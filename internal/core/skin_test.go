package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkinDefaultsAndNormalization(t *testing.T) {
	st := DefaultState()
	if DefaultSkin != "paper" || st.Skin != DefaultSkin {
		t.Fatalf("default skin = %q, want paper", st.Skin)
	}
	// Existing v4/v5 workspaces have no skin field: they open as paper.
	var legacy State
	if err := json.Unmarshal([]byte(`{"version":4,"appearance":"dark"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	NormalizeState(&legacy)
	if legacy.Skin != "paper" || legacy.Appearance != "dark" || legacy.Version != StateVersion {
		t.Fatalf("legacy normalized to skin=%q appearance=%q version=%d", legacy.Skin, legacy.Appearance, legacy.Version)
	}
	for _, id := range []string{"paper", "broadsheet", "phosphor", "neon", "blueprint", "sakura", "shanshui", "celadon",
		"dunhuang", "dusk", "aurora", "obsidian", "riso", "mrrobot", "machine", "samaritan", "christmas"} {
		if !KnownSkin(id) {
			t.Errorf("built-in skin %q is not known", id)
		}
		next := State{Version: StateVersion, Appearance: "system", Skin: id}
		NormalizeState(&next)
		if next.Skin != id {
			t.Errorf("known skin %q normalized away to %q", id, next.Skin)
		}
	}
	for _, bad := range []string{"", "Paper", "no-such-skin", "calculator", "warm-clay"} {
		// The gallery-only Bowel packs are not built into Vessel.
		next := State{Version: StateVersion, Appearance: "system", Skin: bad}
		NormalizeState(&next)
		if next.Skin != DefaultSkin {
			t.Errorf("skin %q normalized to %q, want paper", bad, next.Skin)
		}
	}
}

func TestSkinPersistsInWorkspace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store := NewStore(path)
	st := DefaultState()
	st.Skin = "aurora"
	st.Appearance = "light" // remembered even though aurora is dark-only
	if err := store.Save(st); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"skin": "aurora"`) && !strings.Contains(string(raw), `"skin":"aurora"`) {
		t.Fatalf("state.json does not carry the chosen skin: %s", raw)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Skin != "aurora" || got.Appearance != "light" {
		t.Fatalf("reloaded skin=%q appearance=%q", got.Skin, got.Appearance)
	}
}
