package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace", "state.json")
	s := NewStore(path)
	st, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Networks) != 1 || st.Networks[0].ID != DefaultNetworkID {
		t.Fatalf("fresh state has no default network: %+v", st.Networks)
	}
	st.Appearance = "dark"
	st.Machines = []MachineSpec{{
		ID: "m-store", Name: "stored-node", MemoryMB: 512, NetworkID: DefaultNetworkID,
		Aliases:   []string{"node", "db"},
		Egress:    []EgressRule{{ID: "r", Effect: "allow", Host: "example.com", Ports: []int{443}}},
		Ports:     []PortSpec{{ID: "p", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 8080}},
		CreatedAt: time.Now().Truncate(time.Second),
	}}
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Appearance != "dark" || len(got.Machines) != 1 {
		t.Fatalf("round trip lost data: %+v", got)
	}
	m := got.Machines[0]
	if m.Name != "stored-node" || m.Aliases[1] != "db" || m.Egress[0].Ports[0] != 443 || m.Ports[0].GuestPort != 8080 {
		t.Fatalf("round trip changed machine: %+v", m)
	}
}

func TestStoreBacksUpCorruptState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path)
	st, err := s.Load()
	if err == nil {
		t.Fatal("Load should report corrupt JSON")
	}
	if len(st.Networks) != 1 || st.Machines != nil {
		t.Fatalf("fallback state is not default: %+v", st)
	}
	matches, _ := filepath.Glob(path + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("corrupt backup count = %d, want 1", len(matches))
	}
	if raw, _ := os.ReadFile(matches[0]); string(raw) != "{not json" {
		t.Fatalf("backup content = %q", string(raw))
	}
	// A later successful save replaces the primary file without touching the backup.
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(matches[0]); err != nil {
		t.Fatalf("backup disappeared after save: %v", err)
	}
}

func TestNormalizeStateRepairsMissingFields(t *testing.T) {
	st := State{Machines: []MachineSpec{{Name: "bare-node"}}}
	NormalizeState(&st)
	if st.Version != StateVersion || st.Appearance != "system" {
		t.Fatalf("defaults missing: %+v", st)
	}
	if len(st.Networks) == 0 || st.Networks[0].ID != DefaultNetworkID {
		t.Fatalf("default network was not added")
	}
	m := st.Machines[0]
	if m.ID == "" || m.MemoryMB != 256 || m.CreatedAt.IsZero() {
		t.Fatalf("machine defaults missing: %+v", m)
	}
}

func TestValidation(t *testing.T) {
	st := DefaultState()
	st.Machines = []MachineSpec{{ID: "m1", Name: "node-one"}}
	if err := ValidateMachineName("node-one", &st, ""); err == nil {
		t.Fatal("duplicate machine name accepted")
	}
	if err := ValidateMachineName("node-one", &st, "m1"); err != nil {
		t.Fatalf("self duplicate should be allowed: %v", err)
	}
	if err := ValidateMachineName("bad name", &st, ""); err == nil {
		t.Fatal("invalid machine name accepted")
	}
	if err := ValidateNetworkName("dev-net", &st, ""); err != nil {
		t.Fatalf("valid network name rejected: %v", err)
	}
	if err := ValidateNetworkName("Dev_Net", &st, ""); err == nil {
		t.Fatal("invalid network name accepted")
	}
	aliases, err := ParseAliases(" db, worker，db ")
	if err != nil || len(aliases) != 2 {
		t.Fatalf("aliases = %v, %v", aliases, err)
	}
	ports, err := ParseEgressPorts("80, 443 443")
	if err != nil || len(ports) != 2 || ports[1] != 443 {
		t.Fatalf("ports = %v, %v", ports, err)
	}
	if _, err := ParseEgressPorts("80,notaport"); err == nil {
		t.Fatal("invalid port accepted")
	}
	valid := PortSpec{Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 8080}
	if err := ValidatePortSpec(valid); err != nil {
		t.Fatalf("valid port rejected: %v", err)
	}
	valid.GuestPort = 70000
	if err := ValidatePortSpec(valid); err == nil {
		t.Fatal("invalid guest port accepted")
	}
}
