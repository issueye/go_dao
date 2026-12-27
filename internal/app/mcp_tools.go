package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"

	"vessel/internal/core"
	"vessel/internal/mcp"
)

type emptyArgs struct{}

func newVesselMCPServer(a *app) *mcp.Server {
	backend := &mcpBackend{app: a}
	server := mcp.NewServer(mcp.Implementation{
		Name: "vessel", Title: "Vessel Linux 运行时", Version: core.AppVersion,
	}, mcp.ServerInstructions)
	backend.registerReadTools(server)
	backend.registerLifecycleTools(server)
	backend.registerConfigTools(server)
	backend.registerPackageTools(server)
	backend.registerCloneTools(server)
	backend.registerFileTools(server)
	backend.registerSpecTools(server)
	backend.registerTemplateTools(server)
	server.AddResource(mcp.Resource{
		URI: "vessel://guide", Name: "Vessel MCP 使用指南",
		Description: "面向模型的操作说明、工具工作流、错误处理与本地安全边界。",
		MIMEType:    "text/markdown",
		Read: func(context.Context) (string, error) {
			return mcp.Guide, nil
		},
	})
	return server
}

func toolHandler[T any](fn func(context.Context, *T) (any, error)) mcp.HandlerFunc {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		return decodeMCPArgs(ctx, raw, fn)
	}
}

func (b *mcpBackend) registerReadTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_get_overview", Title: "Vessel 工作区概览", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "查看 Vessel 版本、工作区目录、OCI 镜像加速地址、MCP 服务状态，以及实例/网络/产物数量。开始操作前可用它确认工作区和运行服务。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(ctx context.Context, _ *emptyArgs) (any, error) {
			return b.getOverview(ctx)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_list_instances", Title: "列出 Linux 实例", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "列出工作区中的所有 Linux 实例，包括配置、运行状态、固定 IP、生效的出站规则、端口映射和实时 CPU/内存/磁盘采样。默认包含已停止的实例。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(_ context.Context, _ *emptyArgs) (any, error) {
			return b.listInstances()
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_get_instance", Title: "查看 Linux 实例详情", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "按实例名称（不区分大小写）或 ID 查看一个实例的完整配置与实时状态，包括内嵌启动命令的退出码与输出、实时资源、端口实际监听地址，以及是否需要重启来应用改动。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID，例如 http-server-01 或 m-xxxx"),
		}),
		Handler: toolHandler(func(_ context.Context, args *instanceArgs) (any, error) {
			return b.getInstance(args.Instance)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_list_networks", Title: "列出内部网络", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "列出所有内部网络：子网、网络总出站防火墙、成员及其固定 IP/运行状态。也包含默认网络 default。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(_ context.Context, _ *emptyArgs) (any, error) {
			return b.listNetworks()
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_list_images", Title: "列出本地镜像缓存", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "列出已经拉取并转换为 linux/arm64 可启动格式的 OCI 镜像缓存条目。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(_ context.Context, _ *emptyArgs) (any, error) {
			return b.listImages()
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_list_artifacts", Title: "列出打包产物", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "列出工作区产物（.img 导出的镜像、.snap 内存快照、.vesselpack 运行时包），包含路径、大小、来源实例以及文件当前是否存在。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(_ context.Context, _ *emptyArgs) (any, error) {
			return b.listArtifacts()
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_get_activity", Title: "查看操作动态", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "读取工作区最近的操作记录（最新在前），可用于确认 MCP 调用对桌面界面与持久化状态的影响。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{
			"limit": mcp.PropInt("最多返回的记录条数，默认 20，范围 1–100", 1, 100),
		}),
		Handler: toolHandler(func(_ context.Context, args *activityArgs) (any, error) {
			return b.getActivity(args.Limit)
		}),
	})
}

type instanceArgs struct {
	Instance string `json:"instance"`
}

type activityArgs struct {
	Limit int `json:"limit,omitempty"`
}

func (b *mcpBackend) getOverview(ctx context.Context) (any, error) {
	images, err := b.app.engine.Images()
	if err != nil {
		return nil, err
	}
	status := b.app.mcpStatus()
	var out map[string]any
	err = b.onUI(func() {
		a := b.app
		running := 0
		instances := make([]map[string]any, 0, len(a.state.Machines))
		for i := range a.state.Machines {
			m := &a.state.Machines[i]
			isRunning := a.engine.Running(m.ID)
			if isRunning {
				running++
			}
			instances = append(instances, map[string]any{
				"id": m.ID, "name": m.Name, "running": isRunning, "ip_address": m.IPAddress,
			})
		}
		registry := a.engine.Registry()
		mcpInfo := map[string]any{
			"enabled": a.state.MCP.Enabled, "running": status.Running, "port": a.state.MCP.Port,
			"endpoint": b.configuredMCPEndpoint(status), "error": status.Error,
		}
		out = map[string]any{
			"app": core.AppName, "version": core.AppVersion, "platform": runtime.GOOS + "/" + runtime.GOARCH,
			"workspace": filepath.Dir(a.store.Path), "images_dir": a.engine.Options().ImagesDir,
			"artifacts_dir": a.engine.Options().ArtifactsDir, "registry": registry,
			"mcp": mcpInfo,
			"totals": map[string]any{
				"instances": len(a.state.Machines), "running_instances": running,
				"networks": len(a.state.Networks), "cached_images": len(images),
				"artifacts": len(a.state.Artifacts), "build_recipes": len(a.state.BuildRecipes),
				"build_records": len(a.state.BuildRecords),
			},
			"instances": instances,
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (b *mcpBackend) configuredMCPEndpoint(status mcpRuntimeStatus) string {
	if status.Running && status.Endpoint != "" {
		return status.Endpoint
	}
	return b.app.mcpConfiguredEndpoint()
}

func (b *mcpBackend) listInstances() (any, error) {
	var out map[string]any
	err := b.onUI(func() {
		a := b.app
		views := make([]mcpInstanceView, 0, len(a.state.Machines))
		running := 0
		for i := range a.state.Machines {
			m := &a.state.Machines[i]
			view := a.instanceViewOnUI(m)
			if view.Running {
				running++
			}
			views = append(views, view)
		}
		out = map[string]any{"instances": views, "total": len(views), "running": running}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (b *mcpBackend) getInstance(identifier string) (any, error) {
	var out map[string]any
	var err error
	uiErr := b.onUI(func() {
		a := b.app
		m, resolveErr := core.ResolveMachine(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		out = map[string]any{"instance": a.instanceViewOnUI(m)}
	})
	if uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (b *mcpBackend) listNetworks() (any, error) {
	var out map[string]any
	err := b.onUI(func() {
		a := b.app
		views := make([]mcpNetworkView, 0, len(a.state.Networks))
		for i := range a.state.Networks {
			views = append(views, a.networkViewOnUI(&a.state.Networks[i]))
		}
		out = map[string]any{"networks": views, "total": len(views)}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (b *mcpBackend) listImages() (any, error) {
	images, err := b.app.engine.Images()
	if err != nil {
		return nil, err
	}
	views := make([]mcpImageView, 0, len(images))
	for _, info := range images {
		views = append(views, mcpImageViewOf(info))
	}
	return map[string]any{"images": views, "total": len(views)}, nil
}

func (b *mcpBackend) listArtifacts() (any, error) {
	var copied []core.Artifact
	if err := b.onUI(func() {
		copied = append([]core.Artifact(nil), b.app.state.Artifacts...)
	}); err != nil {
		return nil, err
	}
	views := make([]mcpArtifactView, 0, len(copied))
	for _, art := range copied {
		views = append(views, mcpArtifactViewOf(art))
	}
	return map[string]any{"artifacts": views, "total": len(views)}, nil
}

func (b *mcpBackend) getActivity(limit int) (any, error) {
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("limit 必须在 1–100 之间")
	}
	var out map[string]any
	err := b.onUI(func() {
		all := b.app.state.Activity
		n := min(limit, len(all))
		items := append([]core.Activity{}, all[:n]...)
		out = map[string]any{"activity": items, "returned": len(items), "total": len(all), "limit": limit}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
