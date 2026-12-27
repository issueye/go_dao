// Package mcp implements the Model Context Protocol primitives Vessel uses:
// a small JSON-RPC 2.0 dispatcher and a stateless Streamable HTTP transport.
// It has no dependency on the desktop UI or on any third-party MCP SDK.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"
)

const (
	// LatestProtocolVersion is the newest MCP revision this server implements.
	LatestProtocolVersion = "2025-06-18"

	jsonRPCVersion = "2.0"

	codeParseError       = -32700
	codeInvalidRequest   = -32600
	codeMethodNotFound   = -32601
	codeInvalidParams    = -32602
	codeInternalError    = -32603
	codeRequestCancelled = -32800
	codeResourceNotFound = -32002
)

var supportedProtocolVersions = []string{
	LatestProtocolVersion,
	"2025-03-26",
	"2024-11-05",
}

// Implementation identifies this MCP server to clients.
type Implementation struct {
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"`
	Version    string `json:"version"`
	WebsiteURL string `json:"websiteUrl,omitempty"`
}

// ToolAnnotations are optional behavioural hints from the MCP tool spec.
type ToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint,omitempty"`
	DestructiveHint bool `json:"destructiveHint,omitempty"`
	IdempotentHint  bool `json:"idempotentHint,omitempty"`
	OpenWorldHint   bool `json:"openWorldHint,omitempty"`
}

// HandlerFunc executes a tool. Returning an error produces a tool result with
// isError=true (a model can read and recover from it), not a JSON-RPC fault.
type HandlerFunc func(ctx context.Context, args json.RawMessage) (any, error)

// Tool is one MCP tool definition. InputSchema must be a JSON Schema object.
type Tool struct {
	Name        string           `json:"name"`
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description"`
	InputSchema map[string]any   `json:"inputSchema"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
	Handler     HandlerFunc      `json:"-"`
}

// Resource is one readable MCP resource (for example, agent-facing docs).
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`

	Read func(ctx context.Context) (string, error) `json:"-"`
}

// TextContent is a text item in a tool or prompt result.
type TextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallResult is the MCP tools/call result for one tool invocation.
type CallResult struct {
	Content           []TextContent   `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

// DecodeArgs decodes a tool's JSON arguments into T. The object must not
// contain unknown fields or trailing JSON; omitted or null arguments decode as
// the zero value. The error text is safe to return to a model as a tool error.
func DecodeArgs[T any](raw json.RawMessage) (T, error) {
	var out T
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return out, nil
	}
	if raw[0] != '{' {
		return out, errors.New("arguments 必须是一个 JSON 对象")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return out, fmt.Errorf("参数无效: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return out, errors.New("参数无效: 包含多余的内容")
	}
	return out, nil
}

type activeCall struct {
	cancel context.CancelFunc
}

// Server is a concurrency-safe MCP request dispatcher. It is intentionally
// stateless between HTTP requests; the only shared mutable state is the set
// of in-flight tool calls used for notifications/cancelled.
type Server struct {
	info         Implementation
	instructions string

	tools       []Tool
	toolIndex   map[string]int
	resources   []Resource
	resourceMap map[string]int

	mu     sync.Mutex
	active map[string][]*activeCall

	readOnly bool
}

// SetReadOnly restricts the server to tools annotated ReadOnlyHint:
// tools/list hides the rest and tools/call rejects them. Call before
// serving.
func (s *Server) SetReadOnly(v bool) { s.readOnly = v }

func toolReadOnly(t Tool) bool {
	return t.Annotations != nil && t.Annotations.ReadOnlyHint
}

// NewServer creates a server with protocol scaffolding but no tools yet.
func NewServer(info Implementation, instructions string) *Server {
	if strings.TrimSpace(info.Name) == "" {
		info.Name = "vessel"
	}
	return &Server{
		info:         info,
		instructions: instructions,
		toolIndex:    map[string]int{},
		resourceMap:  map[string]int{},
		active:       map[string][]*activeCall{},
	}
}

// AddTool registers a tool. A later registration with the same name replaces
// the earlier one while preserving listing order.
func (s *Server) AddTool(t Tool) {
	if t.InputSchema == nil {
		t.InputSchema = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	if i, ok := s.toolIndex[t.Name]; ok {
		s.tools[i] = t
		return
	}
	s.toolIndex[t.Name] = len(s.tools)
	s.tools = append(s.tools, t)
}

// AddResource registers a readable resource, replacing an equal URI.
func (s *Server) AddResource(r Resource) {
	if i, ok := s.resourceMap[r.URI]; ok {
		s.resources[i] = r
		return
	}
	s.resourceMap[r.URI] = len(s.resources)
	s.resources = append(s.resources, r)
}

// Tools returns a copy of the registered tool metadata.
func (s *Server) Tools() []Tool {
	return append([]Tool(nil), s.tools...)
}

// Resources returns a copy of the registered resources.
func (s *Server) Resources() []Resource {
	return append([]Resource(nil), s.resources...)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Reply is the transport-independent result of handling one HTTP POST body.
// An empty Body means the input consisted only of notifications and HTTP
// should answer 202 Accepted.
type Reply struct {
	Status int
	Body   []byte
}

// Handle processes one JSON-RPC message or batch and returns the bytes to
// send. Protocol-level faults use JSON-RPC error responses; tool failures are
// successful JSON-RPC responses whose CallResult has isError=true.
func (s *Server) Handle(ctx context.Context, raw []byte) Reply {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || !json.Valid(raw) {
		return jsonReply(400, encodeResponse(nil, nil, &rpcError{Code: codeParseError, Message: "Parse error: 请求体不是有效的 JSON"}))
	}
	if raw[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return jsonReply(400, encodeResponse(nil, nil, &rpcError{Code: codeInvalidRequest, Message: "Invalid Request: 无效的批量请求"}))
		}
		if len(items) == 0 {
			return jsonReply(400, encodeResponse(nil, nil, &rpcError{Code: codeInvalidRequest, Message: "Invalid Request: 批量请求不能为空"}))
		}
		responses := make([]json.RawMessage, 0, len(items))
		for _, item := range items {
			if resp, ok := s.handleMessage(ctx, item); ok {
				responses = append(responses, resp)
			}
		}
		if len(responses) == 0 {
			return Reply{Status: 202}
		}
		body, err := json.Marshal(responses)
		if err != nil {
			log.Printf("mcp: encode batch response: %v", err)
			return Reply{Status: 500}
		}
		return Reply{Status: 200, Body: body}
	}
	resp, ok := s.handleMessage(ctx, raw)
	if !ok {
		return Reply{Status: 202}
	}
	status := 200
	var probe struct {
		Error *rpcError `json:"error"`
	}
	if err := json.Unmarshal(resp, &probe); err == nil && probe.Error != nil &&
		(probe.Error.Code == codeParseError || probe.Error.Code == codeInvalidRequest) {
		status = 400
	}
	return Reply{Status: status, Body: resp}
}

func jsonReply(status int, body []byte) Reply {
	return Reply{Status: status, Body: body}
}

func encodeResponse(id json.RawMessage, result any, rpcErr *rpcError) []byte {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	// A response carries exactly one of result or error. Clearing result on a
	// fault also keeps omitempty from emitting a typed zero value.
	if rpcErr != nil {
		result = nil
	}
	raw, err := json.Marshal(rpcResponse{JSONRPC: jsonRPCVersion, ID: id, Result: result, Error: rpcErr})
	if err != nil {
		log.Printf("mcp: encode response: %v", err)
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"Internal error"}}`)
	}
	return raw
}

func (s *Server) handleMessage(ctx context.Context, raw json.RawMessage) (json.RawMessage, bool) {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return encodeResponse(nil, nil, &rpcError{Code: codeInvalidRequest, Message: "Invalid Request: 请求必须是 JSON-RPC 2.0 对象"}), true
	}
	hasID := len(req.ID) != 0
	if req.JSONRPC != jsonRPCVersion || strings.TrimSpace(req.Method) == "" {
		if !hasID {
			return nil, false
		}
		return encodeResponse(req.ID, nil, &rpcError{Code: codeInvalidRequest, Message: "Invalid Request: 需要 jsonrpc=\"2.0\" 与 method"}), true
	}
	if !hasID {
		s.handleNotification(req)
		return nil, false
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		return encodeResponse(req.ID, nil, &rpcError{Code: codeMethodNotFound, Message: "Method not found: " + req.Method}), true
	}
	result, rpcErr := s.dispatch(ctx, req)
	return encodeResponse(req.ID, result, rpcErr), true
}

func (s *Server) handleNotification(req rpcRequest) {
	if req.Method != "notifications/cancelled" {
		// notifications/initialized, progress cancellations and unknown
		// notifications are accepted silently by this stateless server.
		return
	}
	var params struct {
		RequestID json.RawMessage `json:"requestId"`
		Reason    string          `json:"reason"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || len(params.RequestID) == 0 {
		return
	}
	s.cancelCall(string(params.RequestID))
}

func (s *Server) dispatch(ctx context.Context, req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params)
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return s.listTools(req.Params)
	case "tools/call":
		return s.callTool(ctx, req.ID, req.Params)
	case "resources/list":
		return s.listResources(req.Params)
	case "resources/templates/list":
		return map[string]any{"resourceTemplates": []any{}}, nil
	case "resources/read":
		return s.readResource(ctx, req.Params)
	default:
		return nil, &rpcError{Code: codeMethodNotFound, Message: "Method not found: " + req.Method}
	}
}

func (s *Server) initialize(params json.RawMessage) (any, *rpcError) {
	requested := ""
	if trimmed := bytes.TrimSpace(params); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if err := json.Unmarshal(trimmed, &p); err != nil {
			return nil, &rpcError{Code: codeInvalidParams, Message: "initialize 参数无效"}
		}
		requested = p.ProtocolVersion
	}
	version := LatestProtocolVersion
	for _, supported := range supportedProtocolVersions {
		if requested == supported {
			version = requested
			break
		}
	}
	capabilities := map[string]any{}
	if len(s.tools) > 0 {
		capabilities["tools"] = map[string]any{"listChanged": false}
	}
	if len(s.resources) > 0 {
		capabilities["resources"] = map[string]any{"subscribe": false, "listChanged": false}
	}
	result := map[string]any{
		"protocolVersion": version,
		"capabilities":    capabilities,
		"serverInfo":      s.info,
	}
	if s.instructions != "" {
		result["instructions"] = s.instructions
	}
	return result, nil
}

func (s *Server) listTools(params json.RawMessage) (any, *rpcError) {
	if err := checkEmptyCursor(params); err != nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: err.Error()}
	}
	if !s.readOnly {
		return map[string]any{"tools": s.tools}, nil
	}
	tools := make([]Tool, 0, len(s.tools))
	for _, t := range s.tools {
		if toolReadOnly(t) {
			tools = append(tools, t)
		}
	}
	return map[string]any{"tools": tools}, nil
}

func (s *Server) listResources(params json.RawMessage) (any, *rpcError) {
	if err := checkEmptyCursor(params); err != nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: err.Error()}
	}
	return map[string]any{"resources": s.resources}, nil
}

func checkEmptyCursor(params json.RawMessage) error {
	trimmed := bytes.TrimSpace(params)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var p struct {
		Cursor string `json:"cursor"`
	}
	if err := json.Unmarshal(trimmed, &p); err != nil {
		return errors.New("分页参数无效")
	}
	if p.Cursor != "" {
		return errors.New("分页游标无效：此列表没有更多页")
	}
	return nil
}

func (s *Server) readResource(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(params, &p); err != nil || strings.TrimSpace(p.URI) == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "resources/read 需要 uri 参数"}
	}
	index, ok := s.resourceMap[p.URI]
	if !ok {
		return nil, &rpcError{Code: codeResourceNotFound, Message: "资源不存在: " + p.URI}
	}
	resource := s.resources[index]
	if resource.Read == nil {
		return nil, &rpcError{Code: codeInternalError, Message: "资源不可读取: " + p.URI}
	}
	text, err := resource.Read(ctx)
	if err != nil {
		return nil, &rpcError{Code: codeInternalError, Message: "读取资源失败: " + err.Error()}
	}
	return map[string]any{"contents": []map[string]any{{
		"uri": p.URI, "mimeType": resource.MIMEType, "text": text,
	}}}, nil
}

func (s *Server) callTool(ctx context.Context, id json.RawMessage, params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(bytes.TrimSpace(params)) == 0 || json.Unmarshal(params, &p) != nil || strings.TrimSpace(p.Name) == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "tools/call 需要工具名称 name"}
	}
	index, ok := s.toolIndex[p.Name]
	if !ok {
		return nil, &rpcError{Code: codeInvalidParams, Message: "未知工具: " + p.Name}
	}
	args := bytes.TrimSpace(p.Arguments)
	if len(args) == 0 || bytes.Equal(args, []byte("null")) {
		args = []byte("{}")
	}
	if args[0] != '{' {
		return nil, &rpcError{Code: codeInvalidParams, Message: "tools/call 的 arguments 必须是 JSON 对象"}
	}
	tool := s.tools[index]
	if s.readOnly && !toolReadOnly(tool) {
		return nil, &rpcError{Code: codeInvalidParams, Message: "只读模式：工具 " + tool.Name + " 不可用（在 Vessel 设置中关闭只读模式后重试）"}
	}
	if tool.Handler == nil {
		return nil, &rpcError{Code: codeInternalError, Message: "工具未实现: " + tool.Name}
	}

	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	key := string(id)
	call := &activeCall{cancel: cancel}
	s.mu.Lock()
	s.active[key] = append(s.active[key], call)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		calls := s.active[key]
		for i, existing := range calls {
			if existing == call {
				calls = append(calls[:i], calls[i+1:]...)
				break
			}
		}
		if len(calls) == 0 {
			delete(s.active, key)
		} else {
			s.active[key] = calls
		}
		s.mu.Unlock()
	}()

	started := time.Now()
	value, err := invokeSafely(callCtx, tool.Handler, args)
	// Audit log: tool name, duration and outcome only. Arguments may carry
	// commands, paths or environment values and are never logged.
	if err != nil {
		log.Printf("mcp: tool %s failed in %s: %v", tool.Name, time.Since(started).Round(time.Millisecond), err)
	} else {
		log.Printf("mcp: tool %s ok in %s", tool.Name, time.Since(started).Round(time.Millisecond))
	}
	if callCtx.Err() != nil && errors.Is(callCtx.Err(), context.Canceled) {
		return nil, &rpcError{Code: codeRequestCancelled, Message: "请求已取消", Data: map[string]any{"requestId": json.RawMessage(id)}}
	}
	if err != nil {
		text := err.Error()
		if strings.TrimSpace(text) == "" {
			text = "工具执行失败"
		}
		return CallResult{Content: []TextContent{{Type: "text", Text: text}}, IsError: true}, nil
	}
	return successResult(value)
}

func invokeSafely(ctx context.Context, handler HandlerFunc, args json.RawMessage) (value any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("mcp: tool handler panic: %v", recovered)
			err = fmt.Errorf("工具内部错误: %v", recovered)
		}
	}()
	return handler(ctx, args)
}

func successResult(value any) (CallResult, *rpcError) {
	if value == nil {
		value = map[string]any{}
	}
	compact, err := json.Marshal(value)
	if err != nil {
		return CallResult{}, &rpcError{Code: codeInternalError, Message: "编码工具结果失败: " + err.Error()}
	}
	if bytes.Equal(compact, []byte("null")) {
		// A handler that returned a typed nil produced JSON null; tools
		// always return objects, so normalise it to an empty one.
		compact = []byte("{}")
	}
	if len(compact) == 0 || compact[0] != '{' {
		return CallResult{}, &rpcError{Code: codeInternalError, Message: "工具结果必须是 JSON 对象"}
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, compact, "", "  "); err != nil {
		pretty.Reset()
		pretty.Write(compact)
	}
	return CallResult{
		Content:           []TextContent{{Type: "text", Text: pretty.String()}},
		StructuredContent: compact,
	}, nil
}

func (s *Server) cancelCall(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, call := range s.active[key] {
		call.cancel()
	}
}

func supportedProtocolVersion(version string) bool {
	for _, supported := range supportedProtocolVersions {
		if version == supported {
			return true
		}
	}
	return false
}
