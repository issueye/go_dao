package app

// The skin gallery: Bowel's appearance page brought to Vessel.
//
// Every built-in pack is shown as a live miniature of Vessel drawn in that
// pack's own palette, display face, rounding and atmosphere. Clicking a card
// chooses the skin for the whole workspace; the choice is saved in state.json
// and takes effect immediately. Single-palette packs carry a quiet "仅深色"
// (or "仅浅色") note; two-palette packs follow the appearance preference
// below the gallery.

import (
	"fmt"
	"strings"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/formatx"
)

const skinGalleryColumns = 4

// skinBarHeights is the little equalizer every card carries, like Bowel's
// gallery previews. Its colours are the pack's own route marks.
var skinBarHeights = []float32{9, 15, 11, 21, 17, 26, 13, 20, 10, 23, 16, 25, 12, 19}

func (a *app) viewAppearance(c *ui.Context) {
	t := c.Theme()
	a.scrollPage(c, func() {
		current := skinByID(a.currentSkinID())
		pageHeading(c, "外观", "整个界面的颜色、字体、圆角与质感；主题色随之换成皮肤自己的。", func() {
			a.dot(c, t.Accent, 7)
			components.Text(c, "当前 · "+current.name()).FontSize(paperPx(t, paperTextMeta)).
				FontWeight(500).TextColor(t.TextMuted).SingleLine()
			ui.Spacer(c)
			components.Text(c, fmt.Sprintf("内置皮肤 · %d 套", len(builtinSkinOrder))).
				FontSize(paperPx(t, paperTextLabel)).FontWeight(600).LetterSpacing(paperTrackLabel).
				TextColor(t.TextMuted)
		})

		all := skins()
		gallery := ui.Column(c).FillWidth().Gap(t.Space(3))
		gallery.Children(func() {
			for start := 0; start < len(all); start += skinGalleryColumns {
				row := ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(4))
				row.Children(func() {
					for col := 0; col < skinGalleryColumns; col++ {
						i := start + col
						if i >= len(all) {
							ui.Box(c).Grow(1).MinWidth(0)
							continue
						}
						def := all[i]
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							a.skinCard(c, def, def.ID == current.ID)
						})
					}
				})
			}
		})

		// The chosen pack explains itself in one editorial line.
		ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(1), t.Space(1)).Children(func() {
			components.Text(c, current.name()+" · "+current.note()).
				FontSize(paperPx(t, paperTextBody)).FontWeight(500).TextColor(t.Text).Wrap()
			components.Text(c, fmt.Sprintf("标识 %s · 整体字体按该皮肤的设定，圆角系数 %.2f。切换立即生效并保存到当前工作区。", current.ID, current.Look.Round)).
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
		})

		a.appearancePreferencePanel(c)
		a.skinImportPanel(c)
		a.skinEditorPanel(c)
	})
}

func (a *app) skinImportPanel(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "导入皮肤",
			"导入 Bowel 格式的 skin.json 皮肤包（调色板、字体、圆角与主题色）；导入后出现在上面的画廊中，保存在工作区 skins 目录。", nil)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			input := components.TextBox(c, &a.skinImportPath, components.TextBoxOptions{LeadingIcon: lucide.Palette()}).
				Label("skin.json 路径").Placeholder("例如 /Users/me/Downloads/my-skin.json")
			input.Grow(1).MinWidth(0)
			imp := a.primaryButtonKeyed(c, "skin:import-overwrite:"+a.skinImportPath, "导入皮肤", lucide.Upload())
			imp.Disabled(strings.TrimSpace(a.skinImportPath) == "")
			if imp.Clicked() || input.Submitted() {
				def, err := a.importSkinFile(a.skinImportPath)
				if err != nil {
					a.skinImportErr = err.Error()
					a.toast(components.ToastError, "导入皮肤失败", formatx.ShortErr(err, 180))
				} else {
					a.skinImportErr = ""
					a.skinImportPath = ""
					a.setSkin(def.ID)
					a.toast(components.ToastSuccess, "皮肤已导入", def.Name)
				}
				a.refresh()
			}
		})
		if a.skinImportErr != "" {
			notice(c, "danger", "无法导入皮肤", a.skinImportErr, nil)
		}
		for _, def := range skins() {
			if !def.Custom {
				continue
			}
			def := def
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Text(c, def.Name+"（自定义 · "+def.ID+"）").FontSize(paperPx(t, paperTextMeta)).
					TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine()
				del := paperButtonKeyed(c, "skin:delete:"+def.ID, "删除", lucide.Trash(), components.ButtonGhost)
				if del.Clicked() {
					if err := a.removeCustomSkin(def.ID); err != nil {
						a.toast(components.ToastError, "删除皮肤失败", formatx.ShortErr(err, 180))
					} else {
						a.toast(components.ToastInfo, "自定义皮肤已删除", def.Name)
					}
					a.refresh()
				}
			})
		}
	})
}

// skinCard is one gallery item: a miniature interface drawn entirely in the
// pack it offers, with the pack's name and fixed-appearance note beneath.
func (a *app) skinCard(c *ui.Context, def *skinDef, selected bool) {
	t := c.Theme()
	dark := t.Dark
	if f := def.fixed(); f == "dark" {
		dark = true
	} else if f == "light" {
		dark = false
	}
	pal := def.pal(dark)
	accent := skinAccentOf(def, pal)

	card := ui.ButtonBase(c).Key("skin-" + def.ID).Label("使用皮肤 " + def.name())
	card.FillWidth().AlignItems(ui.Center).Padding(t.Space(0.75)).
		Radius(max(t.Radius*1.8, 4)).Border(2, ui.Transparent).Background(ui.Transparent)
	switch {
	case selected:
		card.Border(2, t.Accent).Background(t.Text.Alpha(.045))
	case card.Hovered():
		card.Background(t.SurfaceHover)
	case card.Pressed():
		card.Background(t.SurfacePressed)
	}
	card.Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.25)).Children(func() {
			preview := ui.Column(c).FillWidth().Height(104).Padding(t.Space(3), t.Space(3)).
				Gap(t.Space(1)).Radius(max(t.Radius*1.2, 3)).Clip().Background(pal.paper)
			if def.ID != "paper" {
				radius := max(t.Radius*1.2, 3)
				preview.Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.Clip(r, radius, func() { paintSkinAtmosphere(pt, r, def, pal, true) })
				})
			}
			preview.Children(func() {
				// Three small masthead pills: the accent, then two quiet inks.
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					skinPreviewPill(c, 19, 4, accent)
					skinPreviewPill(c, 15, 4, pal.ink.Alpha(.22))
					skinPreviewPill(c, 15, 4, pal.ink.Alpha(.12))
				})
				title := components.Text(c, "Vessel").Font(skinFace(def.Look.Display)).
					FontSize(paperPx(t, 28)).FontWeight(600).LetterSpacing(-.45).LineHeight(1.1).
					TextColor(pal.ink).SingleLine()
				if pal.glow.A > 0 {
					title.TextShadow(0, 0, 8, pal.glow)
				}
				ui.Spacer(c)
				ui.Row(c).AlignItems(ui.End).Gap(4).Height(27).Children(func() {
					for i, h := range skinBarHeights {
						ui.Box(c).Width(5).Height(h).Radius(2).Shrink(0).
							Background(pal.route[i%len(pal.route)].Alpha(.95))
					}
				})
			})

			label := ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
				weight := 500
				if selected {
					weight = 600
				}
				components.Text(c, def.name()).FontSize(paperPx(t, paperTextRow)).FontWeight(weight).
					TextColor(t.Text).SingleLine()
				if fixed := def.fixed(); fixed == "dark" {
					components.Text(c, "仅深色").FontSize(paperPx(t, paperTextLabel)).FontWeight(500).
						TextColor(t.TextMuted).SingleLine()
				} else if fixed == "light" {
					components.Text(c, "仅浅色").FontSize(paperPx(t, paperTextLabel)).FontWeight(500).
						TextColor(t.TextMuted).SingleLine()
				}
			})
			label.FillWidth().Justify(ui.Center)
		})
	})
	if card.Clicked() {
		a.setSkin(def.ID)
	}
}

func skinPreviewPill(c *ui.Context, w, h float32, color ui.Color) ui.Element {
	return ui.Box(c).Width(w).Height(h).Radius(h / 2).Shrink(0).Background(color)
}

// appearancePreferencePanel is the light/dark preference for packs that
// carry both palettes. A single-palette skin keeps its own appearance; the
// preference is still remembered for the next two-palette skin.
func (a *app) appearancePreferencePanel(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Padding(t.Space(5)).Gap(t.Space(3))
	p.Children(func() {
		current := skinByID(a.currentSkinID())
		sectionHeading(c, "明暗外观", "两套纸面的皮肤跟随这里的选择；系统选项随桌面浅色 / 深色切换。高对比度与文字缩放自动跟随系统。", nil)
		idx := appearanceIndex(a.state.Appearance)
		before := idx
		components.Tabs(c, &idx, components.TabsSegmented, "跟随系统", "浅色", "深色")
		if idx != before {
			a.setAppearance([]string{"system", "light", "dark"}[idx])
		}
		note := ""
		switch current.fixed() {
		case "dark":
			note = fmt.Sprintf("「%s」是固定深色皮肤，当前界面始终按深色纸面绘制；切回纸墨等双外观皮肤后会恢复上面的偏好。", current.name())
		case "light":
			note = fmt.Sprintf("「%s」是固定浅色皮肤，当前界面始终按浅色纸面绘制；切回双外观皮肤后会恢复上面的偏好。", current.name())
		default:
			label := map[string]string{"system": "跟随系统", "light": "浅色", "dark": "深色"}[a.state.Appearance]
			note = fmt.Sprintf("「%s」同时提供浅色与深色纸面，当前偏好：%s。皮肤决定纸色、墨色、字体、圆角与质感；系统的高对比度和文字大小始终优先。", current.name(), label)
		}
		components.Text(c, note).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
	})
}
