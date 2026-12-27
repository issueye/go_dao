package app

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

// panel is the shared section surface of the paper theme: a card face, one
// hairline, and the theme-scaled padding used throughout the workspace.
func panel(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).FillWidth().MinWidth(0).
		Padding(t.Space(5)).Gap(t.Space(3.5)).Radius(t.Radius*1.7).
		Background(t.Surface).Border(1, t.Border)
}

// pageHeading and sectionHeading speak Bowel's editorial hierarchy: a page
// title is 24 px semibold with tight tracking, a section title is 18 px
// semibold, and their descriptions are muted body-size prose. Size and
// whitespace carry the level; weight tops out at 600.
func pageHeading(c *ui.Context, title, description string, actions func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.End).Gap(t.Space(4)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1.25)).Children(func() {
			skinDisplay(components.Text(c, title).FontSize(paperPx(t, paperTextPage)).FontWeight(600).
				LetterSpacing(paperTrackBig).LineHeight(1.2).SingleLine(), t)
			if description != "" {
				components.Text(c, description).FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).Wrap()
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
			skinDisplay(components.Text(c, title).FontSize(paperPx(t, paperTextSection)).FontWeight(600).
				LineHeight(1.2).SingleLine(), t)
			if description != "" {
				components.Text(c, description).FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).Wrap()
			}
		})
		if actions != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(actions)
		}
	})
}

// paperButton is the paper skin's button. Bowel keeps controls flat: a
// primary action is the one lime fill with ink calculated to read on it,
// every other button is a card-faced hairline or a quiet ink label. Controls
// answer the pointer only by pressing, never by glowing or lifting. We build
// it on MyGo's ButtonBase so role, focus, keyboard activation and the
// disabled state stay the toolkit's.
func paperButton(c *ui.Context, label string, icon *ui.SVG, variant components.ButtonVariant) ui.Element {
	t := c.Theme()
	transparent := ui.Color{}
	bg, fg, border, pressed := transparent, t.Text, t.Border, t.SurfacePressed
	weight := 500
	switch variant {
	case components.ButtonPrimary:
		bg, fg, border, pressed, weight = t.Accent, t.AccentText, t.Accent, t.AccentPressed, 600
	case components.ButtonSecondary:
		bg = t.Surface
	case components.ButtonGhost:
		// Bowel's quiet button is ink2 on either paper, not the tertiary
		// mute reserved for captions.
		fg, border, pressed = paperInk2(t), transparent, t.SurfaceHover
	}
	b := ui.ButtonBase(c)
	b.Padding(t.Space(1.5), t.Space(3)).Radius(t.Radius).
		Background(bg).TextColor(fg).Border(1, border).
		FontSize(paperPx(t, paperTextBody)).FontWeight(weight)
	if !b.IsDisabled() && b.Pressed() {
		b.Background(pressed)
	}
	// A glowing pack (phosphor, neon, aurora, mrrobot, christmas) haloes the
	// lime-like accent fill; console manners keep their primary button flat.
	if variant == components.ButtonPrimary && skinGlow(t).A > 0 && !activeSkin().Look.Console {
		b.Shadow(0, 0, 14, 0, t.Accent.Alpha(.5))
	}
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

// iconButton is Vessel's icon-only button. It mirrors Onevra's plain and
// compact icon buttons, but resolves the hover/press face while building
// instead of in a Draw closure: Onevra's closure captures the element
// handle, and MyGo v0.11 expires handles from earlier passes, so a later
// paint-only pass (for example an exiting dialog) panics on it.
func iconButton(c *ui.Context, icon *ui.SVG, label string, compact bool) ui.Element {
	t := c.Theme()
	size, glyph := max(32, t.Rem(2)), t.Rem(1.25)
	if compact {
		size, glyph = max(20, t.Rem(1.25)), t.Rem(.875)
	}
	b := ui.ButtonBase(c).Size(size, size).Radius(t.Radius).TextColor(t.TextMuted).Label(label)
	switch {
	case b.IsDisabled():
	case b.Pressed():
		b.Background(t.Text.Alpha(0.14))
	case b.Hovered():
		b.Background(t.Text.Alpha(0.08))
	}
	b.Children(func() {
		components.Icon(c, icon).Size(glyph, glyph)
	})
	components.Tooltip(c, b, label)
	return b
}

func (a *app) buttonWithIcon(c *ui.Context, label string, icon *ui.SVG, variant components.ButtonVariant) ui.Element {
	return paperButton(c, label, icon, variant)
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
		// Ordinary things are ink and paper. Lime is never sprinkled over
		// neutral objects as decoration; it belongs to the primary action.
		fg = t.Text
		return fg, t.Text.Alpha(0.06)
	}
	return fg, fg.Alpha(0.11)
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
			// A small tracked label over a large semibold numeral: the
			// editorial summary block of Bowel's home page, brought to
			// Vessel's workspace counters.
			components.Text(c, title).FontSize(paperPx(t, paperTextLabel)).FontWeight(600).
				LetterSpacing(paperTrackLabel).TextColor(t.TextMuted).SingleLine()
			ui.Spacer(c)
			a.iconTile(c, icon, tone, t.Space(7))
		})
		skinDisplay(components.Text(c, value).FontSize(paperPx(t, paperTextDisplay)).FontWeight(600).
			LetterSpacing(paperTrackBig).LineHeight(1.15).SingleLine(), t)
		components.Text(c, caption).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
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
				components.Text(c, title).FontSize(paperPx(t, paperTextBody)).FontWeight(600).Wrap().TextColor(t.Text)
			} else {
				components.Text(c, title).FontSize(paperPx(t, paperTextBody)).FontWeight(600).Wrap().TextColor(t.Text)
				components.Text(c, detail).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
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
		components.Text(c, title).FontSize(paperPx(t, paperTextSection)).FontWeight(600).
			LineHeight(1.2).TextAlign(ui.Center).Wrap()
		components.Text(c, description).FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).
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
		components.Text(c, label).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Width(keyColumnWidth).Shrink(0)
		v := components.Text(c, value).FontSize(paperPx(t, paperTextBody)).Grow(1).MinWidth(0).Wrap()
		if mono && value != "" {
			v.Font(paperMono).FontSize(paperPx(t, paperTextMeta))
		}
	})
}

// copyIPButton copies an instance's assigned network address and confirms it
// with a toast. Its label gives assistive technology the exact IP it copies.
func (a *app) copyIPButton(c *ui.Context, ip string) ui.Element {
	b := iconButton(c, lucide.Copy(), "复制 IP 地址 "+ip, true)
	if b.Clicked() {
		c.WriteClipboard(ip)
		a.toast(components.ToastSuccess, "已复制 IP 地址", ip)
	}
	return b
}

func (a *app) keyValueIPRow(c *ui.Context, label, ip string) ui.Element {
	t := c.Theme()
	return ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
		components.Text(c, label).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Width(keyColumnWidth).Shrink(0)
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(.75)).Children(func() {
			v := components.Text(c, assignedIPText(ip)).Font(paperMono).FontSize(paperPx(t, paperTextMeta))
			if ip == "" {
				v.TextColor(t.TextMuted)
			} else {
				v.TextColor(t.Text).FontWeight(500)
				a.copyIPButton(c, ip)
			}
		})
	})
}

func bullet(c *ui.Context, text string) ui.Element {
	t := c.Theme()
	return ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(2)).Children(func() {
		ui.Box(c).Size(5, 5).Margin(t.Space(1.7), 0, 0, 0).Shrink(0).Radius(3).Background(t.TextMuted)
		components.Text(c, text).FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).Grow(1).Wrap()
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

// artifactTone is quiet on purpose. What an artifact is (image, snapshot or
// runtime pack) is said by its label and icon; it is not a warning or a
// healthy state, so the paper skin does not spend signal colour on it.
func artifactTone(string) string { return "neutral" }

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

// usagePair reads two byte counts that share a unit as one compact quantity,
// e.g. "21.9/241.2 MB · 9%". The resource strip packs three meters into the
// width of a panel, so it prints the unit once instead of twice; when the
// two counts have different units it falls back to the full form.
func usagePair(used, total int64, percent float64) string {
	u, t := formatBytes(used), formatBytes(total)
	ui, ut := u, ""
	if i := strings.LastIndexByte(u, ' '); i >= 0 {
		ui, ut = u[:i], u[i+1:]
	}
	ti, tt := t, ""
	if i := strings.LastIndexByte(t, ' '); i >= 0 {
		ti, tt = t[:i], t[i+1:]
	}
	if ut != "" && ut == tt {
		return fmt.Sprintf("%s/%s %s · %.0f%%", ui, ti, tt, percent)
	}
	return fmt.Sprintf("%s / %s · %.0f%%", u, t, percent)
}

// usageStrip shows the three live guest resource meters. It is used by both
// the overview and instance list rows for running instances.
func usageStrip(c *ui.Context, usage *core.InstanceUsage) ui.Element {
	t := c.Theme()
	cpu, memory, disk := "采样中…", "采样中…", "采样中…"
	var cpuPct, memPct, diskPct float64
	if usage != nil {
		cpuPct = usage.CPUPercent / 100
		memPct = usage.MemoryPercent / 100
		diskPct = usage.DiskPercent / 100
		cpu = fmt.Sprintf("%.1f%%", usage.CPUPercent)
		memory = usagePair(int64(usage.MemoryUsedBytes), int64(usage.MemoryTotalBytes), usage.MemoryPercent)
		if usage.DiskTotalBytes > 0 {
			disk = usagePair(int64(usage.DiskUsedBytes), int64(usage.DiskTotalBytes), usage.DiskPercent)
		} else {
			disk = "不可用"
		}
	}
	metric := func(label, value string, icon *ui.SVG, fraction float64) ui.Element {
		col := ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(.65)).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1)).Children(func() {
				components.Icon(c, icon).Size(13, 13).TextColor(t.TextMuted).Shrink(0)
				components.Text(c, label).FontSize(paperPx(t, paperTextLabel)).FontWeight(600).
					LetterSpacing(paperTrackLabel).TextColor(t.TextMuted).Shrink(0)
			})
			// The reading sits on its own line under the label. Stacked, all
			// three meters stay legible at the narrowest workspace width,
			// where an inline value would ellipsize the memory or disk figure.
			components.Text(c, value).Font(paperMono).FontSize(paperPx(t, paperTextMeta)).FontWeight(500).
				TextColor(t.Text).SingleLine()
			bar := components.Progress(c, fraction).Label(label + " 使用率")
			if usage == nil {
				bar.Label(label + " 正在采样")
			}
		})
		return col
	}
	return ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3.5)).Padding(t.Space(2), t.Space(2.5)).
		Radius(t.Radius).Background(t.Surface).Border(1, t.Border).Children(func() {
		metric("CPU", cpu, lucide.Cpu(), cpuPct)
		metric("内存", memory, lucide.MemoryStick(), memPct)
		metric("硬盘", disk, lucide.HardDrive(), diskPct)
	})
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
	case "no":
		return "解释执行"
	case "region":
		return "Region JIT"
	case "basic":
		return "BasicBlock JIT"
	default:
		return "自动加速"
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
