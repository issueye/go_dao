package core

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingWriterRotates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vessel.log")
	w, err := NewRotatingWriter(path, 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"first line\n", "second line\n", "third line\n", "fourth line\n"} {
		if _, err := w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vessel.log", "vessel.log.1", "vessel.log.2"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s after rotation: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "vessel.log.3")); !os.IsNotExist(err) {
		t.Fatalf("backup count not enforced: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "fourth") {
		t.Fatalf("current log should hold the newest line, got %q", data)
	}
}

func TestCrashReportAndBundle(t *testing.T) {
	ws := t.TempDir()
	home, _ := os.UserHomeDir()
	stack := []byte("goroutine 1 [running]:\n" + filepath.Join(home, "secret", "main.go") + ":1\n")
	path, err := WriteCrashReport(ws, "boom", stack)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "panic: boom") || !strings.Contains(string(data), "version: "+AppVersion) {
		t.Fatalf("crash report missing fields:\n%s", data)
	}
	if home != "" && strings.Contains(string(data), home) {
		t.Fatalf("crash report leaks home path:\n%s", data)
	}
	if got := LatestCrashReport(ws); got != path {
		t.Fatalf("LatestCrashReport = %q, want %q", got, path)
	}

	if err := os.WriteFile(filepath.Join(LogDir(ws), "vessel.log"), []byte("log line in "+home+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(ws, "artifacts", "diagnostics.zip")
	if err := ExportDiagnosticBundle(ws, out, DiagnosticSummary{Machines: 2, Networks: 1, Artifacts: 3, Running: 1}); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	names := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 8192)
		n, _ := rc.Read(buf)
		rc.Close()
		names[f.Name] = string(buf[:n])
	}
	if !strings.Contains(names["summary.txt"], "machines: 2 (running 1)") {
		t.Fatalf("summary missing counts: %q", names["summary.txt"])
	}
	foundLog, foundCrash := false, false
	for name, content := range names {
		if home != "" && strings.Contains(content, home) {
			t.Fatalf("bundle entry %s leaks home path", name)
		}
		foundLog = foundLog || name == "logs/vessel.log"
		foundCrash = foundCrash || strings.HasPrefix(name, "logs/crash-")
	}
	if !foundLog || !foundCrash {
		t.Fatalf("bundle missing log/crash entries: %v", names)
	}
	if _, ok := names["state.json"]; ok {
		t.Fatal("bundle must not include state.json")
	}
}
