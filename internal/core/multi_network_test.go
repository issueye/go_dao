package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestMachineJoinsMultipleNetworks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var st State
	st.Version = 2
	st.Networks = []NetworkSpec{
		{ID: "net-a", Name: "a-net"},
		{ID: "net-b", Name: "b-net"},
	}
	hub := testSpec("m-hub", "hub")
	hub.NetworkID = "net-a"
	hub.ExtraNetworks = []NetworkAttachment{{NetworkID: "net-b", Aliases: []string{"gateway"}}}
	peerA := testSpec("m-peer-a", "peera")
	peerA.NetworkID = "net-a"
	peerB := testSpec("m-peer-b", "peerb")
	peerB.NetworkID = "net-b"
	st.Machines = []MachineSpec{hub, peerA, peerB}
	NormalizeState(&st)
	hub, peerA, peerB = st.Machines[0], st.Machines[1], st.Machines[2]
	if hub.IPAddress == "" || len(hub.ExtraNetworks) != 1 || hub.ExtraNetworks[0].IPAddress == "" {
		t.Fatalf("hub addresses not assigned: %+v", hub)
	}
	if hub.ExtraNetworks[0].IPAddress == peerB.IPAddress {
		t.Fatalf("extra address collides with peerb: %s", peerB.IPAddress)
	}

	m := testManager(t)
	for _, spec := range []MachineSpec{hub, peerA, peerB} {
		if _, err := m.Start(ctx, spec); err != nil {
			t.Fatalf("start %s: %v", spec.Name, err)
		}
	}
	// Hub reaches members of both networks by name.
	for _, name := range []string{"peera", "peerb"} {
		res, err := m.Exec(ctx, hub.ID, "ping -c 1 -W 2 "+name)
		if err != nil || res.ExitCode != 0 || !strings.Contains(res.Stdout, "0% packet loss") {
			t.Fatalf("hub ping %s: err=%v exit=%d out=%q", name, err, res.ExitCode, res.Stdout)
		}
	}
	// Peer B reaches hub through its extra-network alias.
	res, err := m.Exec(ctx, peerB.ID, "ping -c 1 -W 2 gateway")
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("peerb ping gateway: err=%v exit=%d out=%q", err, res.ExitCode, res.Stdout)
	}
	// Both addresses are on hub's eth0.
	res, err = m.Exec(ctx, hub.ID, "ip -4 addr show dev eth0")
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{hub.IPAddress, hub.ExtraNetworks[0].IPAddress} {
		if !strings.Contains(res.Stdout, "inet "+addr+"/32") {
			t.Fatalf("hub eth0 missing %s: %q", addr, res.Stdout)
		}
	}
	// Peer A (only net-a) cannot resolve peer B (only net-b).
	res, err = m.Exec(ctx, peerA.ID, "ping -c 1 -W 2 peerb")
	if err == nil && res.ExitCode == 0 {
		t.Fatalf("peera unexpectedly reached peerb: %q", res.Stdout)
	}
}
