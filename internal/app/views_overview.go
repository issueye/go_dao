package app

import (
	"fmt"
	"time"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func (a *app) viewOverview(c *ui.Context) {
	t := c.Theme()
	a.scrollPage(c, func() {
		running := a.runningCount()
		pageHeading(c, "概览", "你的 Linux 运行时，本地、隔离、可打包。", func() {
			create := a.primaryButton(c, "新建 Linux", lucide.Plus())
			if create.Clicked() && !a.busy("create") {
				a.openCreateDialog()
			}
		})

		ui.Row(c).FillWidth().Gap(t.Space(3)).Children(func() {
			a.statCard(c, "运行中", fmt.Sprintf("%d", running), "个 Linux 实例正在运行",
				lucide.CirclePlay(), "success")
			a.statCard(c, "全部实例", fmt.Sprintf("%d", len(a.state.Machines)), "已保存在本地工作区",
				lucide.Container(), "accent")
			a.statCard(c, "内部网络", fmt.Sprintf("%d", len(a.state.Networks)), "按实例名称互访",
				lucide.Network(), "accent")
			a.statCard(c, "打包产物", fmt.Sprintf("%d", len(a.state.Artifacts)), "镜像 · 快照 · 运行时包",
				lucide.Package(), "accent")
		})

		if len(a.state.Machines) == 0 {
			a.overviewWelcome(c)
			a.overviewCapabilities(c)
			return
		}

		a.overviewInstances(c)
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(4)).Children(func() {
			ui.Column(c).Grow(1.35).MinWidth(0).Children(func() { a.overviewActivityPanel(c) })
			ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.overviewRuntimePanel(c) })
		})
	})
}

func (a *app) overviewWelcome(c *ui.Context) {
	t := c.Theme()
	hero := panel(c)
	hero.Padding(t.Space(7)).Gap(t.Space(5))
	hero.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(6)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(3)).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
					a.dot(c, t.Accent, 7)
					components.Text(c, "LOCAL-FIRST LINUX RUNTIME").FontSize(paperPx(t, paperTextLabel)).FontWeight(600).
						LetterSpacing(paperTrackKicker).TextColor(t.Accent)
				})
				skinDisplay(components.Text(c, "在一台桌面应用里，\n运行真正的 Linux。").FontSize(paperPx(t, paperTextDisplay)).
					FontWeight(600).LetterSpacing(paperTrackBig).LineHeight(1.2).Wrap(), t)
				components.Text(c, "Vessel 用 go-linux 在本地进程中启动内嵌的真实 Linux 内核。"+
					"无需 root、Docker 或虚拟机，就能创建实例、连接终端、管理网络并打包带走。").
					FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).Wrap()
				ui.Row(c).Gap(t.Space(2)).Wrap().Children(func() {
					create := a.primaryButton(c, "创建第一台 Linux", lucide.Plus())
					if create.Clicked() {
						a.openCreateDialog()
					}
					networks := a.secondaryButton(c, "探索网络管理", lucide.Network())
					if networks.Clicked() {
						a.openPage(pageNetworks)
					}
				})
			})
			ui.Column(c).Width(270).Shrink(0).Children(func() { a.runtimeSpec(c) })
		})
	})
}

func (a *app) runtimeSpec(c *ui.Context) ui.Element {
	t := c.Theme()
	card := ui.Column(c).FillWidth().Gap(t.Space(2.5)).Padding(t.Space(4)).Radius(t.Radius*1.5).
		Background(t.Background).Border(1, t.Border)
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2.25)).Children(func() {
			a.iconTile(c, lucide.Cpu(), "accent", 34)
			ui.Column(c).Gap(0).Children(func() {
				components.Text(c, "go-linux").FontSize(paperPx(t, paperTextRow)).FontWeight(600)
				components.Text(c, "Linux in a Go process").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
			})
		})
		ui.Divider(c)
		runtimeFact(c, "内核", "真实 Linux 内核")
		runtimeFact(c, "处理器", "模拟 arm64 · 无需 KVM")
		runtimeFact(c, "边界", "进程内 · 默认拒绝")
		ui.Divider(c)
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
			a.dot(c, t.Success, 6)
			components.Text(c, "开箱即用 · 单文件可携带").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).SingleLine()
		})
	})
	return card
}

func runtimeFact(c *ui.Context, label, value string) ui.Element {
	t := c.Theme()
	return ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
		components.Text(c, label).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Width(56).Shrink(0)
		components.Text(c, value).FontSize(paperPx(t, paperTextBody)).FontWeight(500).Grow(1).MinWidth(0).SingleLine()
	})
}

func (a *app) overviewCapabilities(c *ui.Context) {
	t := c.Theme()
	items := []struct {
		step, title, description string
		icon                     *ui.SVG
	}{
		{"01", "创建并连接 Linux", "从内置基础系统即开即用，或拉取带 linux/arm64 变体的 OCI 镜像。启动后，在集成终端中执行命令。", lucide.SquareTerminal()},
		{"02", "设计你的网络", "用内部网络按实例名称互访；用出站规则决定谁能访问外部主机和端口；把服务端口发布到本机。", lucide.Network()},
		{"03", "打包并带走", "导出可重新读取的 .img 镜像、内存 .snap 快照，或包含配置与镜像的 .vesselpack 运行时包。", lucide.Package()},
	}
	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(t.Space(3)).Children(func() {
		for _, it := range items {
			card := ui.Column(c).Grow(1).MinWidth(0).Padding(t.Space(4)).Gap(t.Space(2)).
				Radius(t.Radius*1.5).Background(t.Surface).Border(1, t.Border)
			card.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					components.Text(c, it.step).FontSize(paperPx(t, paperTextLabel)).FontWeight(600).
						LetterSpacing(paperTrackKicker).TextColor(t.Accent)
					ui.Spacer(c)
					components.Icon(c, it.icon).Size(18, 18).TextColor(t.TextMuted)
				})
				components.Text(c, it.title).FontSize(paperPx(t, paperTextRow)).FontWeight(600)
				components.Text(c, it.description).FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).Wrap()
			})
		}
	})
}

func (a *app) overviewInstances(c *ui.Context) {
	t := c.Theme()
	running := a.runningCount()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "实例", fmt.Sprintf("%d 个实例 · %d 个正在运行", len(a.state.Machines), running), func() {
			viewAll := paperButton(c, "查看全部", nil, components.ButtonGhost).Label("查看全部实例")
			if viewAll.Clicked() {
				a.openPage(pageMachines)
			}
		})

		shown := 0
		for i := range a.state.Machines {
			if shown >= 4 {
				break
			}
			a.overviewInstanceRow(c, a.state.Machines[i])
			shown++
		}
		if len(a.state.Machines) > shown {
			components.Text(c, fmt.Sprintf("还有 %d 个实例，在「实例」页查看全部。", len(a.state.Machines)-shown)).
				FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted)
		}
	})
}

func (a *app) overviewInstanceRow(c *ui.Context, m core.MachineSpec) {
	t := c.Theme()
	st := a.engine.Status(m.ID)
	running := st.Running
	tone := "neutral"
	if running {
		tone = "success"
	}
	row := ui.Row(c).Key("overview-machine-"+m.ID).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Padding(t.Space(3.25)).
		Radius(t.Radius*1.4).Background(t.Background).Border(1, t.Border)
	row.Children(func() {
		a.iconTile(c, lucide.Container(), tone, 38)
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
				machineMeta(c, lucide.MemoryStick(), fmt.Sprintf("%d MB 内存", m.MemoryMB))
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
			})
			if running {
				usageStrip(c, st.Usage)
			}
		})
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(t.Space(1.25)).Children(func() {
			if a.machineBusy(m.ID) {
				components.Spinner(c, components.SpinnerRing).Size(18, 18).Label("正在操作实例")
			} else if running {
				b := a.buttonWithIcon(c, "连接", lucide.SquareTerminal(), components.ButtonSecondary)
				if b.Clicked() {
					a.openMachine(m.ID, machineTabTerminal)
				}
				stop := a.buttonWithIconKeyed(c, "machine:stop:overview:"+m.ID, "停用", lucide.Square(), components.ButtonOutline)
				if stop.Clicked() {
					a.stopMachine(m.ID)
				}
			} else {
				b := a.buttonWithIcon(c, "启动", lucide.Play(), components.ButtonPrimary)
				if b.Clicked() {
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

func (a *app) overviewIPBadge(c *ui.Context, ip string) ui.Element {
	t := c.Theme()
	return ui.Row(c).AlignItems(ui.Center).Gap(t.Space(.5)).Padding(t.Space(.25), t.Space(.5), t.Space(.25), t.Space(1.25)).
		Radius(t.Radius).Background(t.Surface).Border(1, t.Border).Children(func() {
		components.Text(c, "IP").FontSize(paperPx(t, paperTextLabel)).FontWeight(600).LetterSpacing(paperTrackLabel).TextColor(t.TextMuted)
		components.Text(c, ip).Font(paperMono).FontSize(paperPx(t, paperTextMeta)).FontWeight(500).TextColor(t.Text)
		a.copyIPButton(c, ip)
	})
}

func (a *app) overviewActivityPanel(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "最近动态", "工作区里最近发生的事。", func() {
			b := paperButton(c, "全部动态", nil, components.ButtonGhost)
			if b.Clicked() {
				a.openPage(pageActivity)
			}
		})
		if len(a.state.Activity) == 0 {
			components.Text(c, "还没有动态。创建实例或修改网络后，记录会出现在这里。").
				FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).Wrap()
			return
		}
		n := min(5, len(a.state.Activity))
		for i := 0; i < n; i++ {
			a.activityRow(c, a.state.Activity[i], true)
		}
	})
}

func (a *app) overviewRuntimePanel(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "运行时引擎", "go-linux 在 Vessel 进程内启动真实 Linux 内核。", nil)
		runtimeFact(c, "内核", "真实 Linux 内核")
		runtimeFact(c, "处理器", "模拟 arm64")
		runtimeFact(c, "镜像", "linux/arm64 · OCI")
		ui.Divider(c)
		ui.Column(c).Gap(t.Space(1.5)).Children(func() {
			bullet(c, "不依赖 Docker、WSL、KVM 或 root 权限。")
			bullet(c, "每台实例拥有独立内核、进程和文件系统。")
			if a.runningCount() > 0 {
				best := a.fastestBoot()
				components.Text(c, "最近启动 "+best).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			}
		})
	})
}

func (a *app) fastestBoot() string {
	var best time.Duration
	for i := range a.state.Machines {
		st := a.engine.Status(a.state.Machines[i].ID)
		if !st.Running || st.BootDuration <= 0 {
			continue
		}
		if best == 0 || st.BootDuration < best {
			best = st.BootDuration
		}
	}
	if best == 0 {
		return "—"
	}
	return formatx.Boot(best)
}
