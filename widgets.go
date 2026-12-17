package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"vessel/internal/core"
)

const keyColumnWidth = 104

// panel is the shared section surface: a border, the surface tint and the
// theme-scaled padding used throughout the workspace.
func panel(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).FillWidth().MinWidth(0).
		Padding(t.Space(5)).Gap(t.Space(3.5)).Radius(t.Radius*1.7).
		Background(t.Surface).Border(1, t.Border)
}

func pageHeading(c *ui.Context, title, description string, actions func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.End).Gap(t.Space(4)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1.25)).Children(func() {
			components.Text(c, title).FontSize(t.Rem(2)).Bold().LetterSpacing(-0.3)
			if description != "" {
				components.Text(c, description).FontSize(t.Rem(0.94)).TextColor(t.TextMuted).Wrap()
			}
		})
		if actions != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(t.Space(2)).Children(actions)
		}
	})
}

func sectionHeading(c *ui.Context, title, description string, actions func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.5)).Children(func() {
			components.Text(c, title).FontSize(t.Rem(1.1)).FontWeight(650)
			if description != "" {
				components.Text(c, description).FontSize(t.Rem(.85)).TextColor(t.TextMuted).Wrap()
			}
		})
		if actions != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(actions)
		}
	})
}

func (a *app) buttonWithIcon(c *ui.Context, label string, icon *ui.SVG, variant components.ButtonVariant) ui.Element {
	b := components.Button(c, "", variant)
	b.Label(label)
	b.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(c.Theme().Space(1.5)).Children(func() {
			if icon != nil {
				components.Icon(c, icon).Size(16, 16).Shrink(0)
			}
			components.Text(c, label).SingleLine()
		})
	})
	return b
}

func (a *app) primaryButton(c *ui.Context, label string, icon *ui.SVG) ui.Element {
	return a.buttonWithIcon(c, label, icon, components.ButtonPrimary)
}

func (a *app) secondaryButton(c *ui.Context, label string, icon *ui.SVG) ui.Element {
	return a.buttonWithIcon(c, label, icon, components.ButtonSecondary)
}

func (a *app) ghostButton(c *ui.Context, label string, icon *ui.SVG) ui.Element {
	return a.buttonWithIcon(c, label, icon, components.ButtonGhost)
}

func toneColors(t *ui.Theme, tone string) (fg, bg ui.Color) {
	switch tone {
	case "success":
		fg = t.Success
	case "warning":
		fg = t.Warning
	case "danger":
		fg = t.Danger
	case "neutral":
		fg = t.TextMuted
	default:
		fg = t.Accent
	}
	return fg, fg.Alpha(0.12)
}

func (a *app) iconTile(c *ui.Context, icon *ui.SVG, tone string, size float32) ui.Element {
	if size <= 0 {
		size = 40
	}
	fg, bg := toneColors(c.Theme(), tone)
	return ui.Box(c).Size(size, size).Shrink(0).Center().Radius(c.Theme().Radius * 1.25).Background(bg).
		Children(func() {
			components.Icon(c, icon).Size(size*0.48, size*0.48).TextColor(fg)
		})
}

func (a *app) statusBadge(c *ui.Context, running bool) ui.Element {
	if running {
		return components.Badge(c, "运行中", components.BadgeOptions{Tone: components.BadgeSuccess, Icon: lucide.CirclePlay()})
	}
	return components.Badge(c, "已停止", components.BadgeOptions{Tone: components.BadgeNeutral, Icon: lucide.CircleStop()})
}

func (a *app) statCard(c *ui.Context, title, value, caption string, icon *ui.SVG, tone string) ui.Element {
	t := c.Theme()
	card := ui.Column(c).Grow(1).MinWidth(0).Padding(t.Space(4)).Gap(t.Space(1.5)).
		Radius(t.Radius*1.6).Background(t.Surface).Border(1, t.Border)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Text(c, title).FontSize(t.Rem(.82)).FontWeight(550).TextColor(t.TextMuted).SingleLine()
			ui.Spacer(c)
			a.iconTile(c, icon, tone, t.Space(7))
		})
		components.Text(c, value).FontSize(t.Rem(1.85)).FontWeight(700).SingleLine()
		components.Text(c, caption).FontSize(t.Rem(.76)).TextColor(t.TextMuted).Wrap()
	})
	return card
}

// notice is an inline feedback block. It deliberately stays beside the
// controls it describes rather than reporting a condition only in a toast.
func notice(c *ui.Context, tone, title, detail string, action func()) ui.Element {
	t := c.Theme()
	fg, bg := toneColors(t, tone)
	icon := lucide.Info()
	switch tone {
	case "success":
		icon = lucide.CircleCheck()
	case "warning", "danger":
		icon = lucide.CircleAlert()
	}
	box := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).
		Padding(t.Space(2.5), t.Space(3)).Radius(t.Radius).
		Background(bg).Border(1, fg.Alpha(.24))
	box.Children(func() {
		components.Icon(c, icon).Size(18, 18).TextColor(fg).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			if detail == "" {
				components.Text(c, title).FontSize(t.Rem(.88)).FontWeight(550).Wrap().TextColor(t.Text)
			} else {
				components.Text(c, title).FontSize(t.Rem(.88)).FontWeight(600).Wrap().TextColor(t.Text)
				components.Text(c, detail).FontSize(t.Rem(.8)).TextColor(t.TextMuted).Wrap()
			}
		})
		if action != nil {
			action()
		}
	})
	return box
}

func emptyState(c *ui.Context, icon *ui.SVG, title, description string, actions func()) ui.Element {
	t := c.Theme()
	box := ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).
		Padding(t.Space(9), t.Space(5)).Radius(t.Radius*1.7).Background(t.Surface).Border(1, t.Border)
	box.Children(func() {
		fg, bg := toneColors(t, "accent")
		ui.Box(c).Size(t.Space(14), t.Space(14)).Center().Radius(t.Space(7)).Background(bg).
			Children(func() { components.Icon(c, icon).Size(t.Space(6), t.Space(6)).TextColor(fg) })
		components.Text(c, title).FontSize(t.Rem(1.12)).FontWeight(650).TextAlign(ui.Center).Wrap()
		components.Text(c, description).FontSize(t.Rem(.9)).TextColor(t.TextMuted).
			TextAlign(ui.Center).Wrap().MaxWidth(t.Space(120))
		if actions != nil {
			ui.Row(c).Gap(t.Space(2)).Children(actions)
		}
	})
	return box
}

func keyValueRow(c *ui.Context, label, value string, mono bool) ui.Element {
	t := c.Theme()
	return ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(2)).Children(func() {
		components.Text(c, label).FontSize(t.Rem(.8)).TextColor(t.TextMuted).Width(keyColumnWidth).Shrink(0)
		v := components.Text(c, value).FontSize(t.Rem(.86)).Grow(1).MinWidth(0).Wrap()
		if mono && value != "" {
			v.Font("monospace").FontSize(t.Rem(.82))
		}
	})
}

func bullet(c *ui.Context, text string) ui.Element {
	t := c.Theme()
	return ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(2)).Children(func() {
		ui.Box(c).Size(5, 5).Margin(t.Space(1.7), 0, 0, 0).Shrink(0).Radius(3).Background(t.Accent)
		components.Text(c, text).FontSize(t.Rem(.86)).TextColor(t.TextMuted).Grow(1).Wrap()
	})
}

func (a *app) dot(c *ui.Context, color ui.Color, size float32) ui.Element {
	if size <= 0 {
		size = 8
	}
	return ui.Box(c).Size(size, size).Shrink(0).Radius(size / 2).Background(color)
}

func activityIcon(kind string) *ui.SVG {
	switch kind {
	case "network":
		return lucide.Network()
	case "package":
		return lucide.Package()
	case "image":
		return lucide.Images()
	case "build":
		return lucide.Hammer()
	case "system":
		return lucide.Settings2()
	default:
		return lucide.Container()
	}
}

func activityTone(level string) string {
	switch level {
	case "success":
		return "success"
	case "warn", "warning":
		return "warning"
	case "error":
		return "danger"
	default:
		return "accent"
	}
}

func artifactIcon(kind string) *ui.SVG {
	switch kind {
	case core.KindSnapshot:
		return lucide.Camera()
	case core.KindRuntime:
		return lucide.FileArchive()
	default:
		return lucide.Images()
	}
}

func artifactTone(kind string) string {
	switch kind {
	case core.KindSnapshot:
		return "warning"
	case core.KindRuntime:
		return "success"
	default:
		return "accent"
	}
}

func artifactKindLabel(kind string) string {
	switch kind {
	case core.KindSnapshot:
		return "内存快照"
	case core.KindRuntime:
		return "运行时包"
	default:
		return "转换镜像"
	}
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatTimestamp(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02 15:04")
}

func formatRelative(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d/time.Hour))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d/(24*time.Hour)))
	default:
		return t.Format("01-02 15:04")
	}
}

func formatBoot(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

func formatUptime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d/time.Second))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟", int(d/time.Minute))
	}
	hours := int(d / time.Hour)
	mins := int((d % time.Hour) / time.Minute)
	if mins == 0 {
		return fmt.Sprintf("%d 小时", hours)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", hours, mins)
}

func jitLabel(jit string) string {
	switch jit {
	case "region":
		return "Region JIT"
	case "basic":
		return "BasicBlock JIT"
	default:
		return "解释执行"
	}
}

func trimmed(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	return trimmed(s, max)
}

func shortErr(err error, max int) string {
	if err == nil {
		return ""
	}
	return trimmed(err.Error(), max)
}
