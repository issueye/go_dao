package app

import (
	"fmt"
	"strings"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"
	"vessel/internal/uikit/sidebar"

	"vessel/internal/core"
)

func (a *app) viewNetworks(c *ui.Context) {
	t := c.Theme()
	header := sidebar.HeaderHeight(c)
	root := ui.Column(c).Fill().Padding(header+2, t.Space(7), t.Space(4), t.Space(7)).Gap(t.Space(3))
	root.Children(func() {
		pageHeading(c, "网络", "管理内部网络、总出站防火墙与固定 IP 分配；实例规则和端口映射仍可按实例单独配置。", func() {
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
			components.Text(c, "网络列表").FontSize(paperPx(t, paperTextLabel)).FontWeight(600).TextColor(t.TextMuted).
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
					// Bowel marks the chosen row with a neutral ink tint and
					// a slightly firmer hairline; lime stays on the primary
					// action, open switches and focus.
					bg, border = t.Text.Alpha(.07), t.Text.Alpha(.18)
				} else if b.Hovered() {
					bg = t.SurfaceHover
				}
				b.Background(bg).Border(1, border)
				b.Children(func() {
					a.iconTile(c, lucide.Network(), "accent", 34)
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
							components.Text(c, n.Name).Font(paperMono).FontSize(paperPx(t, paperTextBody)).FontWeight(600).SingleLine()
							if n.ID == core.DefaultNetworkID {
								components.Badge(c, "默认", components.BadgeOptions{Tone: components.BadgeNeutral})
							}
						})
						desc := n.Description
						if strings.TrimSpace(desc) == "" {
							desc = "内部网络"
						}
						components.Text(c, desc).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
					})
					components.Text(c, fmt.Sprintf("%d", count)).FontSize(paperPx(t, paperTextLabel)).FontWeight(600).
						TextColor(t.TextMuted).Padding(t.Space(.5), t.Space(1.5))
				})
				if b.Clicked() {
					a.networkID = n.ID
					a.refresh()
				}
			}
			ui.Divider(c)
			components.Text(c, "内部网络只在 Vessel 进程内可达，不会自动暴露到宿主机。").
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap().Padding(t.Space(1), t.Space(2))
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
					components.Text(c, "在左侧选择网络，或新建一个内部网络。").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
				})
				return
			}
			count := a.networkMemberCount(n.ID)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
				a.iconTile(c, lucide.Network(), "accent", 46)
				ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
						components.Text(c, n.Name).Font(paperMono).FontSize(paperPx(t, paperTextTitle)).FontWeight(600).SingleLine()
						if n.ID == core.DefaultNetworkID {
							components.Badge(c, "默认网络", components.BadgeOptions{Tone: components.BadgeNeutral})
						} else {
							components.Badge(c, fmt.Sprintf("%d 个成员", count), components.BadgeOptions{Tone: components.BadgeNeutral})
						}
					})
					desc := n.Description
					if strings.TrimSpace(desc) == "" {
						desc = "内部网络"
					}
					components.Text(c, desc).FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).Wrap()
					subnet := n.Subnet
					if subnet == "" {
						subnet = "未分配子网"
					}
					components.Text(c, "子网 "+subnet).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				})
				if n.ID != core.DefaultNetworkID {
					del := iconButtonKeyed(c, "network:delete-request:"+n.ID, lucide.Trash(), "删除网络", false)
					del.Disabled(count > 0)
					if del.Clicked() {
						a.requestDeleteNetwork(n.ID)
					}
				}
			})
			if n.ID != core.DefaultNetworkID && count > 0 {
				components.Text(c, "有成员时不能删除网络。请先把成员移到其他网络，或删除这些实例。").
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
			}

			notice(c, "accent", "固定 IP · 按名称互访",
				"同一网络中的每个实例都会分配一个固定 IP，可用「实例名:端口」「别名:端口」或「IP:端口」访问彼此；这个内部网络不会暴露到宿主机。", nil)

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
						components.Text(c, "还没有成员").FontSize(paperPx(t, paperTextRow)).FontWeight(600)
						components.Text(c, "新建 Linux 时选择这个网络，或打开已有实例并在「网络」页将它切换到这里。").
							FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(100)).Wrap()
					})
					return
				}
				for i := range members {
					a.networkMemberRow(c, members[i])
				}
			})

			a.networkEgressPanel(c, n)

			ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(1), t.Space(1)).Children(func() {
				components.Text(c, "出站防火墙分两层。").FontSize(paperPx(t, paperTextLabel)).FontWeight(600).TextColor(t.TextMuted)
				components.Text(c, "上方的总规则作用于本网络全部实例；实例「网络」页中的规则只作用于该实例。两层合并判定：任何拒绝规则优先，否则命中任一允许规则即可访问；仅端口留空的规则覆盖 ICMP ping。").
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
			})
		})
	})
}

func (a *app) networkEgressPanel(c *ui.Context, n *core.NetworkSpec) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "总出站防火墙",
			fmt.Sprintf("作用于网络 %s 的全部实例，与成员各自的实例规则合并；默认拒绝，任一层拒绝优先。", n.Name), func() {
				add := a.secondaryButton(c, "添加总规则", lucide.Plus())
				if add.Clicked() {
					a.openNetworkRuleDialog(n.ID)
				}
			})
		if len(n.Egress) == 0 {
			empty := ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(4)).
				Radius(t.Radius).Background(t.Background).Border(1, t.Border)
			empty.Children(func() {
				components.Text(c, "还没有网络总规则").FontSize(paperPx(t, paperTextBody)).FontWeight(600)
				components.Text(c, "成员仍按各自的实例规则出站；添加总允许后整个网络的实例都获得该出口，添加总拒绝可统一封禁目标。").
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			})
			return
		}
		rules := append([]core.EgressRule(nil), n.Egress...)
		for _, r := range rules {
			rule := r
			a.egressRuleRow(c, rule, a.networkEgressHits(n.ID), "network:egress-delete:"+n.ID+":"+rule.ID, func() { a.removeNetworkRule(n.ID, rule.ID) })
		}
		running, pending := 0, 0
		for i := range a.state.Machines {
			m := &a.state.Machines[i]
			if m.InNetwork(n.ID) && a.engine.Running(m.ID) {
				running++
				if a.dirty[m.ID] {
					pending++
				}
			}
		}
		if pending > 0 {
			notice(c, "warning", "网络总规则有变更尚未应用",
				fmt.Sprintf("网络内有 %d 个运行中的实例需要重启才能应用新规则；请到对应实例的「网络」页点击「立即重启」。", pending), nil)
		} else if running > 0 {
			components.Text(c, fmt.Sprintf("网络内有 %d 个运行中的实例正在按当前总规则运行；后续修改总规则后需要重启成员才能生效。", running)).
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		} else {
			components.Text(c, "网络内当前没有运行中的实例；规则会在成员启动时生效。").
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		}
	})
}

func (a *app) membersOfNetwork(id string) []core.MachineSpec {
	out := make([]core.MachineSpec, 0)
	for i := range a.state.Machines {
		if a.state.Machines[i].InNetwork(id) {
			out = append(out, a.state.Machines[i])
		}
	}
	return out
}

func (a *app) networkMemberRow(c *ui.Context, m core.MachineSpec) {
	t := c.Theme()
	running := a.engine.Running(m.ID)
	row := ui.Row(c).Key("network-member-"+m.ID).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Padding(t.Space(2.5)).
		Radius(t.Radius).Background(t.Background).Border(1, t.Border)
	row.Children(func() {
		a.iconTile(c, lucide.Container(), "accent", 33)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
				components.Text(c, m.Name).FontSize(paperPx(t, paperTextBody)).FontWeight(600).SingleLine()
				a.statusBadge(c, running)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1)).Children(func() {
				if m.IPAddress != "" {
					components.Text(c, "IP "+m.IPAddress).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
						FontWeight(500).TextColor(t.Text).SingleLine()
					a.copyIPButton(c, m.IPAddress)
					components.Text(c, "·").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				}
				components.Text(c, "出口："+core.EgressSummary(a.effectiveEgress(&m))).
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
			})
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
		manage := paperButton(c, "管理", nil, components.ButtonGhost)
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

// networkEgressHits sums a network rule's hits across running members.
func (a *app) networkEgressHits(networkID string) map[string]uint64 {
	var out map[string]uint64
	for i := range a.state.Machines {
		m := &a.state.Machines[i]
		if !m.InNetwork(networkID) {
			continue
		}
		for id, n := range a.engine.EgressHits(m.ID) {
			if out == nil {
				out = map[string]uint64{}
			}
			out[id] += n
		}
	}
	return out
}
