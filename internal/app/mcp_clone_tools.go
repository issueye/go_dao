package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"
	"vessel/internal/mcp"

	"vessel/internal/formatx"
)

type cloneArgs struct {
	Instance string `json:"instance"`
	Name     string `json:"name,omitempty"`
}

type restoreArgs struct {
	Artifact string `json:"artifact"`
	AsNew    bool   `json:"as_new,omitempty"`
}

func (b *mcpBackend) registerCloneTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_clone_instance", Title: "克隆实例",
		Description: "复制一个实例的配置（镜像、内存、网络、环境变量、出站规则、文件夹映射）为新实例并启动。别名不复制，固定 IP 重新分配，端口映射改用自动宿主端口；guest 文件系统状态不复制，需要内存状态请用快照恢复。name 省略时自动生成 <原名>-copy。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("源实例名称或 ID"),
			"name":     mcp.PropString("可选新实例名称；省略时自动生成"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *cloneArgs) (any, error) {
			return b.cloneInstance(ctx, args.Instance, args.Name)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_restore_snapshot", Title: "恢复内存快照", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "把 .snap 快照产物恢复运行：默认恢复到源实例（先停止其当前运行），as_new=true 时克隆配置恢复为新实例。内存与后台进程继续，网络连接重置。artifact 可用产物名称、ID 或路径（vessel_list_artifacts 查询）。",
		InputSchema: mcp.SchemaObject([]string{"artifact"}, map[string]any{
			"artifact": mcp.PropString("快照产物名称、ID 或路径"),
			"as_new":   mcp.PropBool("true 时恢复为新实例，默认 false 恢复到源实例"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *restoreArgs) (any, error) {
			return b.restoreSnapshot(ctx, args.Artifact, args.AsNew)
		}),
	})
}

func (b *mcpBackend) cloneInstance(ctx context.Context, identifier, name string) (any, error) {
	a := b.app
	var err error
	var spec core.MachineSpec
	var srcName, key string
	if uiErr := b.onUI(func() {
		src, resolveErr := core.ResolveMachine(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		srcName = src.Name
		cloneName := strings.TrimSpace(name)
		if cloneName == "" {
			cloneName = core.SuggestedCloneName(&a.state, src.Name+"-copy")
		}
		clone, cloneErr := core.CloneMachineSpec(&a.state, *src, cloneName)
		if cloneErr != nil {
			err = cloneErr
			return
		}
		spec = clone
		a.state.Machines = append(a.state.Machines, clone)
		a.saveState()
		key = "clone:" + src.ID
		a.jobs[key] = true
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	defer b.finishMachineJob(key)
	workCtx, cancel := mcpTimeout(ctx, 5*time.Minute)
	defer cancel()
	if _, startErr := a.engine.Start(workCtx, cloneMachineSpec(spec)); startErr != nil {
		_ = b.onUI(func() {
			a.record("machine", "error", "克隆实例 "+spec.Name+" 启动失败", startErr.Error())
			a.toast(components.ToastError, "克隆已创建但启动失败", formatx.ShortErr(startErr, 200))
			a.refresh()
		})
		return nil, fmt.Errorf("克隆实例 %s 已创建但启动失败: %w", spec.Name, startErr)
	}
	var view mcpInstanceView
	_ = b.onUI(func() {
		a.record("machine", "success", "已克隆实例 "+srcName+" 为 "+spec.Name, spec.ImageText())
		a.toast(components.ToastSuccess, spec.Name+" 已启动", "实例克隆完成。")
		if m := a.machine(spec.ID); m != nil {
			view = a.instanceViewOnUI(m)
		}
		a.refresh()
	})
	return map[string]any{"instance": view}, nil
}

func (b *mcpBackend) restoreSnapshot(ctx context.Context, identifier string, asNew bool) (any, error) {
	a := b.app
	var err error
	var spec core.MachineSpec
	var art core.Artifact
	var key string
	if uiErr := b.onUI(func() {
		found := false
		for _, candidate := range a.state.Artifacts {
			if candidate.Kind != core.KindSnapshot {
				continue
			}
			if candidate.ID == identifier || candidate.Name == identifier || candidate.Path == identifier {
				art, found = candidate, true
				break
			}
		}
		if !found {
			err = fmt.Errorf("找不到快照产物 %q（可用 vessel_list_artifacts 查询）", identifier)
			return
		}
		src := a.machine(art.MachineID)
		if src == nil {
			err = fmt.Errorf("快照 %s 的源实例已不存在，无法确定镜像与配置", art.Name)
			return
		}
		if asNew {
			name := core.SuggestedCloneName(&a.state, src.Name+"-restored")
			clone, cloneErr := core.CloneMachineSpec(&a.state, *src, name)
			if cloneErr != nil {
				err = cloneErr
				return
			}
			spec = clone
			a.state.Machines = append(a.state.Machines, clone)
			a.saveState()
		} else {
			if a.machineBusy(src.ID) {
				err = fmt.Errorf("实例 %s 正在执行另一个操作，请稍后重试", src.Name)
				return
			}
			spec = *src
		}
		key = "restore:" + art.ID
		if a.jobs[key] {
			err = fmt.Errorf("快照 %s 的恢复任务正在进行", art.Name)
			return
		}
		a.jobs[key] = true
		a.dropTerminalSession(spec.ID)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	defer b.finishMachineJob(key)
	workCtx, cancel := mcpTimeout(ctx, 5*time.Minute)
	defer cancel()
	if !asNew {
		if stopErr := a.engine.Stop(spec.ID); stopErr != nil {
			return nil, fmt.Errorf("停止实例 %s 失败: %w", spec.Name, stopErr)
		}
	}
	if _, restoreErr := a.engine.RestoreSnapshot(workCtx, cloneMachineSpec(spec), art.Path); restoreErr != nil {
		_ = b.onUI(func() {
			a.record("package", "error", "恢复快照到 "+spec.Name+" 失败", restoreErr.Error())
			a.toast(components.ToastError, "恢复快照失败", formatx.ShortErr(restoreErr, 200))
			a.refresh()
		})
		return nil, fmt.Errorf("恢复快照 %s 失败: %w", art.Name, restoreErr)
	}
	var view mcpInstanceView
	_ = b.onUI(func() {
		delete(a.dirty, spec.ID)
		delete(a.probes, spec.ID)
		delete(a.probeErrs, spec.ID)
		a.record("package", "success", "已从快照恢复实例 "+spec.Name, art.Name)
		a.toast(components.ToastSuccess, spec.Name+" 已从快照恢复", "内存与后台进程已继续。")
		if m := a.machine(spec.ID); m != nil {
			view = a.instanceViewOnUI(m)
		}
		a.refresh()
	})
	return map[string]any{"instance": view, "artifact": art.Name}, nil
}
