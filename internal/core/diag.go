package core

import (
	"archive/zip"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Diagnostics: file logging with rotation, crash reports and an exportable
// diagnostic bundle. Everything stays inside the workspace directory; the
// bundle redacts the user's home path and never includes state.json,
// environment values or guest data.

// RotatingWriter appends to a file and rotates it by size, keeping a fixed
// number of backups (name.log.1, name.log.2, ...). It is safe for
// concurrent use.
type RotatingWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	backups  int
	file     *os.File
	size     int64
}

func NewRotatingWriter(path string, maxBytes int64, backups int) (*RotatingWriter, error) {
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	if backups < 0 {
		backups = 0
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	w := &RotatingWriter{path: path, maxBytes: maxBytes, backups: backups}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *RotatingWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	w.file = f
	w.size = info.Size()
	return nil
}

func (w *RotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotatingWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	if w.backups == 0 {
		if err := os.Remove(w.path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return w.open()
	}
	oldest := fmt.Sprintf("%s.%d", w.path, w.backups)
	_ = os.Remove(oldest)
	for i := w.backups - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", w.path, i), fmt.Sprintf("%s.%d", w.path, i+1))
	}
	if err := os.Rename(w.path, w.path+".1"); err != nil {
		return err
	}
	return w.open()
}

func (w *RotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// LogDir is the diagnostics directory inside a workspace.
func LogDir(workspaceDir string) string {
	return filepath.Join(workspaceDir, "logs")
}

// SetupFileLogging mirrors the standard logger to a rotating file under
// <workspace>/logs/vessel.log (5 MiB × 3 backups) in addition to stderr,
// and returns the log file path.
func SetupFileLogging(workspaceDir string) (string, io.Closer, error) {
	path := filepath.Join(LogDir(workspaceDir), "vessel.log")
	w, err := NewRotatingWriter(path, 5<<20, 3)
	if err != nil {
		return "", nil, err
	}
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	log.SetOutput(io.MultiWriter(os.Stderr, w))
	return path, w, nil
}

// WriteCrashReport records a recovered panic with version, platform and
// stack trace under <workspace>/logs/crash-<timestamp>.txt and returns its
// path. The home directory is redacted from the report.
func WriteCrashReport(workspaceDir string, recovered any, stack []byte) (string, error) {
	dir := LogDir(workspaceDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "crash-" + time.Now().Format("20060102-150405") + ".txt"
	path := filepath.Join(dir, name)
	var b strings.Builder
	fmt.Fprintf(&b, "Vessel crash report\n")
	fmt.Fprintf(&b, "time: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "version: %s\n", AppVersion)
	fmt.Fprintf(&b, "platform: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "go: %s\n", runtime.Version())
	fmt.Fprintf(&b, "panic: %v\n\n", recovered)
	b.Write(stack)
	if err := os.WriteFile(path, []byte(redactHome(b.String())), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// LatestCrashReport returns the newest crash report path in the workspace,
// or "" when there is none.
func LatestCrashReport(workspaceDir string) string {
	entries, err := os.ReadDir(LogDir(workspaceDir))
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "crash-") && strings.HasSuffix(e.Name(), ".txt") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return filepath.Join(LogDir(workspaceDir), names[len(names)-1])
}

// DiagnosticSummary is the non-sensitive workspace overview included in a
// diagnostic bundle.
type DiagnosticSummary struct {
	Machines  int
	Networks  int
	Artifacts int
	Running   int
}

// ExportDiagnosticBundle writes a zip with a summary, the log files and
// crash reports (home path redacted) to outPath. It deliberately excludes
// state.json, environment values, images and guest data.
func ExportDiagnosticBundle(workspaceDir, outPath string, summary DiagnosticSummary) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)

	var b strings.Builder
	fmt.Fprintf(&b, "Vessel diagnostic bundle\n")
	fmt.Fprintf(&b, "time: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "version: %s\n", AppVersion)
	fmt.Fprintf(&b, "platform: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "go: %s\n", runtime.Version())
	fmt.Fprintf(&b, "machines: %d (running %d)\n", summary.Machines, summary.Running)
	fmt.Fprintf(&b, "networks: %d\n", summary.Networks)
	fmt.Fprintf(&b, "artifacts: %d\n", summary.Artifacts)
	if err := writeZipText(zw, "summary.txt", b.String()); err != nil {
		f.Close()
		return err
	}

	entries, _ := os.ReadDir(LogDir(workspaceDir))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(LogDir(workspaceDir), e.Name()))
		if err != nil {
			continue
		}
		if err := writeZipText(zw, "logs/"+e.Name(), redactHome(string(data))); err != nil {
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writeZipText(zw *zip.Writer, name, text string) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, text)
	return err
}

// redactHome replaces the user's home directory with "~" so diagnostic
// files can be shared without leaking the account name or layout.
func redactHome(s string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return s
	}
	s = strings.ReplaceAll(s, home, "~")
	if slash := filepath.ToSlash(home); slash != home {
		s = strings.ReplaceAll(s, slash, "~")
	}
	return s
}
