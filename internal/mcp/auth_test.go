package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadOnlyModeFiltersAndRejects(t *testing.T) {
	s := testServer()
	s.SetReadOnly(true)
	reply := callRPC(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if strings.Contains(string(reply.Result), `"panic"`) {
		t.Fatalf("write tool leaked into read-only list: %s", reply.Result)
	}
	if !strings.Contains(string(reply.Result), `"echo"`) {
		t.Fatalf("read tool missing from read-only list: %s", reply.Result)
	}
	reply = callRPC(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"panic","arguments":{}}}`)
	if reply.Error == nil || !strings.Contains(reply.Error.Message, "只读模式") {
		t.Fatalf("write call should be rejected, got %+v", reply.Error)
	}
	reply = callRPC(t, s, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"message":"hi"}}}`)
	if reply.Error != nil {
		t.Fatalf("read call should pass, got %+v", reply.Error)
	}
}

func TestHTTPTokenAuth(t *testing.T) {
	s := testServer()
	handler := s.HTTPHandler(HTTPOptions{Port: 47821, Token: "vessel-secret"})
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, tc := range []struct {
		auth string
		want int
	}{
		{"", http.StatusUnauthorized},
		{"Bearer wrong", http.StatusUnauthorized},
		{"vessel-secret", http.StatusUnauthorized},
		{"Bearer vessel-secret", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47821/mcp", strings.NewReader(body))
		req.Host = "127.0.0.1:47821"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("auth %q: status %d, want %d (%s)", tc.auth, rec.Code, tc.want, rec.Body)
		}
	}
}
