package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Custom skins: Bowel-format skin.json packs the user imports into
// <workspace>/skins/. They register alongside the built-ins; a pack
// whose id collides with a built-in is registered as custom-<id>.

var skinIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func parseSkinPack(raw []byte) (*skinDef, error) {
	var pk skinPackJSON
	if err := json.Unmarshal(raw, &pk); err != nil {
		return nil, fmt.Errorf("解析皮肤包失败: %w", err)
	}
	if !skinIDPattern.MatchString(pk.ID) {
		return nil, fmt.Errorf("皮肤 id %q 无效（小写字母、数字与连字符）", pk.ID)
	}
	light, err := resolveSkinPalette(pk.Light, false)
	if err != nil {
		return nil, fmt.Errorf("皮肤 %s light: %w", pk.ID, err)
	}
	dark, err := resolveSkinPalette(pk.Dark, true)
	if err != nil {
		return nil, fmt.Errorf("皮肤 %s dark: %w", pk.ID, err)
	}
	if light == nil && dark == nil {
		return nil, fmt.Errorf("皮肤 %s 没有调色板", pk.ID)
	}
	def := &skinDef{
		ID: pk.ID, Name: pk.Names["zh"], Note: pk.Notes["zh"], Tags: pk.Tags,
		Accent: pk.Accent, Look: pk.Look, Light: light, Dark: dark, Custom: true,
	}
	if def.Name == "" {
		def.Name = pk.Names["en"]
	}
	if def.Name == "" {
		def.Name = pk.ID
	}
	if def.Note == "" {
		def.Note = pk.Notes["en"]
	}
	if def.Look.Round <= 0 {
		rawLook := map[string]json.RawMessage{}
		_ = json.Unmarshal(raw, &rawLook)
		if _, stated := rawLook["look"]; !stated {
			def.Look.Round = 1
		}
	}
	return def, nil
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

// loadCustomSkins registers every *.json pack in dir; bad packs are
// reported but do not block the rest.
func loadCustomSkins(dir string) []error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var errs []error
	names := []string{}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		def, err := parseSkinPack(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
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
