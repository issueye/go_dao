// Command vessel-http-test starts a small HTTP service inside a Vessel
// Linux/arm64 guest, for testing port publication to the host.
//
// Build:
//
//	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/vessel-http-test
//
// Run inside the guest, then publish guest port 8080 from Vessel and open
// the published host address in a browser or with curl.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type service struct {
	listen   string
	hostname string
	hits     atomic.Uint64
}

func main() {
	listen := flag.String("listen", "0.0.0.0:8080", "TCP address to listen on")
	flag.Parse()

	host, _ := os.Hostname()
	svc := &service{listen: *listen, hostname: host}
	mux := http.NewServeMux()
	mux.HandleFunc("/", svc.index)
	mux.HandleFunc("/healthz", svc.healthz)
	mux.HandleFunc("/api/info", svc.info)
	mux.HandleFunc("/api/echo", svc.echo)
	mux.HandleFunc("/slow", svc.slow)

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("listen %s: %v", *listen, err)
	}
	log.Printf("Vessel HTTP test service listening on http://%s", ln.Addr())
	log.Printf("guest hostname: %s; build: %s/%s", host, runtime.GOOS, runtime.GOARCH)
	log.Printf("try: /  /healthz  /api/info  /api/echo?message=hello  /slow?ms=2000")

	server := &http.Server{Handler: svc.logRequests(mux)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	log.Print("server stopped")
}

func (s *service) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s from %s in %s", r.Method, r.URL.RequestURI(), r.RemoteAddr, time.Since(start).Round(time.Millisecond))
	})
}

func (s *service) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	n := s.hits.Add(1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>Vessel HTTP test</title>
<style>body{font-family:system-ui,sans-serif;max-width:720px;margin:3em auto;padding:0 1em;line-height:1.5}code{background:#eee;padding:.1em .3em}</style></head>
<body><h1>Vessel HTTP 测试服务</h1>
<p>这个页面来自 Vessel guest 内的 Go HTTP 服务，经宿主机端口映射访问。</p>
<ul><li>guest hostname: <code>%s</code></li><li>build: <code>%s/%s</code></li>
<li>request #%d from <code>%s</code> at %s</li></ul>
<ul><li><a href="/api/info">/api/info</a> — JSON 诊断</li>
<li><a href="/healthz">/healthz</a> — 健康检查</li>
<li><a href="/api/echo?message=hello">/api/echo?message=hello</a></li>
<li><a href="/slow?ms=2000">/slow?ms=2000</a></li></ul>
</body></html>
`, html.EscapeString(s.hostname), runtime.GOOS, runtime.GOARCH, n, html.EscapeString(r.RemoteAddr), time.Now().Format(time.RFC3339))
}

func (s *service) healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "ok")
}

func (s *service) info(w http.ResponseWriter, r *http.Request) {
	payload := map[string]any{
		"message":    "hello from Vessel HTTP test service",
		"hostname":   s.hostname,
		"goos":       runtime.GOOS,
		"goarch":     runtime.GOARCH,
		"listen":     s.listen,
		"request":    r.Method + " " + r.URL.RequestURI(),
		"remoteAddr": r.RemoteAddr,
		"time":       time.Now().Format(time.RFC3339),
		"hits":       s.hits.Load(),
		"headers":    r.Header,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *service) echo(w http.ResponseWriter, r *http.Request) {
	msg := r.URL.Query().Get("message")
	if msg == "" {
		msg = "hello"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "echo: %s\n", msg)
}

func (s *service) slow(w http.ResponseWriter, r *http.Request) {
	ms := 1000
	if raw := strings.TrimSpace(r.URL.Query().Get("ms")); raw != "" {
		var v int
		if _, err := fmt.Sscanf(raw, "%d", &v); err == nil && v >= 0 && v <= 30000 {
			ms = v
		}
	}
	select {
	case <-time.After(time.Duration(ms) * time.Millisecond):
	case <-r.Context().Done():
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "slept %dms\n", ms)
}
