package app

import (
	"fmt"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"
)

func (a *app) buildDialogs(c *ui.Context) {
	a.createDialog(c)
	a.ruleDialog(c)
	a.portDialog(c)
	a.mountDialog(c)
	a.networkDialog(c)
	a.buildDialog(c)
	a.deleteMachineAlert(c)
	a.deleteNetworkAlert(c)
	a.paletteDialog(c)
}

func formField(c *ui.Context, label, hint string, body func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().MinWidth(0).Gap(t.Space(1)).Children(func() {
		components.Text(c, label).FontSize(paperPx(t, paperTextMeta)).FontWeight(600)
		body()
		if hint != "" {
			components.Text(c, hint).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		}
	})
}

func dialogHeader(c *ui.Context, title, subtitle string, busy bool, close func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
			skinDisplay(components.Text(c, title).FontSize(paperPx(t, paperTextSection)).FontWeight(600), t)
			if subtitle != "" {
				components.Text(c, subtitle).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			}
		})
		closeButton := iconButton(c, lucide.X(), "关闭对话框", false)
		closeButton.Disabled(busy)
		if closeButton.Clicked() {
			close()
		}
	})
	ui.Divider(c)
}

func (a *app) createDialog(c *ui.Context) {
	busy := a.busy("create")
	t := c.Theme()
	components.Dialog(c, &a.createOpen, components.DialogOptions{
		Label:                "新建 Linux",
		DisableBackdropClose: busy,
		DisableEscapeClose:   busy,
	}, func(panel ui.Element) {
		w, _ := c.Size()
		panel.Width(min(float32(620), w-84)).Padding(t.Space(6)).Gap(t.Space(3.25))
		dialogHeader(c, "新建 Linux", "go-linux 会在这台电脑的 Vessel 进程里启动一台拥有独立内核的 Linux 机器。",
			busy, a.closeCreateDialog)

		f := &a.createForm
		formField(c, "实例名称", "同时用作内部网络里的主机名：字母或数字开头，可包含点、下划线和连字符。", func() {
			components.TextBox(c, &f.Name, components.TextBoxOptions{}).
				Label("实例名称").Placeholder("linux-01").AutoFocus()
		})

		if f.BuildID != "" {
			rec := a.buildRecordByID(f.BuildID)
			if rec != nil {
				name := rec.RecipeID
				if r := a.buildRecipeByID(rec.RecipeID); r != nil {
					name = r.Name
				}
				formField(c, "镜像来源", "由 Vesselfile 构建生成的镜像，不需要再填写 OCI 镜像引用。", func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
						components.Text(c, "构建结果："+name).FontSize(paperPx(t, paperTextBody)).FontWeight(600).Grow(1).MinWidth(0).SingleLine()
						clear := paperButton(c, "改用 OCI 镜像", nil, components.ButtonGhost).FontSize(paperPx(t, paperTextLabel))
						if clear.Clicked() {
							f.BuildID = ""
							f.ImageRef = ""
						}
					})
				})
			}
		} else {
			formField(c, "OCI 镜像引用（可选）", "留空则使用内置 go-linux 基础系统。也可填写任意带 linux/arm64 变体的 OCI 镜像引用。", func() {
				components.TextBox(c, &f.ImageRef, components.TextBoxOptions{LeadingIcon: lucide.CloudDownload()}).
					Label("OCI 镜像引用").Placeholder("例如 alpine:3.22")
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1)).Wrap().Children(func() {
					components.Text(c, "常用").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Shrink(0)
					for _, preset := range imagePresets {
						label := preset
						if label == "" {
							label = "基础系统"
						}
						b := paperButton(c, label, nil, components.ButtonGhost).FontSize(paperPx(t, paperTextLabel))
						b.Padding(t.Space(1), t.Space(2))
						if b.Clicked() {
							f.ImageRef = preset
						}
					}
				})
			})
		}

		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "内存", "", func() {
					idx := memoryIndex(f.MemoryMB)
					sel := components.Select(c, &idx)
					sel.Trigger.Label("内存").FillWidth()
					sel.Trigger.Children(func() {
						components.Text(c, fmt.Sprintf("%d MB", memoryChoices[idx])).SingleLine()
					})
					sel.Popup(func(pop ui.Element) {
						for i, v := range memoryChoices {
							it := sel.Item(i)
							it.Children(func() { components.Text(c, fmt.Sprintf("%d MB", v)).SingleLine() })
						}
					})
					if sel.Trigger.Changed() {
						f.MemoryMB = memoryChoices[idx]
					}
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "内部网络", "", func() {
					sel := components.Select(c, &f.NetworkID)
					sel.Trigger.Label("内部网络").FillWidth()
					sel.Trigger.Children(func() { components.Text(c, a.networkDisplay(f.NetworkID)).SingleLine() })
					sel.Popup(func(pop ui.Element) {
						none := sel.Item("")
						none.Children(func() { components.Text(c, "不接入网络").SingleLine() })
						for i := range a.state.Networks {
							net := a.state.Networks[i]
							it := sel.Item(net.ID)
							it.Children(func() {
								components.Text(c, fmt.Sprintf("%s · %d 个成员", net.Name, a.networkMemberCount(net.ID))).SingleLine()
							})
						}
					})
				})
			})
		})

		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "处理器加速", "自动模式在 arm64 Linux / macOS 宿主启用 BasicBlock JIT，其他宿主使用解释器。", func() {
					idx := jitIndex(f.JIT)
					sel := components.Select(c, &idx)
					sel.Trigger.Label("处理器加速").FillWidth()
					sel.Trigger.Children(func() { components.Text(c, jitLabels[idx]).SingleLine() })
					sel.Popup(func(pop ui.Element) {
						for i := range jitLabels {
							it := sel.Item(i)
							it.Children(func() { components.Text(c, jitLabels[i]).SingleLine() })
						}
					})
					if sel.Trigger.Changed() {
						f.JIT = jitChoices[idx]
					}
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "网络别名（可选）", "用逗号分隔；同网络的其他实例可用别名访问它。", func() {
					components.TextBox(c, &f.Aliases, components.TextBoxOptions{}).
						Label("网络别名").Placeholder("例如 db, postgres")
				})
			})
		})

		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "自动重启", "意外停止或健康检查失败时自动重启（有冷却与上限）。", func() {
					labels := []string{"不自动重启", "失败时重启", "总是重启"}
					values := []string{"", "on-failure", "always"}
					idx := 0
					for i, v := range values {
						if v == f.Restart {
							idx = i
						}
					}
					sel := components.Select(c, &idx)
					sel.Trigger.Label("自动重启").FillWidth()
					sel.Trigger.Children(func() { components.Text(c, labels[idx]).SingleLine() })
					sel.Popup(func(pop ui.Element) {
						for i := range labels {
							it := sel.Item(i)
							it.Children(func() { components.Text(c, labels[i]).SingleLine() })
						}
					})
					if sel.Trigger.Changed() {
						f.Restart = values[idx]
					}
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "健康检查命令（可选）", "每 30 秒在实例内执行，连续失败 3 次标记不健康。", func() {
					components.TextBox(c, &f.HealthCmd, components.TextBoxOptions{}).
						Label("健康检查命令").Placeholder("例如 wget -qO- http://127.0.0.1/ || exit 1")
				})
			})
		})

		components.Checkbox(c, &f.AutoStart, "随 Vessel 启动（开机自启时一并启动）")
		components.Checkbox(c, &f.Display, "启用桌面（framebuffer 与键鼠，1024×768）")

		if f.Err != "" {
			notice(c, "danger", "无法创建实例", f.Err, nil)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			if busy {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在启动 Linux")
				components.Text(c, "正在准备镜像并启动 Linux…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			} else {
				components.Text(c, "创建后立即启动；稍后可在实例的「网络」页修改出站规则和端口。").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
			}
			ui.Spacer(c)
			cancel := paperButton(c, "取消", nil, components.ButtonSecondary)
			cancel.Disabled(busy)
			if cancel.Clicked() {
				a.closeCreateDialog()
			}
			label := "创建并启动"
			if busy {
				label = "正在启动…"
			}
			submit := a.primaryButton(c, label, lucide.Rocket())
			submit.Disabled(busy)
			if submit.Clicked() {
				a.submitCreate()
			}
		})
	})
}

func (a *app) ruleDialog(c *ui.Context) {
	t := c.Theme()
	dialogLabel := "添加出站规则"
	title := "添加出站规则"
	description := "为 " + machineNameByID(a.state, a.ruleMachine) + " 决定一个外部主机（或网段）是否可访问。"
	if a.ruleNetwork != "" {
		dialogLabel = "添加网络总出站规则"
		title = dialogLabel
		description = "适用于该内部网络的全部实例；与实例级规则合并后拒绝规则优先。"
	}
	components.Dialog(c, &a.ruleOpen, components.DialogOptions{Label: dialogLabel}, func(panel ui.Element) {
		w, _ := c.Size()
		panel.Width(min(float32(560), w-84)).Padding(t.Space(6)).Gap(t.Space(3.25))
		dialogHeader(c, title, description, false, func() {
			a.ruleOpen = false
		})
		f := &a.ruleForm
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Width(140).Shrink(0).Children(func() {
				formField(c, "行为", "", func() {
					sel := components.Select(c, &f.Effect)
					sel.Trigger.Label("规则行为").FillWidth()
					sel.Trigger.Children(func() {
						label := "允许"
						if f.Effect == "deny" {
							label = "拒绝"
						}
						components.Text(c, label).SingleLine()
					})
					sel.Popup(func(pop ui.Element) {
						it := sel.Item("allow")
						it.Children(func() { components.Text(c, "允许").SingleLine() })
						it = sel.Item("deny")
						it.Children(func() { components.Text(c, "拒绝").SingleLine() })
					})
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "主机 / 地址", "支持 example.com、*.example.com、203.0.113.7、203.0.113.0/24 或 *。", func() {
					components.TextBox(c, &f.Host, components.TextBoxOptions{LeadingIcon: lucide.Globe()}).
						Label("主机或地址").Placeholder("example.com").AutoFocus()
				})
			})
		})
		formField(c, "端口（可选）", "用逗号分隔，例如 80,443。留空表示所有端口。", func() {
			components.TextBox(c, &f.Ports, components.TextBoxOptions{LeadingText: ":"}).
				Label("端口").Placeholder("80,443")
		})
		if f.Effect == "allow" {
			components.Checkbox(c, &f.AllowPrivate, "允许访问私网地址（loopback、RFC1918 等）")
		} else {
			components.Text(c, "拒绝规则优先于允许规则，且不需要端口才能阻止名称解析。").
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		}
		if f.Err != "" {
			notice(c, "danger", "无法添加规则", f.Err, nil)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			ui.Spacer(c)
			cancel := paperButton(c, "取消", nil, components.ButtonSecondary)
			if cancel.Clicked() {
				a.ruleOpen = false
			}
			submit := a.primaryButton(c, "保存规则", lucide.ShieldCheck())
			if submit.Clicked() {
				a.submitRule()
			}
		})
	})
}

func (a *app) portDialog(c *ui.Context) {
	t := c.Theme()
	editing := a.portEditID != ""
	title := "添加端口映射"
	errorTitle := "无法添加端口映射"
	description := "把 " + machineNameByID(a.state, a.portMachine) + " 内部的端口发布到宿主机。默认只监听 127.0.0.1。"
	if editing {
		title = "编辑端口映射"
		errorTitle = "无法保存端口映射"
		description = "修改 " + machineNameByID(a.state, a.portMachine) + " 的端口发布配置；运行中的实例会立即重新发布新端口。"
	}
	components.Dialog(c, &a.portOpen, components.DialogOptions{Label: title}, func(panel ui.Element) {
		w, _ := c.Size()
		panel.Width(min(float32(600), w-84)).Padding(t.Space(6)).Gap(t.Space(3.25))
		dialogHeader(c, title, description, false, func() {
			a.portOpen = false
			a.portEditID = ""
		})
		f := &a.portForm
		formField(c, "协议", "", func() {
			sel := components.Select(c, &f.Proto)
			sel.Trigger.Label("协议").FillWidth()
			sel.Trigger.Children(func() {
				label := "TCP"
				if f.Proto == "udp" {
					label = "UDP"
				}
				components.Text(c, label).SingleLine()
			})
			sel.Popup(func(pop ui.Element) {
				it := sel.Item("tcp")
				it.Children(func() { components.Text(c, "TCP").SingleLine() })
				it = sel.Item("udp")
				it.Children(func() { components.Text(c, "UDP").SingleLine() })
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Grow(1.35).MinWidth(0).Children(func() {
				formField(c, "宿主监听地址", "", func() {
					components.TextBox(c, &f.HostIP, components.TextBoxOptions{}).
						Label("宿主监听地址").Placeholder("127.0.0.1")
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "宿主端口", "", func() {
					components.TextBox(c, &f.HostPort, components.TextBoxOptions{}).
						Label("宿主端口").Placeholder("0 = 自动")
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "实例端口", "", func() {
					components.TextBox(c, &f.GuestPort, components.TextBoxOptions{}).
						Label("实例端口").Placeholder("8080")
				})
			})
		})
		components.Text(c, "宿主端口填 0 会自动选择一个空闲端口。实例端口对应 Linux 内部监听的端口（默认 127.0.0.1）。").
			FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		if f.Err != "" {
			notice(c, "danger", errorTitle, f.Err, nil)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			ui.Spacer(c)
			cancel := paperButton(c, "取消", nil, components.ButtonSecondary)
			if cancel.Clicked() {
				a.portOpen = false
				a.portEditID = ""
			}
			label, icon := "发布端口", lucide.Plug()
			if editing {
				label, icon = "保存修改", lucide.Save()
			}
			submit := a.primaryButton(c, label, icon)
			if submit.Clicked() {
				a.submitPort()
			}
		})
	})
}

func (a *app) networkDialog(c *ui.Context) {
	t := c.Theme()
	components.Dialog(c, &a.networkOpen, components.DialogOptions{Label: "新建网络"}, func(panel ui.Element) {
		w, _ := c.Size()
		panel.Width(min(float32(500), w-84)).Padding(t.Space(6)).Gap(t.Space(3.25))
		dialogHeader(c, "新建内部网络", "同一网络内的实例可以用实例名或别名加端口互相访问。", false, func() {
			a.networkOpen = false
		})
		f := &a.networkForm
		formField(c, "网络名称", "小写字母、数字和连字符；以字母或数字开头，最长 32 个字符。", func() {
			components.TextBox(c, &f.Name, components.TextBoxOptions{LeadingIcon: lucide.Network()}).
				Label("网络名称").Placeholder("backend").AutoFocus()
		})
		formField(c, "说明（可选）", "", func() {
			components.TextBox(c, &f.Description, components.TextBoxOptions{}).
				Label("网络说明").Placeholder("例如：数据库与应用服务器之间的私有网络")
		})
		if f.Err != "" {
			notice(c, "danger", "无法创建网络", f.Err, nil)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			ui.Spacer(c)
			cancel := paperButton(c, "取消", nil, components.ButtonSecondary)
			if cancel.Clicked() {
				a.networkOpen = false
			}
			submit := a.primaryButton(c, "创建网络", lucide.Plus())
			if submit.Clicked() {
				a.submitNetwork()
			}
		})
	})
}

func (a *app) deleteMachineAlert(c *ui.Context) {
	name := "这个实例"
	if m := a.machine(a.deleteMachineID); m != nil {
		name = m.Name
	}
	result := components.AlertDialog(c, &a.deleteMachineOpen, components.AlertDialogOptions{
		DialogOptions: components.DialogOptions{Label: "删除实例"},
		Title:         "删除 " + name + "？",
		Message:       "这会停止实例并删除它在 Vessel 中的配置。内存中的文件与进程状态将丢失，已导出的打包产物不受影响。",
		ConfirmLabel:  "确认删除",
		CancelLabel:   "取消",
		Key:           "machine:delete-confirm:" + a.deleteMachineID,
	})
	if result == components.DialogConfirmed {
		id := a.deleteMachineID
		a.deleteMachineID = ""
		a.deleteMachine(id)
	} else if result == components.DialogCancelled {
		a.deleteMachineID = ""
	}
}

func (a *app) deleteNetworkAlert(c *ui.Context) {
	name := "这个网络"
	if n := a.state.FindNetwork(a.deleteNetworkID); n != nil {
		name = n.Name
	}
	result := components.AlertDialog(c, &a.deleteNetworkOpen, components.AlertDialogOptions{
		DialogOptions: components.DialogOptions{Label: "删除网络"},
		Title:         "删除网络 " + name + "？",
		Message:       "网络记录会从工作区移除。只有没有成员的内部网络才能被删除。",
		ConfirmLabel:  "确认删除",
		CancelLabel:   "取消",
		Key:           "network:delete-confirm:" + a.deleteNetworkID,
	})
	if result == components.DialogConfirmed {
		id := a.deleteNetworkID
		a.deleteNetworkID = ""
		a.deleteNetwork(id)
	} else if result == components.DialogCancelled {
		a.deleteNetworkID = ""
	}
}
