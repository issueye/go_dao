package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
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
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "声明式规格 vessel.yaml",
			"用一份 YAML 描述网络与实例：应用时按名称创建或更新（不删除未声明的条目），start: true 的实例会被启动。导出可把当前工作区写成规格。", nil)
		area := ui.TextArea(c, &a.specDraft)
		area.Label("vessel.yaml").Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
			FillWidth().Height(320).Placeholder(specExample)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
			apply := a.primaryButton(c, "应用规格", lucide.Play())
			apply.Disabled(strings.TrimSpace(a.specDraft) == "")
			if apply.Clicked() {
				a.applySpecFromUI()
			}
			export := a.secondaryButton(c, "导出当前工作区", lucide.FileDown())
			if export.Clicked() {
				a.exportSpecToDraft()
			}
			save := a.secondaryButton(c, "保存到产物目录", lucide.Save())
			if save.Clicked() {
				a.saveSpecFile()
			}
			example := paperButton(c, "填入示例", nil, components.ButtonGhost)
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
