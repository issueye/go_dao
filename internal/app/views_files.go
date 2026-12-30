package app

import (
	"path"
	"strings"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func (a *app) machineFilesTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	if !st.Running {
		box := panel(c)
		box.Children(func() {
			emptyState(c, lucide.FolderOpen(), "实例未运行",
				"启动实例后可以浏览 guest 文件系统、预览文本、下载与上传文件。",
				func() {
					b := a.primaryButton(c, "启动实例", lucide.Play())
					b.Disabled(a.machineBusy(m.ID))
					if b.Clicked() {
						a.startMachine(m.ID)
					}
				})
		})
		return
	}
	a.ensureFileBrowser(m.ID)
	busy := a.busy("files:" + m.ID)

	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "文件浏览器", "浏览 guest 文件系统；点击目录进入，点击文件预览文本。", func() {
			reload := iconButton(c, lucide.RefreshCw(), "刷新目录", false)
			reload.Disabled(busy)
			if reload.Clicked() {
				a.loadGuestDir(m.ID, a.files.dir)
			}
		})
		// Breadcrumb + parent.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Wrap().Children(func() {
			up := iconButton(c, lucide.ArrowUp(), "上一级目录", false)
			up.Disabled(busy || a.files.dir == "/")
			if up.Clicked() {
				a.loadGuestDir(m.ID, path.Dir(a.files.dir))
			}
			parts := strings.Split(strings.Trim(a.files.dir, "/"), "/")
			root := paperButton(c, "/", nil, components.ButtonGhost)
			if root.Clicked() {
				a.loadGuestDir(m.ID, "/")
			}
			if a.files.dir != "/" {
				for i, part := range parts {
					target := "/" + strings.Join(parts[:i+1], "/")
					components.Text(c, "/").TextColor(t.TextMuted)
					b := paperButton(c, part, nil, components.ButtonGhost)
					if b.Clicked() {
						a.loadGuestDir(m.ID, target)
					}
				}
			}
			ui.Spacer(c)
			if busy {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在读取目录")
			}
		})
		if a.files.err != "" {
			notice(c, "danger", "读取目录失败", a.files.err, nil)
		}
		for _, entry := range a.files.entries {
			a.guestEntryRow(c, m, entry, busy)
		}
		if a.files.loaded && len(a.files.entries) == 0 && a.files.err == "" {
			components.Text(c, "空目录").FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
		}
		// Upload row.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			input := components.TextBox(c, &a.files.upload, components.TextBoxOptions{LeadingIcon: lucide.Upload()}).
				Label("上传本地文件到当前目录").Placeholder("本地文件绝对路径")
			input.Grow(1).MinWidth(0)
			up := a.secondaryButtonKeyed(c, "guest:upload-overwrite:"+m.ID+":"+a.files.dir+":"+a.files.upload, "上传", lucide.Upload())
			up.Disabled(strings.TrimSpace(a.files.upload) == "" || a.busy("files-ul:"+m.ID))
			if up.Clicked() {
				a.uploadGuestFile(m.ID)
			}
		})
	})

	if a.files.preview != "" {
		pv := panel(c)
		pv.Children(func() {
			sectionHeading(c, a.files.preview, previewNote(a.files), func() {
				closeBtn := iconButton(c, lucide.X(), "关闭预览", false)
				if closeBtn.Clicked() {
					a.files.preview = ""
					a.files.content = ""
					a.refresh()
				}
			})
			if a.files.binary {
				notice(c, "warning", "二进制文件", "该文件不是文本，可用下载按钮保存到产物目录。", nil)
			} else {
				components.Text(c, a.files.content).Font(paperMono).
					FontSize(paperPx(t, paperTextLabel)).Wrap()
			}
		})
	}
}

func previewNote(f fileBrowserState) string {
	if f.truncated {
		return "文本预览（已截断到 128 KiB）"
	}
	return "文本预览"
}

func (a *app) guestEntryRow(c *ui.Context, m *core.MachineSpec, entry core.GuestEntry, busy bool) {
	t := c.Theme()
	row := ui.Row(c).Key("guest-"+entry.Name).FillWidth().AlignItems(ui.Center).
		Gap(t.Space(2)).Padding(t.Space(1.5), t.Space(2)).Radius(t.Radius)
	row.Children(func() {
		icon := lucide.File()
		if entry.IsDir {
			icon = lucide.Folder()
		} else if entry.Symlink != "" {
			icon = lucide.Link()
		}
		open := ui.ButtonBase(c).Key("open-" + entry.Name).Label(entry.Name).Grow(1).MinWidth(0)
		open.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Icon(c, icon).Size(16, 16).Shrink(0)
				name := entry.Name
				if entry.Symlink != "" {
					name += " → " + entry.Symlink
				}
				components.Text(c, name).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
					FontWeight(500).SingleLine()
				ui.Spacer(c)
				meta := entry.Mode.String()
				if !entry.IsDir {
					meta += " · " + formatx.Bytes(entry.Size)
				}
				components.Text(c, meta).Font(paperMono).FontSize(paperPx(t, paperTextMeta)).
					TextColor(t.TextMuted).SingleLine()
			})
		})
		open.Disabled(busy)
		if open.Clicked() {
			a.openGuestEntry(m.ID, entry)
		}
		if !entry.IsDir {
			dl := iconButton(c, lucide.Download(), "下载到产物目录", true)
			dl.Disabled(a.busy("files-dl:" + m.ID))
			if dl.Clicked() {
				a.downloadGuestEntry(m.ID, entry)
			}
		}
		del := iconButtonKeyed(c, "guest:delete:"+m.ID+":"+a.files.dir+"/"+entry.Name, lucide.Trash(), "删除", true)
		del.Disabled(a.busy("files-del:" + m.ID))
		if del.Clicked() {
			a.deleteGuestEntry(m.ID, entry)
		}
	})
}
