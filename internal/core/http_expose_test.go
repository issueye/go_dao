package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestHTTPTestServicePublishedToHost builds the Linux/arm64 HTTP test
// service, runs it in a guest, and reaches it through Vessel's host port
// publication. It also checks that another instance on the internal
// network can reach the service by hostname.
func TestHTTPTestServicePublishedToHost(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	bin := filepath.Join(t.TempDir(), "vessel-http-test")
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w",
		"-o", bin, "./cmd/vessel-http-test")
	build.Dir = root
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build arm64 HTTP test service: %v\n%s", err, out)
	}

	hostDir := t.TempDir()
	binBytes, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostDir, "vessel-http-test"), binBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	spec := testSpec("m-http-e2e", "http-e2e")
	spec.Mounts = []MountSpec{{ID: "mt-http-e2e", HostPath: hostDir, GuestPath: "/work", ReadOnly: true}}
	spec.Ports = []PortSpec{{ID: "p-http-e2e", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 8080}}
	st, err := m.Start(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Published) != 1 {
		t.Fatalf("published ports = %+v", st.Published)
	}
	base := "http://" + st.Published[0].HostAddr

	res, err := m.Exec(ctx, spec.ID,
		"cp /work/vessel-http-test /tmp/vessel-http-test && chmod 755 /tmp/vessel-http-test; "+
			"/tmp/vessel-http-test -listen 0.0.0.0:8080 >/tmp/http.log 2>&1 </dev/null & "+
			"echo $! >/tmp/http.pid; sleep 0.3; cat /tmp/http.log")
	if err != nil {
		t.Fatalf("start HTTP service: %v\n%s\n%s", err, res.Stdout, res.Stderr)
	}

	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	deadline := time.Now().Add(10 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		resp, err := client.Get(base + "/healthz")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && strings.TrimSpace(string(body)) == "ok" {
				lastErr = nil
				break
			}
		}
		if err != nil {
			lastErr = err
		}
		time.Sleep(80 * time.Millisecond)
	}
	if lastErr != nil {
		logs, _ := m.Exec(ctx, spec.ID, "cat /tmp/http.log; cat /tmp/http.pid")
		t.Fatalf("host GET published port %s: %v\n%s", base, lastErr, logs.Stdout)
	}

	resp, err := client.Get(base + "/api/info")
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		Hostname string `json:"hostname"`
		GOOS     string `json:"goos"`
		GOARCH   string `json:"goarch"`
	}
	err = json.NewDecoder(resp.Body).Decode(&info)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if info.Hostname != spec.Name || info.GOOS != "linux" || info.GOARCH != "arm64" {
		t.Fatalf("GET /api/info = %+v", info)
	}

	resp, err = client.Get(base + "/api/echo?message=hello%20vessel")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.TrimSpace(string(body)) != "echo: hello vessel" {
		t.Fatalf("GET /api/echo = %q", body)
	}

	logRes, err := m.Exec(ctx, spec.ID, "cat /tmp/http.log")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logRes.Stdout, "GET /api/info") {
		t.Fatalf("HTTP request log missing host GET: %q", logRes.Stdout)
	}

	clientSpec := testSpec("m-http-client", "http-client")
	if _, err := m.Start(ctx, clientSpec); err != nil {
		t.Fatal(err)
	}
	internal, err := m.Exec(ctx, clientSpec.ID, "wget -qO- --timeout=3 http://http-e2e:8080/healthz")
	if err != nil {
		t.Fatalf("internal-network HTTP GET: %v\n%s\n%s", err, internal.Stdout, internal.Stderr)
	}
	if strings.TrimSpace(internal.Stdout) != "ok" {
		t.Fatalf("internal-network HTTP GET = %q", internal.Stdout)
	}
}
