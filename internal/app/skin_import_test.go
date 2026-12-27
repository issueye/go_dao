package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vessel/internal/core"
)

func TestImportAndRemoveCustomSkin(t *testing.T) {
	raw, err := skinPacks.ReadFile("resources/skins/paper/skin.json")
	if err != nil {
		t.Fatal(err)
	}
	custom := strings.Replace(string(raw), `"id": "paper"`, `"id": "my-paper"`, 1)
	path := filepath.Join(t.TempDir(), "my.json")
	if err := os.WriteFile(path, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, core.State{})
	a.workspaceDir = t.TempDir()
	def, err := a.importSkinFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if def.ID != "my-paper" || !skinValid("my-paper") {
		t.Fatalf("def = %+v", def)
	}
	if _, err := os.Stat(filepath.Join(a.customSkinsDir(), "my-paper.json")); err != nil {
		t.Fatal(err)
	}
	a.setSkin("my-paper")
	if err := a.removeCustomSkin("my-paper"); err != nil {
		t.Fatal(err)
	}
	if skinValid("my-paper") || a.state.Skin != "paper" {
		t.Fatalf("after remove: valid=%v skin=%s", skinValid("my-paper"), a.state.Skin)
	}
	if _, err := a.importSkinFile(path); err != nil {
		t.Fatal(err)
	}
	_ = a.removeCustomSkin("my-paper")
	// Built-ins cannot be removed; bad packs are rejected.
	if err := a.removeCustomSkin("paper"); err == nil {
		t.Fatal("removing built-in should fail")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(bad, []byte(`{"id":"Bad ID!"}`), 0o644)
	if _, err := a.importSkinFile(bad); err == nil {
		t.Fatal("bad pack should fail")
	}
}
