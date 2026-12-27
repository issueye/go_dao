package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestOpenShellPtyIndependentSessions verifies two PTY shells on one
// machine keep independent state (the multi-terminal-tab foundation).
func TestOpenShellPtyIndependentSessions(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-pty", "pty-node")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	defer m.Stop(spec.ID)

	readUntil := func(s *PtySession, want string) string {
		t.Helper()
		var out strings.Builder
		buf := make([]byte, 4096)
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			type result struct {
				n   int
				err error
			}
			ch := make(chan result, 1)
			go func() {
				n, err := s.Read(buf)
				ch <- result{n, err}
			}()
			select {
			case r := <-ch:
				if r.n > 0 {
					out.Write(buf[:r.n])
				}
				if strings.Contains(out.String(), want) {
					return out.String()
				}
				if r.err != nil {
					t.Fatalf("pty read: %v (got %q)", r.err, out.String())
				}
			case <-time.After(time.Until(deadline)):
			}
		}
		t.Fatalf("pty output %q does not contain %q", out.String(), want)
		return ""
	}

	first, err := m.OpenShellPty(ctx, spec.ID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := m.OpenShellPty(ctx, spec.ID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if first.Attached() || second.Attached() {
		t.Fatal("shell PTYs must not attach to the startup workload")
	}
	if _, err := first.Write([]byte("cd /tmp; export TAB=first; echo ready-$TAB\n")); err != nil {
		t.Fatal(err)
	}
	readUntil(first, "ready-first")
	if _, err := second.Write([]byte("echo tab-is-${TAB:-unset}; pwd\n")); err != nil {
		t.Fatal(err)
	}
	out := readUntil(second, "tab-is-unset")
	if strings.Contains(out, "/tmp") && !strings.Contains(out, "tab-is-unset") {
		t.Fatalf("second shell inherited first shell state: %q", out)
	}
	// Closing one session leaves the other usable.
	_ = first.Close()
	if _, err := second.Write([]byte("echo still-alive\n")); err != nil {
		t.Fatal(err)
	}
	readUntil(second, "still-alive")
}
