package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMCPSettingsDefaultsAndMigration(t *testing.T) {
	fresh := DefaultState()
	if fresh.Version != 5 || !fresh.MCP.Enabled || fresh.MCP.Port != DefaultMCPPort {
		t.Fatalf("fresh MCP defaults = %+v version=%d", fresh.MCP, fresh.Version)
	}

	// A workspace written by Vessel 0.1.0 before MCP existed (version 4, no
	// mcp field) is upgraded with the loopback service enabled by default.
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	legacy := `{"version":4,"appearance":"dark","machines":[],"networks":[{"id":"default","name":"default","subnet":"172.30.0.0/24"}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Version != StateVersion || loaded.Appearance != "dark" {
		t.Fatalf("legacy fields changed: version=%d appearance=%q", loaded.Version, loaded.Appearance)
	}
	if !loaded.MCP.Enabled || loaded.MCP.Port != DefaultMCPPort {
		t.Fatalf("legacy workspace MCP = %+v, want enabled on default port", loaded.MCP)
	}

	// Explicit preferences in a current workspace survive normalization and
	// a disk round trip, including a deliberately disabled service.
	loaded.MCP = MCPSettings{Enabled: false, Port: 51234}
	NormalizeState(&loaded)
	if loaded.MCP.Enabled || loaded.MCP.Port != 51234 {
		t.Fatalf("explicit disabled setting was not preserved: %+v", loaded.MCP)
	}
	if err := NewStore(path).Save(loaded); err != nil {
		t.Fatal(err)
	}
	roundTrip, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if roundTrip.MCP.Enabled || roundTrip.MCP.Port != 51234 {
		t.Fatalf("round trip MCP = %+v", roundTrip.MCP)
	}

	// Missing or out-of-range ports fall back to the documented default
	// without changing the enabled choice.
	for _, port := range []int{-1, 0, 65536, 70000} {
		s := State{Version: StateVersion, MCP: MCPSettings{Enabled: true, Port: port}}
		NormalizeState(&s)
		if s.MCP.Port != DefaultMCPPort || !s.MCP.Enabled {
			t.Fatalf("port %d normalized to %+v", port, s.MCP)
		}
		s = State{Version: StateVersion, MCP: MCPSettings{Enabled: false, Port: port}}
		NormalizeState(&s)
		if s.MCP.Port != DefaultMCPPort || s.MCP.Enabled {
			t.Fatalf("disabled with port %d normalized to %+v", port, s.MCP)
		}
	}
}

func TestValidateMCPPort(t *testing.T) {
	for _, valid := range []int{1, 80, DefaultMCPPort, 65535} {
		if err := ValidateMCPPort(valid); err != nil {
			t.Fatalf("port %d rejected: %v", valid, err)
		}
	}
	for _, invalid := range []int{-1, 0, 65536, 99999} {
		if err := ValidateMCPPort(invalid); err == nil {
			t.Fatalf("port %d accepted", invalid)
		}
	}
}
