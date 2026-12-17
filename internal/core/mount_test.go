package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHostDirMountReadWriteAndReadOnly(t *testing.T) {
	hostDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostDir, "hello.txt"), []byte("from-host"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	rw := testSpec("m-mount-rw", "mount-rw")
	rw.Mounts = []MountSpec{{ID: "mt-rw", HostPath: hostDir, GuestPath: "/work"}}
	if _, err := m.Start(ctx, rw); err != nil {
		t.Fatalf("start with host dir: %v", err)
	}
	res, err := m.Exec(ctx, rw.ID, "cat /work/hello.txt")
	if err != nil || strings.TrimSpace(res.Stdout) != "from-host" {
		t.Fatalf("read mounted file: %+v, %v", res, err)
	}
	res, err = m.Exec(ctx, rw.ID, "printf from-guest > /work/out.txt && cat /work/out.txt")
	if err != nil || res.ExitCode != 0 || res.Stdout != "from-guest" {
		t.Fatalf("write mounted file: %+v, %v", res, err)
	}
	written, err := os.ReadFile(filepath.Join(hostDir, "out.txt"))
	if err != nil || string(written) != "from-guest" {
		t.Fatalf("guest write did not reach host: %q, %v", written, err)
	}
	if err := m.Stop(rw.ID); err != nil {
		t.Fatalf("stop rw: %v", err)
	}

	ro := testSpec("m-mount-ro", "mount-ro")
	ro.Mounts = []MountSpec{{ID: "mt-ro", HostPath: hostDir, GuestPath: "/work", ReadOnly: true}}
	if _, err := m.Start(ctx, ro); err != nil {
		t.Fatalf("start read-only mount: %v", err)
	}
	res, err = m.Exec(ctx, ro.ID, "echo nope > /work/nope.txt")
	if err != nil {
		t.Fatalf("exec read-only attempt returned transport error: %v", err)
	}
	if res.ExitCode == 0 {
		t.Fatalf("write through read-only mount unexpectedly succeeded: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(hostDir, "nope.txt")); !os.IsNotExist(err) {
		t.Fatalf("read-only mount created a host file: %v", err)
	}
	res, err = m.Exec(ctx, ro.ID, "cat /work/hello.txt")
	if err != nil || strings.TrimSpace(res.Stdout) != "from-host" {
		t.Fatalf("read on read-only mount: %+v, %v", res, err)
	}
}

func TestMountValidationAndMissingHostDirectory(t *testing.T) {
	good := MountSpec{ID: "mt", HostPath: t.TempDir(), GuestPath: "/work", ReadOnly: true}
	if err := ValidateMountSpec(good); err != nil {
		t.Fatalf("valid mount rejected: %v", err)
	}
	for _, bad := range []MountSpec{
		{ID: "mt", HostPath: "relative/dir", GuestPath: "/work"},
		{ID: "mt", HostPath: good.HostPath, GuestPath: "relative"},
		{ID: "mt", HostPath: good.HostPath, GuestPath: "/"},
		{ID: "mt", HostPath: good.HostPath, GuestPath: "/a,b"},
		{ID: "mt", HostPath: good.HostPath, GuestPath: "/a\x00b"},
	} {
		if err := ValidateMountSpec(bad); err == nil {
			t.Fatalf("invalid mount accepted: %+v", bad)
		}
	}
	m := testManager(t)
	spec := testSpec("m-missing-host", "missing-host")
	spec.Mounts = []MountSpec{{
		ID: "mt-missing", HostPath: filepath.Join(t.TempDir(), "does-not-exist"), GuestPath: "/work",
	}}
	if _, err := m.Start(context.Background(), spec); err == nil || !strings.Contains(err.Error(), "打开宿主文件夹") {
		t.Fatalf("missing host folder error = %v", err)
	}
	if m.Running(spec.ID) {
		t.Fatal("failed mount start left an instance running")
	}
}
