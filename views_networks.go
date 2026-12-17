package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"

	"vessel/internal/core"
)

func (a *app) viewNetworks(c *ui.Context) {
	t := c.Theme()
	header := sidebar.HeaderHeight(c)
	root := ui.Column(c).Fill().Padding(header+2, t.Space(7), t.Space(4), t.Space(7)).Gap(t.Space(3))
	root.Children(func() {
		pageHeading(c, "网络", "管理实例之间的内部网络；出站访问与端口映射按实例配置。", func() {
			add := a.primaryButton(c, "新建网络", lucide.Plus())
			if add.Clicked() {
				a.openNetworkDialog()
			}
		})
		split := components.Split(c, &a.networkSplit, func() {
			a.networkListPane(c)
		}, func() {
			a.networkDetailPane(c)
		}, components.SplitOptions{FirstMin: 210, SecondMin: 360, Default: 260})
		split.FillWidth().Grow(1).MinHeight(0)
	})
}

func (a *app) networkListPane(c *ui.Context) {
	t := c.Theme()
	components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(t.Space(1), t.Space(1), t.Space(4), t.Space(1.5)).Gap(t.Space(2)).Children(func() {
			components.Text(c, "网络列表").FontSize(t.Rem(.74)).FontWeight(600).TextColor(t.TextMuted).
				Padding(t.Space(1), t.Space(2))
			networks := append([]core.NetworkSpec(nil), a.state.Networks...)
			for _, n := range networks {
				selected := n.ID == a.networkID
				count := a.networkMemberCount(n.ID)
				b := ui.ButtonBase(c).Key("nav-network-" + n.ID).Label("选择网络 " + n.Name).
					FillWidth().Padding(t.Space(2.5)).Gap(t.Space(2.25)).Radius(t.Radius * 1.4).
					AlignItems(ui.Center).Justify(ui.Start)
				bg, border := t.Surface, t.Border
				if selected {
					bg, border = t.Accent.Alpha(.10), t.Accent.Alpha(.45)
				} else if b.Hovered() {
					bg = t.SurfaceHover
				}
				b.Background(bg).Border(1, border)
				b.Children(func() {
					a.iconTile(c, lucide.Network(), "accent", 34)
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
							components.Text(c, n.Name).Font("monospace").FontSize(t.Rem(.88)).FontWeight(600).SingleLine()
							if n.ID == core.DefaultNetworkID {
								components.Badge(c, "默认", components.BadgeOptions{Tone: components.BadgeNeutral})
							}
						})
						desc := n.Description
						if strings.TrimSpace(desc) == "" {
							desc = "内部网络"
						}
						components.Text(c, desc).FontSize(t.Rem(.72)).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
					})
					components.Text(c, fmt.Sprintf("%d", count)).FontSize(t.Rem(.76)).FontWeight(600).
						TextColor(t.TextMuted).Padding(t.Space(.5), t.Space(1.5))
				})
				if b.Clicked() {
					a.networkID = n.ID
					a.refresh()
				}
			}
			ui.Divider(c)
			components.Text(c, "内部网络只在 Vessel 进程内可达，不会自动暴露到宿主机。").
				FontSize(t.Rem(.72)).TextColor(t.TextMuted).Wrap().Padding(t.Space(1), t.Space(2))
		})
	})
}

func (a *app) networkDetailPane(c *ui.Context) {
	t := c.Theme()
	components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(t.Space(1), t.Space(4), t.Space(6), t.Space(2)).Gap(t.Space(4)).Children(func() {
			n := a.state.FindNetwork(a.networkID)
			if n == nil {
				empty := panel(c)
				empty.AlignItems(ui.Center).Padding(t.Space(8))
				empty.Children(func() {
					components.Text(c, "选择一个网络").FontWeight(600)
					components.Text(c, "在左侧选择网络，或新建一个内部网络。").FontSize(t.Rem(.84)).TextColor(t.TextMuted)
				})
				return
			}
			count := a.networkMemberCount(n.ID)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
				a.iconTile(c, lucide.Network(), "accent", 46)
				ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
						components.Text(c, n.Name).Font("monospace").FontSize(t.Rem(1.6)).FontWeight(700).SingleLine()
						if n.ID == core.DefaultNetworkID {
							components.Badge(c, "默认网络", components.BadgeOptions{Tone: components.BadgeAccent})
						} else {
							components.Badge(c, fmt.Sprintf("%d 个成员", count), components.BadgeOptions{Tone: components.BadgeNeutral})
						}
					})
					desc := n.Description
					if strings.TrimSpace(desc) == "" {
						desc = "内部网络"
					}
					components.Text(c, desc).FontSize(t.Rem(.86)).TextColor(t.TextMuted).Wrap()
				})
				if n.ID != core.DefaultNetworkID {
					del := components.IconButton(c, lucide.Trash(), "删除网络", components.IconButtonPlain)
					del.Disabled(count > 0)
					if del.Clicked() {
						a.requestDeleteNetwork(n.ID)
					}
				}
			})
			if n.ID != core.DefaultNetworkID && count > 0 {
				components.Text(c, "有成员时不能删除网络。请先把成员移到其他网络，或删除这些实例。").
					FontSize(t.Rem(.76)).TextColor(t.TextMuted).Wrap()
			}

			notice(c, "accent", "按名称互访",
				"同一网络中的实例可以用「实例名:端口」或别名访问彼此；这个内部网络不会暴露到宿主机。", nil)

			p := panel(c)
			p.Children(func() {
				sectionHeading(c, fmt.Sprintf("成员 · %d", count), "成员可以用实例名或别名彼此访问。", func() {
					add := a.secondaryButton(c, "新建 Linux", lucide.Plus())
					if add.Clicked() {
						a.openCreateDialogForNetwork(n.ID)
					}
				})
				members := a.membersOfNetwork(n.ID)
				if len(members) == 0 {
					empty := ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).
						Padding(t.Space(6)).Radius(t.Radius).Background(t.Background).Border(1, t.Border)
					empty.Children(func() {
						components.Text(c, "还没有成员").FontSize(t.Rem(.95)).FontWeight(600)
						components.Text(c, "新建 Linux 时选择这个网络，或打开已有实例并在「网络」页将它切换到这里。").
							FontSize(t.Rem(.82)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(100)).Wrap()
					})
					return
				}
				for i := range members {
					a.networkMemberRow(c, members[i])
				}
			})

			ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(1), t.Space(1)).Children(func() {
				components.Text(c, "出站规则是实例级配置。").FontSize(t.Rem(.78)).FontWeight(600).TextColor(t.TextMuted)
				components.Text(c, "允许哪些外部主机与端口由每个实例自己的出站防火墙决定；在实例的「网络」页添加或移除。").
					FontSize(t.Rem(.76)).TextColor(t.TextMuted).Wrap()
			})
		})
	})
}

func (a *app) membersOfNetwork(id string) []core.MachineSpec {
	out := make([]core.MachineSpec, 0)
	for i := range a.state.Machines {
		if a.state.Machines[i].NetworkID == id {
			out = append(out, a.state.Machines[i])
		}
	}
	return out
}

func (a *app) networkMemberRow(c *ui.Context, m core.MachineSpec) {
	t := c.Theme()
	running := a.engine.Running(m.ID)
	row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Padding(t.Space(2.5)).
		Radius(t.Radius).Background(t.Background).Border(1, t.Border).Key("network-member-" + m.ID)
	row.Children(func() {
		a.iconTile(c, lucide.Container(), "accent", 33)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
				components.Text(c, m.Name).FontSize(t.Rem(.9)).FontWeight(600).SingleLine()
				a.statusBadge(c, running)
			})
			components.Text(c, "出口："+core.EgressSummary(m.Egress)).FontSize(t.Rem(.73)).
				TextColor(t.TextMuted).SingleLine()
		})
		if a.machineBusy(m.ID) {
			components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在操作实例")
		} else if running {
			b := a.buttonWithIcon(c, "连接", lucide.SquareTerminal(), components.ButtonSecondary)
			if b.Clicked() {
				a.openMachine(m.ID, machineTabTerminal)
			}
		} else {
			b := a.buttonWithIcon(c, "启动", lucide.Play(), components.ButtonSecondary)
			if b.Clicked() {
				a.startMachine(m.ID)
			}
		}
		manage := components.Button(c, "管理", components.ButtonGhost)
		if manage.Clicked() {
			a.openMachine(m.ID, machineTabNetwork)
		}
	})
}

func (a *app) openCreateDialogForNetwork(networkID string) {
	a.openCreateDialog()
	if a.state.FindNetwork(networkID) != nil {
		a.createForm.NetworkID = networkID
	}
	a.refresh()
}
