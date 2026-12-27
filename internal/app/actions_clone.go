package app

import (
	"context"
	"fmt"
	"time"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

// cloneMachine duplicates an instance's configuration as a new instance
// and starts it. Guest filesystem state is not copied (instances boot
// from their image); use a snapshot restore to carry memory state.
func (a *app) cloneMachine(id string) {
	src := a.machine(id)
	if src == nil || a.busy("clone:"+id) {
		return
	}
	name := core.SuggestedCloneName(&a.state, src.Name+"-copy")
	clone, err := core.CloneMachineSpec(&a.state, *src, name)
	if err != nil {
		a.toast(components.ToastError, "克隆失败", formatx.ShortErr(err, 180))
		return
	}
	a.state.Machines = append(a.state.Machines, clone)
	a.saveState()
	workSpec := cloneMachineSpec(clone)
	a.job("clone:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.engine.Start(ctx, workSpec)
	}, func(v any, err error) {
		if err != nil {
			a.record("machine", "error", "克隆实例 "+clone.Name+" 启动失败", err.Error())
			a.toast(components.ToastError, "克隆已创建但启动失败", formatx.ShortErr(err, 180))
			return
		}
		a.machineID = clone.ID
		a.machineTab = machineTabOverview
		a.page = pageMachine
		a.record("machine", "success", "已克隆实例 "+src.Name+" 为 "+clone.Name,
			fmt.Sprintf("%s · %d MB · 网络 %s", clone.ImageText(), clone.MemoryMB, a.networkDisplay(clone.NetworkID)))
		a.toast(components.ToastSuccess, clone.Name+" 已启动", "配置已复制；别名未复制，端口映射使用自动宿主端口。")
		a.ensureProbe(clone.ID)
	})
}

// restoreSnapshotArtifact restores a .snap artifact. With asNew=false it
// replaces the source instance's current run (stopping it first); with
// asNew=true it clones the source configuration and restores into the
// clone, leaving the source untouched.
func (a *app) restoreSnapshotArtifact(art core.Artifact, asNew bool) {
	src := a.machine(art.MachineID)
	if src == nil {
		a.toast(components.ToastError, "无法恢复快照", "源实例已不存在，无法确定镜像与配置。")
		return
	}
	key := "restore:" + art.ID
	if a.busy(key) {
		return
	}
	target := *src
	if asNew {
		name := core.SuggestedCloneName(&a.state, src.Name+"-restored")
		clone, err := core.CloneMachineSpec(&a.state, *src, name)
		if err != nil {
			a.toast(components.ToastError, "恢复失败", formatx.ShortErr(err, 180))
			return
		}
		target = clone
		a.state.Machines = append(a.state.Machines, clone)
		a.saveState()
	}
	a.dropTerminalSession(target.ID)
	workSpec := cloneMachineSpec(target)
	a.job(key, func() (any, error) {
		if !asNew {
			if err := a.engine.Stop(target.ID); err != nil {
				return nil, err
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.engine.RestoreSnapshot(ctx, workSpec, art.Path)
	}, func(v any, err error) {
		if err != nil {
			a.record("package", "error", "恢复快照到 "+target.Name+" 失败", err.Error())
			a.toast(components.ToastError, "恢复快照失败", formatx.ShortErr(err, 180))
			return
		}
		delete(a.dirty, target.ID)
		delete(a.probes, target.ID)
		delete(a.probeErrs, target.ID)
		a.machineID = target.ID
		a.machineTab = machineTabOverview
		a.page = pageMachine
		a.record("package", "success", "已从快照恢复实例 "+target.Name, art.Name)
		a.toast(components.ToastSuccess, target.Name+" 已从快照恢复", "内存与后台进程已继续；网络连接已重置。")
		a.ensureProbe(target.ID)
	})
}
