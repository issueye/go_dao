// Package skinpack parses Bowel-format skin.json packs. It knows the
// file format and its validation, but nothing about MyGo colours or
// Vessel's theme mapping; internal/app resolves palettes from here.
package skinpack

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Look struct {
	Font    string  `json:"font"`
	Display string  `json:"display"`
	Label   string  `json:"label"`
	Round   float32 `json:"round"`
	Caps    bool    `json:"caps"`
	Console bool    `json:"console"`
	Pick    string  `json:"pick"`
	Tags    string  `json:"tags"`
	Marker  string  `json:"marker"`
}

// Palette is one light or dark block. Colours are #rrggbb or
// #rrggbb@opacity, as Bowel's skin format defines.
type Palette struct {
	Paper  string            `json:"paper"`
	Paper2 string            `json:"paper2"`
	Card   string            `json:"card"`
	Sheet  string            `json:"sheet"`
	Ink    string            `json:"ink"`
	Ink2   string            `json:"ink2"`
	Mute   string            `json:"mute"`
	Faint  string            `json:"faint"`
	Hair   string            `json:"hair"`
	Hair2  string            `json:"hair2"`
	Hover  string            `json:"hover"`
	Signal string            `json:"signal"`
	Good   string            `json:"good"`
	Warn   string            `json:"warn"`
	Glow   string            `json:"glow"`
	Route  map[string]string `json:"route"`
}

type Pack struct {
	ID     string            `json:"id"`
	Names  map[string]string `json:"names"`
	Notes  map[string]string `json:"notes"`
	Tags   []string          `json:"tags"`
	Accent string            `json:"accent"`
	Look   Look              `json:"look"`
	Light  *Palette          `json:"light"`
	Dark   *Palette          `json:"dark"`
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Parse validates one pack: id shape, at least one palette, and the
// round default (absent look means 1; stated zero is square corners).
func Parse(raw []byte) (*Pack, error) {
	var pk Pack
	if err := json.Unmarshal(raw, &pk); err != nil {
		return nil, fmt.Errorf("解析皮肤包失败: %w", err)
	}
	if !idPattern.MatchString(pk.ID) {
		return nil, fmt.Errorf("皮肤 id %q 无效（小写字母、数字与连字符）", pk.ID)
	}
	if pk.Light == nil && pk.Dark == nil {
		return nil, fmt.Errorf("皮肤 %s 没有调色板", pk.ID)
	}
	if pk.Look.Round <= 0 {
		rawLook := map[string]json.RawMessage{}
		_ = json.Unmarshal(raw, &rawLook)
		if _, stated := rawLook["look"]; !stated {
			pk.Look.Round = 1
		}
	}
	return &pk, nil
}

// Name returns the display name, preferring Chinese.
func (p *Pack) Name() string {
	if n := p.Names["zh"]; n != "" {
		return n
	}
	if n := p.Names["en"]; n != "" {
		return n
	}
	return p.ID
}

// Note returns the description, preferring Chinese.
func (p *Pack) Note() string {
	if n := p.Notes["zh"]; n != "" {
		return n
	}
	return p.Notes["en"]
}

// LoadDir parses every *.json pack in dir; bad packs are reported
// but do not block the rest.
func LoadDir(dir string) ([]*Pack, []error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	names := []string{}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var packs []*Pack
	var errs []error
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		pk, err := Parse(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		packs = append(packs, pk)
	}
	return packs, errs
}
