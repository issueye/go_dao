package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/formatx"
	"vessel/internal/skinpack"
)

// The skin editor clones the current skin into an editable custom
// pack: name, id, accent, rounding and the main colours of each
// palette. Saving validates through the same path as import, writes
// <workspace>/skins/<id>.json and applies the result.

type skinEditPalette struct {
	paper, ink, mute, signal, good, warn string
}

type skinEditForm struct {
	loaded  bool
	baseID  string
	name    string
	id      string
	accent  string
	round   string
	light   skinEditPalette
	dark    skinEditPalette
	hasLite bool
	hasDark bool
	err     string
}

func editPaletteOf(p *skinpack.Palette) skinEditPalette {
	if p == nil {
		return skinEditPalette{}
	}
	return skinEditPalette{p.Paper, p.Ink, p.Mute, p.Signal, p.Good, p.Warn}
}

func (a *app) loadSkinEditor() {
	def := skinByID(a.currentSkinID())
	f := skinEditForm{loaded: true, baseID: def.ID,
		name: def.Name + " 改", id: def.ID + "-custom", accent: def.Accent,
		round: strconv.FormatFloat(float64(def.Look.Round), 'f', -1, 32)}
	if def.pack != nil {
		f.light = editPaletteOf(def.pack.Light)
		f.dark = editPaletteOf(def.pack.Dark)
		f.hasLite = def.pack.Light != nil
		f.hasDark = def.pack.Dark != nil
	}
	a.skinEdit = f
}

// saveSkinEditor builds, validates, writes and applies the edited pack.
func (a *app) saveSkinEditor() (*skinDef, error) {
	f := &a.skinEdit
	base := skinByID(f.baseID)
	if base == nil || base.pack == nil {
		return nil, fmt.Errorf("模板皮肤 %q 不可用", f.baseID)
	}
	raw, err := json.Marshal(base.pack)
	if err != nil {
		return nil, err
	}
	var pk skinpack.Pack
	if err := json.Unmarshal(raw, &pk); err != nil {
		return nil, err
	}
	pk.ID = strings.TrimSpace(f.id)
	pk.Names = map[string]string{"zh": strings.TrimSpace(f.name), "en": strings.TrimSpace(f.name)}
	pk.Accent = strings.TrimSpace(f.accent)
	if round, err := strconv.ParseFloat(strings.TrimSpace(f.round), 32); err == nil {
		pk.Look.Round = float32(round)
	} else {
		return nil, fmt.Errorf("圆角系数无效: %s", f.round)
	}
	apply := func(dst *skinpack.Palette, src skinEditPalette) {
		if dst == nil {
			return
		}
		dst.Paper, dst.Ink, dst.Mute = strings.TrimSpace(src.paper), strings.TrimSpace(src.ink), strings.TrimSpace(src.mute)
		dst.Signal, dst.Good, dst.Warn = strings.TrimSpace(src.signal), strings.TrimSpace(src.good), strings.TrimSpace(src.warn)
	}
	apply(pk.Light, f.light)
	apply(pk.Dark, f.dark)
	for label, value := range map[string]string{
		"accent": pk.Accent,
	} {
		if _, err := parseSkinColor(value); err != nil || value == "" {
			return nil, fmt.Errorf("%s 颜色无效: %s", label, value)
		}
	}
	out, err := json.MarshalIndent(pk, "", "  ")
	if err != nil {
		return nil, err
	}
	def, err := parseSkinPack(out)
	if err != nil {
		return nil, err
	}
	registerCustomSkin(def)
	dir := a.customSkinsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, def.ID+".json"), out, 0o644); err != nil {
		return nil, err
	}
	a.record("system", "info", "编辑皮肤 "+def.Name, def.ID)
	return def, nil
}

func (a *app) skinEditorPanel(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "皮肤编辑器",
			"以当前皮肤为模板克隆一份，修改名称、主题色、圆角与主要颜色后保存为自定义皮肤并立即应用。颜色格式 #rrggbb。", nil)
		f := &a.skinEdit
		if !f.loaded {
			load := a.primaryButton(c, "以当前皮肤为模板", lucide.Palette())
			if load.Clicked() {
				a.loadSkinEditor()
				a.refresh()
			}
			return
		}
		field := func(label string, value *string) {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, label).FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
				input := components.TextBox(c, value, components.TextBoxOptions{}).Label(label)
				input.FillWidth()
			})
		}
		colorField := func(label string, value *string) {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
					if col, err := parseSkinColor(*value); err == nil {
						ui.Box(c).Size(14, 14).Radius(4).Border(1, t.Border).Background(col)
					}
					components.Text(c, label).FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
				})
				input := components.TextBox(c, value, components.TextBoxOptions{}).Label(label)
				input.FillWidth()
			})
		}
		ui.Row(c).FillWidth().Gap(t.Space(3)).Children(func() {
			field("名称", &f.name)
			field("标识 id", &f.id)
			colorField("主题色 accent", &f.accent)
			field("圆角系数", &f.round)
		})
		paletteRow := func(title string, pal *skinEditPalette) {
			components.Text(c, title).FontSize(paperPx(t, paperTextMeta)).FontWeight(600).TextColor(t.TextMuted)
			ui.Row(c).FillWidth().Gap(t.Space(3)).Children(func() {
				colorField("纸面 paper", &pal.paper)
				colorField("墨色 ink", &pal.ink)
				colorField("次要 mute", &pal.mute)
			})
			ui.Row(c).FillWidth().Gap(t.Space(3)).Children(func() {
				colorField("信号 signal", &pal.signal)
				colorField("成功 good", &pal.good)
				colorField("警告 warn", &pal.warn)
			})
		}
		if f.hasLite {
			paletteRow("浅色调色板", &f.light)
		}
		if f.hasDark {
			paletteRow("深色调色板", &f.dark)
		}
		if f.err != "" {
			notice(c, "danger", "无法保存皮肤", f.err, nil)
		}
		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			save := a.primaryButton(c, "保存并应用", lucide.Check())
			if save.Clicked() {
				def, err := a.saveSkinEditor()
				if err != nil {
					f.err = err.Error()
					a.toast(components.ToastError, "保存皮肤失败", formatx.ShortErr(err, 180))
				} else {
					f.err = ""
					a.setSkin(def.ID)
					a.toast(components.ToastSuccess, "皮肤已保存", def.Name)
				}
				a.refresh()
			}
			reload := a.secondaryButtonKeyed(c, "skin-editor:draft-reload:"+a.currentSkinID(), "重新载入当前皮肤", lucide.RotateCw())
			if reload.Clicked() {
				a.loadSkinEditor()
				a.refresh()
			}
		})
	})
}
