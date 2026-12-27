package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

// saveRegistryAddress validates the draft pull address, applies it to the
// running engine immediately and persists the canonical value in the workspace.
func (a *app) saveRegistryAddress() {
	a.registryErr = ""
	if err := a.engine.SetRegistry(a.registryDraft); err != nil {
		a.registryErr = err.Error()
		a.toast(components.ToastError, "OCI 拉取地址无效", formatx.ShortErr(err, 200))
		return
	}
	normalized := a.engine.Registry()
	a.registryDraft = normalized
	a.state.Registry = normalized
	detail := "官方 registry-1.docker.io"
	if normalized != "" {
		detail = normalized
	}
	a.record("system", "info", "更新 OCI 拉取地址", detail)
	a.toast(components.ToastSuccess, "OCI 拉取地址已保存", detail)
}

func (a *app) resetRegistryAddress() {
	a.registryDraft = ""
	a.saveRegistryAddress()
}

func registryAddressLabel(address string) string {
	if strings.TrimSpace(address) == "" {
		return "官方 registry-1.docker.io"
	}
	return address
}

func (a *app) newArtifactPath(stem, ext string) (path, name string) {
	stem = core.SafeStem(stem)
	for n := 1; n < 10000; n++ {
		base := stem
		if n > 1 {
			base = fmt.Sprintf("%s-%d", stem, n)
		}
		candidate := filepath.Join(a.engine.Options().ArtifactsDir, base+ext)
		if _, err := os.Stat(candidate); err == nil {
			continue
		}
		used := false
		for i := range a.state.Artifacts {
			if a.state.Artifacts[i].Path == candidate {
				used = true
				break
			}
		}
		if !used {
			return candidate, base + ext
		}
	}
	return filepath.Join(a.engine.Options().ArtifactsDir, fmt.Sprintf("vessel-%d%s", time.Now().UnixNano(), ext)),
		fmt.Sprintf("vessel-%d%s", time.Now().UnixNano(), ext)
}

func (a *app) addArtifact(kind, name, path, source, machineID, note string, size int64) core.Artifact {
	art := core.Artifact{
		ID:        core.NewID("art"),
		Name:      name,
		Kind:      kind,
		Path:      path,
		Size:      size,
		Source:    source,
		MachineID: machineID,
		Note:      note,
		CreatedAt: time.Now(),
	}
	a.state.Artifacts = append([]core.Artifact{art}, a.state.Artifacts...)
	if len(a.state.Artifacts) > 300 {
		a.state.Artifacts = a.state.Artifacts[:300]
	}
	a.saveState()
	return art
}

func (a *app) snapshotMachine(machineID string) {
	m := a.machine(machineID)
	if m == nil {
		return
	}
	if !a.engine.Running(machineID) {
		a.toast(components.ToastWarning, "实例未运行", "内存快照只支持运行中的 Linux 实例。")
		return
	}
	if a.busy("snap:" + machineID) {
		return
	}
	name := m.Name
	path, fileName := a.newArtifactPath(name+"-"+time.Now().Format("20060102-150405"), ".snap")
	a.job("snap:"+machineID, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		return a.engine.Snapshot(ctx, machineID, path)
	}, func(v any, err error) {
		if err != nil {
			_ = os.Remove(path)
			a.record("package", "error", "创建 "+name+" 的快照失败", err.Error())
			a.toast(components.ToastError, "快照失败", formatx.ShortErr(err, 200))
			return
		}
		size, _ := v.(int64)
		a.addArtifact(core.KindSnapshot, fileName, path, name, machineID, "完整内存快照", size)
		a.record("package", "success", "已创建 "+name+" 的内存快照",
			fileName+" · "+formatx.Bytes(size))
		a.toast(components.ToastSuccess, "快照已保存", fileName+" · "+formatx.Bytes(size))
	})
}

func (a *app) createRuntimePack(machineID string) {
	m := a.machine(machineID)
	if m == nil || a.busy("pack:"+machineID) {
		return
	}
	spec := cloneMachineSpec(*m)
	name := m.Name
	networkName := ""
	if m.NetworkID != "" {
		networkName = a.networkDisplay(m.NetworkID)
	}
	path, fileName := a.newArtifactPath(name+"-runtime", ".vesselpack")
	a.job("pack:"+machineID, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		return a.engine.PackRuntimeWithOptions(ctx, spec, networkName, path, core.PackOptions{Description: a.packDescription, StripEnv: a.packStripEnv})
	}, func(v any, err error) {
		if err != nil {
			_ = os.Remove(path)
			a.record("package", "error", "生成 "+name+" 的运行时包失败", err.Error())
			a.toast(components.ToastError, "生成运行时包失败", formatx.ShortErr(err, 200))
			return
		}
		info, _ := os.Stat(path)
		var size int64
		if info != nil {
			size = info.Size()
		}
		note := "配置与镜像"
		if !specHasImage(spec) {
			note = "配置清单（基础系统）"
		}
		a.addArtifact(core.KindRuntime, fileName, path, name, machineID, note, size)
		a.record("package", "success", "已生成 "+name+" 的运行时包",
			fileName+" · "+formatx.Bytes(size))
		a.toast(components.ToastSuccess, "运行时包已生成", fileName+" · "+formatx.Bytes(size))
	})
}

func specHasImage(spec core.MachineSpec) bool {
	return strings.TrimSpace(spec.ImageRef) != "" || strings.TrimSpace(spec.ImageFile) != ""
}

// exportCachedImage writes one cached converted image as a single .img file.
// nameOrID is what oci.Open accepts (reference or cache ID); label is shown
// to the user and used for the artifact filename.
func (a *app) exportCachedImage(nameOrID, label, machineID string) {
	if strings.TrimSpace(nameOrID) == "" || a.anyBusy("image-export:") {
		return
	}
	stem := core.SafeStem(label)
	path, fileName := a.newArtifactPath(stem, ".img")
	a.job("image-export:"+nameOrID, func() (any, error) {
		n, err := a.engine.ExportImage(nameOrID, path)
		return n, err
	}, func(v any, err error) {
		if err != nil {
			_ = os.Remove(path)
			a.record("package", "error", "导出镜像 "+label+" 失败", err.Error())
			a.toast(components.ToastError, "导出镜像失败", formatx.ShortErr(err, 200))
			return
		}
		size, _ := v.(int64)
		a.addArtifact(core.KindImage, fileName, path, label, machineID, "转换后的 OCI 镜像", size)
		a.record("package", "success", "已导出镜像 "+label, fileName+" · "+formatx.Bytes(size))
		a.toast(components.ToastSuccess, "镜像已导出", fileName+" · "+formatx.Bytes(size))
	})
}

func (a *app) exportImageByRef(ref, machineID string) {
	a.exportCachedImage(ref, ref, machineID)
}

func (a *app) importRuntimePack() {
	if a.busy("pack-import") {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      a.win,
		Title:       "导入 Vessel 运行时包",
		ButtonLabel: "导入",
		Filters: []mygo.FileFilter{{
			Name:       "Vessel 运行时包",
			Extensions: []string{"vesselpack"},
		}},
	})
	if err != nil {
		a.toast(components.ToastError, "无法打开文件选择器", formatx.ShortErr(err, 200))
		return
	}
	if len(paths) == 0 {
		return
	}
	path := paths[0]
	man, err := core.InspectRuntimePack(path)
	if err != nil {
		a.toast(components.ToastError, "无法预览运行时包", formatx.ShortErr(err, 200))
		return
	}
	a.pendingPackPath = path
	a.pendingPack = &man
	a.refresh()
}

func (a *app) confirmImportRuntimePack() {
	path := a.pendingPackPath
	a.pendingPack = nil
	a.pendingPackPath = ""
	if path == "" || a.busy("pack-import") {
		return
	}
	a.job("pack-import", func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		return a.engine.ImportRuntimePack(ctx, path)
	}, func(v any, err error) {
		if err != nil {
			a.record("package", "error", "导入运行时包失败", err.Error())
			a.toast(components.ToastError, "导入运行时包失败", formatx.ShortErr(err, 200))
			return
		}
		man, ok := v.(core.RuntimePackManifest)
		if !ok {
			a.toast(components.ToastError, "导入运行时包失败", "返回了无效的清单")
			return
		}
		spec := man.Machine
		spec.ID = core.NewID("m")
		spec.Name = core.SuggestedCloneName(&a.state, spec.Name)
		spec.CreatedAt = time.Now()
		spec.NetworkID = ""
		spec.IPAddress = ""
		networkNote := ""
		netName := strings.TrimSpace(man.NetworkName)
		if netName != "" {
			id := a.state.NetworkIDByName(netName)
			if id == "" {
				if err := core.ValidateNetworkName(netName, &a.state, ""); err == nil {
					n := core.NetworkSpec{ID: core.NewID("net"), Name: netName, Description: "由运行时包导入", CreatedAt: time.Now()}
					if err := core.AssignNetworkSubnet(&a.state, &n); err == nil {
						a.state.Networks = append(a.state.Networks, n)
						id = n.ID
					} else {
						id = core.DefaultNetworkID
						networkNote = "（网络地址池已满，已使用默认网络）"
					}
				} else {
					id = core.DefaultNetworkID
					networkNote = "（原网络名无效，已使用默认网络）"
				}
			}
			spec.NetworkID = id
		}
		if err := core.AssignMachineAddress(&a.state, &spec); err != nil {
			a.record("package", "error", "导入运行时包失败", err.Error())
			a.toast(components.ToastError, "导入运行时包失败", formatx.ShortErr(err, 200))
			return
		}
		// Fresh rule and port IDs keep repeated imports independent.
		for i := range spec.Egress {
			spec.Egress[i].ID = core.NewID("rule")
		}
		for i := range spec.Ports {
			spec.Ports[i].ID = core.NewID("port")
		}
		a.state.Machines = append(a.state.Machines, spec)
		a.record("package", "success", "已导入运行时包 "+spec.Name,
			spec.ImageText()+" · "+a.networkDisplay(spec.NetworkID)+networkNote)
		a.toast(components.ToastSuccess, "运行时包已导入", spec.Name+" 已加入工作区，可启动或继续配置。")
		a.openMachine(spec.ID, machineTabOverview)
	})
}

func (a *app) revealArtifact(art core.Artifact) {
	if _, err := os.Stat(art.Path); err != nil {
		a.toast(components.ToastWarning, "文件不存在", "产物可能已被移动或删除："+art.Path)
		return
	}
	mygo.Shell.ShowItemInFolder(art.Path)
}
