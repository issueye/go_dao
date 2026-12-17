package main

import (
	"github.com/egoist/mygo/plugins/terminal"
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
	termGreen  = ui.Hex("#7bd3a8")
)

var terminalQuickCommands = []string{"uname -a", "cat /etc/os-release", "ip addr", "df -h"}

// vesselTerminalTheme keeps the console dark in both the light and the dark
// app theme, with the same warm ink palette as the rest of Vessel.
func vesselTerminalTheme() *terminal.Theme {
	th := terminal.DarkTheme()
	th.Foreground = termText
	th.Background = termBg
	th.Cursor = termAccent
	th.CursorText = ui.Hex("#1b1714")
	th.Selection = termAccent.Alpha(.28)
	th.SelectionText = termText
	return th
}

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
				components.Text(c, "启动 Linux 实例后，就可以在这里连接 PTY 终端。").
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
		if !terminalAlive(ts.term) {
			if a.jobs["shell-connect:"+m.ID] {
				a.terminalConnectingPanel(c, m)
			} else {
				a.terminalDisconnectedPanel(c, m, ts)
			}
			return
		}

		box := ui.Column(c).FillWidth().Grow(1).MinHeight(0).Clip().
			Radius(t.Radius*1.6).Border(1, t.Border).Background(termBg)
		term := ts.term
		box.Children(func() {
			a.terminalHeader(c, m, ts)
			if ts.term != term {
				return // disconnected by the header button in this pass
			}
			if !ts.attached {
				a.terminalQuickBar(c, m, ts)
				if ts.term != term {
					return
				}
			}
			view := terminal.View(c, term)
			view.Bind(&ts.viewHandle).FillWidth().Grow(1).MinHeight(0).AutoFocus()
		})
	})
}

func (a *app) terminalConnectingPanel(c *ui.Context, m *core.MachineSpec) {
	t := c.Theme()
	box := panel(c)
	box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
	box.Children(func() {
		components.Spinner(c, components.SpinnerRing).Size(t.Space(8), t.Space(8)).Label("正在连接 PTY 终端")
		components.Text(c, "正在连接 PTY 终端…").FontSize(t.Rem(1.15)).FontWeight(650)
		components.Text(c, "正在准备终端输出并加载 PTY 屏幕模拟器。").
			FontSize(t.Rem(.86)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(100)).Wrap()
	})
}

func (a *app) terminalDisconnectedPanel(c *ui.Context, m *core.MachineSpec, ts *terminalState) {
	t := c.Theme()
	box := panel(c)
	box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
	box.Children(func() {
		a.iconTile(c, lucide.SquareTerminal(), "accent", 58)
		components.Text(c, "连接 Linux PTY 终端").FontSize(t.Rem(1.25)).FontWeight(650)
		components.Text(c, "连接后是一个真正的终端会话：PTY、交互式程序、方向键、Ctrl+C、窗口尺寸变化和全屏程序都能使用。").
			FontSize(t.Rem(.88)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(105)).Wrap()
		if ts.connectErr != "" {
			notice(c, "warning", "上次终端会话不可用", trimmed(ts.connectErr, 300), nil)
		}
		label := "连接 PTY 终端"
		if ts.connectErr != "" {
			label = "重新连接 PTY 终端"
		}
		connect := a.primaryButton(c, label, lucide.Plug())
		connect.Disabled(a.machineBusy(m.ID) || a.jobs["shell-connect:"+m.ID])
		if connect.Clicked() {
			a.connectTerminalSession(m.ID)
		}
	})
}

func (a *app) terminalHeader(c *ui.Context, m *core.MachineSpec, ts *terminalState) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Padding(t.Space(2), t.Space(3.5)).
		Background(ui.RGBA(255, 255, 255, 0.035)).Children(func() {
		terminalDot(c, ui.Hex("#d86b5d"))
		terminalDot(c, ui.Hex("#d8ab61"))
		terminalDot(c, ui.Hex("#6bb58c"))
		ui.Spacer(c)
		title := m.Name + "  ·  PTY /bin/sh"
		stateText := "PTY 会话已连接"
		if ts.attached {
			title = m.Name + "  ·  启动命令 ENTRYPOINT / CMD"
			stateText = "启动命令运行中"
		}
		components.Text(c, title).Font("monospace").FontSize(t.Rem(.78)).
			FontWeight(550).TextColor(termText).SingleLine()
		terminalDot(c, termGreen)
		components.Text(c, stateText).FontSize(t.Rem(.72)).TextColor(termMuted)
		disconnect := components.IconButton(c, lucide.Unplug(), "断开会话", components.IconButtonCompact)
		disconnect.TextColor(termMuted)
		if disconnect.Clicked() {
			a.disconnectTerminalSession(m.ID)
		}
		clear := components.IconButton(c, lucide.Eraser(), "清空终端", components.IconButtonCompact)
		clear.TextColor(termMuted)
		if clear.Clicked() {
			a.clearTerminal(m.ID)
			ts.viewHandle.Focus(c)
		}
	})
	ui.Divider(c)
}

func (a *app) terminalQuickBar(c *ui.Context, m *core.MachineSpec, ts *terminalState) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Wrap().
		Padding(t.Space(1.4), t.Space(4), t.Space(1.2), t.Space(4)).
		Background(termBg).Children(func() {
		components.Text(c, "快捷命令").FontSize(t.Rem(.7)).TextColor(termMuted).Shrink(0)
		for _, cmd := range terminalQuickCommands {
			b := ui.ButtonBase(c).Key("quick-"+cmd).Label(cmd).
				Padding(t.Space(.8), t.Space(1.8)).Radius(t.Radius).
				TextColor(termMuted).Background(ui.RGBA(255, 255, 255, 0.055)).
				Border(1, ui.RGBA(255, 255, 255, 0.09))
			if b.Hovered() {
				b.Background(ui.RGBA(255, 255, 255, 0.11)).TextColor(termText)
			}
			b.Children(func() {
				components.Text(c, cmd).Font("monospace").FontSize(t.Rem(.74)).SingleLine()
			})
			if b.Clicked() {
				a.sendTerminalInput(m.ID, cmd)
				ts.viewHandle.Focus(c)
			}
		}
	})
}

func terminalDot(c *ui.Context, color ui.Color) ui.Element {
	return ui.Box(c).Size(9, 9).Shrink(0).Radius(5).Background(color)
}
