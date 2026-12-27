package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGuestFileBrowser(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-files", "files-node")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	defer m.Stop(spec.ID)
	if _, err := m.Exec(ctx, spec.ID, "mkdir -p /tmp/browse/sub && echo hello-browser > /tmp/browse/a.txt && ln -s a.txt /tmp/browse/link.txt"); err != nil {
		t.Fatal(err)
	}

	entries, err := m.ListGuestDir(ctx, spec.ID, "/tmp/browse")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || !entries[0].IsDir || entries[0].Name != "sub" {
		t.Fatalf("entries = %+v", entries)
	}
	var link *GuestEntry
	for i := range entries {
		if entries[i].Name == "link.txt" {
			link = &entries[i]
		}
	}
	if link == nil || link.Symlink != "a.txt" {
		t.Fatalf("symlink entry = %+v", link)
	}

	data, truncated, err := m.ReadGuestFile(ctx, spec.ID, "/tmp/browse/a.txt", 0)
	if err != nil || truncated || !strings.Contains(string(data), "hello-browser") {
		t.Fatalf("read = %q truncated=%v err=%v", data, truncated, err)
	}
	if _, _, err := m.ReadGuestFile(ctx, spec.ID, "/tmp/browse", 0); err == nil {
		t.Fatal("reading a directory should fail")
	}

	// Download, upload, delete round trip.
	dest := filepath.Join(t.TempDir(), "a.txt")
	if n, err := m.DownloadGuestFile(ctx, spec.ID, "/tmp/browse/a.txt", dest); err != nil || n == 0 {
		t.Fatalf("download n=%d err=%v", n, err)
	}
	if raw, err := os.ReadFile(dest); err != nil || !strings.Contains(string(raw), "hello-browser") {
		t.Fatalf("downloaded = %q err=%v", raw, err)
	}
	src := filepath.Join(t.TempDir(), "up.txt")
	if err := os.WriteFile(src, []byte("uploaded-content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.UploadHostFile(ctx, spec.ID, src, "/tmp/browse/up.txt"); err != nil {
		t.Fatal(err)
	}
	data, _, err = m.ReadGuestFile(ctx, spec.ID, "/tmp/browse/up.txt", 0)
	if err != nil || !strings.Contains(string(data), "uploaded-content") {
		t.Fatalf("uploaded read = %q err=%v", data, err)
	}
	if err := m.MkdirGuest(ctx, spec.ID, "/tmp/browse/made"); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteGuestPath(ctx, spec.ID, "/tmp/browse/made"); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteGuestPath(ctx, spec.ID, "/tmp/browse/up.txt"); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteGuestPath(ctx, spec.ID, "/"); err == nil {
		t.Fatal("deleting root should fail")
	}
}
