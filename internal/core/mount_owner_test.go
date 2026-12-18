package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseMountOwner(t *testing.T) {
	for _, tc := range []struct {
		in       string
		uid, gid uint32
		set      bool
		wantErr  bool
	}{
		{"", 0, 0, false, false},
		{"999", 999, 999, true, false},
		{"999:1000", 999, 1000, true, false},
		{"0:0", 0, 0, true, false},
		{"999:x", 0, 0, false, true},
		{"1:2:3", 0, 0, false, true},
	} {
		uid, gid, set, err := ParseMountOwner(tc.in)
		if (err != nil) != tc.wantErr || uid != tc.uid || gid != tc.gid || set != tc.set {
			t.Errorf("ParseMountOwner(%q) = %d,%d,%v,%v", tc.in, uid, gid, set, err)
		}
	}
}

func TestMountOwnerSettingReachesGuest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("owned"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := testManager(t)
	spec := testSpec("m-mount-owner", "mount-owner")
	spec.Mounts = []MountSpec{{
		ID: "mt-owner", HostPath: dir, GuestPath: "/owned",
		ReadOnly: true, Owner: "999:999",
	}}
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, spec.ID, "stat -c '%u:%g' /owned/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(res.Stdout); got != "999:999" {
		t.Fatalf("mounted file owner in guest = %q, want 999:999", got)
	}
	spec.Mounts[0].Owner = "not-a-uid"
	if err := ValidateMountSpec(spec.Mounts[0]); err == nil {
		t.Fatal("invalid mount owner was accepted")
	}
}
