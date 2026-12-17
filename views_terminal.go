package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"vessel/internal/core"
)

var (
	termBg     = ui.Hex("#171512")
	termText   = ui.Hex("#eee8dd")
	termMuted  = ui.Hex("#a49b8d")
	termAccent = ui.Hex("#ffac7f")
	termError  = ui.Hex("#ff958c")
	termGreen  = ui.Hex("#7bd3a8")
)

var terminalQuickCommands = []string{"uname -a", "cat /etc/os-release", "ip addr", "df -h"}

func (a *app) machineTerminalTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	outer := ui.Column(c).Grow(1).MinHeight(0).FillWidth().Padding(t.Space(1), 0, t.Space(4), 0)
	outer.Children(func() {
		if !st.Running {
			box := panel(c)
			box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center)
			box.Children(func() {
				a.iconTile(c, lucide.PowerOff(), "neutral", 58)
				components.Text(c, "实例未运行").FontSize(t.Rem(1.25)).FontWeight(650)
				components.Text(c, "启动 Linux 实例后，就可以在这里连接 /bin/sh 终端。").
					FontSize(t.Rem(.9)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(95)).Wrap()
				start := a.primaryButton(c, "启动实例", lucide.Play())
				start.Disabled(a.machineBusy(m.ID))
				if start.Clicked() {
					a.startMachine(m.ID)
				}
			})
			return
		}

		ts := a.term(m.ID)
		busy := a.jobs["term:"+m.ID]
		box := ui.Column(c).FillWidth().Grow(1).MinHeight(0).Clip().
			Radius(t.Radius*1.6).Background(termBg).Border(1, t.Border)
		box.Children(func() {
			a.terminalHeader(c, m, ts, busy)
			components.List(c, &ts.list, len(ts.entries), func(i int) {
				a.terminalRow(c, ts.entries[i])
			}).FillWidth().Grow(1).MinHeight(0)
			a.terminalInputBar(c, m, ts, busy)
		})
	})
}

func (a *app) terminalHeader(c *ui.Context, m *core.MachineSpec, ts *terminalState, busy bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Padding(t.Space(2), t.Space(3.5)).
		Background(ui.RGBA(255, 255, 255, 0.035)).Children(func() {
		terminalDot(c, ui.Hex("#d86b5d"))
		terminalDot(c, ui.Hex("#d8ab61"))
		terminalDot(c, ui.Hex("#6bb58c"))
		ui.Spacer(c)
		components.Text(c, m.Name+"  ·  /bin/sh").Font("monospace").FontSize(t.Rem(.78)).
			FontWeight(550).TextColor(termText).SingleLine()
		if busy {
			components.Spinner(c, components.SpinnerRing).Size(14, 14).Label("命令执行中")
			components.Text(c, "执行中").FontSize(t.Rem(.72)).TextColor(termAccent)
		} else {
			terminalDot(c, termGreen)
			components.Text(c, "已连接").FontSize(t.Rem(.72)).TextColor(termMuted)
		}
		clear := components.IconButton(c, lucide.Eraser(), "清空终端", components.IconButtonCompact)
		clear.TextColor(termMuted)
		clear.Disabled(busy)
		if clear.Clicked() {
			a.clearTerminal(m.ID)
		}
	})
	ui.Divider(c)
}

func terminalDot(c *ui.Context, color ui.Color) ui.Element {
	return ui.Box(c).Size(9, 9).Shrink(0).Radius(5).Background(color)
}

func (a *app) terminalRow(c *ui.Context, e termEntry) {
	t := c.Theme()
	row := ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Start).Gap(t.Space(1.5))
	switch e.Kind {
	case "banner":
		row.Padding(t.Space(2.5), t.Space(4), t.Space(1), t.Space(4))
		row.Children(func() {
			ui.Box(c).Margin(t.Space(1.4), 0, 0, 0).Size(6, 6).Radius(3).Background(termGreen).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				components.Text(c, e.Text).FontSize(t.Rem(.82)).FontWeight(550).TextColor(termText).Wrap()
				if e.Detail != "" {
					components.Text(c, e.Detail).FontSize(t.Rem(.72)).TextColor(termMuted).Wrap()
				}
			})
		})
	case "command":
		row.Padding(t.Space(2), t.Space(4), t.Space(.5), t.Space(4))
		row.Children(func() {
			components.Text(c, "$").Font("monospace").FontSize(t.Rem(.86)).FontWeight(700).TextColor(termAccent).Shrink(0)
			components.Text(c, e.Text).Font("monospace").FontSize(t.Rem(.86)).FontWeight(600).TextColor(termText).
				Selectable().Wrap().Grow(1).MinWidth(0)
		})
	case "stdout":
		row.Padding(t.Space(.25), t.Space(4), t.Space(.25), t.Space(6.5))
		components.Text(c, e.Text).Font("monospace").FontSize(t.Rem(.83)).TextColor(termText).
			Selectable().Wrap().Grow(1).MinWidth(0)
	case "stderr":
		row.Padding(t.Space(.25), t.Space(4), t.Space(.25), t.Space(6.5))
		components.Text(c, e.Text).Font("monospace").FontSize(t.Rem(.83)).TextColor(termError).
			Selectable().Wrap().Grow(1).MinWidth(0)
	case "meta":
		row.Padding(t.Space(.2), t.Space(4), t.Space(1), t.Space(4))
		components.Text(c, e.Text).FontSize(t.Rem(.7)).TextColor(termMuted).SingleLine()
	case "info":
		row.Padding(t.Space(1.5), t.Space(4), t.Space(1.5), t.Space(4))
		components.Text(c, e.Text).FontSize(t.Rem(.78)).TextColor(termMuted).Wrap().Grow(1)
	default:
		row.Padding(t.Space(.5), t.Space(4))
		components.Text(c, e.Text).Font("monospace").FontSize(t.Rem(.82)).TextColor(termText).Wrap().Grow(1)
	}
}

func (a *app) terminalInputBar(c *ui.Context, m *core.MachineSpec, ts *terminalState, busy bool) {
	t := c.Theme()
	ui.Divider(c)
	ui.Column(c).FillWidth().Gap(t.Space(2)).Padding(t.Space(2.5), t.Space(3.5)).
		Background(t.Surface).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Wrap().Children(func() {
			components.Text(c, "快捷命令").FontSize(t.Rem(.72)).TextColor(t.TextMuted).Shrink(0)
			for _, cmd := range terminalQuickCommands {
				b := components.Button(c, cmd, components.ButtonGhost).FontSize(t.Rem(.78))
				b.Padding(t.Space(1), t.Space(2))
				b.Disabled(busy)
				if b.Clicked() {
					a.sendTerminalCommand(m.ID, cmd)
				}
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			ui.Box(c).Size(34, 34).Shrink(0).Center().Radius(t.Radius).Background(t.Background).Border(1, t.Border).
				Children(func() {
					components.Text(c, "$").Font("monospace").FontSize(t.Rem(.95)).FontWeight(650).TextColor(t.Accent)
				})
			input := components.TextBox(c, &ts.input, components.TextBoxOptions{LeadingIcon: lucide.SquareTerminal()}).
				Label("输入 Linux 命令").Placeholder("输入命令，按 Enter 执行…")
			input.Grow(1).MinWidth(0).Disabled(busy)
			if input.Focused() && !busy {
				if input.Shortcut(0, ui.KeyUp) {
					if len(ts.history) > 0 && ts.histPos > 0 {
						if ts.histPos == len(ts.history) {
							ts.draft = ts.input
						}
						ts.histPos--
						ts.input = ts.history[ts.histPos]
					}
				}
				if input.Shortcut(0, ui.KeyDown) {
					if ts.histPos < len(ts.history) {
						ts.histPos++
						if ts.histPos == len(ts.history) {
							ts.input = ts.draft
						} else {
							ts.input = ts.history[ts.histPos]
						}
					}
				}
			}
			canSend := !busy && strings.TrimSpace(ts.input) != ""
			send := a.primaryButton(c, "执行", lucide.CornerDownLeft())
			send.Disabled(!canSend)
			clicked := send.Clicked()
			submitted := input.Submitted()
			if (clicked || submitted) && canSend {
				a.sendTerminalCommand(m.ID, ts.input)
			}
		})
		components.Text(c, "每条命令由 /bin/sh -c 在实例中独立执行 · 30 秒超时 · 输出上限 1 MiB").
			FontSize(t.Rem(.71)).TextColor(t.TextMuted).Wrap()
	})
}
