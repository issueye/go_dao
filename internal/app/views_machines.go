package app

import (
	"fmt"
	"strings"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func (a *app) viewMachines(c *ui.Context) {
	a.scrollPage(c, func() {
		pageHeading(c, "实例", "创建、启动并连接你本地的 Linux 实例。", func() {
			create := a.primaryButton(c, "新建 Linux", lucide.Plus())
			if create.Clicked() && !a.busy("create") {
				a.openCreateDialog()
			}
		})

		if len(a.state.Machines) == 0 {
			emptyState(c, lucide.Container(), "还没有 Linux 实例",
				"从内置的 go-linux 基础系统立即启动，或填写任意带 linux/arm64 变体的 OCI 镜像引用。",
				func() {
					create := a.primaryButton(c, "创建第一台 Linux", lucide.Plus())
					if create.Clicked() {
						a.openCreateDialog()
					}
				})
			return
		}

		t := c.Theme()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				search := components.TextBox(c, &a.machineQuery, components.TextBoxOptions{LeadingIcon: lucide.Search()}).
					Label("搜索实例").Placeholder("搜索名称、镜像或网络...")
				search.MaxWidth(t.Space(80))
			})
			components.Tabs(c, &a.machineFilter, components.TabsSegmented, "全部", "运行中", "已停止")
		})

		list := a.filteredMachines()
		if len(list) == 0 {
			box := panel(c)
			box.AlignItems(ui.Center).Gap(t.Space(2)).Padding(t.Space(8))
			box.Children(func() {
				components.Text(c, "没有符合筛选条件的实例").FontWeight(600)
				components.Text(c, "试试其他关键词，或清除筛选查看全部。").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
				clear := paperButton(c, "清除筛选", nil, components.ButtonOutline)
				if clear.Clicked() {
					a.machineQuery = ""
					a.machineFilter = 0
				}
			})
			return
		}

		// Instances are one compact, scannable list rather than a stack of
		// separate cards: header, rows separated by hairlines, live usage
		// inside each row and the primary actions pinned to the right.
		listPanel := ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(2)).
			Radius(t.Radius*1.7).Background(t.Surface).Border(1, t.Border)
		listPanel.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Padding(t.Space(1.5), t.Space(3)).Children(func() {
				ui.Box(c).Width(38).Shrink(0)
				components.Text(c, fmt.Sprintf("实例 · %d", len(list))).FontSize(paperPx(t, paperTextLabel)).FontWeight(600).
					TextColor(t.TextMuted).Grow(1)
				components.Text(c, "实时资源 · 操作").FontSize(paperPx(t, paperTextLabel)).FontWeight(600).TextColor(t.TextMuted)
			})
			ui.Divider(c)
			for i := range list {
				a.machineListRow(c, list[i])
				if i < len(list)-1 {
					ui.Divider(c)
				}
			}
		})
	})
}

func (a *app) filteredMachines() []core.MachineSpec {
	q := strings.ToLower(strings.TrimSpace(a.machineQuery))
	out := make([]core.MachineSpec, 0, len(a.state.Machines))
	for i := range a.state.Machines {
		m := a.state.Machines[i]
		running := a.engine.Running(m.ID)
		if a.machineFilter == 1 && !running {
			continue
		}
		if a.machineFilter == 2 && running {
			continue
		}
		if q != "" {
			hay := strings.ToLower(m.Name + " " + m.ImageText() + " " + m.IPAddress + " " + a.networkDisplay(m.NetworkID))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, m)
	}
	return out
}

func (a *app) machineListRow(c *ui.Context, m core.MachineSpec) {
	t := c.Theme()
	st := a.engine.Status(m.ID)
	running := st.Running
	tone := "neutral"
	if running {
		tone = "accent"
	}
	row := ui.Row(c).Key("machine-row-"+m.ID).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Padding(t.Space(2.75), t.Space(3)).
		Radius(t.Radius)
	row.Children(func() {
		a.iconTile(c, lucide.Container(), tone, 40)
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1.25)).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.75)).Wrap().Children(func() {
				components.Text(c, m.Name).FontSize(paperPx(t, paperTextRow)).FontWeight(600).SingleLine()
				a.statusBadge(c, running)
				if m.IPAddress != "" {
					a.overviewIPBadge(c, m.IPAddress)
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3.25)).Wrap().Children(func() {
				machineMeta(c, lucide.Container(), m.ImageText())
				machineMeta(c, lucide.MemoryStick(), fmt.Sprintf("%d MB 配额", m.MemoryMB))
				machineMeta(c, lucide.Network(), a.networkDisplay(m.NetworkID))
				egress := "无外网出口"
				if rules := a.effectiveEgress(&m); len(rules) > 0 {
					egress = fmt.Sprintf("%d 条出站规则", len(rules))
				}
				machineMeta(c, lucide.ShieldCheck(), egress)
				ports := "未发布端口"
				if len(m.Ports) > 0 {
					ports = fmt.Sprintf("%d 个端口映射", len(m.Ports))
				}
				machineMeta(c, lucide.Plug(), ports)
				machineMeta(c, lucide.Cpu(), formatx.JITLabel(m.JIT))
				components.Text(c, "创建于 "+formatx.Relative(m.CreatedAt)).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
			})
			if running {
				usageStrip(c, st.Usage)
			}
		})
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(t.Space(1.25)).Padding(t.Space(.5), 0).Children(func() {
			if a.machineBusy(m.ID) {
				components.Spinner(c, components.SpinnerRing).Size(20, 20).Label("正在操作实例")
			} else if running {
				connect := a.buttonWithIcon(c, "连接", lucide.SquareTerminal(), components.ButtonSecondary)
				if connect.Clicked() {
					a.openMachine(m.ID, machineTabTerminal)
				}
				stop := a.buttonWithIconKeyed(c, "machine:stop:list:"+m.ID, "停用", lucide.Square(), components.ButtonOutline)
				if stop.Clicked() {
					a.stopMachine(m.ID)
				}
			} else {
				start := a.buttonWithIcon(c, "启动", lucide.Play(), components.ButtonPrimary)
				if start.Clicked() {
					a.startMachine(m.ID)
				}
			}
			detail := a.buttonWithIcon(c, "详情", lucide.ChevronRight(), components.ButtonGhost)
			if detail.Clicked() {
				a.openMachine(m.ID, machineTabOverview)
			}
		})
	})
}

func machineMeta(c *ui.Context, icon *ui.SVG, text string) ui.Element {
	t := c.Theme()
	return ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
		components.Icon(c, icon).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
		components.Text(c, text).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
	})
}

func (a *app) machineIPMeta(c *ui.Context, ip string) ui.Element {
	t := c.Theme()
	return ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1)).Children(func() {
		components.Icon(c, lucide.Globe()).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
		components.Text(c, ip).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).FontWeight(500).TextColor(t.TextMuted).SingleLine()
		a.copyIPButton(c, ip)
	})
}
