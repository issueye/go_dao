package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type testReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func testServer() *Server {
	s := NewServer(Implementation{Name: "vessel-test", Title: "Vessel Test", Version: "1.2.3"}, "test instructions")
	s.AddTool(Tool{
		Name: "echo", Title: "Echo", Description: "Echo a message.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"message": map[string]any{"type": "string"}},
			"required":   []string{"message"},
		},
		Annotations: &ToolAnnotations{ReadOnlyHint: true},
		Handler: func(_ context.Context, raw json.RawMessage) (any, error) {
			args, err := DecodeArgs[struct {
				Message string `json:"message"`
			}](raw)
			if err != nil {
				return nil, err
			}
			if args.Message == "" {
				return nil, errors.New("message 不能为空")
			}
			return map[string]any{"echo": args.Message}, nil
		},
	})
	s.AddTool(Tool{Name: "panic", Handler: func(context.Context, json.RawMessage) (any, error) {
		panic("boom")
	}})
	s.AddResource(Resource{
		URI: "vessel://guide", Name: "guide", MIMEType: "text/markdown",
		Read: func(context.Context) (string, error) { return "# guide", nil },
	})
	return s
}

func callRPC(t *testing.T, s *Server, body string) testReply {
	t.Helper()
	reply := s.Handle(context.Background(), []byte(body))
	if reply.Status != 200 {
		t.Fatalf("status = %d, want 200; body=%s", reply.Status, reply.Body)
	}
	var out testReply
	if err := json.Unmarshal(reply.Body, &out); err != nil {
		t.Fatalf("decode reply %q: %v", reply.Body, err)
	}
	if out.JSONRPC != "2.0" {
		t.Fatalf("jsonrpc = %q: %s", out.JSONRPC, reply.Body)
	}
	return out
}

func decodeToolResult(t *testing.T, reply testReply) CallResult {
	t.Helper()
	if reply.Error != nil {
		t.Fatalf("unexpected RPC error: %+v", reply.Error)
	}
	var result CallResult
	if err := json.Unmarshal(reply.Result, &result); err != nil {
		t.Fatalf("decode tool result %s: %v", reply.Result, err)
	}
	return result
}

func TestInitializeNegotiatesVersionAndDescribesCapabilities(t *testing.T) {
	s := testServer()
	reply := callRPC(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if string(reply.ID) != "1" || reply.Error != nil {
		t.Fatalf("initialize reply id=%s error=%+v", reply.ID, reply.Error)
	}
	var init struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      Implementation `json:"serverInfo"`
		Instructions    string         `json:"instructions"`
	}
	if err := json.Unmarshal(reply.Result, &init); err != nil {
		t.Fatal(err)
	}
	if init.ProtocolVersion != "2025-03-26" {
		t.Fatalf("negotiated version = %q", init.ProtocolVersion)
	}
	if init.ServerInfo.Name != "vessel-test" || init.Instructions != "test instructions" {
		t.Fatalf("server info/instructions = %+v / %q", init.ServerInfo, init.Instructions)
	}
	if _, ok := init.Capabilities["tools"]; !ok {
		t.Fatal("tools capability missing")
	}
	if _, ok := init.Capabilities["resources"]; !ok {
		t.Fatal("resources capability missing")
	}
	// A version this server does not know is answered with its own latest.
	reply = callRPC(t, s, `{"jsonrpc":"2.0","id":"init-2","method":"initialize","params":{"protocolVersion":"2099-01-01"}}`)
	var second struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := json.Unmarshal(reply.Result, &second); err != nil {
		t.Fatal(err)
	}
	if second.ProtocolVersion != LatestProtocolVersion || string(reply.ID) != `"init-2"` {
		t.Fatalf("fallback version=%q id=%s", second.ProtocolVersion, reply.ID)
	}
	// Notifications produce no JSON-RPC response.
	notif := s.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	if notif.Status != 202 || len(notif.Body) != 0 {
		t.Fatalf("initialized notification status=%d body=%q", notif.Status, notif.Body)
	}
	ping := callRPC(t, s, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if string(ping.Result) != "{}" {
		t.Fatalf("ping result = %s", ping.Result)
	}
}

func TestToolsListCallSuccessAndRecoverableErrors(t *testing.T) {
	s := testServer()
	list := callRPC(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	var listed struct {
		Tools []map[string]any `json:"tools"`
	}
	if err := json.Unmarshal(list.Result, &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 2 || listed.Tools[0]["name"] != "echo" {
		t.Fatalf("tools/list = %s", list.Result)
	}
	if _, leaked := listed.Tools[0]["Handler"]; leaked {
		t.Fatal("tools/list exposed a handler field")
	}
	annotations, _ := listed.Tools[0]["annotations"].(map[string]any)
	if annotations["readOnlyHint"] != true {
		t.Fatalf("annotations = %#v", listed.Tools[0]["annotations"])
	}
	if listed.Tools[0]["inputSchema"].(map[string]any)["type"] != "object" {
		t.Fatal("inputSchema missing")
	}

	ok := decodeToolResult(t, callRPC(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"message":"你好 Vessel"}}}`))
	if ok.IsError || len(ok.Content) != 1 || ok.Content[0].Type != "text" {
		t.Fatalf("unexpected success result: %+v", ok)
	}
	var structured map[string]string
	if err := json.Unmarshal(ok.StructuredContent, &structured); err != nil {
		t.Fatalf("structuredContent = %s: %v", ok.StructuredContent, err)
	}
	if structured["echo"] != "你好 Vessel" {
		t.Fatalf("echo = %q", structured["echo"])
	}
	if !strings.Contains(ok.Content[0].Text, "你好 Vessel") {
		t.Fatalf("text content = %q", ok.Content[0].Text)
	}

	for name, args := range map[string]string{
		"unknown field": `{"message":"hi","surprise":true}`,
		"empty message": `{"message":""}`,
		"wrong type":    `{"message":42}`,
	} {
		reply := callRPC(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":%s}}`, args))
		result := decodeToolResult(t, reply)
		if !result.IsError || len(result.Content) != 1 || result.StructuredContent != nil {
			t.Fatalf("%s: expected tool error, got %+v", name, result)
		}
	}

	// A panic in a handler is isolated and reported as a readable tool error.
	panicked := decodeToolResult(t, callRPC(t, s, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"panic","arguments":{}}}`))
	if !panicked.IsError || !strings.Contains(panicked.Content[0].Text, "工具内部错误") {
		t.Fatalf("panic result = %+v", panicked)
	}

	unknown := callRPC(t, s, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope"}}`)
	if unknown.Error == nil || unknown.Error.Code != codeInvalidParams {
		t.Fatalf("unknown tool error = %+v", unknown.Error)
	}
	badArgs := callRPC(t, s, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"echo","arguments":[1,2]}}`)
	if badArgs.Error == nil || badArgs.Error.Code != codeInvalidParams {
		t.Fatalf("non-object arguments error = %+v", badArgs.Error)
	}
	badMethod := callRPC(t, s, `{"jsonrpc":"2.0","id":7,"method":"vessel/nope"}`)
	if badMethod.Error == nil || badMethod.Error.Code != codeMethodNotFound {
		t.Fatalf("unknown method error = %+v", badMethod.Error)
	}
}

func TestResourcesAndBatchJSONRPC(t *testing.T) {
	s := testServer()
	list := callRPC(t, s, `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`)
	var resources struct {
		Resources []map[string]any `json:"resources"`
	}
	if err := json.Unmarshal(list.Result, &resources); err != nil {
		t.Fatal(err)
	}
	if len(resources.Resources) != 1 || resources.Resources[0]["uri"] != "vessel://guide" || resources.Resources[0]["mimeType"] != "text/markdown" {
		t.Fatalf("resources/list = %s", list.Result)
	}
	read := callRPC(t, s, `{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"vessel://guide"}}`)
	if !strings.Contains(string(read.Result), `"text":"# guide"`) {
		t.Fatalf("resources/read = %s", read.Result)
	}
	missing := callRPC(t, s, `{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"vessel://missing"}}`)
	if missing.Error == nil || missing.Error.Code != codeResourceNotFound {
		t.Fatalf("missing resource error = %+v", missing.Error)
	}

	// A batch may mix calls and notifications; only the calls get replies.
	reply := s.Handle(context.Background(), []byte(`[
		{"jsonrpc":"2.0","id":10,"method":"ping"},
		{"jsonrpc":"2.0","method":"notifications/initialized"},
		{"jsonrpc":"2.0","id":"eleven","method":"tools/call","params":{"name":"echo","arguments":{"message":"batch"}}}
	]`))
	if reply.Status != 200 {
		t.Fatalf("batch status = %d", reply.Status)
	}
	var batch []testReply
	if err := json.Unmarshal(reply.Body, &batch); err != nil {
		t.Fatalf("decode batch: %v: %s", err, reply.Body)
	}
	if len(batch) != 2 || string(batch[0].ID) != "10" || string(batch[1].ID) != `"eleven"` {
		t.Fatalf("batch ids = %+v", batch)
	}
	onlyNotify := s.Handle(context.Background(), []byte(`[{"jsonrpc":"2.0","method":"notifications/initialized"}]`))
	if onlyNotify.Status != 202 || len(onlyNotify.Body) != 0 {
		t.Fatalf("notification batch status=%d body=%q", onlyNotify.Status, onlyNotify.Body)
	}

	for name, raw := range map[string]string{
		"malformed":  `{"jsonrpc":`,
		"empty":      ``,
		"empty list": `[]`,
	} {
		reply := s.Handle(context.Background(), []byte(raw))
		if reply.Status != 400 {
			t.Fatalf("%s status=%d body=%s", name, reply.Status, reply.Body)
		}
		var r testReply
		if err := json.Unmarshal(reply.Body, &r); err != nil || r.Error == nil {
			t.Fatalf("%s error reply = %s", name, reply.Body)
		}
	}
	rawInvalid := s.Handle(context.Background(), []byte(`{"jsonrpc":"1.0","id":1,"method":"ping"}`))
	var invalid testReply
	if err := json.Unmarshal(rawInvalid.Body, &invalid); err != nil || rawInvalid.Status != 400 {
		t.Fatalf("invalid envelope status=%d body=%s", rawInvalid.Status, rawInvalid.Body)
	}
	if invalid.Error == nil || invalid.Error.Code != codeInvalidRequest {
		t.Fatalf("invalid envelope = %+v", invalid.Error)
	}
}

func TestToolsCallCancellationNotification(t *testing.T) {
	s := NewServer(Implementation{Name: "cancel-test", Version: "1"}, "")
	started := make(chan struct{})
	var once sync.Once
	s.AddTool(Tool{Name: "wait", Handler: func(ctx context.Context, _ json.RawMessage) (any, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return nil, ctx.Err()
	}})
	done := make(chan Reply, 1)
	go func() {
		done <- s.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":"slow-id","method":"tools/call","params":{"name":"wait","arguments":{}}}`))
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("tool did not start")
	}
	note := s.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"slow-id","reason":"test"}}`))
	if note.Status != 202 || len(note.Body) != 0 {
		t.Fatalf("cancel notification reply status=%d body=%q", note.Status, note.Body)
	}
	select {
	case reply := <-done:
		var out testReply
		if err := json.Unmarshal(reply.Body, &out); err != nil {
			t.Fatal(err)
		}
		if out.Error == nil || out.Error.Code != codeRequestCancelled {
			t.Fatalf("cancelled call reply = %s", reply.Body)
		}
	case <-time.After(time.Second):
		t.Fatal("tool context was not cancelled")
	}
}

func TestStreamableHTTPTransportAndRequestGuards(t *testing.T) {
	s := testServer()
	ts := httptest.NewUnstartedServer(nil)
	port := ts.Listener.Addr().(*net.TCPAddr).Port
	ts.Config.Handler = s.HTTPHandler(HTTPOptions{Port: port})
	ts.Start()
	defer ts.Close()
	endpoint := ts.URL + "/mcp"
	client := ts.Client()

	post := func(body, contentType, origin, protocol string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		req.Header.Set("Accept", "application/json, text/event-stream")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if protocol != "" {
			req.Header.Set("MCP-Protocol-Version", protocol)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	readBody := func(resp *http.Response) string {
		t.Helper()
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}

	resp := post(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"http-test","version":"1"}}}`, "application/json; charset=utf-8", "", "")
	body := readBody(resp)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("initialize status=%d headers=%v body=%s", resp.StatusCode, resp.Header, body)
	}
	resp = post(`{"jsonrpc":"2.0","id":"p1","method":"ping"}`, "application/json", "http://127.0.0.1:"+strconv.Itoa(port), "2025-06-18")
	body = readBody(resp)
	if resp.StatusCode != 200 || !strings.Contains(body, `"id":"p1"`) {
		t.Fatalf("valid origin ping status=%d body=%s", resp.StatusCode, body)
	}
	resp = post(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, "application/json", "", "")
	body = readBody(resp)
	if resp.StatusCode != http.StatusAccepted || body != "" {
		t.Fatalf("notification status=%d body=%q", resp.StatusCode, body)
	}

	get, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err = client.Do(get)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(resp)
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET status=%d allow=%q body=%s", resp.StatusCode, resp.Header.Get("Allow"), body)
	}

	cases := []struct {
		name, body, contentType, origin, protocol string
		wantStatus                                int
	}{
		{"evil origin", `{"jsonrpc":"2.0","id":2,"method":"ping"}`, "application/json", "https://evil.example", "", http.StatusForbidden},
		{"null origin", `{"jsonrpc":"2.0","id":2,"method":"ping"}`, "application/json", "null", "", http.StatusForbidden},
		{"other local port", `{"jsonrpc":"2.0","id":2,"method":"ping"}`, "application/json", "http://127.0.0.1:1", "", http.StatusForbidden},
		{"wrong content type", `{"jsonrpc":"2.0","id":2,"method":"ping"}`, "text/plain", "", "", http.StatusUnsupportedMediaType},
		{"missing content type", `{"jsonrpc":"2.0","id":2,"method":"ping"}`, "", "", "", http.StatusUnsupportedMediaType},
		{"unsupported protocol", `{"jsonrpc":"2.0","id":2,"method":"ping"}`, "application/json", "", "2099-01-01", http.StatusBadRequest},
		{"parse error", `{broken`, "application/json", "", "", http.StatusBadRequest},
		{"oversized", strings.Repeat(" ", MaxBodyBytes+10), "application/json", "", "", http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		resp := post(tc.body, tc.contentType, tc.origin, tc.protocol)
		got := readBody(resp)
		if resp.StatusCode != tc.wantStatus {
			t.Fatalf("%s: status=%d want=%d body=%s", tc.name, resp.StatusCode, tc.wantStatus, got)
		}
	}

	// Bad Accept is rejected before reading any JSON-RPC message.
	req, _ := http.NewRequest(http.MethodPost, endpoint, bytes.NewBufferString(`{"jsonrpc":"2.0","id":5,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/plain")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(resp)
	if resp.StatusCode != http.StatusNotAcceptable {
		t.Fatalf("bad Accept status=%d", resp.StatusCode)
	}

	// DNS rebinding is also blocked when a non-loopback Host or wrong port is supplied.
	for _, host := range []string{"evil.example:" + strconv.Itoa(port), "127.0.0.1:1", "127.0.0.1.evil.example:" + strconv.Itoa(port)} {
		req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":6,"method":"ping"}`))
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		resp, err = client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = readBody(resp)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("Host %q status=%d, want 403", host, resp.StatusCode)
		}
	}
	// Unknown path is not an MCP endpoint.
	resp, err = client.Get(ts.URL + "/other")
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown path status=%d", resp.StatusCode)
	}
}
