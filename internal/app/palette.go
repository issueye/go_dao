package app

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// paletteCommand is one runnable entry of the command palette.
type paletteCommand struct {
	title    string
	subtitle string
	keywords string
	run      func()
}

// paletteCommands builds the current command list: pages, creation,
// and per-machine actions reflecting live state.
func (a *app) paletteCommands() []paletteCommand {
	cmds := []paletteCommand{
		{"新建 Linux 实例", "创建并启动一台新实例", "new create machine instance xinjian", a.openCreateDialog},
		{"打开概览", "工作区总览", "overview home gailan", func() { a.openPage(pageOverview) }},
		{"打开实例列表", "全部 Linux 实例", "machines list shili", func() { a.openPage(pageMachines) }},
		{"打开网络", "内部网络与出站防火墙", "networks wangluo", func() { a.openPage(pageNetworks) }},
		{"打开打包", "镜像、快照、运行时包与构建", "packages images dabao jingxiang", func() { a.openPage(pagePackages) }},
		{"打开活动记录", "最近操作与结果", "activity log huodong", func() { a.openPage(pageActivity) }},
		{"打开外观", "皮肤与主题", "appearance skins theme waiguan pifu", func() { a.openPage(pageAppearance) }},
		{"打开设置", "MCP、拉取地址、日志与诊断", "settings shezhi", func() { a.openPage(pageSettings) }},
	}
	for i := range a.state.Machines {
		m := a.state.Machines[i]
		running := a.engine.Running(m.ID)
		state := "已停止"
		if running {
			state = "运行中"
		}
		id, name := m.ID, m.Name
		cmds = append(cmds,
			paletteCommand{"打开实例 " + name, state + " · " + m.ImageText(), "open machine " + name,
				func() { a.openMachine(id, machineTabOverview) }},
			paletteCommand{"连接终端 " + name, "PTY shell", "terminal shell zhongduan " + name,
				func() { a.openMachine(id, machineTabTerminal) }},
			paletteCommand{"浏览文件 " + name, "guest 文件浏览器", "files browse wenjian " + name,
				func() { a.openMachine(id, machineTabFiles) }},
			paletteCommand{"克隆实例 " + name, "复制配置为新实例", "clone kelong " + name,
				func() { a.cloneMachine(id) }},
		)
		if running {
			cmds = append(cmds,
				paletteCommand{"停止实例 " + name, "释放内存与端口", "stop tingzhi " + name,
					func() { a.stopMachine(id) }},
				paletteCommand{"重启实例 " + name, "停止后重新启动", "restart chongqi " + name,
					func() { a.restartMachine(id) }},
				paletteCommand{"创建快照 " + name, "保存完整内存状态", "snapshot kuaizhao " + name,
					func() { a.snapshotMachine(id) }},
			)
		} else {
			cmds = append(cmds,
				paletteCommand{"启动实例 " + name, m.ImageText(), "start qidong " + name,
					func() { a.startMachine(id) }},
			)
		}
	}
	for i := range a.state.Networks {
		n := a.state.Networks[i]
		id, name := n.ID, n.Name
		cmds = append(cmds, paletteCommand{"打开网络 " + name, n.Subnet, "network wangluo " + name,
			func() { a.networkID = id; a.openPage(pageNetworks) }})
	}
	return cmds
}

// filterPaletteCommands ranks commands for a query: exact substring in
// the title first, then keywords, then subsequence matches.
func filterPaletteCommands(cmds []paletteCommand, query string) []paletteCommand {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return cmds
	}
	type scored struct {
		cmd   paletteCommand
		score int
	}
	var out []scored
	for _, cmd := range cmds {
		title := strings.ToLower(cmd.title)
		hay := title + " " + strings.ToLower(cmd.subtitle) + " " + cmd.keywords
		score := -1
		switch {
		case strings.HasPrefix(title, query):
			score = 0
		case strings.Contains(title, query):
			score = 1
		case strings.Contains(hay, query):
			score = 2
		case isSubsequence(query, hay):
			score = 3
		}
		if score >= 0 {
			out = append(out, scored{cmd, score})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score < out[j].score })
	result := make([]paletteCommand, len(out))
	for i, s := range out {
		result[i] = s.cmd
	}
	return result
}

func isSubsequence(needle, hay string) bool {
	rest := []rune(hay)
	for _, r := range needle {
		found := false
		for len(rest) > 0 {
			if rest[0] == r {
				found = true
				rest = rest[1:]
				break
			}
			rest = rest[1:]
		}
		if !found {
			return false
		}
	}
	return true
}

func (a *app) openPalette() {
	a.paletteOpen = true
	a.paletteQuery = ""
	a.paletteIndex = 0
	a.refresh()
}

func (a *app) runPaletteCommand(cmd paletteCommand) {
	a.paletteOpen = false
	a.paletteQuery = ""
	a.paletteIndex = 0
	cmd.run()
	a.refresh()
}

// paletteDialog renders the Ctrl/Cmd+K command palette. Arrow keys
// move the selection, Enter runs it, Esc closes (Dialog default).
func (a *app) paletteDialog(c *ui.Context) {
	t := c.Theme()
	if c.Shortcut(ui.Cmd, ui.KeyK) || c.Shortcut(ui.Ctrl, ui.KeyK) {
		if a.paletteOpen {
			a.paletteOpen = false
		} else {
			a.openPalette()
		}
	}
	components.Dialog(c, &a.paletteOpen, components.DialogOptions{Label: "命令面板"},
		func(panel ui.Element) {
			w, _ := c.Size()
			panel.Width(min(float32(560), w-84)).Padding(t.Space(4)).Gap(t.Space(2.5))
			cmds := filterPaletteCommands(a.paletteCommands(), a.paletteQuery)
			if a.paletteIndex >= len(cmds) {
				a.paletteIndex = max(0, len(cmds)-1)
			}
			if c.Shortcut(0, ui.KeyDown) && a.paletteIndex < len(cmds)-1 {
				a.paletteIndex++
			}
			if c.Shortcut(0, ui.KeyUp) && a.paletteIndex > 0 {
				a.paletteIndex--
			}
			input := components.TextBox(c, &a.paletteQuery, components.TextBoxOptions{LeadingIcon: lucide.Search()}).
				Label("命令面板").Placeholder("输入命令、实例名或页面…")
			input.FillWidth().AutoFocus()
			if input.Submitted() && len(cmds) > 0 {
				a.runPaletteCommand(cmds[a.paletteIndex])
				return
			}
			if len(cmds) == 0 {
				components.Text(c, "没有匹配的命令").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				return
			}
			shown := cmds
			if len(shown) > 12 {
				shown = shown[:12]
			}
			for i, cmd := range shown {
				b := ui.ButtonBase(c).Key("palette-"+cmd.title).Label(cmd.title).FillWidth().
					Padding(t.Space(2), t.Space(3)).Radius(t.Radius)
				if i == a.paletteIndex {
					b.Background(t.Surface).Border(1, t.Border)
				}
				b.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
						components.Text(c, cmd.title).FontSize(paperPx(t, paperTextBody)).
							FontWeight(600).SingleLine()
						ui.Spacer(c)
						components.Text(c, cmd.subtitle).FontSize(paperPx(t, paperTextMeta)).
							TextColor(t.TextMuted).SingleLine()
					})
				})
				if b.Clicked() {
					a.runPaletteCommand(cmd)
					return
				}
				if b.Hovered() {
					a.paletteIndex = i
				}
			}
			components.Text(c, "↑↓ 选择 · Enter 执行 · Esc 关闭").
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
		})
}
