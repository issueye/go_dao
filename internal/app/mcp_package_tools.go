package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"
	"vessel/internal/mcp"

	"vessel/internal/formatx"
)

func (b *mcpBackend) registerPackageTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_pull_image", Title: "拉取 OCI 镜像", Annotations: &mcp.ToolAnnotations{OpenWorldHint: true},
		Description: "从注册表拉取镜像的 linux/arm64 变体并转换为 Vessel 可启动的本地缓存。Docker Hub 引用受 vessel_set_registry 的拉取地址影响；需要联网，可能耗时较长，可取消。",
		InputSchema: mcp.SchemaObject([]string{"image"}, map[string]any{
			"image": mcp.PropString("OCI 镜像引用，例如 alpine:3.22、redis:7-alpine、ghcr.io/owner/name:tag"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *imageArgs) (any, error) {
			return b.pullImage(ctx, args.Image)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_remove_image", Title: "从缓存移除镜像", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "按引用或缓存 ID 从本地 OCI 镜像缓存移除一个镜像。运行中的实例保持自己的已打开句柄；之后再次启动可能需要重新拉取。不会删除 .img 打包产物。",
		InputSchema: mcp.SchemaObject([]string{"image"}, map[string]any{
			"image": mcp.PropString("镜像引用或缓存 ID（可用 vessel_list_images 查询）"),
		}),
		Handler: toolHandler(func(_ context.Context, args *imageArgs) (any, error) {
			return b.removeImage(args.Image)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_import_image", Title: "导入本地镜像",
		Description: "从宿主本地路径导入镜像到缓存：docker save / podman save 的 tar、OCI 布局目录，或 Vessel 导出的 .img。只接受 linux/arm64 变体。ref 省略时按文件名生成 <名称>:imported；导入后可用该引用创建实例。",
		InputSchema: mcp.SchemaObject([]string{"path"}, map[string]any{
			"path": mcp.PropString("宿主上的本地镜像文件或 OCI 布局目录绝对路径"),
			"ref":  mcp.PropString("可选导入引用，例如 my-alpine:3.22"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *importImageArgs) (any, error) {
			return b.importImage(ctx, args.Path, args.Ref)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_tag_image", Title: "给缓存镜像打标签",
		Description: "给本地缓存镜像添加一个新引用（类似 docker tag），之后可用新引用创建实例或导出。",
		InputSchema: mcp.SchemaObject([]string{"image", "ref"}, map[string]any{
			"image": mcp.PropString("已有镜像引用或缓存 ID"),
			"ref":   mcp.PropString("新引用，例如 my-alpine:latest"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *tagImageArgs) (any, error) {
			return b.tagImage(ctx, args.Image, args.Ref)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_prune_images", Title: "清理未使用镜像", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "移除本地缓存中未被任何实例或构建配方引用的镜像，返回移除列表与释放字节数。运行中实例的已打开句柄不受影响。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(ctx context.Context, args *struct{}) (any, error) {
			return b.pruneImages(ctx)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_snapshot_instance", Title: "创建实例内存快照",
		Description: "为运行中的实例创建完整内存快照并写入工作区 artifacts 目录（.snap 产物），返回产物路径与大小。快照只可由相同构建版本的 go-linux 读取；外部镜像、挂载与网络连接不进入快照。实例停止时拒绝。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("运行中的实例名称或 ID"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *instanceArgs) (any, error) {
			return b.snapshotInstance(ctx, args.Instance)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_pack_runtime", Title: "生成运行时包",
		Description: "把一个实例的配置和（如使用 OCI 镜像）镜像文件封装成可携带的 .vesselpack ZIP，写入 artifacts 目录并记录为产物。实例可运行或已停止；宿主文件夹映射不会进入包，网络 IP 在导入时重新分配。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *instanceArgs) (any, error) {
			return b.packRuntime(ctx, args.Instance)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_export_image", Title: "导出缓存镜像为 .img",
		Description: "把本地缓存中已转换的镜像导出为单个 .img 产物并记录到产物列表。可用引用或缓存 ID 指定；不会从网络拉取。",
		InputSchema: mcp.SchemaObject([]string{"image"}, map[string]any{
			"image": mcp.PropString("已缓存的镜像引用或缓存 ID（可用 vessel_list_images 查询）"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *imageArgs) (any, error) {
			return b.exportImage(ctx, args.Image)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_build_image", Title: "用 Vesselfile 构建镜像", Annotations: &mcp.ToolAnnotations{OpenWorldHint: true},
		Description: "保存（同名配方则更新）并用 Vesselfile 在一次性 Linux 构建机里构建新 OCI 镜像，生成可追溯的构建记录并返回 build_id；可把 build_id 传给 vessel_create_instance。Vesselfile 支持 FROM、ARG、ENV、WORKDIR、RUN、COPY、USER、EXPOSE、CMD、ENTRYPOINT。默认不允许构建期外网；FROM 非 vessel-base 可能需要访问注册表。构建可能耗时较长，可取消；失败时错误文本包含记录 ID 与日志尾部。",
		InputSchema: mcp.SchemaObject([]string{"name", "vesselfile"}, map[string]any{
			"name":          mcp.PropString("配方名称，最长 64 字符；同名（不区分大小写）会更新并重新构建"),
			"vesselfile":    mcp.PropString("Vesselfile 文本，每行一条指令，例如 FROM vessel-base\\nRUN echo hello > /hello.txt\\nCMD [\"cat\", \"/hello.txt\"]"),
			"context_dir":   mcp.PropString("可选 COPY 源目录的绝对路径；省略时使用 Vessel 进程当前工作目录。COPY 源必须是此目录内相对路径"),
			"args":          map[string]any{"type": "object", "description": "可选构建参数，例如 {\"WHO\":\"world\"}；只有 Vesselfile 的 ARG 声明的名称生效", "additionalProperties": map[string]any{"type": "string"}},
			"allow_network": mcp.PropBool("是否允许构建机访问外网，默认 false；只有 RUN 需要下载软件包时启用"),
			"no_cache":      mcp.PropBool("true 时跳过整构建缓存，默认 false；相同输入的构建默认复用缓存镜像"),
			"memory_mb":     mcp.PropInt("构建机内存（MB），默认 512，可选 256–2048", 256, 2048),
		}),
		Handler: toolHandler(func(ctx context.Context, args *buildImageArgs) (any, error) {
			return b.buildImage(ctx, args)
		}),
	})
}

type imageArgs struct {
	Image string `json:"image"`
}

type buildImageArgs struct {
	Name         string            `json:"name"`
	Vesselfile   string            `json:"vesselfile"`
	ContextDir   string            `json:"context_dir,omitempty"`
	Args         map[string]string `json:"args,omitempty"`
	AllowNetwork bool              `json:"allow_network,omitempty"`
	NoCache      bool              `json:"no_cache,omitempty"`
	MemoryMB     int               `json:"memory_mb,omitempty"`
}

func copyMCPStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (b *mcpBackend) pullImage(ctx context.Context, rawRef string) (any, error) {
	ref := strings.TrimSpace(rawRef)
	if ref == "" {
		return nil, errors.New("请填写 OCI 镜像引用（image），例如 alpine:3.22")
	}
	if err := validateImageReference(ref); err != nil {
		return nil, err
	}
	a := b.app
	var err error
	reserved := false
	const key = "images-pull"
	if uiErr := b.onUI(func() {
		if a.jobs[key] {
			err = errors.New("已有另一个镜像拉取任务正在进行，请稍后重试")
			return
		}
		a.jobs[key] = true
		a.imagesErr = ""
		reserved = true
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

	workCtx, cancel := mcpTimeout(ctx, 10*time.Minute)
	defer cancel()
	pullErr := a.engine.PullImage(workCtx, ref)
	if pullErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			a.imagesErr = formatx.ShortErr(pullErr, 600)
			a.record("image", "error", "拉取 OCI 镜像 "+ref+" 失败", pullErr.Error())
			a.toast(components.ToastError, "拉取镜像失败", formatx.ShortErr(pullErr, 180))
			a.refresh()
		})
		return nil, fmt.Errorf("拉取镜像 %s 失败: %w", ref, pullErr)
	}
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		a.imagesErr = ""
		a.record("image", "success", "已拉取 OCI 镜像 "+ref, "已转换为本地可启动的 linux/arm64 镜像。")
		a.toast(components.ToastSuccess, "镜像已就绪", ref)
		a.imagesLoaded = false
		a.reloadImages()
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	images, listErr := a.engine.Images()
	if listErr != nil {
		return map[string]any{"pulled": ref, "images_error": listErr.Error()}, nil
	}
	views := make([]mcpImageView, 0, len(images))
	for _, info := range images {
		views = append(views, mcpImageViewOf(info))
	}
	return map[string]any{"pulled": ref, "images": views}, nil
}

func (b *mcpBackend) removeImage(raw string) (any, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return nil, errors.New("请提供镜像引用或缓存 ID（image）")
	}
	a := b.app
	var err error
	label := name
	if uiErr := b.onUI(func() {
		if a.jobs["images-pull"] {
			err = errors.New("正在拉取镜像，暂时不能移除缓存")
			return
		}
		if a.anyBusy("image-export:") {
			err = errors.New("正在导出镜像，暂时不能移除缓存")
			return
		}
		if images, e := a.engine.Images(); e == nil {
			for _, info := range images {
				if info.DisplayName() == name {
					label = info.DisplayName()
					break
				}
			}
		}
		if e := a.engine.RemoveImage(name); e != nil {
			a.record("image", "error", "从缓存移除镜像 "+name+" 失败", e.Error())
			a.toast(components.ToastError, "移除镜像失败", formatx.ShortErr(e, 200))
			a.refresh()
			err = e
			return
		}
		a.record("image", "info", "已从缓存移除镜像 "+label, "")
		a.toast(components.ToastInfo, "已从缓存移除", label)
		a.imagesLoaded = false
		a.reloadImages()
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, fmt.Errorf("移除缓存镜像 %s 失败: %w", name, err)
	}
	return map[string]any{"removed": name}, nil
}

func (b *mcpBackend) snapshotInstance(ctx context.Context, identifier string) (any, error) {
	a := b.app
	var err error
	var id, name, artifactPath, fileName string
	reserved := false
	key := ""
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		id, name = m.ID, m.Name
		if !a.engine.Running(id) {
			err = fmt.Errorf("实例 %s 未运行；内存快照只支持运行中的 Linux 实例", name)
			return
		}
		if a.machineBusy(id) {
			err = fmt.Errorf("实例 %s 正在执行另一个操作，请稍后重试", name)
			return
		}
		key = "snap:" + id
		if a.jobs[key] {
			err = fmt.Errorf("实例 %s 的快照任务正在进行", name)
			return
		}
		artifactPath, fileName = a.newArtifactPath(name+"-"+time.Now().Format("20060102-150405"), ".snap")
		a.jobs[key] = true
		reserved = true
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
	size, snapErr := a.engine.Snapshot(workCtx, id, artifactPath)
	if snapErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			_ = os.Remove(artifactPath)
			a.record("package", "error", "创建 "+name+" 的快照失败", snapErr.Error())
			a.toast(components.ToastError, "快照失败", formatx.ShortErr(snapErr, 200))
			a.refresh()
		})
		return nil, fmt.Errorf("创建实例 %s 的快照失败: %w", name, snapErr)
	}
	var view mcpArtifactView
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		art := a.addArtifact(core.KindSnapshot, fileName, artifactPath, name, id, "完整内存快照", size)
		a.record("package", "success", "已创建 "+name+" 的内存快照", fileName+" · "+formatx.Bytes(size))
		a.toast(components.ToastSuccess, "快照已保存", fileName+" · "+formatx.Bytes(size))
		view = mcpArtifactViewOf(art)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	return map[string]any{"artifact": view, "instance_id": id}, nil
}

func (b *mcpBackend) packRuntime(ctx context.Context, identifier string) (any, error) {
	a := b.app
	var err error
	var spec core.MachineSpec
	var artifactPath, fileName, name, networkName string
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
		key = "pack:" + m.ID
		if a.jobs[key] {
			err = fmt.Errorf("实例 %s 的运行时包任务正在进行", m.Name)
			return
		}
		spec = cloneMachineSpec(*m)
		name = m.Name
		if spec.NetworkID != "" {
			networkName = a.networkDisplay(spec.NetworkID)
		}
		artifactPath, fileName = a.newArtifactPath(name+"-runtime", ".vesselpack")
		a.jobs[key] = true
		reserved = true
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

	workCtx, cancel := mcpTimeout(ctx, 10*time.Minute)
	defer cancel()
	if _, packErr := a.engine.PackRuntime(workCtx, spec, networkName, artifactPath); packErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			_ = os.Remove(artifactPath)
			a.record("package", "error", "生成 "+name+" 的运行时包失败", packErr.Error())
			a.toast(components.ToastError, "生成运行时包失败", formatx.ShortErr(packErr, 200))
			a.refresh()
		})
		return nil, fmt.Errorf("生成实例 %s 的运行时包失败: %w", name, packErr)
	}
	var size int64
	if info, statErr := os.Stat(artifactPath); statErr == nil {
		size = info.Size()
	}
	var view mcpArtifactView
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		note := "配置与镜像"
		if !specHasImage(spec) {
			note = "配置清单（基础系统）"
		}
		art := a.addArtifact(core.KindRuntime, fileName, artifactPath, name, spec.ID, note, size)
		a.record("package", "success", "已生成 "+name+" 的运行时包", fileName+" · "+formatx.Bytes(size))
		a.toast(components.ToastSuccess, "运行时包已生成", fileName+" · "+formatx.Bytes(size))
		view = mcpArtifactViewOf(art)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	return map[string]any{"artifact": view, "instance_id": spec.ID}, nil
}

func (b *mcpBackend) exportImage(ctx context.Context, raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("请提供已缓存的镜像引用或 ID（image）")
	}
	a := b.app
	var err error
	var label, artifactPath, fileName, key string
	reserved := false
	if uiErr := b.onUI(func() {
		if a.anyBusy("image-export:") {
			err = errors.New("已有另一个镜像导出任务正在进行，请稍后重试")
			return
		}
		label = raw
		if images, e := a.engine.Images(); e == nil {
			for _, info := range images {
				if info.ID == raw || info.DisplayName() == raw {
					label = info.DisplayName()
					break
				}
			}
		}
		key = "image-export:" + raw
		artifactPath, fileName = a.newArtifactPath(core.SafeStem(label), ".img")
		a.jobs[key] = true
		reserved = true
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

	_ = ctx // ExportImage copies an already-open cache file and has no context parameter.
	size, exportErr := a.engine.ExportImage(raw, artifactPath)
	if exportErr != nil {
		_ = b.onUI(func() {
			delete(a.jobs, key)
			_ = os.Remove(artifactPath)
			a.record("package", "error", "导出镜像 "+label+" 失败", exportErr.Error())
			a.toast(components.ToastError, "导出镜像失败", formatx.ShortErr(exportErr, 200))
			a.refresh()
		})
		return nil, fmt.Errorf("导出镜像 %s 失败: %w", label, exportErr)
	}
	var view mcpArtifactView
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		art := a.addArtifact(core.KindImage, fileName, artifactPath, label, "", "转换后的 OCI 镜像", size)
		a.record("package", "success", "已导出镜像 "+label, fileName+" · "+formatx.Bytes(size))
		a.toast(components.ToastSuccess, "镜像已导出", fileName+" · "+formatx.Bytes(size))
		view = mcpArtifactViewOf(art)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	return map[string]any{"artifact": view}, nil
}

func mcpTruncateLog(logText string, limit int) (string, bool) {
	if len(logText) <= limit {
		return logText, false
	}
	const marker = "…（较早日志已省略，完整日志保存在 Vessel 构建记录中）…\n"
	keep := limit - len(marker)
	if keep < 1 {
		keep = 1
	}
	tail := logText[len(logText)-keep:]
	if i := strings.IndexAny(tail, "\n"); i >= 0 && i+1 < len(tail) && tail[0] != '\n' {
		// Usually the cut lands in the middle of a line; drop that partial
		// line when there is a complete line to show instead.
		tail = tail[i+1:]
	}
	tail = strings.ToValidUTF8(tail, "")
	return marker + tail, true
}

func (b *mcpBackend) buildImage(ctx context.Context, args *buildImageArgs) (any, error) {
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return nil, errors.New("请填写构建名称（name）")
	}
	if len(name) > 64 {
		return nil, errors.New("构建名称不能超过 64 个字符")
	}
	if _, err := core.ParseVesselfile(args.Vesselfile); err != nil {
		return nil, err
	}
	memoryMB := args.MemoryMB
	if memoryMB == 0 {
		memoryMB = 512
	}
	if memoryMB < 256 || memoryMB > 2048 {
		return nil, errors.New("memory_mb 必须在 256–2048 之间")
	}
	buildArgs := make(map[string]string, len(args.Args))
	for k, v := range args.Args {
		key := strings.TrimSpace(k)
		if key == "" {
			return nil, errors.New("构建参数名称不能为空")
		}
		buildArgs[key] = v
	}
	contextDir := strings.TrimSpace(args.ContextDir)
	vesselfile := args.Vesselfile

	a := b.app
	var err error
	var recipeID, recordID, imageFile, recipeName string
	reserved := false
	key := ""
	started := time.Now()
	if uiErr := b.onUI(func() {
		var recipe *core.BuildRecipe
		for i := range a.state.BuildRecipes {
			if strings.EqualFold(strings.TrimSpace(a.state.BuildRecipes[i].Name), name) {
				recipe = &a.state.BuildRecipes[i]
				break
			}
		}
		now := time.Now()
		if recipe == nil {
			r := core.BuildRecipe{ID: core.NewID("build"), CreatedAt: now}
			a.state.BuildRecipes = append(a.state.BuildRecipes, r)
			recipe = &a.state.BuildRecipes[len(a.state.BuildRecipes)-1]
		}
		recipeID = recipe.ID
		recipeName = recipe.Name
		key = "vbuild:" + recipeID
		if a.jobs[key] {
			err = fmt.Errorf("构建 %s 正在进行，请等待完成或先取消", name)
			return
		}
		recipeID = recipe.ID
		recipe.Name = name
		recipe.Vesselfile = vesselfile
		recipe.ContextDir = contextDir
		recipe.Args = copyMCPStringMap(buildArgs)
		recipe.AllowNetwork = args.AllowNetwork
		recipe.MemoryMB = memoryMB
		recipe.UpdatedAt = now
		recipeName = name
		recordID = core.NewID("buildres")
		imageFile = filepath.Join(filepath.Dir(a.store.Path), "builds", recordID, "image.img")
		a.jobs[key] = true
		reserved = true
		a.buildProgress[recipeID] = &buildProgressState{Message: "准备构建…"}
		a.buildLogFor = ""
		a.saveState()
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

	workCtx, cancel := mcpTimeout(ctx, 30*time.Minute)
	defer cancel()
	res, buildErr := a.engine.BuildVesselfile(workCtx, vesselfile, core.VesselfileBuildOptions{
		ContextDir: contextDir, Args: copyMCPStringMap(buildArgs),
		AllowNetwork: args.AllowNetwork, NoCache: args.NoCache, MemoryMB: memoryMB, ImageFile: imageFile,
		Progress: func(ev core.VesselfileProgress) {
			_ = b.onUI(func() {
				if p := a.buildProgress[recipeID]; p != nil {
					p.Step, p.Total, p.Message = ev.Step, ev.Total, ev.Message
					if ev.Message != "" {
						p.Lines = append(p.Lines, ev.Message)
						if len(p.Lines) > 200 {
							p.Lines = p.Lines[len(p.Lines)-200:]
						}
					}
					a.refresh()
				}
			})
		},
	})
	finished := time.Now()
	var record core.BuildRecord
	if uiErr := b.onUI(func() {
		delete(a.jobs, key)
		delete(a.buildProgress, recipeID)
		a.buildLogFor = recordID
		record = core.BuildRecord{
			ID: recordID, RecipeID: recipeID, CreatedAt: started, FinishedAt: finished,
			Log: res.Log, Config: res.Config,
		}
		if buildErr != nil {
			record.Status = "failed"
			record.Error = formatx.ShortErr(buildErr, 600)
		} else {
			record.Status = "success"
			record.ImageFile = res.ImageFile
			record.ImageDigest = res.ImageDigest
			record.ImageSize = res.ImageSize
		}
		a.state.BuildRecords = append(a.state.BuildRecords, record)
		if r := a.buildRecipeByID(recipeID); r != nil {
			r.LastBuildID = recordID
			r.UpdatedAt = finished
		}
		if buildErr != nil {
			a.record("build", "error", "构建 "+recipeName+" 失败", buildErr.Error())
			a.toast(components.ToastError, "构建失败", formatx.ShortErr(buildErr, 180))
		} else {
			a.record("build", "success", "已构建 "+recipeName, res.ImageDigest)
			a.toast(components.ToastSuccess, "构建完成", recipeName+" · "+formatx.Bytes(res.ImageSize))
		}
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if buildErr != nil {
		msg := fmt.Sprintf("构建 %s 失败: %v（构建记录 %s；完整日志已保存在 Vessel 工作区）", name, buildErr, recordID)
		if tail, truncated := mcpTruncateLog(res.Log, 3000); strings.TrimSpace(tail) != "" {
			if truncated {
				msg += "\n最近日志：\n" + tail
			} else {
				msg += "\n构建日志：\n" + tail
			}
		}
		return nil, errors.New(msg)
	}
	logText, logTruncated := mcpTruncateLog(res.Log, 64<<10)
	return map[string]any{
		"status": "success", "recipe_id": recipeID, "recipe_name": recipeName,
		"build_id": recordID, "image_file": res.ImageFile, "image_digest": res.ImageDigest,
		"image_size_bytes": res.ImageSize, "duration_ms": res.Duration.Milliseconds(), "cached": res.Cached,
		"steps": res.Steps, "base": res.Base, "config": res.Config,
		"log": logText, "log_truncated": logTruncated,
	}, nil
}

type importImageArgs struct {
	Path string `json:"path"`
	Ref  string `json:"ref,omitempty"`
}

func (b *mcpBackend) importImage(ctx context.Context, path, ref string) (any, error) {
	a := b.app
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("请提供本地镜像路径（path）")
	}
	info, err := a.engine.ImportImage(path, strings.TrimSpace(ref))
	if err != nil {
		_ = b.onUI(func() {
			a.record("image", "error", "导入本地镜像失败", err.Error())
			a.toast(components.ToastError, "导入镜像失败", formatx.ShortErr(err, 200))
			a.refresh()
		})
		return nil, err
	}
	_ = b.onUI(func() {
		a.record("image", "success", "已导入本地镜像 "+info.DisplayName(), path)
		a.toast(components.ToastSuccess, "镜像已导入", info.DisplayName())
		a.imagesLoaded = false
		a.reloadImages()
		a.refresh()
	})
	return map[string]any{"image": mcpImageViewOf(info)}, nil
}

type tagImageArgs struct {
	Image string `json:"image"`
	Ref   string `json:"ref"`
}

func (b *mcpBackend) tagImage(ctx context.Context, image, ref string) (any, error) {
	a := b.app
	info, err := a.engine.TagImage(strings.TrimSpace(image), strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	_ = b.onUI(func() {
		a.record("image", "info", "镜像打标签 "+ref, info.DisplayName())
		a.imagesLoaded = false
		a.reloadImages()
		a.refresh()
	})
	return map[string]any{"image": mcpImageViewOf(info)}, nil
}

func (b *mcpBackend) pruneImages(ctx context.Context) (any, error) {
	a := b.app
	var keep []string
	if uiErr := b.onUI(func() { keep = a.usedImageRefs() }); uiErr != nil {
		return nil, uiErr
	}
	removed, freed, err := a.engine.PruneImages(keep)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(removed))
	for i, img := range removed {
		names[i] = img.DisplayName()
	}
	_ = b.onUI(func() {
		if len(removed) > 0 {
			a.record("image", "info", fmt.Sprintf("清理 %d 个未使用镜像", len(removed)), strings.Join(names, "、"))
		}
		a.imagesLoaded = false
		a.reloadImages()
		a.refresh()
	})
	return map[string]any{"removed": names, "freed_bytes": freed}, nil
}
