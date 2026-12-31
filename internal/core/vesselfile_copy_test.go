package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A symlink nested inside a copied directory must not smuggle host files
// from outside the build context into the image.
func TestCopyNestedSymlinkEscapeRejected(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("host-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctxDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(ctxDir, "ok.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(ctxDir, "leak.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	// vm is nil: the escape must be rejected while collecting entries,
	// before anything is written to the guest.
	err := copyFromBuildContext(context.Background(), nil,
		VesselfileInstruction{Op: "COPY", Args: ". /app/"},
		ctxDir, "/", func(string) (string, bool) { return "", false })
	if err == nil || !strings.Contains(err.Error(), "构建上下文之外") {
		t.Fatalf("nested symlink escape error = %v", err)
	}
}

// A nested symlink that stays inside the context still resolves normally.
func TestEntryInfoNestedSymlinkInsideContext(t *testing.T) {
	ctxDir := t.TempDir()
	real := filepath.Join(ctxDir, "real.txt")
	if err := os.WriteFile(real, []byte("inside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ctxDir, "link.txt")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	root, err := filepath.EvalSymlinks(ctxDir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(ctxDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "link.txt" {
			continue
		}
		info, err := entryInfo(root, link, e)
		if err != nil {
			t.Fatalf("entryInfo inside-context symlink: %v", err)
		}
		if !info.Mode().IsRegular() || info.Size() != int64(len("inside\n")) {
			t.Fatalf("entryInfo = %v size %d", info.Mode(), info.Size())
		}
		return
	}
	t.Fatal("link.txt not found in context dir")
}
