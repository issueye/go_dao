package app

import (
	"github.com/egoist/mygo/plugins/terminal"
	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

// vesselTerminalColors is the console's palette for a skin. The console
// stays dark on every skin, as a terminal should, so it always draws from
// the pack's dark palette: its paper as ground, its ink as text, its accent
// as cursor (falling back to its signal colour when the accent is too dark
// to read on its own paper, as with 报刊's vermilion), and its state hues.
type vesselTerminalColors struct {
	bg, text, muted     ui.Color
	accent              ui.Color
	green, signal, warn ui.Color
}

func currentTerminalColors() vesselTerminalColors {
	def := activeSkin()
	p := def.pal(true)
	accent := skinAccentOf(def, p)
	if skinContrast(accent, p.paper) < 3 {
		accent = p.signal
	}
	return vesselTerminalColors{
		bg: p.paper, text: p.ink, muted: p.mute, accent: accent,
		green: p.good, signal: p.signal, warn: p.warn,
	}
}

var terminalQuickCommands = []string{"uname -a", "cat /etc/os-release", "ip addr", "df -h"}

// vesselTerminalTheme keeps the console dark under the active skin. 纸墨
// gives graphite, warm ink and lime; neon gives deep purple and magenta;
// phosphor gives a green tube and so on.
func vesselTerminalTheme() *terminal.Theme {
	tc := currentTerminalColors()
	th := terminal.DarkTheme()
	th.Foreground = tc.text
	th.Background = tc.bg
	th.Cursor = tc.accent
	th.CursorText = skinInkOn(tc.accent, tc.text)
	th.Selection = tc.accent.Alpha(.25)
	th.SelectionText = tc.text
	return th
}

func (a *app) machineTerminalTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	tc := currentTerminalColors()
	outer := ui.Column(c).Grow(1).MinHeight(0).FillWidth().Padding(t.Space(1), 0, t.Space(4), 0)
	outer.Children(func() {
		if !st.Running {
			box := panel(c)
			box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center)
			box.Children(func() {
				a.iconTile(c, lucide.PowerOff(), "neutral", 58)
				components.Text(c, "实例未运行").FontSize(paperPx(t, paperTextSection)).FontWeight(600)
				components.Text(c, "启动 Linux 实例后，就可以在这里连接 PTY 终端。").
					FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(95)).Wrap()
				start := a.primaryButton(c, "启动实例", lucide.Play())
				start.Disabled(a.machineBusy(m.ID))
				if start.Clicked() {
					a.startMachine(m.ID)
				}
			})
			return
		}

		a.terminalTabBar(c, m)
		ts := a.term(m.ID)
		if terminalAlive(ts.term) && (c.Shortcut(ui.Cmd, ui.KeyF) || c.Shortcut(ui.Ctrl, ui.KeyF)) {
			ts.searchOpen = !ts.searchOpen
			if !ts.searchOpen {
				ts.term.EndSearch()
			}
		}
		if !terminalAlive(ts.term) {
			if a.jobs[terminalConnectKey(m.ID, ts)] {
				a.terminalConnectingPanel(c, m)
			} else {
				a.terminalDisconnectedPanel(c, m, ts)
			}
			return
		}

		box := ui.Column(c).FillWidth().Grow(1).MinHeight(0).Clip().
			Radius(t.Radius*1.6).Border(1, t.Border).Background(tc.bg)
		term := ts.term
		box.Children(func() {
			a.terminalHeader(c, m, ts)
			if ts.term != term {
				return // disconnected by the header button in this pass
			}
			if ts.searchOpen {
				a.terminalSearchBar(c, ts)
			}
			if !ts.attached {
				a.terminalQuickBar(c, m, ts)
				if ts.term != term {
					return
				}
			}
			view := ui.Wrap(c, terminal.View(term))
			view.FillWidth().Grow(1).MinHeight(0).AutoFocus()
		})
	})
}

func (a *app) terminalConnectingPanel(c *ui.Context, m *core.MachineSpec) {
	t := c.Theme()
	box := panel(c)
	box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
	box.Children(func() {
		components.Spinner(c, components.SpinnerRing).Size(t.Space(8), t.Space(8)).Label("正在连接 PTY 终端")
		components.Text(c, "正在连接 PTY 终端…").FontSize(paperPx(t, paperTextSection)).FontWeight(600)
		components.Text(c, "正在准备终端输出并加载 PTY 屏幕模拟器。").
			FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(100)).Wrap()
	})
}

func (a *app) terminalDisconnectedPanel(c *ui.Context, m *core.MachineSpec, ts *terminalState) {
	t := c.Theme()
	box := panel(c)
	box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
	box.Children(func() {
		a.iconTile(c, lucide.SquareTerminal(), "accent", 58)
		components.Text(c, "连接 Linux PTY 终端").FontSize(paperPx(t, paperTextSection)).FontWeight(600)
		components.Text(c, "连接后是一个真正的终端会话：PTY、交互式程序、方向键、Ctrl+C、窗口尺寸变化和全屏程序都能使用。").
			FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(105)).Wrap()
		if ts.connectErr != "" {
			notice(c, "warning", "上次终端会话不可用", formatx.Trimmed(ts.connectErr, 300), nil)
		}
		label := "连接 PTY 终端"
		if ts.connectErr != "" {
			label = "重新连接 PTY 终端"
		}
		connect := a.primaryButton(c, label, lucide.Plug())
		connect.Disabled(a.machineBusy(m.ID) || a.jobs[terminalConnectKey(m.ID, ts)])
		if connect.Clicked() {
			a.connectTerminalSession(m.ID)
		}
	})
}

func (a *app) terminalHeader(c *ui.Context, m *core.MachineSpec, ts *terminalState) {
	t := c.Theme()
	tc := currentTerminalColors()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Padding(t.Space(2), t.Space(3.5)).
		Background(tc.text.Alpha(.04)).Children(func() {
		terminalDot(c, tc.signal)
		terminalDot(c, tc.warn)
		terminalDot(c, tc.green)
		ui.Spacer(c)
		title := m.Name + "  ·  PTY /bin/sh"
		stateText := "PTY 会话已连接"
		if ts.attached {
			title = m.Name + "  ·  启动命令 ENTRYPOINT / CMD"
			stateText = "启动命令运行中"
		}
		components.Text(c, title).Font(paperMono).FontSize(paperPx(t, paperTextMeta)).
			FontWeight(500).TextColor(tc.text).SingleLine()
		terminalDot(c, tc.green)
		components.Text(c, stateText).FontSize(paperPx(t, paperTextMeta)).TextColor(tc.muted)
		search := iconButton(c, lucide.Search(), "查找 (Ctrl+F)", true)
		search.TextColor(tc.muted)
		if search.Clicked() {
			ts.searchOpen = !ts.searchOpen
			if !ts.searchOpen {
				ts.term.EndSearch()
				ts.viewHandle.Focus(c)
			}
		}
		disconnect := iconButtonKeyed(c, "terminal:disconnect:"+m.ID+":"+itoa(ts.id), lucide.Unplug(), "断开会话", true)
		disconnect.TextColor(tc.muted)
		if disconnect.Clicked() {
			a.disconnectTerminalSession(m.ID)
		}
		clear := iconButtonKeyed(c, "terminal:clear:"+m.ID+":"+itoa(ts.id), lucide.Eraser(), "清空终端", true)
		clear.TextColor(tc.muted)
		if clear.Clicked() {
			a.clearTerminal(m.ID)
			ts.viewHandle.Focus(c)
		}
	})
	ui.Divider(c)
}

func (a *app) terminalQuickBar(c *ui.Context, m *core.MachineSpec, ts *terminalState) {
	t := c.Theme()
	tc := currentTerminalColors()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Wrap().
		Padding(t.Space(1.4), t.Space(4), t.Space(1.2), t.Space(4)).
		Background(tc.bg).Children(func() {
		components.Text(c, "快捷命令").FontSize(paperPx(t, paperTextLabel)).TextColor(tc.muted).Shrink(0)
		for _, cmd := range terminalQuickCommands {
			b := ui.ButtonBase(c).Key("quick-"+cmd).Label(cmd).
				Padding(t.Space(.8), t.Space(1.8)).Radius(t.Radius).
				TextColor(tc.muted).Background(tc.text.Alpha(.055)).
				Border(1, tc.text.Alpha(.09))
			if b.Hovered() {
				b.Background(tc.text.Alpha(.10)).TextColor(tc.text)
			}
			b.Children(func() {
				components.Text(c, cmd).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).FontWeight(500).SingleLine()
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

func terminalConnectKey(machineID string, ts *terminalState) string {
	return "shell-connect:" + machineID + ":" + itoa(ts.id)
}

// terminalTabBar renders the machine's terminal tabs with new/close
// controls. Each tab is an independent PTY shell; the first tab may
// attach to the image startup command.
func (a *app) terminalTabBar(c *ui.Context, m *core.MachineSpec) {
	t := c.Theme()
	mt := a.termTabs(m.ID)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Wrap().
		Padding(0, 0, t.Space(1.5), 0).Children(func() {
		for i, ts := range mt.tabs {
			label := "终端 " + itoa(i+1)
			if ts.attached {
				label = "启动命令"
			}
			active := i == mt.active
			b := ui.ButtonBase(c).Key("term-tab-"+itoa(ts.id)).Label(label).
				Padding(t.Space(1), t.Space(2.5)).Radius(t.Radius).Border(1, t.Border)
			if active {
				b.Background(t.Surface).TextColor(t.Text)
			} else {
				b.Background(t.Background).TextColor(t.TextMuted)
			}
			b.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
					if terminalAlive(ts.term) {
						terminalDot(c, currentTerminalColors().green)
					}
					components.Text(c, label).FontSize(paperPx(t, paperTextLabel)).FontWeight(600).SingleLine()
				})
			})
			if b.Clicked() {
				a.selectTerminalTab(m.ID, i)
			}
			if len(mt.tabs) > 1 {
				x := iconButtonKeyed(c, "terminal:close-tab:"+m.ID+":"+itoa(ts.id), lucide.X(), "关闭终端标签", true)
				if x.Clicked() {
					a.closeTerminalTab(m.ID, i)
				}
			}
		}
		add := iconButton(c, lucide.Plus(), "新建终端标签", true)
		add.Disabled(len(mt.tabs) >= 8 || a.machineBusy(m.ID))
		if add.Clicked() {
			a.newTerminalTab(m.ID)
		}
	})
}

// terminalSearchBar is the find bar over the terminal: it drives the
// terminal plugin's scrollback search (highlight, count, jump).
func (a *app) terminalSearchBar(c *ui.Context, ts *terminalState) {
	t := c.Theme()
	tc := currentTerminalColors()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).
		Padding(t.Space(1.5), t.Space(3.5)).Background(tc.text.Alpha(.04)).Children(func() {
		input := components.TextBox(c, &ts.searchQuery, components.TextBoxOptions{LeadingIcon: lucide.Search()}).
			Label("终端查找").Placeholder("在终端输出中查找…")
		input.Grow(1).MinWidth(0).AutoFocus()
		if input.Changed() {
			ts.term.Search(ts.searchQuery)
		}
		if input.Submitted() {
			ts.term.SearchNext()
		}
		status := ts.term.SearchStatus()
		count := "无匹配"
		if status.Total > 0 {
			count = itoa(status.Selected) + " / " + itoa(status.Total)
			if status.Searching {
				count += "…"
			}
		} else if ts.searchQuery == "" {
			count = ""
		}
		components.Text(c, count).FontSize(paperPx(t, paperTextLabel)).TextColor(tc.muted).SingleLine()
		prev := iconButton(c, lucide.ChevronUp(), "上一个匹配", true)
		prev.TextColor(tc.muted)
		prev.Disabled(status.Total == 0)
		if prev.Clicked() {
			ts.term.SearchPrevious()
		}
		next := iconButton(c, lucide.ChevronDown(), "下一个匹配", true)
		next.TextColor(tc.muted)
		next.Disabled(status.Total == 0)
		if next.Clicked() {
			ts.term.SearchNext()
		}
		closeBtn := iconButton(c, lucide.X(), "关闭查找", true)
		closeBtn.TextColor(tc.muted)
		if closeBtn.Clicked() {
			ts.searchOpen = false
			ts.term.EndSearch()
			ts.viewHandle.Focus(c)
		}
	})
	ui.Divider(c)
}
