package app

import (
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func (a *app) viewSettings(c *ui.Context) {
	t := c.Theme()
	a.scrollPage(c, func() {
		pageHeading(c, "设置", "外观、MCP 服务、工作区位置，以及 Vessel 使用的运行时组件。", nil)

		appearance := panel(c)
		appearance.Children(func() {
			sectionHeading(c, "外观", "当前皮肤："+skinByID(a.currentSkinID()).name()+"。内置 Bowel 的十七套皮肤，覆盖纸墨、报刊、荧光屏、霓虹等；每套皮肤决定整个界面的配色、字体、圆角与质感。", func() {
				lib := a.secondaryButton(c, "浏览皮肤", lucide.SwatchBook())
				if lib.Clicked() {
					a.openPage(pageAppearance)
				}
			})
			idx := appearanceIndex(a.state.Appearance)
			before := idx
			components.Tabs(c, &idx, components.TabsSegmented, "跟随系统", "浅色", "深色")
			if idx != before {
				a.setAppearance([]string{"system", "light", "dark"}[idx])
			}
			note := "浅色与深色偏好对同时提供两套纸面的皮肤生效；固定深色的皮肤（如霓虹、暮色、极光）始终按自己的深色纸面绘制。外观偏好会立即生效，并保存到当前工作区。"
			switch skinByID(a.currentSkinID()).fixed() {
			case "dark":
				note = "当前皮肤「" + skinByID(a.currentSkinID()).name() + "」是固定深色，始终按深色纸面绘制；这里的偏好会被记住，切回纸墨等双外观皮肤后生效。"
			case "light":
				note = "当前皮肤「" + skinByID(a.currentSkinID()).name() + "」是固定浅色，始终按浅色纸面绘制；这里的偏好会被记住，切回双外观皮肤后生效。"
			}
			components.Text(c, note).
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
		})

		autostart := panel(c)
		autostart.Children(func() {
			sectionHeading(c, "开机自启",
				"登录系统后自动启动 Vessel；标记为「随应用启动」的实例会一并启动。Windows 写注册表 Run 项，macOS 写 LaunchAgent，Linux 写 autostart 桌面文件。", nil)
			enabled := a.state.AutoStart
			components.Checkbox(c, &enabled, "登录时自动启动 Vessel")
			if enabled != a.state.AutoStart {
				a.setAutostart(enabled)
			}
		})

		registry := panel(c)
		registry.Children(func() {
			sectionHeading(c, "OCI 镜像拉取地址",
				"修改 oci.Pull 拉取 Docker Hub 镜像（如 alpine:3.22）时访问的注册表或镜像加速地址；留空使用官方 registry-1.docker.io。", nil)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				input := components.TextBox(c, &a.registryDraft, components.TextBoxOptions{LeadingIcon: lucide.CloudDownload()}).
					Label("OCI 拉取地址").Placeholder("留空使用官方；例如 https://mirror.example.com 或 http://127.0.0.1:5000")
				input.Grow(1).MinWidth(0)
				if input.Submitted() {
					a.saveRegistryAddress()
				}
				save := a.primaryButton(c, "保存拉取地址", lucide.Save())
				if save.Clicked() {
					a.saveRegistryAddress()
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
				components.Text(c, "当前生效："+registryAddressLabel(a.engine.Registry())).
					Font(paperMono).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Grow(1).MinWidth(0).Wrap()
				reset := a.secondaryButtonKeyed(c, "settings:registry-reset", "恢复官方地址", lucide.RotateCcw())
				reset.Disabled(strings.TrimSpace(a.state.Registry) == "")
				if reset.Clicked() {
					a.resetRegistryAddress()
				}
			})
			if a.registryErr != "" {
				notice(c, "danger", "无法保存 OCI 拉取地址", a.registryErr, nil)
			}
			components.Text(c, "支持 host[:port] 或 http(s)://host[:port][/路径前缀]；裸主机默认 HTTPS，localhost / 127.0.0.1 默认 HTTP。只重定向 Docker Hub 引用（alpine:3.22、docker.io/...），显式指定其他注册表的引用（如 ghcr.io/...）仍直连。设置立即对拉取镜像、Vesselfile 的 FROM 和缓存缺失时的启动补拉生效。").
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		})

		mcpStatus := a.mcpStatus()
		mcpEndpoint := a.mcpConfiguredEndpoint()
		if mcpStatus.Running && mcpStatus.Endpoint != "" {
			mcpEndpoint = mcpStatus.Endpoint
		}
		mcp := panel(c)
		mcp.Children(func() {
			sectionHeading(c, "MCP 服务",
				"内置 Model Context Protocol 服务，让支持 Streamable HTTP 的本地 AI 客户端直接管理当前工作区的实例、网络、镜像与产物。", nil)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Wrap().Children(func() {
				components.Switch(c, &a.mcpEnabledDraft, "启用本地 MCP 服务")
				if mcpStatus.Running {
					components.Badge(c, "运行中", components.BadgeOptions{Tone: components.BadgeSuccess, Icon: lucide.Server()})
				} else if a.state.MCP.Enabled {
					components.Badge(c, "未运行", components.BadgeOptions{Tone: components.BadgeDanger})
				} else {
					components.Badge(c, "已停用", components.BadgeOptions{Tone: components.BadgeNeutral})
				}
				ui.Spacer(c)
				portInput := components.TextBox(c, &a.mcpPortDraft, components.TextBoxOptions{LeadingIcon: lucide.Server()}).
					Label("MCP 端口").Placeholder("默认 47821")
				portInput.Width(178)
				if portInput.Submitted() {
					a.saveMCPSettings()
				}
				save := a.primaryButton(c, "保存 MCP 设置", lucide.Save())
				if save.Clicked() {
					a.saveMCPSettings()
				}
				reset := a.secondaryButtonKeyed(c, "settings:mcp-port-draft-reset", "恢复默认端口", lucide.RotateCcw())
				if reset.Clicked() {
					a.mcpPortDraft = itoa(core.DefaultMCPPort)
					a.mcpSaveErr = ""
					a.refresh()
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
				components.Text(c, "Streamable HTTP 端点："+mcpEndpoint).
					Font(paperMono).FontSize(paperPx(t, paperTextMeta)).FontWeight(500).TextColor(t.TextMuted).Grow(1).MinWidth(0).Wrap()
				copyEndpoint := a.secondaryButton(c, "复制 MCP 地址", lucide.Copy())
				if copyEndpoint.Clicked() {
					c.WriteClipboard(mcpEndpoint)
					a.toast(components.ToastSuccess, "已复制 MCP 地址", mcpEndpoint)
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).Wrap().Children(func() {
				components.Switch(c, &a.mcpAuthDraft, "要求访问令牌（Bearer）")
				components.Switch(c, &a.mcpReadOnlyDraft, "只读模式")
				if a.state.MCP.ReadOnly {
					components.Badge(c, "只读", components.BadgeOptions{Tone: components.BadgeWarning, Icon: lucide.Lock()})
				}
			})
			if a.state.MCP.Token != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
					components.Text(c, "访问令牌："+maskedToken(a.state.MCP.Token)).
						Font(paperMono).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Grow(1).MinWidth(0).Wrap()
					copyToken := a.secondaryButton(c, "复制令牌", lucide.Copy())
					if copyToken.Clicked() {
						c.WriteClipboard(a.state.MCP.Token)
						a.toast(components.ToastSuccess, "已复制 MCP 令牌", "在客户端配置 Authorization: Bearer <令牌>。")
					}
					regen := a.secondaryButtonKeyed(c, "settings:mcp-token-regenerate", "更换令牌", lucide.RefreshCw())
					if regen.Clicked() {
						a.regenerateMCPToken()
					}
				})
			}
			if a.mcpSaveErr != "" {
				notice(c, "danger", "无法保存 MCP 设置", a.mcpSaveErr, nil)
			}
			if mcpStatus.Error != "" && mcpStatus.Error != a.mcpSaveErr {
				notice(c, "warning", "MCP 服务当前不可用", mcpStatus.Error, nil)
			}
			if mcpStatus.Running {
				components.Text(c, "服务运行中 · 仅监听本机回环 127.0.0.1。开启访问令牌后客户端必须携带 Authorization: Bearer 令牌；只读模式只暴露查询类工具。请勿把端口转发给不可信来源。").
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
			} else if !a.state.MCP.Enabled {
				components.Text(c, "服务已停用。修改开关或端口后点击「保存 MCP 设置」立即生效，并持久化到工作区。").
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
			} else if mcpStatus.Error == "" {
				components.Text(c, "服务尚未启动。点击「保存 MCP 设置」重试启动。").
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
			}
			components.Text(c, "在 MCP 客户端中填写上面的端点即可连接；服务只在 Vessel 运行时可用，关闭窗口隐藏到托盘时会继续提供服务。修改端口后需让客户端同步更新地址。详细工具说明见仓库 docs/mcp.md；模型也可读取资源 vessel://guide。").
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		})

		paths := panel(c)
		paths.Children(func() {
			sectionHeading(c, "工作区", "配置、镜像缓存和打包产物都保存在这台电脑的本地目录。", nil)
			a.settingsPathRow(c, "工作区", filepath.Dir(a.store.Path))
			a.settingsPathRow(c, "镜像缓存", a.engine.Options().ImagesDir)
			a.settingsPathRow(c, "打包产物", a.engine.Options().ArtifactsDir)
			ui.Row(c).Gap(t.Space(2)).Children(func() {
				open := a.secondaryButton(c, "打开产物目录", lucide.FolderOpen())
				if open.Clicked() {
					a.openLocalPath(a.engine.Options().ArtifactsDir)
				}
				stateFile := paperButton(c, "查看状态文件", nil, components.ButtonGhost)
				if stateFile.Clicked() {
					a.openLocalPath(a.store.Path)
				}
			})
		})

		diag := panel(c)
		diag.Children(func() {
			sectionHeading(c, "日志与诊断", "运行日志保存在工作区的 logs 目录并自动轮转；崩溃时会在同一目录生成报告。诊断包只包含日志、崩溃报告与数量摘要，不包含状态文件、环境变量或客户机数据，家目录路径会被脱敏。", nil)
			if a.logPath != "" {
				a.settingsPathRow(c, "运行日志", a.logPath)
			}
			if crash := core.LatestCrashReport(a.workspaceDir); crash != "" {
				a.settingsPathRow(c, "最近崩溃报告", crash)
			}
			ui.Row(c).Gap(t.Space(2)).Children(func() {
				openLogs := a.secondaryButton(c, "打开日志目录", lucide.FolderOpen())
				if openLogs.Clicked() {
					a.openLocalPath(core.LogDir(a.workspaceDir))
				}
				export := paperButton(c, "导出诊断包", lucide.Package(), components.ButtonGhost)
				if export.Clicked() {
					a.exportDiagnostics()
				}
			})
		})

		enginePanel := panel(c)
		enginePanel.Children(func() {
			sectionHeading(c, "运行时与组件", "", nil)
			ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
				keyValueRow(c, "Vessel", core.AppName+" "+core.AppVersion, false)
				keyValueRow(c, "go-linux", "v0.1.2-preview · 2026-12-14", true)
				keyValueRow(c, "MyGo", "v0.11.1", true)
				keyValueRow(c, "Onevra", "v0.2026.19", true)
				keyValueRow(c, "Go 工具链", runtime.Version(), true)
				keyValueRow(c, "宿主平台", runtime.GOOS+"/"+runtime.GOARCH, true)
			})
			sectionHeading(c, "版本与更新",
				"当前版本 v"+core.AppVersion+"。启动时检查 GitHub 上的最新正式版并提示，只通知、不自动下载或执行。", nil)
			enabled := !a.state.DisableUpdateCheck
			components.Checkbox(c, &enabled, "启动时检查更新")
			if enabled == a.state.DisableUpdateCheck {
				a.state.DisableUpdateCheck = !enabled
				a.saveState()
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
				check := a.secondaryButton(c, "立即检查", lucide.RefreshCw())
				check.Disabled(a.updateChecking)
				if check.Clicked() {
					a.checkForUpdate(true)
				}
				if a.updateLatest != "" && core.UpdateAvailable(core.AppVersion, a.updateLatest) {
					components.Badge(c, "新版本 v"+a.updateLatest, components.BadgeOptions{Tone: components.BadgeSuccess})
					open := a.primaryButton(c, "打开下载页面", lucide.ExternalLink())
					if open.Clicked() && a.updateURL != "" {
						a.openURL(a.updateURL)
					}
				} else if a.updateLatest != "" {
					components.Text(c, "已是最新版本（v"+a.updateLatest+"）").
						FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				}
			})
			if a.updateErr != "" {
				notice(c, "danger", "检查更新失败", a.updateErr, nil)
			}

			ui.Divider(c)
			components.Text(c, "客户机始终是模拟的 arm64 处理器，因此镜像必须包含 linux/arm64 变体。").
				FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
		})

		gpl := panel(c)
		gpl.Children(func() {
			sectionHeading(c, "分发前请阅读", "", nil)
			notice(c, "warning", "go-linux 内嵌的 Linux 内核与 BusyBox 使用 GPL-2.0-only",
				"使用 Vessel 不分发二进制时通常没有额外义务；向他人分发构建产物前，请先满足 GPL-2.0 的源码提供等要求，并完成法务确认。", nil)
			ui.Row(c).Gap(t.Space(2)).Children(func() {
				repo := paperButton(c, "查看 go-linux 源码", nil, components.ButtonOutline)
				if repo.Clicked() {
					a.openURL("https://github.com/goccy/go-linux")
				}
				license := paperButton(c, "查看许可证说明", nil, components.ButtonGhost)
				if license.Clicked() {
					a.openThirdPartyNotice()
				}
			})
		})
	})
}

func appearanceIndex(value string) int {
	switch value {
	case "light":
		return 1
	case "dark":
		return 2
	default:
		return 0
	}
}

func (a *app) settingsPathRow(c *ui.Context, label, path string) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Padding(t.Space(2.25), t.Space(3)).
		Radius(t.Radius).Background(t.Background).Border(1, t.Border).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			components.Text(c, label).FontSize(paperPx(t, paperTextLabel)).FontWeight(600)
			components.Text(c, path).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		})
		copyButton := iconButton(c, lucide.Copy(), "复制"+label+"路径", false)
		if copyButton.Clicked() {
			c.WriteClipboard(path)
			a.toast(components.ToastSuccess, "已复制路径", path)
		}
		openButton := iconButton(c, lucide.FolderOpen(), "打开"+label+"目录", false)
		if openButton.Clicked() {
			a.openLocalPath(path)
		}
	})
}

func (a *app) openLocalPath(path string) {
	if err := mygo.Shell.OpenPath(path); err != nil {
		a.toast(components.ToastError, "无法打开路径", formatx.ShortErr(err, 180))
	}
}

func (a *app) openURL(url string) {
	if err := mygo.Shell.OpenExternal(url); err != nil {
		a.toast(components.ToastError, "无法打开链接", formatx.ShortErr(err, 180))
	}
}

func (a *app) openThirdPartyNotice() {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		a.toast(components.ToastError, "无法定位资源目录", formatx.ShortErr(err, 180))
		return
	}
	a.openLocalPath(filepath.Join(dir, "THIRD-PARTY.md"))
}

// exportDiagnostics writes a redacted diagnostic bundle into the artifacts
// directory and reveals it, so it can be attached to a bug report.
func (a *app) exportDiagnostics() {
	name := "diagnostics-" + time.Now().Format("20060102-150405") + ".zip"
	out := filepath.Join(a.engine.Options().ArtifactsDir, name)
	summary := core.DiagnosticSummary{
		Machines:  len(a.state.Machines),
		Networks:  len(a.state.Networks),
		Artifacts: len(a.state.Artifacts),
		Running:   a.runningCount(),
	}
	if err := core.ExportDiagnosticBundle(a.workspaceDir, out, summary); err != nil {
		a.toast(components.ToastError, "导出诊断包失败", formatx.ShortErr(err, 180))
		return
	}
	a.toast(components.ToastSuccess, "诊断包已导出", out)
	a.openLocalPath(a.engine.Options().ArtifactsDir)
}
