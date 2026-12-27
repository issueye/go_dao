package mcp

import (
	"crypto/subtle"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	// MaxBodyBytes bounds a single JSON-RPC request or batch. Tool arguments
	// are small; Vesselfile text is the largest legitimate payload.
	MaxBodyBytes = 4 << 20

	mcpPath = "/mcp"
)

// HTTPOptions configures the Streamable HTTP handler. Port is the actual
// loopback port the listener is bound to; Host and Origin headers must name
// that port. It is required and exists to defeat DNS-rebinding requests.
type HTTPOptions struct {
	Port int
	// Token, when non-empty, requires Authorization: Bearer <token>
	// (constant-time compared) on every request.
	Token string
}

// HTTPHandler returns a stateless MCP Streamable HTTP endpoint at /mcp.
//
// POST accepts JSON-RPC requests and returns application/json (one JSON
// object or a batch array). Notification-only posts receive 202 Accepted with
// no body. This implementation does not open a standalone SSE stream, so GET
// and DELETE return 405 as allowed by the transport specification.
func (s *Server) HTTPHandler(opts HTTPOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != mcpPath {
			http.NotFound(w, r)
			return
		}
		if !validHostHeader(r.Host, opts.Port) {
			http.Error(w, "Forbidden: Host 必须是本机回环地址与当前 MCP 端口", http.StatusForbidden)
			return
		}
		if opts.Token != "" {
			header := strings.TrimSpace(r.Header.Get("Authorization"))
			got := ""
			if rest, ok := strings.CutPrefix(header, "Bearer "); ok {
				got = strings.TrimSpace(rest)
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(opts.Token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="vessel-mcp"`)
				http.Error(w, "Unauthorized: 需要 Authorization: Bearer <令牌>（在 Vessel 设置中查看）", http.StatusUnauthorized)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if origin := r.Header.Get("Origin"); origin != "" && !validOrigin(origin, opts.Port) {
			http.Error(w, "Forbidden: 不接受跨源浏览器请求", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method Not Allowed: 此 MCP 服务仅支持无状态 Streamable HTTP POST /mcp", http.StatusMethodNotAllowed)
			return
		}
		if version := strings.TrimSpace(r.Header.Get("MCP-Protocol-Version")); version != "" && !supportedProtocolVersion(version) {
			writeJSON(w, http.StatusBadRequest, encodeResponse(nil, nil, &rpcError{
				Code: codeInvalidRequest, Message: "不支持的 MCP-Protocol-Version: " + version,
			}))
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.EqualFold(mediaType, "application/json") {
			http.Error(w, "Unsupported Media Type: Content-Type 必须是 application/json", http.StatusUnsupportedMediaType)
			return
		}
		if !acceptable(r.Header.Get("Accept")) {
			http.Error(w, "Not Acceptable: Accept 需要包含 application/json 或 text/event-stream", http.StatusNotAcceptable)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "Payload Too Large: MCP 请求超过 4 MiB", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "Bad Request: 无法读取请求体", http.StatusBadRequest)
			return
		}
		_ = r.Body.Close()
		reply := s.Handle(r.Context(), body)
		if len(reply.Body) == 0 {
			status := reply.Status
			if status == 0 {
				status = http.StatusAccepted
			}
			w.WriteHeader(status)
			return
		}
		status := reply.Status
		if status == 0 {
			status = http.StatusOK
		}
		writeJSON(w, status, reply.Body)
	})
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		log.Printf("mcp: write HTTP response: %v", err)
	}
}

func acceptable(header string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return true
	}
	for _, part := range strings.Split(header, ",") {
		media := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		if media == "application/json" || media == "text/event-stream" || media == "*/*" || media == "application/*" {
			return true
		}
	}
	return false
}

func validHostHeader(hostHeader string, port int) bool {
	if strings.TrimSpace(hostHeader) == "" {
		return false
	}
	host, portText, err := net.SplitHostPort(hostHeader)
	if err != nil {
		// No explicit port (only valid when serving on the default port).
		host = strings.Trim(hostHeader, "[]")
		portText = ""
	}
	if port > 0 && portText != strconv.Itoa(port) {
		return false
	}
	return isLoopbackName(host)
}

func validOrigin(origin string, port int) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if port > 0 && u.Port() != strconv.Itoa(port) {
		return false
	}
	return isLoopbackName(u.Hostname())
}

func isLoopbackName(host string) bool {
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}
