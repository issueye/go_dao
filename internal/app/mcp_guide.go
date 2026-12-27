package app

const mcpServerInstructions = `你是通过 Vessel 内置的本地 MCP 服务操作 Vessel Linux 运行时。实例参数 instance 可传实例名称（不区分大小写）或 ID；网络参数 network 可传网络名称或 ID。所有工具直接作用于当前桌面应用的工作区：变更会立即反映在界面并持久化到 state.json，产生的后台任务与桌面按钮使用同一套引擎。

推荐流程：先用 vessel_get_overview 或 vessel_list_instances 了解现状；创建实例用 vessel_create_instance（默认创建并启动）；在运行中的实例里执行非交互命令用 vessel_exec；修改防火墙、端口或文件夹映射后，对运行中的实例调用 vessel_restart_instance 使其生效；临时实例用 vessel_delete_instance 删除。工具返回 isError=true 时阅读错误文本修正参数或状态后重试。不要并行启动/停止同一个实例。详细说明可读取资源 vessel://guide。`

const mcpGuide = `# Vessel MCP 使用指南

Vessel 是一个本地 Linux 运行时工作台。内置 MCP 服务让模型或本地客户端通过标准
Model Context Protocol 管理当前 Vessel 工作区里的真实 Linux 实例、内部网络、
出站防火墙、端口映射、文件夹映射、OCI 镜像与打包产物。

## 连接

- 传输：无状态 Streamable HTTP（MCP 协议版本 2025-06-18，并兼容 2025-03-26 与 2024-11-05）。
- 地址：默认 ` + "`http://127.0.0.1:47821/mcp`" + `，只监听本机回环地址，只在 Vessel 运行时可用。
- Vessel 界面的「设置 → MCP 服务」可启用/停用服务、修改端口并复制当前端点。
- 客户端配置示例（通用 Streamable HTTP MCP 服务器）：

  ` + "```json" + `
  {
    "mcpServers": {
      "vessel": {
        "type": "http",
        "url": "http://127.0.0.1:47821/mcp"
      }
    }
  }
  ` + "```" + `

  不同客户端字段名可能略有不同；有的使用 ` + "`transport: \"http\"`" + ` 或 ` + "`streamableHttp`" + `，以客户端文档为准。
- 手工调用需 POST JSON，并携带 ` + "`Content-Type: application/json`" + ` 与
  ` + "`Accept: application/json, text/event-stream`" + `。服务返回普通 JSON（不是 SSE 流），
  不签发会话 ID；GET/DELETE 返回 405 属于正常行为。

## 基本信息与参数约定

- ` + "`instance`" + `：实例名称（不区分大小写）或 ID，例如 ` + "`http-server-01`" + `。
- ` + "`network`" + `：网络名称或 ID，例如 ` + "`default`" + `、` + "`lab-net`" + `。
- 所有工具都返回 ` + "`content[0].text`" + `（格式化 JSON）和 ` + "`structuredContent`" + `（同样结构的 JSON 对象）。
- 工具执行失败返回 ` + "`isError: true`" + ` 与可读的中文原因；未知工具、非法 JSON-RPC 等协议错误才是 JSON-RPC ` + "`error`" + `。
- ` + "`vessel_exec`" + ` 中命令非零退出是正常结果：看 ` + "`exit_code`" + `、` + "`stdout`" + `、` + "`stderr`" + `，不是 ` + "`isError`" + `。
- 所有修改立即写入当前工作区并出现在桌面界面；Vessel 退出后实例停止，配置保留。

## 工具速查

### 查看状态

| 工具 | 用途 |
| --- | --- |
| ` + "`vessel_get_overview`" + ` | 版本、工作区、注册表地址、MCP 运行状态、数量与实例简表 |
| ` + "`vessel_list_instances`" + ` | 全部实例的配置、运行状态、实时 CPU/内存/硬盘、端口与规则 |
| ` + "`vessel_get_instance`" + ` | 单个实例详情；含启动命令输出与 ` + "`restart_required`" + ` |
| ` + "`vessel_list_networks`" + ` | 内部网络、子网、总出站规则、成员与固定 IP |
| ` + "`vessel_list_images`" + ` | 已转换的 OCI 镜像缓存条目（引用、ID、大小） |
| ` + "`vessel_list_artifacts`" + ` | .img / .snap / .vesselpack 产物及文件是否存在 |
| ` + "`vessel_get_activity`" + ` | 最近操作记录，可传 ` + "`limit`" + `（1–100） |

### 实例生命周期与命令

| 工具 | 用途 |
| --- | --- |
| ` + "`vessel_create_instance`" + ` | 新建实例，默认立即启动；可指定基础系统、OCI ` + "`image`" + ` 或 ` + "`build_id`" + ` |
| ` + "`vessel_start_instance`" + ` | 启动已保存实例；已运行时幂等返回当前状态 |
| ` + "`vessel_stop_instance`" + ` | 停止并释放内存/端口/PTY，保留配置；已停止时幂等返回 |
| ` + "`vessel_restart_instance`" + ` | 停止再启动，使配置改动生效 |
| ` + "`vessel_delete_instance`" + ` | 停止并永久删除实例记录；产物保留，不可撤销 |
| ` + "`vessel_exec`" + ` | 在运行实例中 /bin/sh -c command 非交互执行，返回 stdout/stderr/exit_code |

` + "`vessel_create_instance`" + ` 参数：` + "`name`" + ` 必填；` + "`image`" + ` 与 ` + "`build_id`" + ` 互斥；
` + "`memory_mb`" + ` 默认 256（256–2048）；` + "`network`" + ` 省略时使用 ` + "`default`" + `，显式传空字符串或
` + "`none`" + ` 表示不接入内部网络；` + "`aliases`" + ` 是字符串数组；` + "`env`" + ` 是每项 ` + "`KEY=value`" + ` 的字符串数组（实例级环境变量，会覆盖镜像 ENV）；` + "`jit`" + ` 为 auto/no/region/basic；
` + "`start:false`" + ` 只保存不启动。示例参数：

` + "```json" + `
{"name":"api-node","image":"alpine:3.22","memory_mb":512,"network":"default","aliases":["api","backend"],"start":true}
` + "```" + `

` + "`vessel_exec`" + ` 每次是新进程，不保留上次的 ` + "`cd`" + ` 或环境变量。` + "`timeout_seconds`" + `
默认 30、范围 1–600；输出有上限并可能设置 ` + "`truncated:true`" + `。需要交互式 shell 请让用户
在桌面里打开「连接终端」。

### 网络、防火墙与映射

| 工具 | 用途 |
| --- | --- |
| ` + "`vessel_create_network`" + ` | 创建网络并自动分配独立 /24 子网 |
| ` + "`vessel_delete_network`" + ` | 删除空的非 default 网络；有成员则拒绝 |
| ` + "`vessel_add_egress_rule`" + ` | 给单个实例或整个网络添加 allow/deny 出站规则 |
| ` + "`vessel_remove_egress_rule`" + ` | 按 ` + "`rule_id`" + ` 移除一条规则 |
| ` + "`vessel_add_port_mapping`" + ` | 发布 tcp/udp 实例端口到宿主；运行中立即生效 |
| ` + "`vessel_remove_port_mapping`" + ` | 按 ` + "`port_id`" + ` 移除映射并关闭实时监听 |
| ` + "`vessel_add_mount`" + ` | 映射宿主机文件夹；默认只读，运行中实例重启后生效 |
| ` + "`vessel_remove_mount`" + ` | 按 ` + "`mount_id`" + ` 移除文件夹映射，不删除文件 |
| ` + "`vessel_set_registry`" + ` | 设置或清空 Docker Hub 拉取地址并持久化 |

**出站防火墙**：` + "`effect`" + ` 为 ` + "`allow`" + ` 或 ` + "`deny`" + `，` + "`host`" + ` 可为域名、通配符、
IP、CIDR 或 ` + "`*`" + `，` + "`ports`" + ` 省略表示所有端口。实例自身规则与所在网络的总规则合并：
任一 deny 优先，否则任一 allow 放行，否则拒绝。没有外网规则时仍可访问同一内部网络。
` + "`allow_private`" + ` 只对 allow 有意义。新规则只在下一次启动时加载；对运行中的实例或含运行
成员的网络，返回 ` + "`restart_required:true`" + `，随后调用 ` + "`vessel_restart_instance`" + `。
规则 ID 从 ` + "`vessel_get_instance`" + ` 的 ` + "`egress`" + ` 或 ` + "`vessel_list_networks`" + ` 的
` + "`egress`" + ` 获取（总规则在网络的 ` + "`egress`" + ` 中，实例的 ` + "`effective_egress`" + ` 是两层合并视图）。

**端口映射**：` + "`vessel_add_port_mapping`" + ` 返回 ` + "`port.id`" + ` 与 ` + "`published_now`" + `。
运行中立即监听，` + "`port.live_endpoint`" + ` 给出实际宿主地址；` + "`host_port:0`" + ` 自动选端口时
该实际端口只在本次运行期间有效。已停止的实例只保存配置。默认只绑定 ` + "`127.0.0.1`" + `，
` + "`host_ip:\"0.0.0.0\"`" + ` 会暴露到局域网，仅在明确需要且用户知情时使用。

**文件夹映射**：` + "`host_path`" + ` 必须是已存在的宿主机绝对目录；` + "`guest_path`" + ` 是 Linux 内绝对路径且
不能为 ` + "`/`" + `，同一实例内不可重复。` + "`read_only`" + ` 默认 true；只有显式传 false 才允许客户机写入
宿主机目录。` + "`owner`" + ` 可选 UID:GID（如 MySQL 的 999:999）；留空默认 1000:1000。
映射不自动重启，运行中的实例返回 ` + "`restart_required:true`" + `。

### 镜像、构建与产物

| 工具 | 用途 |
| --- | --- |
| ` + "`vessel_pull_image`" + ` | 拉取并转换含 linux/arm64 变体的 OCI 镜像（需网络） |
| ` + "`vessel_remove_image`" + ` | 从缓存移除镜像；不影响运行句柄和已导出产物 |
| ` + "`vessel_export_image`" + ` | 把已缓存镜像导出为 .img 产物 |
| ` + "`vessel_build_image`" + ` | 保存 Vesselfile 配方并构建新镜像，返回 ` + "`build_id`" + ` |
| ` + "`vessel_snapshot_instance`" + ` | 为运行中实例创建 .snap 完整内存快照 |
| ` + "`vessel_restore_snapshot`" + ` | 恢复 .snap 到源实例或新实例（as_new） |
| ` + "`vessel_clone_instance`" + ` | 克隆实例配置为新实例并启动 |
| ` + "`vessel_import_image`" + ` | 导入本地 tar / OCI 布局 / .img 镜像 |
| ` + "`vessel_list_files`" + ` | 列举 guest 目录 |
| ` + "`vessel_read_file`" + ` | 读取 guest 文本文件（≤128 KiB） |
| ` + "`vessel_tag_image`" + ` | 给缓存镜像打标签 |
| ` + "`vessel_prune_images`" + ` | 清理未使用镜像 |
| ` + "`vessel_apply_spec`" + ` | 应用 vessel.yaml 声明式规格（按名称 upsert） |
| ` + "`vessel_export_spec`" + ` | 导出当前工作区为 vessel.yaml |
| ` + "`vessel_list_templates`" + ` | 列出内置模板库 |
| ` + "`vessel_apply_template`" + ` | 按 ID 应用内置模板 |
| ` + "`vessel_pack_runtime`" + ` | 把实例配置与镜像打包成 .vesselpack |

**从源码构建并运行**：

1. ` + "`vessel_build_image`" + `：` + "`name`" + ` 与 ` + "`vesselfile`" + ` 必填；` + "`context_dir`" + ` 是 COPY 源根目录
   （省略时是 Vessel 进程当前目录），` + "`args`" + ` 为字符串键值对象，` + "`allow_network`" + ` 默认 false，
   ` + "`memory_mb`" + ` 默认 512。同名配方会被更新并重新构建，每次产生新的 ` + "`build_id`" + `。
2. 成功时返回 ` + "`recipe_id`" + `、` + "`build_id`" + `、` + "`image_file`" + `、` + "`image_digest`" + `、
   ` + "`image_size_bytes`" + `、` + "`duration_ms`" + `、` + "`config`" + `（含 ENTRYPOINT/CMD/ENV/WORKDIR/USER）、
   ` + "`log`" + `（过长会截断）。失败时构建记录仍保留，错误文本含 ` + "`build_id`" + ` 与最近日志。
3. ` + "`vessel_create_instance`" + ` 传该 ` + "`build_id`" + `（不要再传 ` + "`image`" + `），启动后镜像的 ENTRYPOINT/CMD
   会自动运行，可通过 ` + "`vessel_get_instance`" + ` 的 ` + "`runtime.startup`" + ` 查看输出与退出码，
   或继续用 ` + "`vessel_exec`" + ` 验证文件、服务等。

Vesselfile 支持 FROM、ARG、ENV、WORKDIR、RUN、COPY、USER、EXPOSE、CMD、ENTRYPOINT。
` + "`FROM vessel-base`" + ` 使用内置基础系统；其他 FROM 优先使用本地缓存，缓存缺失时才从注册表拉取 arm64 镜像。
客户机始终是模拟 arm64；内置 go-linux 基础系统不附带包管理器，需要 apk 等工具时请用
` + "`FROM alpine:3.22`" + ` 等真实镜像（需要拉取权限）。构建期网络默认关闭，只有 ` + "`allow_network:true`" + `
时 RUN 才能访问外网；从注册表取基础镜像/拉取始终可能需要宿主网络。

**快照**只支持运行中实例，生成 .snap；外部镜像、宿主映射与网络连接不会进入快照。
` + "`vessel_restore_snapshot`" + ` 可恢复到源实例（先停止当前运行）或以 as_new 恢复为新实例，
内存与后台进程继续，网络连接重置。**克隆**只复制配置不复制 guest 状态，别名不复制、
IP 重新分配、端口映射改用自动宿主端口。**运行时包**可对停止或运行的实例生成，包含 ` + "`manifest.json`" + `、可选
` + "`image.img`" + ` 与 README；宿主挂载与固定 IP 不进入包，导入后重新分配。MCP 当前不提供导入
运行时包或切换外观等纯桌面设置；这些可在桌面界面操作。

## 推荐工作流

### 启动内置系统并验证

1. ` + "`vessel_create_instance`" + ` ` + "`{\"name\":\"demo\",\"memory_mb\":256}`" + `
2. ` + "`vessel_exec`" + ` ` + "`{\"instance\":\"demo\",\"command\":\"uname -a; cat /etc/os-release\"}`" + `
3. 完成后 ` + "`vessel_stop_instance`" + `，或需要清理时 ` + "`vessel_delete_instance`" + `。

### 运行长期 HTTP 服务并发布端口

1. 用 ` + "`vessel_build_image`" + ` 构建包含 arm64 服务与 ` + "`CMD`" + ` 的镜像（可参考仓库内示例），
   或 ` + "`vessel_pull_image`" + ` 拉取带入口程序的现成镜像。
2. ` + "`vessel_create_instance`" + ` 使用该镜像/` + "`build_id`" + ` 启动。
3. ` + "`vessel_add_port_mapping`" + ` ` + "`{\"instance\":\"http-server-01\",\"guest_port\":8080}`" + `
   读取返回值中的 ` + "`port.live_endpoint`" + `（或 ` + "`instance.runtime.published`" + `）。
4. 从宿主访问该地址验证；用 ` + "`vessel_get_instance`" + ` 查看 ` + "`runtime.startup.output`" + ` 排查启动问题。
5. 需要外网出站时先给实例或网络添加 allow 规则，再 ` + "`vessel_restart_instance`" + `。

### 配置请求后按顺序应用

防火墙、文件夹映射和已停止实例的端口修改会写入配置并返回 ` + "`restart_required`" + `。
在运行中的实例上批量配置可先完成所有修改，再调用一次 ` + "`vessel_restart_instance`" + `。
不要假设修改已经影响正在运行的客户机。

## 错误处理

- 找不到实例/网络/规则：先 ` + "`vessel_list_instances`" + ` / ` + "`vessel_list_networks`" + ` 核对名称与 ID。
- 实例正在执行另一个操作（` + "`busy`" + ` 或错误文本）：不要并发重试同一生命周期操作，等待后用查看工具确认状态。
- 实例未运行：先 ` + "`vessel_start_instance`" + `；运行中耗资源较大的操作可 ` + "`vessel_stop_instance`" + `。
- 端口已被占用/宿主端口冲突：修改 ` + "`host_port`" + `（0 自动选择）或移除旧映射。
- 镜像必须包含 linux/arm64；不支持的引用或不存在的标签会由注册表错误说明。
- 构建失败：日志与退出码已保存为构建记录；修正 Vesselfile 后用同名或新名重建。
- 启动、拉取、构建、快照、打包、exec 等长操作收到取消通知或连接断开后会在引擎可中断点
  停止并清理临时文件/后台任务标记；镜像导出等纯本地复制可能继续完成。无论哪种情况，
  服务器端都可能已完成部分副作用，应先用只读工具检查实际状态再决定是否重试。

## 安全边界

- 仅监听 ` + "`127.0.0.1`" + `，校验 Host 与 Origin 防止 DNS 重绑定/跨源浏览器请求；没有内置身份认证。
  能连接本机回环端口的本地进程都拥有与 Vessel 桌面相同的控制能力，请只在可信本机使用。
- ` + "`vessel_exec`" + `、读写挂载和自定义镜像可影响宿主机可访问资源；不要把 Vessel 当作抗恶意代码的强隔离。
- 默认只读挂载，默认不出站；谨慎使用 ` + "`read_only:false`" + `、` + "`allow_network:true`" + ` 和 ` + "`host_ip:\"0.0.0.0\"`" + `。
- 删除实例、移除映射、停止实例可能中断正在运行的工作；仅在符合用户意图时调用。
`
