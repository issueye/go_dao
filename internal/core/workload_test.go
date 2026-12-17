package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func buildTestImage(t *testing.T, m *Manager, vesselfile string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out := filepath.Join(t.TempDir(), "image.img")
	res, err := m.BuildVesselfile(ctx, vesselfile, VesselfileBuildOptions{
		ContextDir: t.TempDir(),
		ImageFile:  out,
	})
	if err != nil {
		t.Fatalf("BuildVesselfile: %v\n%s", err, res.Log)
	}
	return out
}

func waitStartup(t *testing.T, m *Manager, id string, done func(*StartupStatus) bool) *StartupStatus {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		st := m.Status(id)
		if st.Startup != nil && done(st.Startup) {
			return st.Startup
		}
		if time.Now().After(deadline) {
			t.Fatalf("startup status did not reach expected state: %+v", st.Startup)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestVesselfileCmdRunsOnStartAndAppearsBeforeShell(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m := testManager(t)
	image := buildTestImage(t, m, "FROM vessel-base\nWORKDIR /app\nRUN echo hello-from-vesselfile > /app/hello.txt\nCMD [\"cat\", \"/app/hello.txt\"]\n")

	spec := testSpec("m-workload-cat", "workload-cat")
	spec.ImageFile = image
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	startup := waitStartup(t, m, spec.ID, func(s *StartupStatus) bool { return !s.Running })
	if len(startup.Command) != 2 || startup.Command[0] != "cat" || startup.Command[1] != "/app/hello.txt" {
		t.Fatalf("startup command = %v", startup.Command)
	}
	if startup.ExitCode != 0 || !strings.Contains(startup.Output, "hello-from-vesselfile") {
		t.Fatalf("startup result = %+v", startup)
	}

	// Once the short-lived CMD exits, connecting opens a shell whose
	// terminal begins with what the command printed.
	s, err := m.OpenPty(ctx, spec.ID, 100, 30)
	if err != nil {
		t.Fatalf("OpenPty: %v", err)
	}
	defer s.Close()
	if s.Attached() {
		t.Fatal("finished startup command should fall back to an interactive shell")
	}
	out := startPtyCollector(s)
	waitPtyText(t, out, "hello-from-vesselfile", 5*time.Second)
	if _, err := io.WriteString(s, "printf 'SHELL_AFTER_CMD:%s\\n' \"$PWD\"\r"); err != nil {
		t.Fatal(err)
	}
	waitPtyText(t, out, "SHELL_AFTER_CMD:/app", 5*time.Second)
}

func TestRunningStartupCommandStreamsToTerminalAndSurvivesDetach(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m := testManager(t)
	image := buildTestImage(t, m, "FROM vessel-base\nWORKDIR /app\nCMD [\"sh\", \"-c\", \"echo workload-ready; sleep 30\"]\n")

	spec := testSpec("m-workload-long", "workload-long")
	spec.ImageFile = image
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	startup := waitStartup(t, m, spec.ID, func(s *StartupStatus) bool {
		return s.Running && strings.Contains(s.Output, "workload-ready")
	})
	if startup.ExitCode != 0 {
		t.Fatalf("running startup exit code = %d", startup.ExitCode)
	}

	s, err := m.OpenPty(ctx, spec.ID, 90, 25)
	if err != nil {
		t.Fatalf("attach OpenPty: %v", err)
	}
	if !s.Attached() {
		t.Fatal("OpenPty did not attach to the running startup command")
	}
	out := startPtyCollector(s)
	waitPtyText(t, out, "workload-ready", 5*time.Second)
	if err := s.Resize(110, 35); err != nil {
		t.Fatalf("resize attached terminal: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("detach: %v", err)
	}

	// Detaching must not send SIGHUP or otherwise end the image program.
	time.Sleep(100 * time.Millisecond)
	st := m.Status(spec.ID)
	if !m.Running(spec.ID) || st.Startup == nil || !st.Startup.Running {
		t.Fatalf("detaching ended the startup workload: %+v", st)
	}

	// Reconnecting replays its output again, then streams live output.
	s2, err := m.OpenPty(ctx, spec.ID, 90, 25)
	if err != nil {
		t.Fatalf("re-attach OpenPty: %v", err)
	}
	if !s2.Attached() {
		_ = s2.Close()
		t.Fatal("reconnect did not attach to the still-running command")
	}
	out2 := startPtyCollector(s2)
	waitPtyText(t, out2, "workload-ready", 5*time.Second)
	if err := s2.Close(); err != nil {
		t.Fatalf("second detach: %v", err)
	}
	if err := m.Stop(spec.ID); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

func TestVesselfileHTTPServerRunsAndAnswersPublishedPort(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m := testManager(t)

	// vessel-base is BusyBox: nc -l is the smallest HTTP server available
	// without adding a binary to the build context. Each connection answers
	// with a fixed response, then the loop listens again for the next one.
	body := "hello from vesselfile http\n"
	response := "HTTP/1.1 200 OK\\r\\n" +
		"Content-Type: text/plain; charset=utf-8\\r\\n" +
		"Content-Length: " + strconv.Itoa(len(body)) + "\\r\\n" +
		"Connection: close\\r\\n\\r\\n" + body
	script := "while true; do printf '" + response + "' | nc -l -p 8080; done"
	cmdJSON, err := json.Marshal([]string{"sh", "-c", script})
	if err != nil {
		t.Fatal(err)
	}
	vesselfile := "FROM vessel-base\nWORKDIR /app\nEXPOSE 8080\nCMD " + string(cmdJSON) + "\n"
	image := buildTestImage(t, m, vesselfile)

	spec := testSpec("m-workload-http", "workload-http")
	spec.ImageFile = image
	spec.Ports = []PortSpec{{ID: "p-http", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 8080}}
	started, err := m.Start(ctx, spec)
	if err != nil {
		t.Fatalf("start HTTP server image: %v", err)
	}
	if started.Startup == nil || !started.Startup.Running {
		t.Fatalf("HTTP server CMD was not started: %+v", started.Startup)
	}
	if len(started.Startup.Command) != 3 || started.Startup.Command[0] != "sh" || started.Startup.Command[1] != "-c" || !strings.Contains(started.Startup.Command[2], "nc -l -p 8080") {
		t.Fatalf("startup command = %v", started.Startup.Command)
	}
	if len(started.Published) != 1 || started.Published[0].HostAddr == "" {
		t.Fatalf("published endpoints = %+v", started.Published)
	}
	url := "http://" + started.Published[0].HostAddr + "/healthz"

	client := &http.Client{Timeout: 3 * time.Second}
	get := func() (string, error) {
		var lastErr error
		for attempt := 0; attempt < 50; attempt++ {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return "", err
			}
			resp, err := client.Do(req)
			if err != nil {
				lastErr = err
				time.Sleep(100 * time.Millisecond)
				continue
			}
			raw, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				lastErr = readErr
				time.Sleep(100 * time.Millisecond)
				continue
			}
			if resp.StatusCode != http.StatusOK || string(raw) != body {
				lastErr = fmt.Errorf("status=%d body=%q", resp.StatusCode, raw)
				time.Sleep(100 * time.Millisecond)
				continue
			}
			return string(raw), nil
		}
		return "", lastErr
	}
	if _, err := get(); err != nil {
		t.Fatalf("GET %s never returned the expected response: %v, status %+v", url, err, m.Status(spec.ID).Startup)
	}

	// curl is provided by Vessel inside the built image too, so the service
	// can be checked from the guest's own shell without installing anything.
	curlRes, err := m.Exec(ctx, spec.ID, "curl -fsS http://127.0.0.1:8080/healthz")
	if err != nil {
		t.Fatalf("guest curl: %v", err)
	}
	if curlRes.ExitCode != 0 || curlRes.Stdout != body || curlRes.Stderr != "" {
		t.Fatalf("guest curl = exit %d stdout %q stderr %q, want %q", curlRes.ExitCode, curlRes.Stdout, curlRes.Stderr, body)
	}

	// The server is a long-running startup command: after answering a
	// request it is still running, and a terminal attaches to it.
	st := m.Status(spec.ID)
	if st.Startup == nil || !st.Startup.Running {
		t.Fatalf("HTTP server stopped after serving a request: %+v", st.Startup)
	}
	pty, err := m.OpenPty(ctx, spec.ID, 90, 25)
	if err != nil {
		t.Fatalf("attach terminal to HTTP server: %v", err)
	}
	if !pty.Attached() {
		_ = pty.Close()
		t.Fatal("OpenPty did not attach to the running HTTP server")
	}
	if err := pty.Close(); err != nil {
		t.Fatalf("detach HTTP terminal: %v", err)
	}

	// A second request proves detaching the terminal did not stop the
	// server and the loop accepts connections after the first response.
	secondBody, err := get()
	if err != nil {
		t.Fatalf("second GET %s never returned the expected response: %v, status %+v", url, err, m.Status(spec.ID).Startup)
	}
	if secondBody != body {
		t.Fatalf("second GET body = %q, want %q", secondBody, body)
	}
}
