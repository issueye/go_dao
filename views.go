package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/shells/sidebar"
)

func (a *app) buildPage(c *ui.Context) {
	switch a.page {
	case pageOverview:
		a.viewOverview(c)
	case pageMachines:
		a.viewMachines(c)
	case pageMachine:
		a.viewMachine(c)
	case pageNetworks:
		a.viewNetworks(c)
	case pagePackages:
		a.viewPackages(c)
	case pageActivity:
		a.viewActivity(c)
	case pageAppearance:
		a.viewAppearance(c)
	case pageSettings:
		a.viewSettings(c)
	default:
		a.viewOverview(c)
	}
}

// scrollPage gives a page the shared inset below the floating title bar and
// lets its content scroll to the window's edge, where the scrollbar belongs.
func (a *app) scrollPage(c *ui.Context, build func()) {
	t := c.Theme()
	header := sidebar.HeaderHeight(c)
	ui.Column(c).Fill().Padding(header+2, 0, 0, 0).Children(func() {
		components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(t.Space(3), t.Space(7), t.Space(7), t.Space(7)).
				Gap(t.Space(5)).Children(build)
		})
	})
}
