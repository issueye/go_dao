package main

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"
	"github.com/oneo-me/onevra/source/theme"
)

func (a *app) sidebarView(c *ui.Context) {
	t := c.Theme()
	header := sidebar.HeaderHeight(c)
	ui.Column(c).FillWidth().FillHeight().Padding(header+2, t.Space(3), t.Space(3), t.Space(3)).Gap(t.Space(3)).
		Children(func() {
			// A small brand block. The logo is drawn with the theme's
			// accent; no external image asset is required to start.
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2.5)).Padding(t.Space(1), t.Space(1)).Children(func() {
				ui.Box(c).Size(34, 34).Shrink(0).Center().Radius(10).Background(t.Accent).Children(func() {
					components.Icon(c, lucide.Ship()).Size(19, 19).TextColor(t.AccentText)
				})
				ui.Column(c).Gap(0).Children(func() {
					components.Text(c, "Vessel").FontSize(t.Rem(1.3)).FontWeight(750).LetterSpacing(-0.2)
					components.Text(c, "LINUX RUNTIME STUDIO").FontSize(t.Rem(.57)).FontWeight(650).
						LetterSpacing(1.15).TextColor(t.TextMuted).SingleLine()
				})
			})

			create := a.primaryButton(c, "新建 Linux", lucide.Plus()).FillWidth()
			if create.Clicked() && !a.busy("create") {
				a.openCreateDialog()
			}

			components.Sidebar(c).Grow(1).MinHeight(0).Children(func() {
				components.SidebarSection(c, "工作台", func() {
					a.sidebarNavItem(c, "概览", lucide.LayoutDashboard(), a.page == pageOverview, "", func() {
						a.openPage(pageOverview)
					})
					a.sidebarNavItem(c, "实例", lucide.Container(), a.page == pageMachines || a.page == pageMachine,
						countText(len(a.state.Machines)), func() { a.openPage(pageMachines) })
					a.sidebarNavItem(c, "网络", lucide.Network(), a.page == pageNetworks,
						countText(len(a.state.Networks)), func() { a.openPage(pageNetworks) })
					a.sidebarNavItem(c, "打包", lucide.Package(), a.page == pagePackages,
						countText(len(a.state.Artifacts)), func() { a.openPage(pagePackages) })
					a.sidebarNavItem(c, "动态", lucide.Activity(), a.page == pageActivity, "", func() {
						a.openPage(pageActivity)
					})
				})
				components.SidebarSection(c, "系统", func() {
					a.sidebarNavItem(c, "设置", lucide.Settings(), a.page == pageSettings, "", func() {
						a.openPage(pageSettings)
					})
				})
			})

			a.sidebarFooter(c)
		})
}

func countText(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d", n)
}

func (a *app) sidebarNavItem(c *ui.Context, label string, icon *ui.SVG, selected bool, trailing string, onClick func()) {
	t := c.Theme()
	item := components.SidebarItemWithSlots(c, label, selected,
		func(c *ui.Context, size float32) {
			tone := t.TextMuted
			if selected {
				tone = t.Accent
			}
			components.Icon(c, icon).Size(size, size).TextColor(tone)
		},
		func(c *ui.Context, size float32) {
			if trailing == "" {
				return
			}
			components.Text(c, trailing).FontSize(t.Rem(.78)).FontWeight(550).
				TextColor(t.TextMuted).Padding(0, t.Space(1))
		})
	if item.Clicked() {
		onClick()
	}
}

func (a *app) sidebarFooter(c *ui.Context) {
	t := c.Theme()
	box := ui.Column(c).FillWidth().Gap(t.Space(1.5)).Padding(t.Space(2.5), t.Space(3)).
		Radius(t.Radius*1.4).Background(t.Background).Border(1, t.Border)
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			a.dot(c, t.Success, 8)
			components.Text(c, "go-linux 引擎").FontSize(t.Rem(.8)).FontWeight(600)
			ui.Spacer(c)
			components.Text(c, "本地").FontSize(t.Rem(.7)).TextColor(t.TextMuted)
		})
		components.Text(c, fmt.Sprintf("进程内真实内核 · %s/%s", runtime.GOOS, runtime.GOARCH)).
			FontSize(t.Rem(.68)).TextColor(t.TextMuted).Wrap()
		components.Text(c, "无需 root · 无需守护进程").FontSize(t.Rem(.68)).TextColor(t.TextMuted).Wrap()
	})
}

func (a *app) contentTitle(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
		components.Icon(c, a.currentPageIcon()).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
		components.Text(c, a.crumbText()).FontSize(t.Rem(.84)).FontWeight(550).TextColor(t.TextMuted).SingleLine()
		ui.Spacer(c)
		if n := a.runningCount(); n > 0 {
			a.dot(c, t.Success, 7)
			components.Text(c, fmt.Sprintf("%d 个实例运行中", n)).FontSize(t.Rem(.76)).TextColor(t.TextMuted).SingleLine()
		} else {
			a.dot(c, t.Success, 7)
			components.Text(c, "引擎就绪").FontSize(t.Rem(.76)).TextColor(t.TextMuted).SingleLine()
		}
	})
}

func (a *app) crumbText() string {
	switch a.page {
	case pageOverview:
		return "概览"
	case pageMachines:
		return "实例"
	case pageMachine:
		if m := a.machine(a.machineID); m != nil {
			return "实例 / " + m.Name
		}
		return "实例"
	case pageNetworks:
		return "网络"
	case pagePackages:
		return "打包"
	case pageActivity:
		return "动态"
	case pageSettings:
		return "设置"
	}
	return "Vessel"
}

func (a *app) currentPageIcon() *ui.SVG {
	switch a.page {
	case pageOverview:
		return lucide.LayoutDashboard()
	case pageMachines, pageMachine:
		return lucide.Container()
	case pageNetworks:
		return lucide.Network()
	case pagePackages:
		return lucide.Package()
	case pageActivity:
		return lucide.Activity()
	case pageSettings:
		return lucide.Settings()
	}
	return lucide.Ship()
}

// themeForFrame lets the tester and shell share Onevra's palette logic.
func themeForFrame(c *ui.Context) *ui.Theme { return theme.Onevra(c) }
