package app

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"
	"vessel/internal/mcp"

	"vessel/internal/formatx"
)

// mcpServerRuntime is one live loopback HTTP listener serving /mcp. The app
// replaces it as a unit when the port or enabled state changes.
type mcpServerRuntime struct {
	endpoint string
	port     int
	server   *http.Server
}

// mcpRuntimeStatus is safe to read from the UI thread while the serve
// goroutine is still running.
type mcpRuntimeStatus struct {
	Running  bool
	Endpoint string
	Port     int
	Error    string
}

func (a *app) mcpStatus() mcpRuntimeStatus {
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	status := mcpRuntimeStatus{Error: a.mcpErr}
	if a.mcpRuntime != nil {
		status.Running = true
		status.Endpoint = a.mcpRuntime.endpoint
		status.Port = a.mcpRuntime.port
	}
	return status
}

// startMCPService binds the loopback port and starts serving the MCP
// endpoint. port 0 asks the OS for an ephemeral port (used by tests); the
// desktop app passes the validated configured port.
func (a *app) startMCPService(port int) error {
	if port != 0 {
		if err := core.ValidateMCPPort(port); err != nil {
			a.mcpMu.Lock()
			a.mcpErr = err.Error()
			a.mcpMu.Unlock()
			return err
		}
	}
	a.stopMCPService()
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		wrapped := fmt.Errorf("无法监听 MCP 本地端口 127.0.0.1:%d: %w", port, err)
		a.mcpMu.Lock()
		a.mcpErr = wrapped.Error()
		a.mcpMu.Unlock()
		return wrapped
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	server := newVesselMCPServer(a)
	server.SetReadOnly(a.state.MCP.ReadOnly)
	rt := &mcpServerRuntime{
		endpoint: fmt.Sprintf("http://127.0.0.1:%d/mcp", actualPort),
		port:     actualPort,
	}
	mux := http.NewServeMux()
	token := ""
	if a.state.MCP.RequireAuth {
		token = a.state.MCP.Token
	}
	mux.Handle("/mcp", server.HTTPHandler(mcp.HTTPOptions{Port: actualPort, Token: token}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = fmt.Fprintf(w, `{"status":"ok","server":%q,"version":%q}`+"\n", core.AppName, core.AppVersion)
	})
	httpServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
		// No WriteTimeout: pulls, builds and snapshots are synchronous tool
		// calls and may legitimately take many minutes. Clients cancel via
		// notifications/cancelled or by closing the HTTP request.
	}
	rt.server = httpServer
	a.mcpMu.Lock()
	a.mcpRuntime = rt
	a.mcpErr = ""
	a.mcpMu.Unlock()
	log.Printf("Vessel: MCP 服务已启动：%s（仅本机回环）", rt.endpoint)

	go func() {
		serveErr := httpServer.Serve(listener)
		if serveErr == nil || errors.Is(serveErr, http.ErrServerClosed) {
			return
		}
		log.Printf("Vessel: MCP 服务异常停止: %v", serveErr)
		a.mcpMu.Lock()
		if a.mcpRuntime == rt {
			a.mcpRuntime = nil
			a.mcpErr = "MCP 服务异常停止: " + serveErr.Error()
		}
		a.mcpMu.Unlock()
		if a.postUI != nil {
			a.postUI(func() { a.refresh() })
		}
	}()
	return nil
}

// stopMCPService closes the listener and active connections. It does not wait
// for in-flight tool calls, so it is safe to call on the UI thread during
// quit even when a tool is waiting on that thread.
func (a *app) stopMCPService() {
	a.mcpMu.Lock()
	rt := a.mcpRuntime
	a.mcpRuntime = nil
	a.mcpMu.Unlock()
	if rt != nil && rt.server != nil {
		_ = rt.server.Close()
	}
}

func (a *app) startConfiguredMCPService() {
	if !a.state.MCP.Enabled {
		return
	}
	if err := a.startMCPService(a.state.MCP.Port); err != nil {
		log.Printf("Vessel: MCP 服务启动失败: %v", err)
		a.toast(components.ToastWarning, "MCP 服务未启动", formatx.ShortErr(err, 200))
	}
}

// saveMCPSettings validates the draft, applies it immediately, persists it
// and records the outcome. A failed bind is transactional: the previous
// persisted setting is kept and, if the service was running before, it is
// restored on its old port so a port conflict cannot take MCP offline.
func (a *app) saveMCPSettings() {
	a.mcpSaveErr = ""
	port, err := strconv.Atoi(strings.TrimSpace(a.mcpPortDraft))
	if err != nil {
		a.mcpSaveErr = "MCP 服务端口必须是数字"
		a.refresh()
		return
	}
	if err := core.ValidateMCPPort(port); err != nil {
		a.mcpSaveErr = err.Error()
		a.refresh()
		return
	}
	enabled := a.mcpEnabledDraft
	a.mcpPortDraft = strconv.Itoa(port)
	previous := a.state.MCP
	next := core.MCPSettings{
		Enabled: enabled, Port: port,
		RequireAuth: a.mcpAuthDraft, Token: previous.Token, ReadOnly: a.mcpReadOnlyDraft,
	}
	if next.RequireAuth && next.Token == "" {
		next.Token = core.NewMCPToken()
	}
	// startMCPService reads auth/read-only from state, so stage next
	// before binding; rollback restores previous.
	a.state.MCP = next
	a.stopMCPService()
	a.mcpMu.Lock()
	a.mcpErr = ""
	a.mcpMu.Unlock()
	if enabled {
		if err := a.startMCPService(port); err != nil {
			a.mcpSaveErr = err.Error()
			a.state.MCP = previous
			if previous.Enabled {
				if rollbackErr := a.startMCPService(previous.Port); rollbackErr != nil {
					a.mcpSaveErr = fmt.Sprintf("%v；恢复原端口 %d 也失败: %v", err, previous.Port, rollbackErr)
				}
			}
			a.record("system", "error", "MCP 服务启动失败", err.Error())
			a.toast(components.ToastError, "无法启动 MCP 服务", formatx.ShortErr(err, 180)+"；已保留原设置")
			a.refresh()
			return
		}
	}
	a.saveState()
	detail := fmt.Sprintf("已关闭本地 MCP 服务 · 端口 %d", port)
	if enabled {
		detail = fmt.Sprintf("http://127.0.0.1:%d/mcp · 仅本机回环", port)
	}
	a.record("system", "info", "更新 MCP 服务设置", detail)
	a.toast(components.ToastSuccess, "MCP 服务设置已保存", detail)
	a.refresh()
}

// mcpConfiguredEndpoint is shown even while the service is stopped so the
// user can copy the endpoint they configured.
func (a *app) mcpConfiguredEndpoint() string {
	port := a.state.MCP.Port
	if port <= 0 {
		port = core.DefaultMCPPort
	}
	return fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
}

// regenerateMCPToken rotates the bearer token and restarts the service
// so the old token stops working immediately.
func (a *app) regenerateMCPToken() {
	a.state.MCP.Token = core.NewMCPToken()
	a.state.MCP.RequireAuth = true
	a.mcpAuthDraft = true
	a.saveState()
	if a.state.MCP.Enabled {
		if err := a.startMCPService(a.state.MCP.Port); err != nil {
			a.toast(components.ToastError, "令牌已更换但服务重启失败", formatx.ShortErr(err, 180))
			a.refresh()
			return
		}
	}
	a.record("system", "info", "更换 MCP 访问令牌", "旧令牌立即失效")
	a.toast(components.ToastSuccess, "MCP 令牌已更换", "请把新令牌同步到 MCP 客户端。")
	a.refresh()
}

func maskedToken(token string) string {
	if len(token) <= 12 {
		return "••••"
	}
	return token[:10] + "…" + token[len(token)-4:]
}
