package app

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func nextGuestMountPath(m *core.MachineSpec) string {
	used := map[string]bool{}
	if m != nil {
		for _, mt := range m.Mounts {
			used[path.Clean(mt.GuestPath)] = true
		}
	}
	if !used["/work"] {
		return "/work"
	}
	for i := 2; i < 1000; i++ {
		p := fmt.Sprintf("/work-%d", i)
		if !used[p] {
			return p
		}
	}
	return "/mnt/host"
}

func (a *app) openMountDialog(machineID string) {
	m := a.machine(machineID)
	if m == nil {
		return
	}
	a.mountOpen = true
	a.mountMachine = machineID
	a.mountEditID = ""
	a.mountForm = mountForm{
		GuestPath: nextGuestMountPath(m),
		ReadOnly:  true,
	}
	a.refresh()
}

func (a *app) openEditMountDialog(machineID, mountID string) {
	m := a.machine(machineID)
	if m == nil {
		return
	}
	for _, mt := range m.Mounts {
		if mt.ID != mountID {
			continue
		}
		a.mountOpen = true
		a.mountMachine = machineID
		a.mountEditID = mt.ID
		a.mountForm = mountForm{
			HostPath: mt.HostPath, GuestPath: mt.GuestPath,
			ReadOnly: mt.ReadOnly, Owner: mt.Owner,
		}
		a.refresh()
		return
	}
}

func (a *app) browseMountHostFolder() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      a.win,
		Title:       "选择要映射到 Linux 的宿主机文件夹",
		ButtonLabel: "选择此文件夹",
		Directory:   true,
	})
	if err != nil {
		a.toast(components.ToastError, "无法打开文件夹选择器", formatx.ShortErr(err, 180))
		return
	}
	if len(paths) == 0 {
		return
	}
	a.mountForm.HostPath = paths[0]
	a.mountForm.Err = ""
	a.refresh()
}

func (a *app) submitMount() {
	f := &a.mountForm
	f.Err = ""
	m := a.machine(a.mountMachine)
	if m == nil {
		a.mountOpen = false
		f.Err = "实例已不存在"
		return
	}
	host := strings.Trim(strings.TrimSpace(f.HostPath), `"`)
	if host == "" {
		f.Err = "请填写或选择宿主机文件夹"
		return
	}
	if !filepath.IsAbs(host) {
		f.Err = "宿主机文件夹路径必须是绝对路径，例如 C:\\Users\\you\\project 或 /home/you/project"
		return
	}
	host = filepath.Clean(host)
	info, err := os.Stat(host)
	if err != nil {
		f.Err = "找不到宿主机文件夹：" + formatx.ShortErr(err, 180)
		return
	}
	if !info.IsDir() {
		f.Err = "选择的路径不是文件夹：" + host
		return
	}
	guest := path.Clean(strings.TrimSpace(f.GuestPath))
	owner := strings.TrimSpace(f.Owner)
	if owner != "" {
		uid, gid, _, err := core.ParseMountOwner(owner)
		if err != nil {
			f.Err = err.Error()
			return
		}
		owner = core.FormatMountOwner(uid, gid)
	}
	editIdx := -1
	if a.mountEditID != "" {
		for i := range m.Mounts {
			if m.Mounts[i].ID == a.mountEditID {
				editIdx = i
				break
			}
		}
		if editIdx < 0 {
			f.Err = "要修改的文件夹映射已不存在"
			return
		}
	}
	spec := core.MountSpec{
		ID:        core.NewID("mount"),
		HostPath:  host,
		GuestPath: guest,
		ReadOnly:  f.ReadOnly,
		Owner:     owner,
	}
	if editIdx >= 0 {
		spec.ID = m.Mounts[editIdx].ID
	}
	if err := core.ValidateMountSpec(spec); err != nil {
		f.Err = err.Error()
		return
	}
	for i, old := range m.Mounts {
		if i != editIdx && path.Clean(old.GuestPath) == guest {
			f.Err = fmt.Sprintf("Linux 内路径 %s 已被另一个映射使用", guest)
			return
		}
	}
	running := a.engine.Running(m.ID)
	mode := "读写"
	if spec.ReadOnly {
		mode = "只读"
	}
	detail := mode + " · " + spec.HostPath + " → " + spec.GuestPath
	editing := editIdx >= 0
	if editing {
		old := m.Mounts[editIdx]
		if old == spec {
			a.mountOpen = false
			a.mountEditID = ""
			a.toast(components.ToastInfo, "文件夹映射未修改", "")
			return
		}
		m.Mounts[editIdx] = spec
	} else {
		m.Mounts = append(m.Mounts, spec)
	}
	if running {
		a.dirty[m.ID] = true
	}
	a.mountOpen = false
	a.mountEditID = ""
	if editing {
		a.record("machine", "info", "修改 "+m.Name+" 的文件夹映射", detail)
		if running {
			a.toast(components.ToastInfo, "文件夹映射已修改", "重启实例后生效。")
		} else {
			a.toast(components.ToastSuccess, "文件夹映射已修改", "将在实例下次启动时生效。")
		}
		return
	}
	a.record("machine", "info", "为 "+m.Name+" 添加文件夹映射", detail)
	if running {
		a.toast(components.ToastInfo, "文件夹映射已添加", "重启实例后生效。")
	} else {
		a.toast(components.ToastSuccess, "文件夹映射已添加", "将在实例下次启动时生效。")
	}
}

func (a *app) removeMount(machineID, mountID string) {
	m := a.machine(machineID)
	if m == nil {
		return
	}
	idx := -1
	for i, mt := range m.Mounts {
		if mt.ID == mountID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	removed := m.Mounts[idx]
	m.Mounts = append(m.Mounts[:idx], m.Mounts[idx+1:]...)
	running := a.engine.Running(m.ID)
	if running {
		a.dirty[m.ID] = true
	}
	a.record("machine", "info", "从 "+m.Name+" 移除文件夹映射",
		removed.HostPath+" → "+removed.GuestPath)
	if running {
		a.toast(components.ToastInfo, "文件夹映射已移除", "重启实例后生效。")
	} else {
		a.toast(components.ToastSuccess, "文件夹映射已移除", "")
	}
}
