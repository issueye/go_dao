// Command vessel-http-server is a small HTTP service for running with Vessel.
// It is a static Go program: cross-compile it for the guest's linux/arm64 and
// copy it into an image, or run it on the host while developing.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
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
	started  time.Time
	hostname string
	requests atomic.Uint64
}

func main() {
	defaultListen := strings.TrimSpace(os.Getenv("VESSEL_HTTP_ADDR"))
	if defaultListen == "" {
		defaultListen = "0.0.0.0:8080"
	}
	listen := flag.String("listen", defaultListen, "TCP address to listen on")
	flag.Parse()

	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown"
	}
	svc := &service{started: time.Now(), hostname: hostname}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("listen %s: %v", *listen, err)
	}
	server := &http.Server{
		Handler:           svc.handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	log.Printf("Vessel HTTP server listening on http://%s", ln.Addr())
	log.Printf("try: /  /healthz  /api/info  /api/echo?message=hello")
	if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	log.Print("server stopped")
}

func (s *service) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.index)
	mux.HandleFunc("/healthz", s.healthz)
	mux.HandleFunc("/api/info", s.info)
	mux.HandleFunc("/api/echo", s.echo)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		s.requests.Add(1)
		mux.ServeHTTP(w, r)
		log.Printf("%s %s from %s in %s", r.Method, r.URL.RequestURI(), r.RemoteAddr, time.Since(started).Round(time.Millisecond))
	})
}

func (s *service) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "hello from vessel-http-server\nhostname: %s\n", s.hostname)
}

func (s *service) healthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintln(w, "ok")
}

func (s *service) info(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message":  "hello from Vessel",
		"hostname": s.hostname,
		"goos":     runtime.GOOS,
		"goarch":   runtime.GOARCH,
		"uptime":   time.Since(s.started).Round(time.Millisecond).String(),
		"requests": s.requests.Load(),
		"path":     r.URL.Path,
	})
}

func (s *service) echo(w http.ResponseWriter, r *http.Request) {
	message := r.URL.Query().Get("message")
	if message == "" {
		message = "hello"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "echo: %s\n", message)
}
