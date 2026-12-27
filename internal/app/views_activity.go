package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func (a *app) viewActivity(c *ui.Context) {
	t := c.Theme()
	a.scrollPage(c, func() {
		pageHeading(c, "动态", "工作区里发生过的事：实例生命周期、网络更改与打包记录。", nil)
		items := a.filteredActivity()

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Children(func() {
			components.Tabs(c, &a.activityFilter, components.TabsSegmented, "全部", "实例", "网络", "打包")
			ui.Spacer(c)
			components.Text(c, fmt.Sprintf("%d 条记录", len(items))).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
		})

		if len(items) == 0 {
			desc := "创建实例、修改网络或生成打包产物后，操作记录会显示在这里。"
			if len(a.state.Activity) > 0 {
				desc = "当前筛选条件下没有记录。换一个分类查看全部动态。"
			}
			emptyState(c, lucide.Activity(), "还没有动态", desc, nil)
			return
		}

		p := panel(c)
		p.Children(func() {
			sectionHeading(c, "操作记录", "最新记录显示在最上方；最多保留 300 条。", func() {
				clear := paperButton(c, "清空动态", nil, components.ButtonGhost)
				if clear.Clicked() {
					a.state.Activity = nil
					a.saveState()
					a.toast(components.ToastInfo, "动态已清空", "")
				}
			})
			limit := len(items)
			if limit > 120 {
				limit = 120
			}
			for i := 0; i < limit; i++ {
				a.activityRow(c, items[i], false)
			}
			if len(items) > limit {
				components.Text(c, fmt.Sprintf("仅显示最近 %d 条，共 %d 条记录。", limit, len(items))).
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
			}
		})
	})
}

func (a *app) filteredActivity() []core.Activity {
	if a.activityFilter == 0 {
		return a.state.Activity
	}
	out := make([]core.Activity, 0, len(a.state.Activity))
	for i := range a.state.Activity {
		e := a.state.Activity[i]
		switch a.activityFilter {
		case 1:
			if e.Kind == "machine" {
				out = append(out, e)
			}
		case 2:
			if e.Kind == "network" {
				out = append(out, e)
			}
		case 3:
			if e.Kind == "package" || e.Kind == "image" || e.Kind == "build" {
				out = append(out, e)
			}
		}
	}
	return out
}

func (a *app) activityRow(c *ui.Context, e core.Activity, compact bool) {
	t := c.Theme()
	row := ui.Row(c).Key("activity-" + e.ID).FillWidth().AlignItems(ui.Start).Gap(t.Space(2.5))
	if !compact {
		row.Padding(t.Space(2.5), t.Space(3)).Radius(t.Radius).Background(t.Background).Border(1, t.Border)
	}
	row.Children(func() {
		a.iconTile(c, activityIcon(e.Kind), activityTone(e.Level), 30)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			components.Text(c, e.Message).FontSize(paperPx(t, paperTextBody)).FontWeight(600).Wrap()
			if e.Detail != "" {
				components.Text(c, formatx.Trimmed(e.Detail, 220)).FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
			}
		})
		components.Text(c, formatx.Relative(e.Time)).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Shrink(0)
	})
}

func timeAgo(t time.Time) string { return formatx.Relative(t) }
