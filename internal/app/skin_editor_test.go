package app

import (
	"os"
	"path/filepath"
	"testing"

	"vessel/internal/core"
)

func TestSkinEditorCloneSaveRemove(t *testing.T) {
	a := newTestApp(t, core.State{})
	a.workspaceDir = t.TempDir()
	a.loadSkinEditor()
	if !a.skinEdit.loaded || a.skinEdit.id == "" {
		t.Fatalf("editor not loaded: %+v", a.skinEdit)
	}
	a.skinEdit.name = "编辑测试"
	a.skinEdit.id = "edited-test"
	a.skinEdit.accent = "#ff0000"
	if a.skinEdit.hasLite {
		a.skinEdit.light.paper = "#101010"
	}
	def, err := a.saveSkinEditor()
	if err != nil {
		t.Fatal(err)
	}
	if def.ID != "edited-test" || !def.Custom || def.Accent != "#ff0000" {
		t.Fatalf("def = %+v", def)
	}
	if _, err := os.Stat(filepath.Join(a.customSkinsDir(), "edited-test.json")); err != nil {
		t.Fatal(err)
	}
	// Bad colour is rejected by the same validation as import.
	a.skinEdit.id = "edited-bad"
	a.skinEdit.accent = "red"
	if _, err := a.saveSkinEditor(); err == nil {
		t.Fatal("bad accent should fail")
	}
	_ = a.removeCustomSkin("edited-test")
}
