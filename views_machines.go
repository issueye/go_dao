package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"vessel/internal/core"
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
				components.Text(c, "试试其他关键词，或清除筛选查看全部。").FontSize(t.Rem(.84)).TextColor(t.TextMuted)
				clear := components.Button(c, "清除筛选", components.ButtonOutline)
				if clear.Clicked() {
					a.machineQuery = ""
					a.machineFilter = 0
				}
			})
			return
		}

		for i := range list {
			a.machineListRow(c, list[i])
		}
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
			hay := strings.ToLower(m.Name + " " + m.ImageText() + " " + a.networkDisplay(m.NetworkID))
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
	running := a.engine.Running(m.ID)
	card := ui.Column(c).FillWidth().Gap(t.Space(3)).Padding(t.Space(4)).
		Radius(t.Radius*1.6).Background(t.Surface).Border(1, t.Border).Key("machine-row-" + m.ID)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
			a.iconTile(c, lucide.Container(), "accent", 42)
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
					components.Text(c, m.Name).FontSize(t.Rem(1.1)).FontWeight(650).SingleLine()
					a.statusBadge(c, running)
				})
				components.Text(c, fmt.Sprintf("%s · %d MB · %s", m.ImageText(), m.MemoryMB, jitLabel(m.JIT))).
					FontSize(t.Rem(.8)).TextColor(t.TextMuted).SingleLine()
			})
			if a.machineBusy(m.ID) {
				components.Spinner(c, components.SpinnerRing).Size(20, 20).Label("正在操作实例")
			} else if running {
				b := a.buttonWithIcon(c, "连接", lucide.SquareTerminal(), components.ButtonSecondary)
				if b.Clicked() {
					a.openMachine(m.ID, machineTabTerminal)
				}
			} else {
				b := a.buttonWithIcon(c, "启动", lucide.Play(), components.ButtonPrimary)
				if b.Clicked() {
					a.startMachine(m.ID)
				}
			}
			detail := components.Button(c, "详情", components.ButtonOutline)
			if detail.Clicked() {
				a.openMachine(m.ID, machineTabOverview)
			}
		})
		ui.Divider(c)
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(t.Space(4)).Children(func() {
			machineMeta(c, lucide.MemoryStick(), fmt.Sprintf("%d MB", m.MemoryMB))
			machineMeta(c, lucide.Network(), a.networkDisplay(m.NetworkID))
			egress := "无外网出口"
			if len(m.Egress) > 0 {
				egress = fmt.Sprintf("%d 条出站规则", len(m.Egress))
			}
			machineMeta(c, lucide.ShieldCheck(), egress)
			ports := "未发布端口"
			if len(m.Ports) > 0 {
				ports = fmt.Sprintf("%d 个端口映射", len(m.Ports))
			}
			machineMeta(c, lucide.Plug(), ports)
			ui.Spacer(c)
			components.Text(c, "创建于 "+formatRelative(m.CreatedAt)).FontSize(t.Rem(.74)).TextColor(t.TextMuted)
		})
	})
}

func machineMeta(c *ui.Context, icon *ui.SVG, text string) ui.Element {
	t := c.Theme()
	return ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
		components.Icon(c, icon).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
		components.Text(c, text).FontSize(t.Rem(.78)).TextColor(t.TextMuted).SingleLine()
	})
}
