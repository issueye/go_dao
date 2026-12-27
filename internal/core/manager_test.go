package core

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()
	m, err := NewManager(Options{
		ImagesDir:    filepath.Join(dir, "images"),
		ArtifactsDir: filepath.Join(dir, "artifacts"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Shutdown)
	return m
}

func testSpec(id, name string) MachineSpec {
	return MachineSpec{
		ID:        id,
		Name:      name,
		MemoryMB:  256,
		NetworkID: DefaultNetworkID,
		CreatedAt: time.Now(),
	}
}

func TestStartExecStop(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	spec := testSpec("m-test", "vessel-test")
	st, err := m.Start(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Running || st.BootedAt.IsZero() || st.BootDuration <= 0 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if !m.Running(spec.ID) {
		t.Fatal("Running is false after Start")
	}

	res, err := m.Exec(ctx, spec.ID, "printf hello; printf oops >&2; exit 3")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if res.Stdout != "hello" || res.Stderr != "oops" || res.ExitCode != 3 {
		t.Fatalf("unexpected ExecResult: %+v", res)
	}
	if res.Duration <= 0 {
		t.Fatal("Exec duration was not measured")
	}

	if _, err := m.Exec(ctx, spec.ID, "hostname"); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(spec.ID); err != nil {
		t.Fatal(err)
	}
	if m.Running(spec.ID) {
		t.Fatal("Running is true after Stop")
	}
	if _, err := m.Exec(ctx, spec.ID, "echo nope"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("Exec after Stop = %v, want ErrNotRunning", err)
	}
	if err := m.Stop(spec.ID); err != nil {
		t.Fatalf("second Stop should be a no-op: %v", err)
	}
}

func TestStartTwiceIsRejected(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	spec := testSpec("m-twice", "twice-node")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(ctx, spec); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Start = %v, want ErrAlreadyRunning", err)
	}
}

func TestNetworkHostnameAndNameConflict(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	a := testSpec("m-a", "node-a")
	b := testSpec("m-b", "node-b")
	if _, err := m.Start(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(ctx, b); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, a.ID, "hostname")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(res.Stdout) != "node-a" {
		t.Fatalf("hostname = %q, want node-a", res.Stdout)
	}
	dup := testSpec("m-dup", "node-a")
	if _, err := m.Start(ctx, dup); err == nil {
		t.Fatal("starting a duplicate network name should fail")
	}
	if m.Running("m-dup") {
		t.Fatal("failed duplicate is marked running")
	}
}

func TestPublishUnpublishOnLiveMachine(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	spec := testSpec("m-ports", "ports-node")
	spec.Ports = []PortSpec{{ID: "p-1", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 18080}}
	st, err := m.Start(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Published) != 1 {
		t.Fatalf("published = %+v", st.Published)
	}
	first := st.Published[0]
	if !strings.HasPrefix(first.HostAddr, "127.0.0.1:") || first.GuestPort != 18080 {
		t.Fatalf("unexpected first endpoint: %+v", first)
	}
	added, err := m.PublishPort(spec.ID, PortSpec{ID: "p-2", Proto: "udp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 18081})
	if err != nil {
		t.Fatal(err)
	}
	if added.PortID != "p-2" || added.Proto != "udp" {
		t.Fatalf("unexpected added port: %+v", added)
	}
	if got := len(m.Status(spec.ID).Published); got != 2 {
		t.Fatalf("published count = %d, want 2", got)
	}
	if err := m.UnpublishPort(spec.ID, "p-1"); err != nil {
		t.Fatal(err)
	}
	st = m.Status(spec.ID)
	if len(st.Published) != 1 || st.Published[0].PortID != "p-2" {
		t.Fatalf("published after unpublish = %+v", st.Published)
	}
}

func TestSnapshotAndRuntimePack(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-pack", "pack-node")
	spec.Egress = []EgressRule{{ID: "r1", Effect: "allow", Host: "example.com", Ports: []int{80, 443}}}
	hostDir := t.TempDir()
	spec.Mounts = []MountSpec{{ID: "mt-pack", HostPath: hostDir, GuestPath: "/work", ReadOnly: true}}
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, spec.ID, "echo vessel > /tmp/vessel-proof; cat /tmp/vessel-proof")
	if err != nil || strings.TrimSpace(res.Stdout) != "vessel" {
		t.Fatalf("setup exec: %+v, %v", res, err)
	}

	out := t.TempDir()
	snapPath := filepath.Join(out, "pack-node.snap")
	n, err := m.Snapshot(ctx, spec.ID, snapPath)
	if err != nil {
		t.Fatal(err)
	}
	if n <= 0 {
		t.Fatal("empty snapshot")
	}
	if data, err := os.ReadFile(snapPath); err != nil || !strings.HasPrefix(string(data), "go-linux snapshot\n") {
		t.Fatalf("snapshot header: %v", err)
	}

	packPath := filepath.Join(out, "pack-node.vesselpack")
	man, err := m.PackRuntime(ctx, spec, "default", packPath)
	if err != nil {
		t.Fatal(err)
	}
	if man.Format != RuntimePackFormat || man.NetworkName != "default" || man.ImageIncluded {
		t.Fatalf("unexpected manifest: %+v", man)
	}
	if len(man.Machine.Mounts) != 0 || man.OmittedMounts != 1 {
		t.Fatalf("runtime pack must omit local host mounts: %+v omitted=%d", man.Machine.Mounts, man.OmittedMounts)
	}
	if man.Machine.ID != spec.ID || len(man.Machine.Egress) != 1 {
		t.Fatalf("manifest lost machine spec: %+v", man.Machine)
	}
	zr, err := zip.OpenReader(packPath)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	_ = zr.Close()
	if !names["manifest.json"] || !names["README.txt"] || names["image.img"] {
		t.Fatalf("unexpected zip files: %v", names)
	}

	imported, err := m.ImportRuntimePack(ctx, packPath)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Machine.ID != "" || imported.Machine.Name != "pack-node" {
		t.Fatalf("unexpected imported manifest: %+v", imported.Machine)
	}
	if imported.Machine.ImageFile != "" || imported.ImageIncluded {
		t.Fatalf("base pack should not have an image: %+v", imported)
	}
	if len(imported.Machine.Mounts) != 0 {
		t.Fatalf("imported pack restored a host mount path: %+v", imported.Machine.Mounts)
	}
}

func TestImportRejectsUnknownPack(t *testing.T) {
	m := testManager(t)
	p := filepath.Join(t.TempDir(), "bad.vesselpack")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("manifest.json")
	_, _ = w.Write([]byte(`{"format":"other/v9"}`))
	_ = zw.Close()
	_ = f.Close()
	if _, err := m.ImportRuntimePack(context.Background(), p); err == nil {
		t.Fatal("ImportRuntimePack accepted an unknown format")
	}
}

func TestBuildEgressShapes(t *testing.T) {
	allow, deny, _ := buildEgress([]EgressRule{
		{Effect: "allow", Host: "example.com", Ports: []int{80, 443}, AllowPrivate: true},
		{Effect: "allow", Host: "*"},
		{Effect: "deny", Host: "bad.example", Ports: []int{25}},
	})
	if len(allow) != 2 || len(deny) != 1 {
		t.Fatalf("allow=%d deny=%d", len(allow), len(deny))
	}
}

func TestParseJITAuto(t *testing.T) {
	cases := []struct {
		setting, goos, goarch string
		want                  string
	}{
		{"", "darwin", "arm64", "BasicBlockJIT"},
		{"auto", "linux", "arm64", "BasicBlockJIT"},
		{"", "windows", "amd64", "NoJIT"},
		{"", "windows", "arm64", "NoJIT"},
		{"", "linux", "amd64", "NoJIT"},
		{"no", "darwin", "arm64", "NoJIT"},
		{"region", "linux", "amd64", "RegionJIT"},
		{"basic", "linux", "amd64", "BasicBlockJIT"},
	}
	for _, tc := range cases {
		jit, err := parseJITFor(tc.setting, tc.goos, tc.goarch)
		if err != nil || jit.String() != tc.want {
			t.Fatalf("parseJITFor(%q, %s, %s) = %v, %v; want %s", tc.setting, tc.goos, tc.goarch, jit, err, tc.want)
		}
	}
	if _, err := parseJITFor("turbo", "linux", "arm64"); err == nil {
		t.Fatal("unknown JIT mode should error")
	}
}
