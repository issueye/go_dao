package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *app) buildDialog(c *ui.Context) {
	t := c.Theme()
	components.Dialog(c, &a.buildOpen, components.DialogOptions{Label: "Vesselfile 构建"}, func(panel ui.Element) {
		w, _ := c.Size()
		panel.Width(min(float32(780), w-84)).Padding(t.Space(5)).Gap(t.Space(2.5))
		title := "新建 Vesselfile"
		if a.buildEditing != "" {
			title = "编辑 Vesselfile"
		}
		dialogHeader(c, title, "Vesselfile 会在一次性 Linux 构建机里逐条执行，然后把 rootfs 导出成新的 .img 镜像。", false, a.closeBuildDialog)

		f := &a.buildForm
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "构建名称", "", func() {
					components.TextBox(c, &f.Name, components.TextBoxOptions{}).
						Label("构建名称").Placeholder("例如：my-webapp").AutoFocus()
				})
			})
			ui.Column(c).Width(160).Shrink(0).Children(func() {
				formField(c, "构建内存", "", func() {
					idx := memoryIndex(f.MemoryMB)
					sel := components.Select(c, &idx)
					sel.Trigger.Label("构建内存").FillWidth()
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
		})

		formField(c, "构建上下文目录（COPY 的源目录）", "留空时使用 Vessel 的当前工作目录；COPY 的源路径必须是这个目录内的相对路径。", func() {
			components.TextBox(c, &f.ContextDir, components.TextBoxOptions{LeadingIcon: lucide.FolderOpen()}).
				Label("构建上下文目录").Placeholder("例如 E:\\projects\\my-app 或 /home/me/my-app")
		})

		formField(c, "Vesselfile", "支持 FROM、ARG、ENV、WORKDIR、RUN、COPY、USER、EXPOSE、CMD、ENTRYPOINT。每行一条指令。", func() {
			area := ui.TextArea(c, &f.Vesselfile)
			area.Label("Vesselfile").Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
				FillWidth().Height(150).Placeholder("FROM vessel-base\nRUN echo hello > /hello.txt")
		})

		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(3)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "构建参数（每行 KEY=value）", "只有 Vesselfile 里用 ARG 声明的变量会生效。", func() {
					components.TextBox(c, &f.Args, components.TextBoxOptions{}).
						Label("构建参数").Placeholder("WHO=world")
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				formField(c, "构建期网络", "默认关闭；需要 RUN 下载软件包时再勾选。", func() {
					components.Checkbox(c, &f.AllowNetwork, "允许构建机访问外网")
					components.Checkbox(c, &f.NoCache, "不使用构建缓存")
				})
			})
		})

		if f.Err != "" {
			notice(c, "danger", "无法保存或构建", f.Err, nil)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Text(c, "保存后可随时重新构建；每次构建都会产生一个新结果。").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
			ui.Spacer(c)
			cancel := paperButton(c, "取消", nil, components.ButtonSecondary)
			if cancel.Clicked() {
				a.closeBuildDialog()
			}
			save := paperButton(c, "保存", nil, components.ButtonSecondary)
			if save.Clicked() {
				a.submitBuild(false)
			}
			saveBuild := a.primaryButton(c, "保存并构建", lucide.Hammer())
			if saveBuild.Clicked() {
				a.submitBuild(true)
			}
		})
	})
}
