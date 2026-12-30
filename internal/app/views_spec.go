package app

import (
	"strings"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"
)

const specExample = `networks:
  - name: backend
    egress:
      - effect: allow
        host: example.com
        ports: [443]
instances:
  - name: web
    image: alpine:3.22
    memoryMB: 512
    network: backend
    aliases: [web]
    env:
      MODE: demo
    ports:
      - guestPort: 80
        hostPort: 8080
    start: true
`

func (a *app) specView(c *ui.Context) {
	t := c.Theme()
	gallery := panel(c)
	gallery.Children(func() {
		sectionHeading(c, "模板库",
			"内置模板就是预置的 vessel.yaml：一键应用，或填入编辑器改完再应用。镜像首次使用时自动拉取。", nil)
		for _, tmpl := range core.Templates() {
			tmpl := tmpl
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(3)).
				Padding(t.Space(2)).Radius(t.Radius).Background(t.Background).Border(1, t.Border)
			row.Key("template-" + tmpl.ID)
			row.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.5)).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
						components.Text(c, tmpl.Name).FontWeight(600).SingleLine()
						components.Badge(c, tmpl.Category, components.BadgeOptions{Tone: components.BadgeNeutral})
					})
					components.Text(c, tmpl.Description).FontSize(paperPx(t, paperTextMeta)).
						TextColor(t.TextMuted).Wrap()
				})
				fill := paperButtonKeyed(c, "spec:template-fill:"+tmpl.ID, "填入编辑器", nil, components.ButtonGhost)
				if fill.Clicked() {
					a.specDraft = tmpl.YAML
					a.specErr = ""
					a.refresh()
				}
				apply := a.primaryButtonKeyed(c, "spec:template-apply:"+tmpl.ID, "一键应用", lucide.Play())
				if apply.Clicked() {
					a.specDraft = tmpl.YAML
					a.applySpecFromUI()
				}
			})
		}
	})
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "声明式规格 vessel.yaml",
			"用一份 YAML 描述网络与实例：应用时按名称创建或更新（不删除未声明的条目），start: true 的实例会被启动。导出可把当前工作区写成规格。", nil)
		area := ui.TextArea(c, &a.specDraft)
		area.Label("vessel.yaml").Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
			FillWidth().Height(320).Placeholder(specExample)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
			apply := a.primaryButtonKeyed(c, "spec:apply", "应用规格", lucide.Play())
			apply.Disabled(strings.TrimSpace(a.specDraft) == "")
			if apply.Clicked() {
				a.applySpecFromUI()
			}
			export := a.secondaryButtonKeyed(c, "spec:export-to-draft", "导出当前工作区", lucide.FileDown())
			if export.Clicked() {
				a.exportSpecToDraft()
			}
			save := a.secondaryButtonKeyed(c, "spec:save-overwrite", "保存到产物目录", lucide.Save())
			if save.Clicked() {
				a.saveSpecFile()
			}
			example := paperButtonKeyed(c, "spec:fill-example", "填入示例", nil, components.ButtonGhost)
			if example.Clicked() {
				a.specDraft = specExample
				a.specErr = ""
				a.refresh()
			}
		})
		if a.specErr != "" {
			notice(c, "danger", "规格有误", a.specErr, nil)
		}
	})
}
