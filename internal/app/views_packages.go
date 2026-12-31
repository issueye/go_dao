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

func (a *app) viewPackages(c *ui.Context) {
	a.scrollPage(c, func() {
		pageHeading(c, "打包", "把 Linux 运行时收进一个可携带的文件：镜像、Vesselfile 构建、内存快照和运行时包。", nil)
		components.Tabs(c, &a.packageTab, components.TabsUnderline, "镜像", "内存快照", "运行时包", "构建", "声明式规格")
		switch a.packageTab {
		case 0:
			a.packagesImagesTab(c)
		case 1:
			a.packagesSnapshotsTab(c)
		case 2:
			a.packagesRuntimeTab(c)
		case 4:
			a.specView(c)
		case 3:
			a.packagesBuildsTab(c)
		default:
			a.packageTab = 0
			a.packagesImagesTab(c)
		}
		a.packagesArtifacts(c)
	})
}

func (a *app) packagesImagesTab(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "拉取 OCI 镜像",
			"输入镜像引用，Vessel 会从注册表下载 linux/arm64 变体，并在本地转换成可启动的镜像。", nil)
		busy := a.busy("images-pull")
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			input := components.TextBox(c, &a.pullRef, components.TextBoxOptions{LeadingIcon: lucide.CloudDownload()}).
				Label("OCI 镜像引用").Placeholder("例如 alpine:3.22")
			input.Grow(1).MinWidth(0).Disabled(busy)
			pull := a.primaryButton(c, "拉取镜像", lucide.Download())
			pull.Disabled(busy || strings.TrimSpace(a.pullRef) == "")
			clicked := pull.Clicked()
			submitted := input.Submitted()
			if (clicked || submitted) && !busy && strings.TrimSpace(a.pullRef) != "" {
				a.pullImage()
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
			components.Text(c, "当前 oci.Pull 地址："+registryAddressLabel(a.engine.Registry())).
				Font(paperMono).FontSize(paperPx(t, paperTextLabel)).FontWeight(500).TextColor(t.TextMuted).Grow(1).MinWidth(0).Wrap()
			change := paperButton(c, "修改拉取地址", nil, components.ButtonGhost)
			if change.Clicked() {
				a.openPage(pageSettings)
			}
		})
		if a.busy("images-pull") {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在拉取镜像")
				components.Text(c, "正在下载、校验并转换镜像，请稍候…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			})
			components.Progress(c, -1).Label("正在拉取 OCI 镜像")
		}
		if a.imagesErr != "" {
			notice(c, "danger", "镜像操作失败", a.imagesErr, nil)
		}
		components.Text(c, "只接受带 linux/arm64 变体的 OCI 镜像；常见示例：alpine:3.22、redis:7-alpine、nginx:1.29-alpine。").
			FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
	})

	imp := panel(c)
	imp.Children(func() {
		sectionHeading(c, "导入本地镜像",
			"从本机文件导入：docker save / podman save 的 tar、OCI 布局目录，或 Vessel 导出的 .img。只接受 linux/arm64 变体；引用留空时按文件名生成 <名称>:imported。", nil)
		busy := a.busy("images-import")
		pathInput := components.TextBox(c, &a.importPath, components.TextBoxOptions{LeadingIcon: lucide.FileArchive()}).
			Label("本地镜像路径").Placeholder("例如 D:\\images\\alpine.tar 或 /home/me/alpine.img")
		pathInput.FillWidth().Disabled(busy)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			refInput := components.TextBox(c, &a.importRef, components.TextBoxOptions{LeadingIcon: lucide.Tag()}).
				Label("导入为引用（可选）").Placeholder("例如 my-alpine:3.22")
			refInput.Grow(1).MinWidth(0).Disabled(busy)
			impBtn := a.primaryButtonKeyed(c, "image:import-overwrite:"+a.importPath+":"+a.importRef, "导入镜像", lucide.Import())
			impBtn.Disabled(busy || strings.TrimSpace(a.importPath) == "")
			if impBtn.Clicked() && !busy {
				a.importImage()
			}
		})
		if busy {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在导入镜像")
				components.Text(c, "正在校验并转换镜像，请稍候…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			})
		}
	})

	cache := panel(c)
	cache.Children(func() {
		var totalSize int64
		for _, img := range a.images {
			totalSize += img.Size
		}
		sectionHeading(c, fmt.Sprintf("本地镜像缓存 · %d · %s", len(a.images), formatx.Bytes(totalSize)),
			"已转换的镜像可以启动多个实例；导出为 .img 后可由 go-linux 的 oci.Read 直接读取。清理会移除未被实例或构建配方引用的镜像。", func() {
				prune := a.secondaryButtonKeyed(c, "images:prune", "清理未使用", lucide.Eraser())
				prune.Disabled(a.busy("images-prune") || len(a.images) == 0)
				if prune.Clicked() {
					a.pruneImages()
				}
				reload := iconButton(c, lucide.RefreshCw(), "刷新镜像缓存", false)
				reload.Disabled(a.busy("images-load") || a.busy("images-pull"))
				if reload.Clicked() {
					a.reloadImages()
				}
			})
		if len(a.images) == 0 {
			if a.busy("images-load") {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
					components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在读取镜像缓存")
					components.Text(c, "正在读取本地镜像缓存…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
				})
			} else {
				empty := ui.Column(c).FillWidth().Gap(t.Space(1.5)).Padding(t.Space(4)).
					Radius(t.Radius).Background(t.Background).Border(1, t.Border)
				empty.Children(func() {
					components.Text(c, "还没有本地镜像").FontSize(paperPx(t, paperTextBody)).FontWeight(600)
					components.Text(c, "拉取 alpine:3.22 试试，或者直接使用内置基础系统创建 Linux。").
						FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
					fill := paperButton(c, "填入 alpine:3.22", nil, components.ButtonGhost)
					if fill.Clicked() {
						a.pullRef = "alpine:3.22"
						a.refresh()
					}
				})
			}
			return
		}
		images := append([]core.ImageInfo(nil), a.images...)
		for _, info := range images {
			a.imageCacheRow(c, info)
		}
	})
}

func (a *app) imageCacheRow(c *ui.Context, info core.ImageInfo) {
	t := c.Theme()
	row := ui.Row(c).Key("cached-image-"+info.ID).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Padding(t.Space(2.5), t.Space(3)).
		Radius(t.Radius).Background(t.Background).Border(1, t.Border)
	row.Children(func() {
		a.iconTile(c, lucide.Images(), "accent", 36)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			components.Text(c, info.DisplayName()).Font(paperMono).FontSize(paperPx(t, paperTextBody)).FontWeight(600).SingleLine()
			usedBy := a.imageUsedBy(info)
			usage := "未被引用"
			if len(usedBy) > 0 {
				usage = "被 " + strings.Join(usedBy, "、") + " 使用"
			}
			components.Text(c, fmt.Sprintf("ID %s · %s · %s · %s", shortenHash(info.ID, 12),
				formatx.Bytes(info.Size), formatx.Timestamp(info.Converted), usage)).
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
			if len(info.References) > 1 {
				components.Text(c, strings.Join(info.References, "  ")).Font(paperMono).
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).SingleLine()
			}
		})
		exporting := a.busy("image-export:" + info.ID)
		if exporting {
			components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在导出镜像")
		} else {
			exp := a.secondaryButton(c, "导出 .img", lucide.HardDriveDownload())
			exp.Disabled(a.anyBusy("image-export:") || a.busy("images-load"))
			if exp.Clicked() {
				a.exportCachedImage(info.ID, info.DisplayName(), "")
			}
		}
		tag := iconButton(c, lucide.Tag(), "打标签", false)
		if tag.Clicked() {
			if a.tagFor == info.ID {
				a.tagFor = ""
			} else {
				a.tagFor = info.ID
				a.tagDraft = ""
			}
			a.refresh()
		}
		del := iconButtonKeyed(c, "image:remove:"+info.ID, lucide.Trash(), "从缓存移除镜像", false)
		del.Disabled(a.anyBusy("image-export:") || a.busy("images-load"))
		if del.Clicked() {
			a.removeImage(info)
		}
	})
	if a.tagFor == info.ID {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Padding(t.Space(1), 0, 0, 0).Children(func() {
			input := components.TextBox(c, &a.tagDraft, components.TextBoxOptions{LeadingIcon: lucide.Tag()}).
				Label("新引用").Placeholder("例如 my-alpine:latest")
			input.Grow(1).MinWidth(0).AutoFocus()
			apply := a.primaryButton(c, "添加标签", lucide.Check())
			apply.Disabled(strings.TrimSpace(a.tagDraft) == "")
			if apply.Clicked() || input.Submitted() {
				a.tagImage(info)
			}
		})
	}
}

func shortenHash(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func (a *app) runningMachineSpecs() []core.MachineSpec {
	out := make([]core.MachineSpec, 0)
	for i := range a.state.Machines {
		m := a.state.Machines[i]
		if a.engine.Running(m.ID) {
			out = append(out, m)
		}
	}
	return out
}

func machineIn(list []core.MachineSpec, id string) bool {
	for i := range list {
		if list[i].ID == id {
			return true
		}
	}
	return false
}

func (a *app) packagesSnapshotsTab(c *ui.Context) {
	t := c.Theme()
	running := a.runningMachineSpecs()
	if len(running) == 0 {
		emptyState(c, lucide.Camera(), "没有可快照的实例",
			"内存快照只支持运行中的 Linux 实例。先启动一台实例，再回来保存完整的内存与进程状态。",
			func() {
				b := a.primaryButton(c, "查看实例", lucide.Container())
				if b.Clicked() {
					a.openPage(pageMachines)
				}
			})
		a.snapshotRestorePanel(c)
		return
	}
	current := a.snapMachine
	if !machineIn(running, current) {
		current = running[0].ID
	}
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "创建内存快照", "快照保存运行中实例的完整内存、进程与文件状态。", nil)
		ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			bullet(c, "文件为 .snap，写入工作区的 artifacts 目录。")
			bullet(c, "包含客户机内存；只能用相同构建版本的 go-linux 读取。")
			bullet(c, "外部镜像、挂载和网络连接不会保存进快照。")
		})
		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, "选择运行中的实例").FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
				sel := components.Select(c, &current)
				sel.Trigger.Label("快照实例").FillWidth()
				sel.Trigger.Children(func() {
					components.Text(c, machineNameByID(a.state, current)).SingleLine()
				})
				sel.Popup(func(pop ui.Element) {
					for i := range running {
						m := running[i]
						it := sel.Item(m.ID)
						it.Children(func() {
							components.Text(c, m.Name+"  ·  "+m.ImageText()).SingleLine()
						})
					}
				})
				if sel.Trigger.Changed() {
					a.snapMachine = current
				}
			})
			create := a.primaryButton(c, "创建内存快照", lucide.Camera())
			create.Disabled(a.busy("snap:"+current) || a.machineBusy(current))
			if create.Clicked() {
				a.snapMachine = current
				a.snapshotMachine(current)
			}
		})
		if a.busy("snap:" + current) {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在创建内存快照")
				components.Text(c, "正在暂停任务并保存内存页…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			})
		}
	})
	a.snapshotRestorePanel(c)
}

func (a *app) snapshotRestorePanel(c *ui.Context) {
	t := c.Theme()
	var snaps []core.Artifact
	for _, art := range a.state.Artifacts {
		if art.Kind == core.KindSnapshot {
			snaps = append(snaps, art)
		}
	}
	if len(snaps) == 0 {
		return
	}
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "恢复快照", "恢复会继续快照时的内存与后台进程；网络连接与终端会话重置。恢复到源实例会先停止它当前运行。", nil)
		for i := len(snaps) - 1; i >= 0; i-- {
			art := snaps[i]
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					components.Text(c, art.Name).FontSize(paperPx(t, paperTextLabel)).FontWeight(600).SingleLine()
					components.Text(c, art.Source+" · "+formatx.Bytes(art.Size)+" · "+art.CreatedAt.Format("2006-01-02 15:04")).
						FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).SingleLine()
				})
				busy := a.busy("restore:" + art.ID)
				back := a.secondaryButtonKeyed(c, "snapshot:restore-source:"+art.ID, "恢复到源实例", lucide.RotateCcw())
				back.Disabled(busy)
				if back.Clicked() {
					a.restoreSnapshotArtifact(art, false)
				}
				asNew := paperButtonKeyed(c, "snapshot:restore-new:"+art.ID, "恢复为新实例", lucide.Copy(), components.ButtonGhost)
				asNew.Disabled(busy)
				if asNew.Clicked() {
					a.restoreSnapshotArtifact(art, true)
				}
			})
		}
	})
}

func machineNameByID(st core.State, id string) string {
	if m := st.FindMachine(id); m != nil {
		return m.Name
	}
	return "选择实例"
}

func (a *app) packagesRuntimeTab(c *ui.Context) {
	t := c.Theme()
	specs := append([]core.MachineSpec(nil), a.state.Machines...)

	if len(specs) == 0 {
		emptyState(c, lucide.FileArchive(), "还没有可打包的实例",
			"运行时包会保存一个实例的配置与镜像。先创建 Linux 实例，再把它封装成 .vesselpack。",
			func() {
				b := a.primaryButton(c, "新建 Linux", lucide.Plus())
				if b.Clicked() {
					a.openCreateDialog()
				}
			})
	} else {
		current := a.packMachine
		if !machineIn(specs, current) {
			current = specs[0].ID
		}
		p := panel(c)
		p.Children(func() {
			sectionHeading(c, "运行时包 .vesselpack",
				"把一个实例的配置与镜像封装成一个 ZIP 归档，便于复制、归档或在另一台 Vessel 上导入。", nil)
			ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
				bullet(c, "manifest.json 保存内存、网络、出站规则与端口映射。")
				bullet(c, "使用 OCI 镜像的实例会附带转换后的 image.img；基础系统不附带镜像。")
				bullet(c, "导入时会校验格式与镜像，并自动化解实例名称冲突。")
			})
			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(t.Space(3)).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
					components.Text(c, "选择要打包的实例").FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
					sel := components.Select(c, &current)
					sel.Trigger.Label("运行时包实例").FillWidth()
					sel.Trigger.Children(func() {
						components.Text(c, machineNameByID(a.state, current)+"  ·  "+machineImageByID(a.state, current)).SingleLine()
					})
					sel.Popup(func(pop ui.Element) {
						for i := range specs {
							m := specs[i]
							it := sel.Item(m.ID)
							it.Children(func() {
								components.Text(c, m.Name+"  ·  "+m.ImageText()).SingleLine()
							})
						}
					})
					if sel.Trigger.Changed() {
						a.packMachine = current
					}
				})
				makePack := a.primaryButton(c, "生成 .vesselpack", lucide.FileArchive())
				makePack.Disabled(a.busy("pack:"+current) || a.machineBusy(current))
				if makePack.Clicked() {
					a.packMachine = current
					a.createRuntimePack(current)
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
				desc := components.TextBox(c, &a.packDescription, components.TextBoxOptions{}).
					Label("包说明（可选）").Placeholder("分享说明，写入 manifest 与 README")
				desc.Grow(1).MinWidth(0)
				components.Checkbox(c, &a.packStripEnv, "剥离环境变量值（分享时保护密钥）")
			})
			if a.busy("pack:" + current) {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
					components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在生成运行时包")
					components.Text(c, "正在写入清单与镜像…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
				})
			}
		})
	}

	importPanel := panel(c)
	importPanel.Children(func() {
		sectionHeading(c, "导入运行时包", "从 .vesselpack 恢复一个实例的配置；如果归档包含镜像，会同时解出 image.img。", nil)
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2.5)).Wrap().Children(func() {
			imp := a.secondaryButton(c, "选择 .vesselpack…", lucide.Upload())
			imp.Disabled(a.busy("pack-import"))
			if imp.Clicked() {
				a.importRuntimePack()
			}
			components.Badge(c, "vessel.runtime/v1", components.BadgeOptions{Tone: components.BadgeNeutral})
			if a.busy("pack-import") {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在导入运行时包")
				components.Text(c, "正在校验并导入…").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
			}
		})
		components.Text(c, "导入后会创建一条新的实例记录，不会自动启动；请在实例详情中检查配置并启动它。").
			FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		if a.pendingPack != nil {
			man := a.pendingPack
			summary := fmt.Sprintf("实例 %s · %s · %d MB", man.Machine.Name, man.Machine.ImageText(), man.Machine.MemoryMB)
			if man.Description != "" {
				summary += " · " + man.Description
			}
			if man.ImageIncluded {
				summary += fmt.Sprintf(" · 镜像 %s", formatx.Bytes(man.ImageBytes))
				if man.ImageSHA256 != "" {
					summary += "（含校验和）"
				}
			}
			if man.EnvStripped {
				summary += " · 环境变量值已剥离"
			} else if n := len(man.Machine.Env); n > 0 {
				summary += fmt.Sprintf(" · 环境变量 %d 项（值随包导入）", n)
			}
			// Surface every field that changes the host's exposure or runs
			// on its own, so confirming the import is an informed choice.
			for _, port := range man.Machine.Ports {
				summary += fmt.Sprintf(" · 端口 %s:%d→%d/%s", port.HostIP, port.HostPort, port.GuestPort, port.Proto)
			}
			for _, rule := range man.Machine.Egress {
				summary += fmt.Sprintf(" · 出站 %s %s", rule.Effect, rule.Host)
				if rule.AllowPrivate {
					summary += "（含内网）"
				}
			}
			if man.Machine.AutoStart {
				summary += " · 开机自启"
			}
			if man.Machine.RestartPolicy != "" && man.Machine.RestartPolicy != "never" {
				summary += " · 重启策略 " + man.Machine.RestartPolicy
			}
			if hc := man.Machine.HealthCheck; hc != nil && hc.Command != "" {
				summary += " · 健康检查 " + hc.Command
			}
			tone := "info"
			if len(man.Machine.Ports) > 0 || len(man.Machine.Egress) > 0 || man.Machine.AutoStart {
				tone = "warning"
			}
			notice(c, tone, "运行时包预览", summary, nil)
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				confirm := a.primaryButtonKeyed(c, "pack:confirm-import:"+a.pendingPackPath, "确认导入", lucide.Upload())
				if confirm.Clicked() {
					a.confirmImportRuntimePack()
				}
				cancel := paperButton(c, "取消", nil, components.ButtonGhost)
				if cancel.Clicked() {
					a.pendingPack = nil
					a.pendingPackPath = ""
					a.refresh()
				}
			})
		}
	})
}

func machineImageByID(st core.State, id string) string {
	if m := st.FindMachine(id); m != nil {
		return m.ImageText()
	}
	return ""
}

func (a *app) packagesArtifacts(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, fmt.Sprintf("打包产物 · %d", len(a.state.Artifacts)),
			"文件保存在本机的工作区 artifacts 目录；可在这里在文件管理器中显示。", func() {
				open := paperButton(c, "打开产物目录", nil, components.ButtonGhost)
				if open.Clicked() {
					a.openLocalPath(a.engine.Options().ArtifactsDir)
				}
			})
		if len(a.state.Artifacts) == 0 {
			components.Text(c, "还没有打包产物。导出镜像、创建快照或生成运行时包后，会出现在这里。").
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			return
		}
		arts := append([]core.Artifact(nil), a.state.Artifacts...)
		limit := len(arts)
		if limit > 24 {
			limit = 24
		}
		for i := 0; i < limit; i++ {
			a.artifactRow(c, arts[i], false)
		}
		if len(arts) > limit {
			components.Text(c, fmt.Sprintf("还有 %d 个更早的产物保存在 artifacts 目录中。", len(arts)-limit)).
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
		}
	})
}

func (a *app) artifactRow(c *ui.Context, art core.Artifact, compact bool) {
	t := c.Theme()
	row := ui.Row(c).Key("artifact-" + art.ID).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5))
	if compact {
		row.Padding(t.Space(1), 0)
	} else {
		row.Padding(t.Space(2.5), t.Space(3)).Radius(t.Radius).
			Background(t.Background).Border(1, t.Border)
	}
	row.Children(func() {
		a.iconTile(c, artifactIcon(art.Kind), artifactTone(art.Kind), 36)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			components.Text(c, art.Name).Font(paperMono).FontSize(paperPx(t, paperTextBody)).FontWeight(600).
				SingleLine().Ellipsis("…")
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
				components.Badge(c, artifactKindLabel(art.Kind), components.BadgeOptions{Tone: artifactBadgeTone(art.Kind)})
				meta := fmt.Sprintf("%s · %s", formatx.Bytes(art.Size), formatx.Timestamp(art.CreatedAt))
				if art.Source != "" {
					meta += " · " + art.Source
				}
				if art.Note != "" {
					meta += " · " + art.Note
				}
				components.Text(c, meta).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).
					Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			})
		})
		reveal := iconButton(c, lucide.FolderOpen(), "在文件夹中显示", false)
		if reveal.Clicked() {
			a.revealArtifact(art)
		}
	})
}

func artifactBadgeTone(string) components.BadgeTone {
	// Kind is written on the badge itself; colour is reserved for states.
	return components.BadgeNeutral
}
