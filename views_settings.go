package main

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"vessel/internal/core"
)

func (a *app) viewSettings(c *ui.Context) {
	t := c.Theme()
	a.scrollPage(c, func() {
		pageHeading(c, "设置", "外观、工作区位置，以及 Vessel 使用的运行时组件。", nil)

		appearance := panel(c)
		appearance.Children(func() {
			sectionHeading(c, "外观", "Onevra 的暖色主题会随系统浅色 / 深色设置切换；高对比度与文字缩放自动跟随系统。", nil)
			idx := appearanceIndex(a.state.Appearance)
			before := idx
			components.Tabs(c, &idx, components.TabsSegmented, "跟随系统", "浅色", "深色")
			if idx != before {
				a.setAppearance([]string{"system", "light", "dark"}[idx])
			}
			components.Text(c, "外观偏好会立即生效，并保存到当前工作区。").
				FontSize(t.Rem(.8)).TextColor(t.TextMuted).Wrap()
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
					Font("monospace").FontSize(t.Rem(.78)).TextColor(t.TextMuted).Grow(1).MinWidth(0).Wrap()
				reset := a.secondaryButton(c, "恢复官方地址", lucide.RotateCcw())
				reset.Disabled(strings.TrimSpace(a.state.Registry) == "")
				if reset.Clicked() {
					a.resetRegistryAddress()
				}
			})
			if a.registryErr != "" {
				notice(c, "danger", "无法保存 OCI 拉取地址", a.registryErr, nil)
			}
			components.Text(c, "支持 host[:port] 或 http(s)://host[:port][/路径前缀]；裸主机默认 HTTPS，localhost / 127.0.0.1 默认 HTTP。只重定向 Docker Hub 引用（alpine:3.22、docker.io/...），显式指定其他注册表的引用（如 ghcr.io/...）仍直连。设置立即对拉取镜像、Vesselfile 的 FROM 和启动时补拉生效。").
				FontSize(t.Rem(.78)).TextColor(t.TextMuted).Wrap()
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
				stateFile := components.Button(c, "查看状态文件", components.ButtonGhost)
				if stateFile.Clicked() {
					a.openLocalPath(a.store.Path)
				}
			})
		})

		enginePanel := panel(c)
		enginePanel.Children(func() {
			sectionHeading(c, "运行时与组件", "", nil)
			ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
				keyValueRow(c, "Vessel", core.AppName+" "+core.AppVersion, false)
				keyValueRow(c, "go-linux", "v0.1.2-preview · 2026-12-14", true)
				keyValueRow(c, "MyGo", "v0.10.0", true)
				keyValueRow(c, "Onevra", "v0.2026.19", true)
				keyValueRow(c, "Go 工具链", runtime.Version(), true)
				keyValueRow(c, "宿主平台", runtime.GOOS+"/"+runtime.GOARCH, true)
			})
			ui.Divider(c)
			components.Text(c, "客户机始终是模拟的 arm64 处理器，因此镜像必须包含 linux/arm64 变体。").
				FontSize(t.Rem(.84)).TextColor(t.TextMuted).Wrap()
		})

		gpl := panel(c)
		gpl.Children(func() {
			sectionHeading(c, "分发前请阅读", "", nil)
			notice(c, "warning", "go-linux 内嵌的 Linux 内核与 BusyBox 使用 GPL-2.0-only",
				"使用 Vessel 不分发二进制时通常没有额外义务；向他人分发构建产物前，请先满足 GPL-2.0 的源码提供等要求，并完成法务确认。", nil)
			ui.Row(c).Gap(t.Space(2)).Children(func() {
				repo := components.Button(c, "查看 go-linux 源码", components.ButtonOutline)
				if repo.Clicked() {
					a.openURL("https://github.com/goccy/go-linux")
				}
				license := components.Button(c, "查看许可证说明", components.ButtonGhost)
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
			components.Text(c, label).FontSize(t.Rem(.76)).FontWeight(600)
			components.Text(c, path).Font("monospace").FontSize(t.Rem(.74)).TextColor(t.TextMuted).Wrap()
		})
		copyButton := components.IconButton(c, lucide.Copy(), "复制"+label+"路径", components.IconButtonPlain)
		if copyButton.Clicked() {
			c.WriteClipboard(path)
			a.toast(components.ToastSuccess, "已复制路径", path)
		}
		openButton := components.IconButton(c, lucide.FolderOpen(), "打开"+label+"目录", components.IconButtonPlain)
		if openButton.Clicked() {
			a.openLocalPath(path)
		}
	})
}

func (a *app) openLocalPath(path string) {
	if err := mygo.Shell.OpenPath(path); err != nil {
		a.toast(components.ToastError, "无法打开路径", shortErr(err, 180))
	}
}

func (a *app) openURL(url string) {
	if err := mygo.Shell.OpenExternal(url); err != nil {
		a.toast(components.ToastError, "无法打开链接", shortErr(err, 180))
	}
}

func (a *app) openThirdPartyNotice() {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		a.toast(components.ToastError, "无法定位资源目录", shortErr(err, 180))
		return
	}
	a.openLocalPath(filepath.Join(dir, "THIRD-PARTY.md"))
}
