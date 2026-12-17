package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestShellSessionPersistsState(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-session", "session-node")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	s, err := m.OpenShell(ctx, spec.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.Alive() {
		t.Fatal("new session is not alive")
	}
	if s.Cwd() == "" {
		t.Fatal("session did not report its initial working directory")
	}

	res, err := s.Run(ctx, "cd /tmp")
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("cd: %+v, %v", res, err)
	}
	if res.WorkingDir != "/tmp" || s.Cwd() != "/tmp" {
		t.Fatalf("cwd after cd = %q/%q, want /tmp", res.WorkingDir, s.Cwd())
	}
	res, err = s.Run(ctx, "export VESSEL_SESSION=kept")
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("export: %+v, %v", res, err)
	}
	res, err = s.Run(ctx, "printf '%s|%s' \"$PWD\" \"$VESSEL_SESSION\"")
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("read state: %+v, %v", res, err)
	}
	if res.Stdout != "/tmp|kept" {
		t.Fatalf("state did not persist: %q", res.Stdout)
	}
	res, err = s.Run(ctx, "echo oops >&2; false")
	if err != nil || res.ExitCode != 1 || !strings.Contains(res.Stdout, "oops") {
		t.Fatalf("stderr/exit code: %+v, %v", res, err)
	}
	// A failing command does not tear the session down.
	res, err = s.Run(ctx, "cd /does-not-exist")
	if err != nil || res.ExitCode == 0 {
		t.Fatalf("bad cd should fail with an exit code: %+v, %v", res, err)
	}
	res, err = s.Run(ctx, "pwd")
	if err != nil || strings.TrimSpace(res.Stdout) != "/tmp" {
		t.Fatalf("cwd after failed cd: %+v, %v", res, err)
	}
}

func TestShellSessionSurvivesBadInputAndTimeout(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-session-timeout", "session-timeout")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	s, err := m.OpenShell(ctx, spec.ID)
	if err != nil {
		t.Fatal(err)
	}
	tctx, tcancel := context.WithTimeout(ctx, 200*time.Millisecond)
	_, err = s.Run(tctx, "sleep 3")
	tcancel()
	if err == nil {
		t.Fatal("sleep with a short deadline returned nil error")
	}
	// A timed-out shell is reset; the machine remains alive and a new session
	// can be opened without restarting it.
	if !m.Running(spec.ID) {
		t.Fatal("session timeout stopped the machine")
	}
	s2, err := m.OpenShell(ctx, spec.ID)
	if err != nil {
		t.Fatalf("open a new session after timeout: %v", err)
	}
	defer s2.Close()
	res, err := s2.Run(ctx, "echo recovered")
	if err != nil || strings.TrimSpace(res.Stdout) != "recovered" {
		t.Fatalf("new session after timeout: %+v, %v", res, err)
	}
}

func TestShellSessionEndsOnExitAndClose(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-session-exit", "session-exit")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	s, err := m.OpenShell(ctx, spec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(ctx, "exit"); err == nil {
		t.Fatal("exit should end the session")
	}
	waitDeadline := time.Now().Add(2 * time.Second)
	for s.Alive() && time.Now().Before(waitDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s.Alive() {
		t.Fatal("session is still alive after exit")
	}
	if _, err := s.Run(ctx, "echo never"); !errors.Is(err, ErrSessionEnded) {
		t.Fatalf("Run on ended session = %v, want ErrSessionEnded", err)
	}
	_ = s.Close()

	s2, err := m.OpenShell(ctx, spec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}
	waitDeadline = time.Now().Add(2 * time.Second)
	for s2.Alive() && time.Now().Before(waitDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s2.Alive() {
		t.Fatal("session is still alive after Close")
	}
}
