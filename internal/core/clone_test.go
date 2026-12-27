package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCloneMachineSpec(t *testing.T) {
	st := DefaultState()
	src := MachineSpec{
		ID: "m-src", Name: "web", MemoryMB: 512, NetworkID: DefaultNetworkID,
		IPAddress: "172.30.0.2", Aliases: []string{"www"},
		Env:    []string{"A=1"},
		Egress: []EgressRule{{ID: "r1", Effect: "allow", Host: "example.com", Ports: []int{443}}},
		Ports:  []PortSpec{{ID: "p1", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 8080, GuestPort: 80}},
		Mounts: []MountSpec{{ID: "mnt1", HostPath: "/tmp/data", GuestPath: "/data"}},
	}
	st.Machines = []MachineSpec{src}
	clone, err := CloneMachineSpec(&st, src, SuggestedCloneName(&st, src.Name+"-copy"))
	if err != nil {
		t.Fatal(err)
	}
	if clone.ID == src.ID || clone.Name != "web-copy" {
		t.Fatalf("clone identity = %s %s", clone.ID, clone.Name)
	}
	if clone.IPAddress == "" || clone.IPAddress == src.IPAddress {
		t.Fatalf("clone IP = %q, want a fresh assignment", clone.IPAddress)
	}
	if len(clone.Aliases) != 0 {
		t.Fatalf("clone aliases = %v, want none", clone.Aliases)
	}
	if len(clone.Ports) != 1 || clone.Ports[0].HostPort != 0 || clone.Ports[0].GuestPort != 80 {
		t.Fatalf("clone ports = %+v", clone.Ports)
	}
	clone.Env[0] = "A=2"
	clone.Egress[0].Ports[0] = 8443
	if src.Env[0] != "A=1" || src.Egress[0].Ports[0] != 443 {
		t.Fatal("clone shares slices with source")
	}
	if _, err := CloneMachineSpec(&st, src, "web"); err == nil {
		t.Fatal("clone with taken name should fail")
	}
}

// TestSnapshotRestoreAndClone boots a real instance, snapshots it with a
// background process and a file in memory, restores it after a stop, and
// verifies both survive. It also boots a clone of the spec.
func TestSnapshotRestoreAndClone(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-snap", "snap-node")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Exec(ctx, spec.ID, "echo persisted > /tmp/marker.txt; sleep 300 & echo started"); err != nil {
		t.Fatal(err)
	}
	snapPath := filepath.Join(t.TempDir(), "snap-node.snap")
	if _, err := m.Snapshot(ctx, spec.ID, snapPath); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(spec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.RestoreSnapshot(ctx, spec, snapPath); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, spec.ID, "cat /tmp/marker.txt; ps | grep -c '[s]leep 300'")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Stdout, "persisted") {
		t.Fatalf("restored marker missing: %q", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "\n1") && !strings.HasSuffix(strings.TrimSpace(res.Stdout), "1") {
		t.Fatalf("background sleep did not survive restore: %q", res.Stdout)
	}
	if err := m.Stop(spec.ID); err != nil {
		t.Fatal(err)
	}

	// Restore as a second machine from the same snapshot file.
	st := DefaultState()
	st.Machines = []MachineSpec{spec}
	clone, err := CloneMachineSpec(&st, spec, "snap-node-copy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.RestoreSnapshot(ctx, clone, snapPath); err != nil {
		t.Fatal(err)
	}
	res, err = m.Exec(ctx, clone.ID, "cat /tmp/marker.txt")
	if err != nil || !strings.Contains(res.Stdout, "persisted") {
		t.Fatalf("clone restore exec = %q, %v", res.Stdout, err)
	}
	if err := m.Stop(clone.ID); err != nil {
		t.Fatal(err)
	}
}
