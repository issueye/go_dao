package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"vessel/internal/skinpack"
)

// Custom skins: Bowel-format skin.json packs the user imports into
// <workspace>/skins/. They register alongside the built-ins; a pack
// whose id collides with a built-in is registered as custom-<id>.

func parseSkinPack(raw []byte) (*skinDef, error) {
	pk, err := skinpack.Parse(raw)
	if err != nil {
		return nil, err
	}
	return resolveSkinDef(pk, true)
}

// registerCustomSkin adds or replaces a custom pack in the registry.
func registerCustomSkin(def *skinDef) {
	if existing := skinByIDMap[def.ID]; existing != nil && !existing.Custom {
		def.ID = "custom-" + def.ID
	}
	if existing := skinByIDMap[def.ID]; existing != nil {
		for i, d := range skinDefs {
			if d == existing {
				skinDefs[i] = def
				break
			}
		}
	} else {
		skinDefs = append(skinDefs, def)
	}
	skinByIDMap[def.ID] = def
}

// loadCustomSkins registers every pack in dir.
func loadCustomSkins(dir string) []error {
	packs, errs := skinpack.LoadDir(dir)
	for _, pk := range packs {
		def, err := resolveSkinDef(pk, true)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		registerCustomSkin(def)
	}
	return errs
}

func (a *app) customSkinsDir() string {
	return filepath.Join(a.workspaceDir, "skins")
}

// importSkinFile validates a pack, copies it into the workspace and
// registers it. Returns the registered definition.
func (a *app) importSkinFile(path string) (*skinDef, error) {
	raw, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		return nil, fmt.Errorf("读取皮肤文件失败: %w", err)
	}
	if len(raw) > 1<<20 {
		return nil, fmt.Errorf("皮肤文件过大（上限 1 MiB）")
	}
	def, err := parseSkinPack(raw)
	if err != nil {
		return nil, err
	}
	registerCustomSkin(def)
	dir := a.customSkinsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, def.ID+".json"), raw, 0o644); err != nil {
		return nil, err
	}
	a.record("system", "info", "导入皮肤 "+def.Name, def.ID)
	return def, nil
}

// removeCustomSkin unregisters a custom pack and deletes its file.
// If it was active, the workspace falls back to paper.
func (a *app) removeCustomSkin(id string) error {
	def := skinByIDMap[id]
	if def == nil || !def.Custom {
		return fmt.Errorf("皮肤 %q 不是自定义皮肤", id)
	}
	delete(skinByIDMap, id)
	kept := skinDefs[:0]
	for _, d := range skinDefs {
		if d.ID != id {
			kept = append(kept, d)
		}
	}
	skinDefs = kept
	_ = os.Remove(filepath.Join(a.customSkinsDir(), id+".json"))
	if a.state.Skin == id {
		a.setSkin("paper")
	}
	a.record("system", "info", "删除自定义皮肤 "+def.Name, id)
	return nil
}
