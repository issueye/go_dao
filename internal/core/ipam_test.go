package core

import (
	"strings"
	"testing"
)

func TestNormalizeStateMigratesToPerNetworkAddresses(t *testing.T) {
	st := State{
		Version: 2,
		Networks: []NetworkSpec{
			{ID: DefaultNetworkID, Name: "default"},
			{ID: "net-lab", Name: "lab"},
		},
		Machines: []MachineSpec{
			{ID: "m1", Name: "linux-01", NetworkID: DefaultNetworkID},
			{ID: "m2", Name: "linux-02", NetworkID: DefaultNetworkID},
			{ID: "m3", Name: "lab-01", NetworkID: "net-lab"},
			{ID: "m4", Name: "offline"},
		},
	}
	NormalizeState(&st)
	if st.Version != StateVersion {
		t.Fatalf("version = %d, want %d", st.Version, StateVersion)
	}
	if st.Networks[0].Subnet != "172.30.0.0/24" || st.Networks[1].Subnet != "172.30.1.0/24" {
		t.Fatalf("subnets = %q, %q", st.Networks[0].Subnet, st.Networks[1].Subnet)
	}
	want := map[string]string{
		"m1": "172.30.0.1",
		"m2": "172.30.0.2",
		"m3": "172.30.1.1", // another network has its own address space
		"m4": "",
	}
	for _, m := range st.Machines {
		if m.IPAddress != want[m.ID] {
			t.Errorf("%s (%s) address = %q, want %q", m.Name, m.NetworkID, m.IPAddress, want[m.ID])
		}
	}
}

func TestNormalizeStateRepairsInvalidAndDuplicateLeases(t *testing.T) {
	st := State{
		Networks: []NetworkSpec{
			{ID: DefaultNetworkID, Name: "default", Subnet: "198.18.0.0/15"},
			{ID: "net-a", Name: "a", Subnet: "172.30.9.0/24"},
			{ID: "net-b", Name: "b", Subnet: "172.30.9.0/24"},
		},
		Machines: []MachineSpec{
			{ID: "m1", Name: "one", NetworkID: DefaultNetworkID, IPAddress: "172.30.0.2"},
			{ID: "m2", Name: "two", NetworkID: DefaultNetworkID, IPAddress: "172.30.0.2"},
			{ID: "m3", Name: "three", NetworkID: DefaultNetworkID, IPAddress: "not-an-ip"},
			{ID: "m4", Name: "four", NetworkID: DefaultNetworkID, IPAddress: "172.30.0.255"},
			{ID: "m5", Name: "five", NetworkID: "net-a", IPAddress: "172.30.9.42"},
		},
	}
	NormalizeState(&st)
	if got := []string{st.Networks[0].Subnet, st.Networks[1].Subnet, st.Networks[2].Subnet}; got[0] != "172.30.0.0/24" || got[1] != "172.30.9.0/24" || got[2] != "172.30.1.0/24" {
		t.Fatalf("normalized subnets = %v", got)
	}
	want := []string{"172.30.0.2", "172.30.0.1", "172.30.0.3", "172.30.0.4", "172.30.9.42"}
	for i, w := range want {
		if got := st.Machines[i].IPAddress; got != w {
			t.Errorf("%s address = %q, want %q", st.Machines[i].Name, got, w)
		}
	}
}

func TestAssignNetworkAndMachineAddress(t *testing.T) {
	st := DefaultState()
	NormalizeState(&st)
	mk := func(id string) MachineSpec {
		return MachineSpec{ID: id, Name: id, MemoryMB: 256}
	}
	allocate := func(m *MachineSpec, network string) {
		t.Helper()
		m.NetworkID = network
		if err := AssignMachineAddress(&st, m); err != nil {
			t.Fatalf("AssignMachineAddress(%s, %s): %v", m.ID, network, err)
		}
		exists := false
		for i := range st.Machines {
			if st.Machines[i].ID == m.ID {
				st.Machines[i] = *m
				exists = true
			}
		}
		if !exists {
			st.Machines = append(st.Machines, *m)
		}
	}

	lab := NetworkSpec{ID: "net-lab", Name: "lab"}
	if err := AssignNetworkSubnet(&st, &lab); err != nil {
		t.Fatal(err)
	}
	if lab.Subnet != "172.30.1.0/24" {
		t.Fatalf("lab subnet = %q", lab.Subnet)
	}
	st.Networks = append(st.Networks, lab)
	if err := AssignNetworkSubnet(&st, &lab); err != nil || lab.Subnet != "172.30.1.0/24" {
		t.Fatalf("idempotent subnet assignment = %q, %v", lab.Subnet, err)
	}

	a, b, c := mk("m-a"), mk("m-b"), mk("m-c")
	allocate(&a, "net-lab")
	allocate(&b, "net-lab")
	allocate(&c, DefaultNetworkID)
	if a.IPAddress != "172.30.1.1" || b.IPAddress != "172.30.1.2" || c.IPAddress != "172.30.0.1" {
		t.Fatalf("assigned addresses = %q, %q, %q", a.IPAddress, b.IPAddress, c.IPAddress)
	}

	// Moving a running or stopped instance releases its old lease and
	// acquires one from the destination network.
	allocate(&a, DefaultNetworkID)
	if a.IPAddress != "172.30.0.2" {
		t.Fatalf("moved address = %q, want 172.30.0.2", a.IPAddress)
	}
	d := mk("m-d")
	allocate(&d, "net-lab")
	if d.IPAddress != "172.30.1.1" {
		t.Fatalf("released address was not reused: %q", d.IPAddress)
	}
	allocate(&b, "net-lab") // re-allocating is stable
	if b.IPAddress != "172.30.1.2" {
		t.Fatalf("stable address changed to %q", b.IPAddress)
	}
	allocate(&d, "")
	if d.IPAddress != "" {
		t.Fatalf("detached instance still has address %q", d.IPAddress)
	}
}

func TestNetworkPoolIsBounded(t *testing.T) {
	var st State
	seen := make(map[string]bool)
	for i := 0; i < 256; i++ {
		n := NetworkSpec{ID: "net-" + itoa(i), Name: "net-" + itoa(i)}
		if err := AssignNetworkSubnet(&st, &n); err != nil {
			t.Fatalf("network %d: %v", i, err)
		}
		if seen[n.Subnet] || !strings.HasPrefix(n.Subnet, "172.30.") {
			t.Fatalf("network %d got invalid or duplicate subnet %q", i, n.Subnet)
		}
		seen[n.Subnet] = true
		st.Networks = append(st.Networks, n)
	}
	oneTooMany := NetworkSpec{ID: "net-overflow", Name: "overflow"}
	if err := AssignNetworkSubnet(&st, &oneTooMany); err == nil {
		t.Fatal("exhausted address pool still handed out a subnet")
	}
}
