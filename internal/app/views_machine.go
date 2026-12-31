package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"
	"vessel/internal/uikit/sidebar"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func (a *app) viewMachine(c *ui.Context) {
	m := a.machine(a.machineID)
	if m == nil {
		a.viewMachines(c)
		return
	}
	t := c.Theme()
	st := a.engine.Status(m.ID)
	running := st.Running
	busy := a.machineBusy(m.ID)
	header := sidebar.HeaderHeight(c)

	root := ui.Column(c).Fill().Padding(header+2, t.Space(7), 0, t.Space(7)).Gap(t.Space(2.5))
	root.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
			back := iconButton(c, lucide.ArrowLeft(), "返回实例列表", false)
			if back.Clicked() {
				a.openPage(pageMachines)
			}
			components.Text(c, "实例").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			components.Text(c, "/").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			components.Text(c, m.Name).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
			a.iconTile(c, lucide.Container(), "accent", 48)
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
					skinDisplay(components.Text(c, m.Name).FontSize(paperPx(t, paperTextPage)).FontWeight(600).SingleLine(), t)
					a.statusBadge(c, running)
				})
				components.Text(c, fmt.Sprintf("%s · %s · 创建于 %s", m.ImageText(),
					a.networkDisplay(m.NetworkID), formatx.Timestamp(m.CreatedAt))).
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).SingleLine()
			})

			if busy {
				components.Spinner(c, components.SpinnerRing).Size(20, 20).Label("正在操作实例")
			}
			if running {
				connect := a.primaryButton(c, "连接终端", lucide.SquareTerminal())
				connect.Disabled(busy)
				if connect.Clicked() {
					a.openMachine(m.ID, machineTabTerminal)
				}
				stop := a.secondaryButtonKeyed(c, "machine:stop:detail:"+m.ID, "停止", lucide.Square())
				stop.Disabled(busy)
				if stop.Clicked() {
					a.stopMachine(m.ID)
				}
				restart := iconButtonKeyed(c, "machine:restart:detail:"+m.ID, lucide.RotateCw(), "重启实例", false)
				restart.Disabled(busy)
				if restart.Clicked() {
					a.restartMachine(m.ID)
				}
			} else {
				start := a.primaryButton(c, "启动实例", lucide.Play())
				start.Disabled(busy)
				if start.Clicked() {
					a.startMachine(m.ID)
				}
			}
			del := iconButtonKeyed(c, "machine:delete-request:detail:"+m.ID, lucide.Trash(), "删除实例", false)
			del.Disabled(busy)
			if del.Clicked() {
				a.requestDeleteMachine(m.ID)
			}
		})

		components.Tabs(c, &a.machineTab, components.TabsUnderline, "概览", "连接终端", "桌面", "网络", "文件夹", "环境变量", "打包", "文件")
		if a.machineTab == machineTabTerminal {
			a.tryAutoConnectTerminal(m.ID)
		}
		switch a.machineTab {
		case machineTabOverview:
			a.machineScrollTab(c, func() { a.machineOverviewTab(c, m, st) })
		case machineTabTerminal:
			a.machineTerminalTab(c, m, st)
		case machineTabDesktop:
			a.machineDesktopTab(c, m, st)
		case machineTabNetwork:
			a.machineScrollTab(c, func() { a.machineNetworkTab(c, m, st) })
		case machineTabFolders:
			a.machineScrollTab(c, func() { a.machineMountsTab(c, m, st) })
		case machineTabEnv:
			a.machineScrollTab(c, func() { a.machineEnvTab(c, m, st) })
		case machineTabPackages:
			a.machineScrollTab(c, func() { a.machinePackagingTab(c, m, st) })
		case machineTabFiles:
			a.machineScrollTab(c, func() { a.machineFilesTab(c, m, st) })
		default:
			a.machineTab = machineTabOverview
			a.machineScrollTab(c, func() { a.machineOverviewTab(c, m, st) })
		}
	})
}

func (a *app) machineScrollTab(c *ui.Context, build func()) {
	t := c.Theme()
	components.ScrollView(c, components.ScrollViewOptions{}).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(t.Space(2), 0, t.Space(6), 0).Gap(t.Space(4)).Children(build)
	})
}

func (a *app) machineOverviewTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(4)).Children(func() {
		ui.Column(c).Grow(1.3).MinWidth(0).Gap(t.Space(4)).Children(func() {
			a.machineStatusPanel(c, m, st)
			a.machineStartupPanel(c, st)
			a.machineNetworkSummary(c, m, st)
			a.machineConfigPanel(c, m)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(4)).Children(func() {
			a.machineProbePanel(c, m, st)
			a.machineQuickActions(c, m, st)
		})
	})
}

// machineStartupPanel shows the program an OCI image asked Vessel to run at
// startup. It is absent for plain base instances and images without
// ENTRYPOINT/CMD. The live terminal streams the same output while attached.
func (a *app) machineStartupPanel(c *ui.Context, st core.RuntimeStatus) {
	s := st.Startup
	if s == nil {
		return
	}
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "启动命令 · ENTRYPOINT / CMD", "实例启动时按镜像配置自动运行；输出同时保存在终端可回放的历史中。", nil)
		ui.Column(c).FillWidth().Gap(t.Space(2.25)).Children(func() {
			keyValueRow(c, "命令", startupCommandText(s.Command), true)
			status := "正在运行"
			if !s.Running {
				status = fmt.Sprintf("已结束 · 退出码 %d", s.ExitCode)
			}
			keyValueRow(c, "状态", status, false)
			outputText := startupOutputText(s.Output)
			preview := startupOutputPreview(s.Output)
			if preview == "" {
				if s.Running {
					preview = "（命令正在运行，暂无输出）"
				} else {
					preview = "（无输出）"
				}
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Text(c, "输出").FontSize(paperPx(t, paperTextLabel)).FontWeight(600).TextColor(t.TextMuted)
				ui.Spacer(c)
				copyOutput := paperButton(c, "复制输出", nil, components.ButtonGhost).FontSize(paperPx(t, paperTextLabel))
				copyOutput.Disabled(outputText == "")
				if copyOutput.Clicked() {
					c.WriteClipboard(outputText)
					a.toast(components.ToastSuccess, "已复制启动输出", "")
				}
			})
			out := ui.Column(c).FillWidth().Padding(t.Space(2.5)).Radius(t.Radius).
				Background(t.Background).Border(1, t.Border)
			out.Children(func() {
				components.Text(c, preview).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).TextColor(t.Text).Selectable().Wrap()
			})
		})
	})
}

var startupEscapePattern = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07]*(?:\x07|\x1b\\)`)

func startupCommandText(argv []string) string {
	parts := make([]string, len(argv))
	for i, arg := range argv {
		if arg == "" || strings.ContainsAny(arg, " \t\r\n\"'\\") {
			parts[i] = strconv.Quote(arg)
		} else {
			parts[i] = arg
		}
	}
	return strings.Join(parts, " ")
}

func startupOutputPreview(output string) string {
	text := startupOutputText(output)
	runes := []rune(text)
	const limit = 3000
	if len(runes) > limit {
		text = "…（较早输出已省略）…\n" + string(runes[len(runes)-limit:])
	}
	return text
}

func startupOutputText(output string) string {
	text := startupEscapePattern.ReplaceAllString(output, "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.TrimSpace(text)
}

func (a *app) machineStatusPanel(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "运行状态", "", nil)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
			if st.Running {
				a.iconTile(c, lucide.CirclePlay(), "success", 44)
				ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(.8)).Children(func() {
					components.Text(c, "已运行 "+formatx.Uptime(time.Since(st.BootedAt))).FontSize(paperPx(t, paperTextSection)).FontWeight(600)
					components.Text(c, fmt.Sprintf("启动耗时 %s · 启动于 %s", formatx.Boot(st.BootDuration), formatx.Timestamp(st.BootedAt))).
						FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
				})
			} else {
				a.iconTile(c, lucide.CircleStop(), "neutral", 44)
				ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(.8)).Children(func() {
					components.Text(c, "实例已停止").FontSize(paperPx(t, paperTextSection)).FontWeight(600)
					components.Text(c, "配置仍然保留；启动后会创建新的内核、进程和内存文件系统。").
						FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
				})
			}
		})
		ui.Divider(c)
		ui.Row(c).FillWidth().Wrap().Gap(t.Space(4)).Children(func() {
			machineMeta(c, lucide.Cpu(), "aarch64 客户机")
			machineMeta(c, lucide.MemoryStick(), fmt.Sprintf("%d MB 内存", m.MemoryMB))
			machineMeta(c, lucide.Container(), "独立内核")
		})
		if m.HealthCheck != nil || m.RestartPolicy != "" {
			health := "健康检查未配置"
			if m.HealthCheck != nil {
				health = "健康检查: " + m.HealthCheck.Command
				if hs := a.health[m.ID]; hs != nil && st.Running {
					if hs.healthy {
						health += "（健康）"
					} else {
						health += "（不健康）"
					}
				}
			}
			restart := map[string]string{"": "不自动重启", "never": "不自动重启", "on-failure": "失败时自动重启", "always": "总是自动重启"}[m.RestartPolicy]
			components.Text(c, health+" · "+restart).FontSize(paperPx(t, paperTextMeta)).
				TextColor(t.TextMuted).Wrap()
		}
		if st.Running {
			usageStrip(c, st.Usage)
		}
	})
}

func (a *app) machineConfigPanel(c *ui.Context, m *core.MachineSpec) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "实例配置", "", nil)
		ui.Column(c).FillWidth().Gap(t.Space(2.25)).Children(func() {
			keyValueRow(c, "实例名称", m.Name, false)
			keyValueRow(c, "根文件系统", m.ImageText(), false)
			keyValueRow(c, "内存", fmt.Sprintf("%d MB", m.MemoryMB), false)
			keyValueRow(c, "内部网络", a.networkDisplay(m.NetworkID), false)
			a.keyValueIPRow(c, "IP 地址", m.IPAddress)
			keyValueRow(c, "文件夹映射", fmt.Sprintf("%d 个", len(m.Mounts)), false)
			aliases := "—"
			if len(m.Aliases) > 0 {
				aliases = strings.Join(m.Aliases, ", ")
			}
			keyValueRow(c, "网络别名", aliases, false)
			keyValueRow(c, "环境变量", fmt.Sprintf("%d 个", len(m.Env)), false)
			keyValueRow(c, "处理器加速", formatx.JITLabel(m.JIT), false)
			keyValueRow(c, "桌面", displaySummary(m), false)
			keyValueRow(c, "创建时间", formatx.Timestamp(m.CreatedAt), false)
		})
	})
}

func (a *app) machineNetworkSummary(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "网络与端口", "", func() {
			b := paperButton(c, "管理", nil, components.ButtonGhost)
			if b.Clicked() {
				a.machineTab = machineTabNetwork
			}
		})
		keyValueRow(c, "内部网络", fmt.Sprintf("%s · 主机名 %s", a.networkDisplay(m.NetworkID), m.Name), false)
		a.keyValueIPRow(c, "IP 地址", m.IPAddress)
		keyValueRow(c, "出站规则", core.EgressSummary(a.effectiveEgress(m)), false)
		keyValueRow(c, "端口映射", fmt.Sprintf("%d 个", len(m.Ports)), false)
		for i, ps := range m.Ports {
			if i >= 4 {
				components.Text(c, fmt.Sprintf("还有 %d 个映射，在「网络」页查看。", len(m.Ports)-4)).
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				break
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Badge(c, strings.ToUpper(ps.Proto), components.BadgeOptions{Tone: components.BadgeNeutral})
				components.Text(c, portMappingText(st, ps)).Font(paperMono).FontSize(paperPx(t, paperTextMeta)).
					TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine()
			})
		}
		if a.dirty[m.ID] && st.Running {
			notice(c, "warning", "网络策略已修改，重启实例后生效。", "", nil)
		}
	})
}

func (a *app) machineProbePanel(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "Linux 用户空间", "", nil)
		if !st.Running {
			components.Text(c, "启动实例后，Vessel 会自动读取发行版、内核与架构。").
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			return
		}
		if msg := a.probeErrs[m.ID]; msg != "" {
			notice(c, "warning", "暂时无法读取系统信息", msg, nil)
			return
		}
		if p, ok := a.probes[m.ID]; ok {
			ui.Column(c).FillWidth().Gap(t.Space(2.25)).Children(func() {
				keyValueRow(c, "系统", p.OS, false)
				keyValueRow(c, "内核", p.Kernel, true)
				keyValueRow(c, "架构", p.Arch, true)
				keyValueRow(c, "主机名", p.Hostname, true)
			})
			return
		}
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在读取系统信息")
			components.Text(c, "正在读取系统信息…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
		})
	})
}

func (a *app) machineQuickActions(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "快捷操作", "", nil)
		ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
			if st.Running {
				b := a.secondaryButton(c, "连接终端", lucide.SquareTerminal()).FillWidth()
				if b.Clicked() {
					a.openMachine(m.ID, machineTabTerminal)
				}
			}
			mountLabel := "文件夹映射"
			if len(m.Mounts) > 0 {
				mountLabel = fmt.Sprintf("文件夹映射 · %d", len(m.Mounts))
			}
			mounts := a.secondaryButton(c, mountLabel, lucide.FolderOpen()).FillWidth()
			if mounts.Clicked() {
				a.machineTab = machineTabFolders
			}
			snap := a.secondaryButton(c, "创建内存快照", lucide.Camera()).FillWidth()
			snap.Disabled(!st.Running || a.busy("snap:"+m.ID) || a.machineBusy(m.ID))
			if snap.Clicked() {
				a.snapshotMachine(m.ID)
			}
			clone := a.secondaryButton(c, "克隆实例", lucide.Copy()).FillWidth()
			clone.Disabled(a.busy("clone:" + m.ID))
			if clone.Clicked() {
				a.cloneMachine(m.ID)
			}
			pack := a.secondaryButton(c, "生成运行时包", lucide.FileArchive()).FillWidth()
			pack.Disabled(a.busy("pack:"+m.ID) || a.machineBusy(m.ID))
			if pack.Clicked() {
				a.createRuntimePack(m.ID)
			}
			if m.ImageRef != "" {
				export := a.secondaryButton(c, "导出镜像 .img", lucide.HardDriveDownload()).FillWidth()
				export.Disabled(a.anyBusy("image-export:") || a.machineBusy(m.ID))
				if export.Clicked() {
					a.exportImageByRef(m.ImageRef, m.ID)
				}
			}
			if !st.Running {
				components.Text(c, "内存快照仅支持运行中的实例。").
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
			}
			if a.anyBusy("snap:"+m.ID) || a.anyBusy("pack:"+m.ID) || a.anyBusy("image-export:") {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
					components.Spinner(c, components.SpinnerRing).Size(14, 14).Label("正在打包")
					components.Text(c, "正在写入产物…").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				})
			}
		})
	})
}

func (a *app) machineNetworkTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	if a.dirty[m.ID] && st.Running {
		notice(c, "warning", "有尚未应用的网络更改",
			"出站规则与网络成员关系的修改需要重启实例才会生效。", func() {
				restart := a.secondaryButtonKeyed(c, "machine:restart:network:"+m.ID, "立即重启", lucide.RotateCw())
				restart.Disabled(a.machineBusy(m.ID))
				if restart.Clicked() {
					a.restartMachine(m.ID)
				}
			})
	}

	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "内部网络", "同一网络中的每个实例分配一个固定 IP，可用实例名、别名或 IP 加端口互访。成员关系修改后重启生效。", nil)
		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(t.Space(4)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, "网络").FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
				old := m.NetworkID
				sel := components.Select(c, &m.NetworkID)
				sel.Trigger.Label("内部网络").FillWidth()
				sel.Trigger.Children(func() { components.Text(c, a.networkDisplay(m.NetworkID)).SingleLine() })
				sel.Popup(func(pop ui.Element) {
					none := sel.Item("")
					none.Children(func() { components.Text(c, "不接入网络").SingleLine() })
					for i := range a.state.Networks {
						net := a.state.Networks[i]
						it := sel.Item(net.ID)
						it.Children(func() {
							components.Text(c, fmt.Sprintf("%s  ·  %d 个成员", net.Name, a.networkMemberCount(net.ID))).SingleLine()
						})
					}
				})
				if sel.Trigger.Changed() {
					a.setMachineNetwork(m.ID, old)
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, "网络主机名").FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
				components.Text(c, m.Name).Font(paperMono).FontSize(paperPx(t, paperTextBody)).FontWeight(500)
				components.Text(c, "其他成员可用它访问此实例").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, "网络 IP 地址").FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(.75)).Children(func() {
					components.Text(c, assignedIPText(m.IPAddress)).Font(paperMono).FontSize(paperPx(t, paperTextBody)).FontWeight(500)
					if m.IPAddress != "" {
						a.copyIPButton(c, m.IPAddress)
					}
				})
				components.Text(c, "同网络成员可通过此 IP 访问").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
			})
		})
		ui.Divider(c)
		components.Text(c, "附加网络（可同时加入多个，重启生效）").FontSize(paperPx(t, paperTextMeta)).FontWeight(600).TextColor(t.TextMuted)
		for i := range a.state.Networks {
			net := a.state.Networks[i]
			if net.ID == m.NetworkID {
				continue
			}
			attached := m.InNetwork(net.ID)
			label := net.Name
			if ip := m.IPInNetwork(net.ID); attached && ip != "" {
				label += " · " + ip
			}
			components.Checkbox(c, &attached, label)
			if attached != m.InNetwork(net.ID) {
				a.toggleExtraNetwork(m.ID, net.ID, attached)
			}
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(2)).Children(func() {
			components.Text(c, "网络别名").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Width(keyColumnWidth).Shrink(0)
			aliasText := "—"
			if len(m.Aliases) > 0 {
				aliasText = strings.Join(m.Aliases, ", ")
			}
			components.Text(c, aliasText).FontSize(paperPx(t, paperTextBody)).Grow(1).Wrap()
		})
	})

	a.machineEgressPanel(c, m, st)
	a.machinePortsPanel(c, m, st)
}

func (a *app) machineEgressPanel(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "出站防火墙",
			"默认拒绝。所属网络的总规则与本实例规则合并生效：任一拒绝规则优先，其余命中任一允许规则即放行。", func() {
				add := a.secondaryButton(c, "添加规则", lucide.Plus())
				if add.Clicked() {
					a.openRuleDialog(m.ID)
				}
			})
		network := a.state.FindNetwork(m.NetworkID)
		if network != nil && len(network.Egress) > 0 {
			components.Text(c, fmt.Sprintf("网络总规则 · %s", network.Name)).
				FontSize(paperPx(t, paperTextMeta)).FontWeight(600).TextColor(t.TextMuted)
			for _, r := range network.Egress {
				a.egressRuleRow(c, r, a.engine.EgressHits(m.ID), "", nil)
			}
			ui.Divider(c)
			components.Text(c, fmt.Sprintf("实例规则 · %d", len(m.Egress))).
				FontSize(paperPx(t, paperTextMeta)).FontWeight(600).TextColor(t.TextMuted)
			if len(m.Egress) == 0 {
				components.Text(c, "本实例没有额外规则；网络总规则继续生效，修改网络总规则需前往「网络」页。").
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
				return
			}
		}
		if len(m.Egress) == 0 {
			empty := ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(4)).
				Radius(t.Radius).Background(t.Background).Border(1, t.Border)
			empty.Children(func() {
				components.Text(c, "没有出站规则").FontSize(paperPx(t, paperTextBody)).FontWeight(600)
				components.Text(c, "实例只能访问同一内部网络中的成员；所有外部目的地址都会被拒绝。").
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			})
			return
		}
		rules := append([]core.EgressRule(nil), m.Egress...)
		for _, r := range rules {
			rule := r
			a.egressRuleRow(c, rule, a.engine.EgressHits(m.ID), "machine:egress-delete:"+m.ID+":"+rule.ID, func() { a.removeRule(m.ID, rule.ID) })
		}
	})
}

func (a *app) egressRuleRow(c *ui.Context, r core.EgressRule, hits map[string]uint64, deleteKey string, onDelete func()) {
	t := c.Theme()
	tone := components.BadgeSuccess
	label := "允许"
	if r.Effect == "deny" {
		tone = components.BadgeDanger
		label = "拒绝"
	}
	row := ui.Row(c).Key("egress-"+r.ID).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Padding(t.Space(2.5), t.Space(3)).
		Radius(t.Radius).Background(t.Background).Border(1, t.Border)
	row.Children(func() {
		components.Badge(c, label, components.BadgeOptions{Tone: tone})
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			components.Text(c, r.Host).Font(paperMono).FontSize(paperPx(t, paperTextBody)).FontWeight(600).SingleLine()
			detail := "端口 " + core.FormatPorts(r.Ports)
			if hits != nil {
				detail += " · 命中 " + itoa(int(hits[r.ID])) + " 次"
			}
			if r.AllowPrivate && r.Effect == "allow" {
				detail += " · 允许私网地址"
			}
			components.Text(c, detail).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
		})
		if onDelete != nil {
			del := iconButtonKeyed(c, deleteKey, lucide.Trash(), "删除此规则", false)
			if del.Clicked() {
				onDelete()
			}
		}
	})
}

func (a *app) machinePortsPanel(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "端口映射", "把实例中的 TCP/UDP 端口发布到宿主机；默认只监听 127.0.0.1。", func() {
			add := a.secondaryButton(c, "添加端口", lucide.Plus())
			if add.Clicked() {
				a.openPortDialog(m.ID)
			}
		})
		if len(m.Ports) == 0 {
			empty := ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(4)).
				Radius(t.Radius).Background(t.Background).Border(1, t.Border)
			empty.Children(func() {
				components.Text(c, "还没有端口映射").FontSize(paperPx(t, paperTextBody)).FontWeight(600)
				components.Text(c, "添加后，宿主机 127.0.0.1 上的端口会转发到实例内部；实例停止时监听会关闭。").
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			})
			return
		}
		ports := append([]core.PortSpec(nil), m.Ports...)
		for _, ps := range ports {
			row := ui.Row(c).Key("port-"+ps.ID).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Padding(t.Space(2.5), t.Space(3)).
				Radius(t.Radius).Background(t.Background).Border(1, t.Border)
			row.Children(func() {
				components.Badge(c, strings.ToUpper(ps.Proto), components.BadgeOptions{Tone: components.BadgeNeutral})
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					components.Text(c, portMappingText(st, ps)).Font(paperMono).FontSize(paperPx(t, paperTextMeta)).
						FontWeight(500).SingleLine()
					hint := "启动实例后生效"
					if _, ok := publishedPort(st, ps.ID); ok {
						hint = "正在发布到宿主机"
					}
					components.Text(c, hint).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				})
				edit := iconButton(c, lucide.Pencil(), "编辑端口映射", false)
				if edit.Clicked() {
					a.openEditPortDialog(m.ID, ps.ID)
				}
				del := iconButtonKeyed(c, "machine:port-delete:"+m.ID+":"+ps.ID, lucide.Trash(), "删除端口映射", false)
				if del.Clicked() {
					a.removePort(m.ID, ps.ID)
				}
			})
		}
	})
}

func (a *app) machinePackagingTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()

	snapPanel := panel(c)
	snapPanel.Children(func() {
		sectionHeading(c, "内存快照", "保存运行中实例的完整内存、进程与文件状态。", nil)
		components.Text(c, "快照是一个 .snap 文件，只能在相同构建版本的 go-linux 上读取；它包含完整的客户机内存。").
			FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			snap := a.secondaryButton(c, "创建 .snap 快照", lucide.Camera())
			snap.Disabled(!st.Running || a.busy("snap:"+m.ID) || a.machineBusy(m.ID))
			if snap.Clicked() {
				a.snapshotMachine(m.ID)
			}
			if a.busy("snap:" + m.ID) {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在创建快照")
				components.Text(c, "正在创建快照…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			}
			if !st.Running {
				components.Text(c, "快照只支持运行中的实例").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			}
		})
	})

	packPanel := panel(c)
	packPanel.Children(func() {
		sectionHeading(c, "运行时包 .vesselpack", "把一个实例的配置与镜像封装成一个可导入的文件。", nil)
		ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			bullet(c, "manifest.json 保存实例配置、出站规则和端口映射。")
			bullet(c, "使用 OCI 镜像的实例会附带转换后的 image.img；基础系统不附带镜像。")
			bullet(c, "在另一台装有 Vessel 的机器上，于「打包 → 运行时包」中导入。")
		})
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			pack := a.secondaryButton(c, "生成 .vesselpack", lucide.FileArchive())
			pack.Disabled(a.busy("pack:"+m.ID) || a.machineBusy(m.ID))
			if pack.Clicked() {
				a.createRuntimePack(m.ID)
			}
			if a.busy("pack:" + m.ID) {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在生成运行时包")
				components.Text(c, "正在生成运行时包…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			}
		})
	})

	if m.ImageRef != "" {
		imgPanel := panel(c)
		imgPanel.Children(func() {
			sectionHeading(c, "转换镜像", "导出本地缓存中的 OCI 转换镜像，供 go-linux 的 oci.Read 直接读取。", nil)
			components.Text(c, "导出是写出一份 .img 产物；实例启动会优先使用本地镜像缓存，缓存缺失时才联网拉取。").
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				exp := a.secondaryButton(c, "导出 "+m.ImageRef+" → .img", lucide.HardDriveDownload())
				exp.Disabled(a.anyBusy("image-export:") || a.machineBusy(m.ID))
				if exp.Clicked() {
					a.exportImageByRef(m.ImageRef, m.ID)
				}
				if a.anyBusy("image-export:") {
					components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在导出镜像")
					components.Text(c, "正在导出镜像…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
				}
			})
		})
	}

	artPanel := panel(c)
	artPanel.Children(func() {
		sectionHeading(c, "本实例的产物", "打包生成的文件保存在工作区的 artifacts 目录中。", nil)
		n := 0
		for i := range a.state.Artifacts {
			if a.state.Artifacts[i].MachineID != m.ID {
				continue
			}
			if n >= 6 {
				components.Text(c, "更多产物请前往「打包」页查看。").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
				break
			}
			a.artifactRow(c, a.state.Artifacts[i], true)
			n++
		}
		if n == 0 {
			components.Text(c, "这个实例还没有打包产物。创建快照或运行时包后会出现在这里。").
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
		}
	})
}

func publishedPort(st core.RuntimeStatus, portID string) (core.PublishedPortInfo, bool) {
	for _, p := range st.Published {
		if p.PortID == portID {
			return p, true
		}
	}
	return core.PublishedPortInfo{}, false
}

func portMappingText(st core.RuntimeStatus, ps core.PortSpec) string {
	if info, ok := publishedPort(st, ps.ID); ok {
		return fmt.Sprintf("%s → 127.0.0.1:%d/%s", info.HostAddr, ps.GuestPort, ps.Proto)
	}
	hostIP := ps.HostIP
	if hostIP == "" {
		hostIP = "127.0.0.1"
	}
	host := "自动"
	if ps.HostPort > 0 {
		host = strconv.Itoa(ps.HostPort)
	}
	return fmt.Sprintf("%s:%s → %d/%s", hostIP, host, ps.GuestPort, ps.Proto)
}

func assignedIPText(ip string) string {
	if strings.TrimSpace(ip) == "" {
		return "—"
	}
	return ip
}
