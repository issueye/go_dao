package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"vessel/internal/core"
)

func (a *app) machineMountsTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	if a.dirty[m.ID] && st.Running {
		notice(c, "warning", "有尚未应用的文件夹映射更改",
			"文件夹映射在实例启动时建立，需要重启实例才会生效。", func() {
				restart := a.secondaryButton(c, "立即重启", lucide.RotateCw())
				restart.Disabled(a.machineBusy(m.ID))
				if restart.Clicked() {
					a.restartMachine(m.ID)
				}
			})
	}

	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "文件夹映射",
			"把宿主机上的一个文件夹映射进 Linux 实例。Linux 进程会直接读到、写入这个目录。", func() {
				add := a.secondaryButton(c, "添加文件夹映射", lucide.Plus())
				add.Disabled(a.machineBusy(m.ID))
				if add.Clicked() {
					a.openMountDialog(m.ID)
				}
			})
		components.Text(c, "映射只在实例运行时存在。Linux 内路径是绝对路径（例如 /work）；添加、修改或移除后需要重启实例。").
			FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()

		if len(m.Mounts) == 0 {
			empty := ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).
				Padding(t.Space(6)).Radius(t.Radius).Background(t.Background).Border(1, t.Border)
			empty.Children(func() {
				a.iconTile(c, lucide.FolderOpen(), "accent", 44)
				components.Text(c, "还没有文件夹映射").FontSize(paperPx(t, paperTextRow)).FontWeight(600)
				components.Text(c, "点击「添加文件夹映射」，选择一个宿主机目录并指定它在 Linux 中的绝对路径。未映射的宿主文件对实例不可见。").
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).TextAlign(ui.Center).
					MaxWidth(t.Space(110)).Wrap()
			})
		} else {
			mounts := append([]core.MountSpec(nil), m.Mounts...)
			for _, mt := range mounts {
				a.mountRow(c, m, mt)
			}
			components.Text(c, fmt.Sprintf("共 %d 个映射。在终端里运行 `ls %s` 查看内容。", len(mounts), mounts[0].GuestPath)).
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
		}

		ui.Divider(c)
		ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			bullet(c, "映射范围只限所选目录：go-linux 的 HostDir 会阻止通过 .. 或符号链接逃出这个目录。")
			bullet(c, "只读映射拒绝所有写入；读写映射会让 Linux 进程直接修改或删除宿主机上的文件。")
			bullet(c, "映射会完全替换 guest 里原本的同名目录，不会与镜像原有文件合并；例如映射 /etc/mysql 会隐藏镜像自带的 /etc/mysql/conf.d。")
			bullet(c, "guest 属主留空时文件显示为 uid/gid 1000；需要切换用户并 chmod 挂载文件的服务（如 MySQL）可填其 UID:GID，例如 999:999。chown 仍被接受但不生效。")
			bullet(c, "运行时包不会携带宿主路径；导入后需要重新添加文件夹映射。")
		})
	})
}

func (a *app) mountRow(c *ui.Context, m *core.MachineSpec, mt core.MountSpec) {
	t := c.Theme()
	tone := "warning"
	badgeTone := components.BadgeWarning
	badge := "读写"
	if mt.ReadOnly {
		tone = "success"
		badgeTone = components.BadgeSuccess
		badge = "只读"
	}
	row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Padding(t.Space(3), t.Space(3)).
		Radius(t.Radius).Background(t.Background).Border(1, t.Border).Key("mount-" + mt.ID)
	row.Children(func() {
		a.iconTile(c, lucide.FolderOpen(), tone, 36)
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(.8)).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Text(c, mt.GuestPath).Font(paperMono).FontSize(paperPx(t, paperTextRow)).
					FontWeight(600).SingleLine()
				components.Badge(c, badge, components.BadgeOptions{Tone: badgeTone})
			})
			hostLine := "宿主目录  " + mt.HostPath
			if mt.Owner != "" {
				hostLine += "  ·  guest 属主 " + mt.Owner
			}
			components.Text(c, hostLine).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
				TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		})
		open := components.IconButton(c, lucide.FolderOpen(), "打开宿主文件夹", components.IconButtonPlain)
		if open.Clicked() {
			a.openLocalPath(mt.HostPath)
		}
		edit := components.IconButton(c, lucide.Pencil(), "编辑文件夹映射", components.IconButtonPlain)
		if edit.Clicked() {
			a.openEditMountDialog(m.ID, mt.ID)
		}
		del := components.IconButton(c, lucide.Trash(), "删除文件夹映射", components.IconButtonPlain)
		if del.Clicked() {
			a.removeMount(m.ID, mt.ID)
		}
	})
}
