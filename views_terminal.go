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
		sess := a.sessions[m.ID]
		connected := sess != nil && sess.Alive()
		connecting := a.jobs["shell-connect:"+m.ID]
		if !connected {
			if connecting {
				a.terminalConnectingPanel(c, m)
			} else {
				a.terminalDisconnectedPanel(c, m, ts)
			}
			return
		}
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
		if box.PressedInside() {
			ts.inputHandle.Focus(c)
		}
	})
}

func (a *app) terminalConnectingPanel(c *ui.Context, m *core.MachineSpec) {
	t := c.Theme()
	box := panel(c)
	box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
	box.Children(func() {
		components.Spinner(c, components.SpinnerRing).Size(t.Space(8), t.Space(8)).Label("正在连接 shell 会话")
		components.Text(c, "正在连接 Linux 会话…").FontSize(t.Rem(1.15)).FontWeight(650)
		components.Text(c, "正在建立持久的 /bin/sh 会话。连接后，cd、export 和 shell 变量会保留到后续命令。").
			FontSize(t.Rem(.86)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(100)).Wrap()
	})
}

func (a *app) terminalDisconnectedPanel(c *ui.Context, m *core.MachineSpec, ts *terminalState) {
	t := c.Theme()
	box := panel(c)
	box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
	box.Children(func() {
		a.iconTile(c, lucide.SquareTerminal(), "accent", 58)
		components.Text(c, "连接 Linux 会话").FontSize(t.Rem(1.25)).FontWeight(650)
		components.Text(c, "连接后使用同一个 /bin/sh 会话：cd、export 和普通 shell 变量都会保留到后续命令。").
			FontSize(t.Rem(.88)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(100)).Wrap()
		if ts.connectErr != "" {
			notice(c, "warning", "上次会话不可用", trimmed(ts.connectErr, 300), nil)
		}
		label := "连接会话"
		if ts.connectErr != "" {
			label = "重新连接会话"
		}
		connect := a.primaryButton(c, label, lucide.Plug())
		connect.Disabled(a.machineBusy(m.ID) || a.jobs["shell-connect:"+m.ID])
		if connect.Clicked() {
			a.connectTerminalSession(m.ID)
		}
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
		if ts.cwd != "" {
			components.Text(c, "  ·  "+ts.cwd).Font("monospace").FontSize(t.Rem(.7)).
				TextColor(termMuted).SingleLine().Ellipsis("…").MaxWidth(t.Space(36))
		}
		if busy {
			components.Spinner(c, components.SpinnerRing).Size(14, 14).Label("命令执行中")
			components.Text(c, "执行中").FontSize(t.Rem(.72)).TextColor(termAccent)
		} else {
			terminalDot(c, termGreen)
			components.Text(c, "会话已连接").FontSize(t.Rem(.72)).TextColor(termMuted)
		}
		disconnect := components.IconButton(c, lucide.Unplug(), "断开会话", components.IconButtonCompact)
		disconnect.TextColor(termMuted)
		disconnect.Disabled(busy)
		if disconnect.Clicked() {
			a.disconnectTerminalSession(m.ID)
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
	ui.Column(c).FillWidth().Gap(t.Space(2)).Padding(t.Space(2.5), t.Space(4), t.Space(3), t.Space(4)).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Wrap().Children(func() {
				components.Text(c, "便捷命令").FontSize(t.Rem(.7)).TextColor(termMuted).Shrink(0)
				for _, cmd := range terminalQuickCommands {
					b := ui.ButtonBase(c).Key("quick-"+cmd).Label(cmd).
						Padding(t.Space(.9), t.Space(1.8)).Radius(t.Radius).
						TextColor(termMuted).Background(ui.RGBA(255, 255, 255, 0.055)).
						Border(1, ui.RGBA(255, 255, 255, 0.09))
					if b.Hovered() {
						b.Background(ui.RGBA(255, 255, 255, 0.11)).TextColor(termText)
					}
					b.Disabled(busy)
					b.Children(func() {
						components.Text(c, cmd).Font("monospace").FontSize(t.Rem(.74)).SingleLine()
					})
					if b.Clicked() {
						a.sendTerminalCommand(m.ID, cmd)
					}
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Text(c, "$").Font("monospace").FontSize(t.Rem(1.05)).FontWeight(650).
					TextColor(termAccent).Shrink(0)
				input := components.TextBox(c, &ts.input, components.TextBoxOptions{}).
					Label("输入 Linux 命令").Placeholder("在控制台中输入命令，按 Enter 执行…")
				input.PlaceholderColor(termMuted)
				input.Bind(&ts.inputHandle)
				inputBorder := ui.RGBA(255, 255, 255, 0.14)
				if input.Focused() {
					inputBorder = termAccent
				}
				input.Grow(1).MinWidth(0).Disabled(busy)
				input.Background(ui.RGBA(255, 255, 255, 0.06)).Border(1, inputBorder).
					Radius(t.Radius).TextColor(termText).SelectionColor(termAccent.Alpha(.35))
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
			components.Text(c, "同一 /bin/sh 会话 · cd 与 export 保留 · 30 秒超时 · 输出上限 1 MiB").
				FontSize(t.Rem(.7)).TextColor(termMuted).Wrap()
		})
}
