package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *app) mountDialog(c *ui.Context) {
	t := c.Theme()
	editing := a.mountEditID != ""
	title := "添加文件夹映射"
	errorTitle := "无法添加文件夹映射"
	description := "选择宿主机上的文件夹，并指定它出现在 " + machineNameByID(a.state, a.mountMachine) + " 里的 Linux 路径。"
	if editing {
		title = "编辑文件夹映射"
		errorTitle = "无法保存文件夹映射"
		description = "修改 " + machineNameByID(a.state, a.mountMachine) + " 的宿主机路径、Linux 路径、guest 属主或访问权限。"
	}
	components.Dialog(c, &a.mountOpen, components.DialogOptions{Label: title}, func(panel ui.Element) {
		w, _ := c.Size()
		panel.Width(min(float32(620), w-84)).Padding(t.Space(6)).Gap(t.Space(3.25))
		dialogHeader(c, title, description, false, func() {
			a.mountOpen = false
			a.mountEditID = ""
		})

		f := &a.mountForm
		formField(c, "宿主机文件夹", "宿主机上的绝对路径；可以点「浏览…」从文件夹选择器选取。", func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				input := components.TextBox(c, &f.HostPath, components.TextBoxOptions{LeadingIcon: lucide.FolderOpen()}).
					Label("宿主机文件夹").Placeholder("例如 C:\\Users\\you\\project 或 /home/you/project").AutoFocus()
				input.Grow(1).MinWidth(0)
				browse := paperButton(c, "浏览…", nil, components.ButtonOutline)
				if browse.Clicked() {
					a.browseMountHostFolder()
				}
			})
		})
		formField(c, "Linux 内路径", "必须是绝对路径，例如 /work 或 /data/project；不能是根目录 /，不能包含逗号。", func() {
			components.TextBox(c, &f.GuestPath, components.TextBoxOptions{LeadingIcon: lucide.FolderTree()}).
				Label("Linux 内路径").Placeholder("/work")
		})
		formField(c, "guest 属主 UID:GID（可选）",
			"留空使用 go-linux 默认的 1000:1000。需要 chown/chmod 的镜像（如 MySQL 使用 mysql 用户）可填该用户的 UID:GID，例如 999:999。", func() {
				components.TextBox(c, &f.Owner, components.TextBoxOptions{}).
					Label("guest 属主").Placeholder("留空 = 1000:1000")
			})
		formField(c, "访问权限", "", func() {
			components.Switch(c, &f.ReadOnly, "只读挂载（推荐）")
		})
		hintColor := t.TextMuted
		if !f.ReadOnly {
			hintColor = t.Warning
		}
		components.Text(c, "开启时 Linux 只能读取这个文件夹。关闭后 Linux 可以写入、修改或删除其中的文件，且改动会直接写到宿主机。").
			FontSize(paperPx(t, paperTextLabel)).TextColor(hintColor).Wrap()

		if f.Err != "" {
			notice(c, "danger", errorTitle, f.Err, nil)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Text(c, "添加、修改或移除映射后需要重启实例才会生效。").
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
			ui.Spacer(c)
			cancel := paperButton(c, "取消", nil, components.ButtonSecondary)
			if cancel.Clicked() {
				a.mountOpen = false
				a.mountEditID = ""
			}
			label, icon := "添加映射", lucide.FolderOpen()
			if editing {
				label, icon = "保存修改", lucide.Save()
			}
			submit := a.primaryButton(c, label, icon)
			if submit.Clicked() {
				a.submitMount()
			}
		})
	})
}
