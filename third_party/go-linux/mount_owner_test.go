package linux

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMountOwnerOverridesReportedOwnerAndAllowsOwnerChmod(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("owned"), 0o644); err != nil {
		t.Fatal(err)
	}
	hd, err := OpenHostDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer hd.Close()

	vm, err := New(Config{Mounts: []Mount{{
		Path:  "/mnt/owned",
		FS:    hd,
		Owner: &MountOwner{UID: 999, GID: 999},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	if _, err := vm.Exec(ctx, "sh", "-c", "echo 'test:x:999:999:test:/tmp:/bin/sh' >> /etc/passwd"); err != nil {
		t.Fatal(err)
	}

	res, err := vm.Exec(ctx, "stat", "-c", "%u:%g", "/mnt/owned/file.txt")
	if err != nil {
		t.Fatalf("stat mounted file: %v (%s)", err, res.Stderr)
	}
	if got := strings.TrimSpace(res.Stdout); got != "999:999" {
		t.Fatalf("mounted file owner = %q, want 999:999", got)
	}

	cmd := vm.Command("chmod", "600", "/mnt/owned/file.txt")
	cmd.User = "999"
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("owner chmod failed: %v", err)
	}
	// Windows HostDir maps mode changes to its read-only attribute, so the
	// resulting Unix permission bits need not be exactly 600 here. The point
	// is that the owner's chmod is accepted instead of returning EPERM.
	res, err = vm.Exec(ctx, "cat", "/mnt/owned/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(res.Stdout); got != "owned" {
		t.Fatalf("file after owner chmod = %q, want owned", got)
	}
}
