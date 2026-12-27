package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"
	"vessel/internal/mcp"

	"vessel/internal/formatx"
)

func (b *mcpBackend) registerLifecycleTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_create_instance", Title: "创建 Linux 实例",
		Description: "新建一个 Linux 实例并默认立即启动。可用内置 go-linux 基础系统，或指定 OCI 镜像（必须含 linux/arm64），也可用 build_id 从 Vesselfile 构建结果创建。未指定 network 时加入 default；传入 network:\"\" 或 \"none\" 可创建不联网实例。start:false 仅保存配置不启动。",
		InputSchema: mcp.SchemaObject([]string{"name"}, map[string]any{
			"name":      mcp.PropString("实例名称，同时作为内部网络主机名；以字母或数字开头，可含 . _ -，最长 63 字符，工作区内唯一"),
			"image":     mcp.PropString("可选 OCI 镜像引用，如 alpine:3.22；留空使用内置 go-linux 基础系统"),
			"build_id":  mcp.PropString("可选 Vesselfile 构建记录 ID（vessel_build_image 返回的 build_id）；与 image 互斥"),
			"memory_mb": mcp.PropInt("内存配额（MB），默认 256，可选 256–2048", 256, 2048),
			"network":   mcp.PropString("可选内部网络名称或 ID，默认 default；空字符串或 none 表示不接入网络"),
			"networks":  mcp.PropStringArray("可选附加内部网络名称或 ID 列表，实例同时加入这些网络"),
			"aliases":   mcp.PropStringArray("可选内部网络别名列表，例如 [\"db\", \"postgres\"]"),
			"env":       mcp.PropStringArray("可选实例环境变量列表，每项 KEY=value，例如 [\"APP_ENV=production\", \"PORT=8080\"]；会覆盖镜像 ENV，修改后重启生效"),
			"jit":       mcp.PropStringEnum("可选处理器加速模式；auto 是默认（arm64 Linux/macOS 宿主启用 BasicBlock JIT，其他宿主解释执行），no 强制解释执行，region/basic 仅在 arm64 Linux/macOS 宿主可能生效", "auto", "no", "region", "basic"),
			"start":     mcp.PropBool("是否创建后立即启动，默认 true。false 时只保存实例配置，稍后可用 vessel_start_instance 启动"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *createInstanceArgs) (any, error) {
			return b.createInstance(ctx, args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_start_instance", Title: "启动 Linux 实例", Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
		Description: "启动一个已保存但未运行的 Linux 实例，等待内核与内嵌 ENTRYPOINT/CMD 启动完成，返回最新状态。实例已在运行时直接返回当前状态。镜像未缓存时可能自动拉取，耗时较长；可被取消通知中断。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *instanceArgs) (any, error) {
			return b.startInstance(ctx, args.Instance)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_stop_instance", Title: "停止 Linux 实例", Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: true},
		Description: "停止一个正在运行的实例，释放其内核、内存、PTY 与宿主端口，但保留实例配置、固定 IP 和产物。已停止时直接返回 stopped 状态。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *instanceArgs) (any, error) {
			return b.stopInstance(args.Instance)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_restart_instance", Title: "重启 Linux 实例",
		Description: "停止后重新启动实例，使网络规则、端口、文件夹映射和镜像启动命令重新生效。停止的实例也可用它启动。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *instanceArgs) (any, error) {
			return b.restartInstance(ctx, args.Instance)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_delete_instance", Title: "删除 Linux 实例", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "停止并永久删除一个实例的工作区记录。已生成的 .img/.snap/.vesselpack 产物与镜像缓存保留。此操作不可撤销。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID"),
		}),
		Handler: toolHandler(func(_ context.Context, args *instanceArgs) (any, error) {
			return b.deleteInstance(args.Instance)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_exec", Title: "在实例中执行命令",
		Description: "在运行中的 Linux 实例内用 /bin/sh -c 执行非交互命令并等待结束，返回 stdout、stderr、exit_code。命令非零退出不是 MCP 工具错误；超时、实例未运行或执行失败才是 isError。每次调用是独立进程，不保留 cd/环境变量；输出上限约 1 MiB；实时交互请用桌面终端。",
		InputSchema: mcp.SchemaObject([]string{"instance", "command"}, map[string]any{
			"instance":        mcp.PropString("运行中的实例名称或 ID"),
			"command":         mcp.PropString("交给 /bin/sh -c 执行的命令，例如 uname -a 或 cat /etc/os-release"),
			"timeout_seconds": mcp.PropInt("命令超时秒数，默认 30，范围 1–600", 1, 600),
		}),
		Handler: toolHandler(func(ctx context.Context, args *execArgs) (any, error) {
			return b.execInInstance(ctx, args)
		}),
	})
}

type createInstanceArgs struct {
	Name     string   `json:"name"`
	Image    string   `json:"image,omitempty"`
	BuildID  string   `json:"build_id,omitempty"`
	MemoryMB int      `json:"memory_mb,omitempty"`
	Network  *string  `json:"network,omitempty"`
	Networks []string `json:"networks,omitempty"`
	Aliases  []string `json:"aliases,omitempty"`
	Env      []string `json:"env,omitempty"`
	JIT      string   `json:"jit,omitempty"`
	Start    *bool    `json:"start,omitempty"`
}

type execArgs struct {
	Instance       string `json:"instance"`
	Command        string `json:"command"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

func (b *mcpBackend) finishMachineJob(keys ...string) {
	if len(keys) == 0 {
		return
	}
	_ = b.onUI(func() {
		for _, key := range keys {
			delete(b.app.jobs, key)
		}
		b.app.refresh()
	})
}

func validateImageReference(ref string) error {
	if len(ref) > 512 || strings.ContainsAny(ref, " \t\r\n") {
		return errors.New("镜像引用无效：请输入不含空白的 OCI 引用，例如 alpine:3.22")
	}
	return nil
}

func (b *mcpBackend) createInstance(ctx context.Context, args *createInstanceArgs) (any, error) {
	name := strings.TrimSpace(args.Name)
	imageRef := strings.TrimSpace(args.Image)
	buildID := strings.TrimSpace(args.BuildID)
	if imageRef != "" && buildID != "" {
		return nil, errors.New("image 与 build_id 只能指定一个")
	}
	if imageRef != "" {
		if err := validateImageReference(imageRef); err != nil {
			return nil, err
		}
	}
	memoryMB := args.MemoryMB
	if memoryMB == 0 {
		memoryMB = 256
	}
	if memoryMB < 256 || memoryMB > 2048 {
		return nil, errors.New("memory_mb 必须在 256–2048 之间")
	}
	jit := strings.TrimSpace(args.JIT)
	switch jit {
	case "", "auto":
		jit = ""
	case "no", "region", "basic":
	default:
		return nil, fmt.Errorf("jit 必须是 auto、no、region 或 basic，得到 %q", args.JIT)
	}
	aliases, err := core.ParseAliases(strings.Join(args.Aliases, " "))
	if err != nil {
		return nil, err
	}
	if err := core.ValidateEnv(args.Env); err != nil {
		return nil, fmt.Errorf("env 无效: %w", err)
	}
	start := true
	if args.Start != nil {
		start = *args.Start
	}

	a := b.app
	var spec core.MachineSpec
	var validationErr error
	reserved := false
	if err := b.onUI(func() {
		if a.jobs["create"] {
			validationErr = errors.New("已有另一个创建实例任务正在进行，请稍后重试")
			return
		}
		if err := core.ValidateMachineName(name, &a.state, ""); err != nil {
			validationErr = err
			return
		}
		networkID := ""
		if args.Network == nil {
			networkID = core.DefaultNetworkID
			if a.state.FindNetwork(networkID) == nil {
				validationErr = errors.New("默认内部网络不存在，请显式指定 network")
				return
			}
		} else {
			raw := strings.TrimSpace(*args.Network)
			if raw != "" && !strings.EqualFold(raw, "none") {
				n, err := core.ResolveNetwork(&a.state, raw)
				if err != nil {
					validationErr = err
					return
				}
				networkID = n.ID
			}
		}
		var extras []core.NetworkAttachment
		for _, raw := range args.Networks {
			n, err := core.ResolveNetwork(&a.state, raw)
			if err != nil {
				validationErr = err
				return
			}
			if n.ID == networkID {
				validationErr = errors.New("networks 不能重复主网络")
				return
			}
			extras = append(extras, core.NetworkAttachment{NetworkID: n.ID})
		}
		now := time.Now()
		spec = core.MachineSpec{
			ID: core.NewID("m"), Name: name, ImageRef: imageRef, MemoryMB: memoryMB, JIT: jit,
			NetworkID: networkID, ExtraNetworks: extras, Aliases: aliases, Env: append([]string(nil), args.Env...), CreatedAt: now,
		}
		if buildID != "" {
			rec := a.buildRecordByID(buildID)
			if rec == nil || rec.Status != "success" || rec.ImageFile == "" {
				validationErr = errors.New("选择的构建结果不存在或没有成功镜像：" + buildID)
				return
			}
			spec.ImageFile = rec.ImageFile
			spec.ImageLabel = "构建：" + rec.ID
			if recipe := a.buildRecipeByID(rec.RecipeID); recipe != nil {
				spec.ImageLabel = "构建：" + recipe.Name
			}
		}
		if err := core.AssignMachineAddress(&a.state, &spec); err != nil {
			validationErr = err
			return
		}
		a.state.Machines = append(a.state.Machines, spec)
		a.jobs["create"] = true
		a.jobs["start:"+spec.ID] = true
		reserved = true
		a.saveState()
		a.refresh()
	}); err != nil {
		return nil, err
	}
	if validationErr != nil {
		return nil, validationErr
	}
	if !reserved {
		return nil, errUIUnavailable
	}
	keys := []string{"create", "start:" + spec.ID}
	defer b.finishMachineJob(keys...)
	if !start {
		var view mcpInstanceView
		if err := b.onUI(func() {
			for _, key := range keys {
				delete(a.jobs, key)
			}
			a.record("machine", "success", "已创建实例 "+spec.Name,
				spec.ImageText()+" · "+b.app.networkDisplay(spec.NetworkID)+" · 未启动")
			a.toast(components.ToastSuccess, spec.Name+" 已创建", "实例尚未启动，可稍后调用 vessel_start_instance。")
			view = a.instanceViewOnUI(&a.state.Machines[len(a.state.Machines)-1])
			a.refresh()
		}); err != nil {
			return nil, err
		}
		return map[string]any{"instance": view, "started": false}, nil
	}

	workCtx, cancel := mcpTimeout(ctx, 5*time.Minute)
	defer cancel()
	_, startErr := a.engine.Start(workCtx, cloneMachineSpec(spec))
	if startErr != nil {
		_ = b.onUI(func() {
			for _, key := range keys {
				delete(a.jobs, key)
			}
			a.record("machine", "error", "启动 "+spec.Name+" 失败", startErr.Error())
			a.toast(components.ToastError, "启动失败", formatx.ShortErr(startErr, 180))
			a.refresh()
		})
		return nil, fmt.Errorf("实例 %s 的配置已保存，但启动失败: %w；可在修复后调用 vessel_start_instance 重试", spec.Name, startErr)
	}
	var view mcpInstanceView
	if err := b.onUI(func() {
		for _, key := range keys {
			delete(a.jobs, key)
		}
		m := a.machine(spec.ID)
		delete(a.dirty, spec.ID)
		delete(a.probes, spec.ID)
		delete(a.probeErrs, spec.ID)
		a.record("machine", "success", "创建并启动实例 "+spec.Name,
			fmt.Sprintf("%s · %d MB · 网络 %s", spec.ImageText(), spec.MemoryMB, a.networkDisplay(spec.NetworkID)))
		a.toast(components.ToastSuccess, spec.Name+" 已启动", "已创建一台新的 Linux 实例，可以连接终端或调用 vessel_exec。")
		if m != nil {
			view = a.instanceViewOnUI(m)
			a.ensureProbe(spec.ID)
		}
		a.refresh()
	}); err != nil {
		return nil, err
	}
	return map[string]any{"instance": view, "started": true}, nil
}

func (b *mcpBackend) startInstance(ctx context.Context, identifier string) (any, error) {
	a := b.app
	var spec core.MachineSpec
	var err error
	already := false
	reserved := false
	key := ""
	if uiErr := b.onUI(func() {
		var m *core.MachineSpec
		m, err = core.ResolveMachine(&a.state, identifier)
		if err != nil {
			return
		}
		if a.machineBusy(m.ID) {
			err = fmt.Errorf("实例 %s 正在执行另一个操作，请稍后重试", m.Name)
			return
		}
		if a.engine.Running(m.ID) {
			already = true
			spec = cloneMachineSpec(*m)
			return
		}
		key = "start:" + m.ID
		a.jobs[key] = true
		reserved = true
		a.dropTerminalSession(m.ID)
		spec = cloneMachineSpec(*m)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	if already {
		var view mcpInstanceView
		if uiErr := b.onUI(func() {
			if m := a.machine(spec.ID); m != nil {
				view = a.instanceViewOnUI(m)
			}
		}); uiErr != nil {
			return nil, uiErr
		}
		return map[string]any{"instance": view, "started": true, "already_running": true}, nil
	}
	if !reserved {
		return nil, errUIUnavailable
	}
	defer b.finishMachineJob(key)

	workCtx, cancel := mcpTimeout(ctx, 5*time.Minute)
	defer cancel()
	_, startErr := a.engine.Start(workCtx, cloneMachineSpec(spec))
	if startErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			a.record("machine", "error", "启动 "+spec.Name+" 失败", startErr.Error())
			a.toast(components.ToastError, "启动失败", formatx.ShortErr(startErr, 180))
			a.refresh()
		})
		return nil, fmt.Errorf("启动实例 %s 失败: %w", spec.Name, startErr)
	}
	var view mcpInstanceView
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		delete(a.dirty, spec.ID)
		delete(a.probes, spec.ID)
		delete(a.probeErrs, spec.ID)
		a.record("machine", "success", "已启动实例 "+spec.Name, spec.ImageText())
		a.toast(components.ToastSuccess, spec.Name+" 已启动", "Linux 实例正在运行。")
		if m := a.machine(spec.ID); m != nil {
			view = a.instanceViewOnUI(m)
			a.ensureProbe(spec.ID)
		}
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	return map[string]any{"instance": view, "started": true, "already_running": false}, nil
}

func (b *mcpBackend) stopInstance(identifier string) (any, error) {
	a := b.app
	var view mcpInstanceView
	var err error
	already := false
	reserved := false
	key := ""
	id := ""
	name := ""
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		id, name = m.ID, m.Name
		if a.machineBusy(id) {
			err = fmt.Errorf("实例 %s 正在执行另一个操作，请稍后重试", name)
			return
		}
		if !a.engine.Running(id) {
			already = true
			view = a.instanceViewOnUI(m)
			return
		}
		key = "stop:" + id
		a.jobs[key] = true
		reserved = true
		a.dropTerminalSession(id)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	if already {
		return map[string]any{"instance": view, "running": false, "already_stopped": true}, nil
	}
	if !reserved {
		return nil, errUIUnavailable
	}
	defer b.finishMachineJob(key)
	stopErr := a.engine.Stop(id)
	if stopErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			a.record("machine", "error", "停止 "+name+" 失败", stopErr.Error())
			a.toast(components.ToastError, "停止失败", formatx.ShortErr(stopErr, 180))
			a.refresh()
		})
		return nil, fmt.Errorf("停止实例 %s 失败: %w", name, stopErr)
	}
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		delete(a.probes, id)
		delete(a.probeErrs, id)
		delete(a.dirty, id)
		a.record("machine", "info", "已停止实例 "+name, "内存与进程已释放；配置仍保留在工作区。")
		a.toast(components.ToastInfo, name+" 已停止", "配置已保留，可随时再次启动。")
		if m := a.machine(id); m != nil {
			view = a.instanceViewOnUI(m)
		}
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	return map[string]any{"instance": view, "running": false, "already_stopped": false}, nil
}

func (b *mcpBackend) restartInstance(ctx context.Context, identifier string) (any, error) {
	a := b.app
	var spec core.MachineSpec
	var err error
	reserved := false
	key := ""
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		if a.machineBusy(m.ID) {
			err = fmt.Errorf("实例 %s 正在执行另一个操作，请稍后重试", m.Name)
			return
		}
		key = "restart:" + m.ID
		a.jobs[key] = true
		reserved = true
		a.dropTerminalSession(m.ID)
		spec = cloneMachineSpec(*m)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	if !reserved {
		return nil, errUIUnavailable
	}
	defer b.finishMachineJob(key)

	workCtx, cancel := mcpTimeout(ctx, 5*time.Minute)
	defer cancel()
	restartErr := a.engine.Stop(spec.ID)
	if restartErr == nil {
		_, restartErr = a.engine.Start(workCtx, cloneMachineSpec(spec))
	}
	if restartErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			a.record("machine", "error", "重启 "+spec.Name+" 失败", restartErr.Error())
			a.toast(components.ToastError, "重启失败", formatx.ShortErr(restartErr, 180))
			a.refresh()
		})
		return nil, fmt.Errorf("重启实例 %s 失败: %w", spec.Name, restartErr)
	}
	var view mcpInstanceView
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		delete(a.dirty, spec.ID)
		delete(a.probes, spec.ID)
		delete(a.probeErrs, spec.ID)
		a.record("machine", "success", "已重启实例 "+spec.Name, "网络策略与端口映射已重新应用。")
		a.toast(components.ToastSuccess, spec.Name+" 已重启", "新配置已生效。")
		if m := a.machine(spec.ID); m != nil {
			view = a.instanceViewOnUI(m)
			a.ensureProbe(spec.ID)
		}
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	return map[string]any{"instance": view, "running": true, "restarted": true}, nil
}

func (b *mcpBackend) deleteInstance(identifier string) (any, error) {
	a := b.app
	var err error
	id, name := "", ""
	reserved := false
	key := ""
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		id, name = m.ID, m.Name
		if a.machineBusy(id) {
			err = fmt.Errorf("实例 %s 正在执行另一个操作，请稍后重试", name)
			return
		}
		key = "delete:" + id
		a.jobs[key] = true
		reserved = true
		a.dropTerminalSession(id)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	if !reserved {
		return nil, errUIUnavailable
	}
	defer b.finishMachineJob(key)
	stopErr := a.engine.Stop(id)
	if stopErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			a.record("machine", "error", "删除 "+name+" 失败", stopErr.Error())
			a.toast(components.ToastError, "删除失败", formatx.ShortErr(stopErr, 180))
			a.refresh()
		})
		return nil, fmt.Errorf("删除实例 %s 失败: %w", name, stopErr)
	}
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		a.removeMachineRecord(id)
		a.record("machine", "warning", "已删除实例 "+name, "实例内存与配置已从工作区移除。")
		a.toast(components.ToastInfo, name+" 已删除", "已保存的打包产物不受影响。")
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	return map[string]any{"deleted": true, "id": id, "name": name}, nil
}

func (b *mcpBackend) execInInstance(ctx context.Context, args *execArgs) (any, error) {
	if strings.TrimSpace(args.Command) == "" {
		return nil, errors.New("命令不能为空（command）")
	}
	timeoutSeconds := args.TimeoutSeconds
	if timeoutSeconds == 0 {
		timeoutSeconds = 30
	}
	if timeoutSeconds < 1 || timeoutSeconds > 600 {
		return nil, errors.New("timeout_seconds 必须在 1–600 之间")
	}
	a := b.app
	var id, name string
	var err error
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, args.Instance)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		id, name = m.ID, m.Name
		if !a.engine.Running(id) {
			err = fmt.Errorf("实例 %s 未运行；请先调用 vessel_start_instance", name)
		}
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	execCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	res, execErr := a.engine.Exec(execCtx, id, args.Command)
	if execErr != nil {
		if errors.Is(execCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, fmt.Errorf("命令在实例 %s 中超过 %d 秒未完成: %w", name, timeoutSeconds, execErr)
		}
		return nil, fmt.Errorf("在实例 %s 中执行命令失败: %w", name, execErr)
	}
	return map[string]any{
		"stdout": res.Stdout, "stderr": res.Stderr, "exit_code": res.ExitCode,
		"duration_ms": res.Duration.Milliseconds(), "truncated": res.Truncated,
	}, nil
}
