# Vessel MCP 服务

Vessel 内置一个本地 **Model Context Protocol (MCP)** 服务。支持 Streamable HTTP 的 AI
客户端可以列出并控制当前 Vessel 工作区里的真实 Linux 实例、内部网络、出站防火墙、
端口映射、文件夹映射、OCI 镜像、Vesselfile 构建与打包产物。

服务直接运行在 Vessel 桌面进程内，与界面按钮共用同一个 `core.Manager`、工作区状态与
持久化文件，不是另一套模拟接口。AI 通过 MCP 创建的实例会出现在桌面列表里，修改的
规则与产物也会立即保存到 `state.json`、镜像缓存与 `artifacts/`。

## 快速开始

1. 启动 Vessel。全新工作区和旧版本升级的工作区默认启用 MCP 服务，地址为
   **`http://127.0.0.1:47821/mcp`**。
2. 在 Vessel「设置 → MCP 服务」确认状态为「运行中」。可以在此启停、修改端口、复制端点。
3. 在支持 Streamable HTTP 的 MCP 客户端里添加服务器，例如通用 JSON 配置：

   ```json
   {
     "mcpServers": {
       "vessel": {
         "type": "http",
         "url": "http://127.0.0.1:47821/mcp"
       }
     }
   }
   ```

   不同客户端对远程 HTTP 服务器的字段名可能不同（如 `transport`、`streamableHttp` 或
   `url`），请以客户端文档为准。Vessel 没有 stdio 子命令，应配置为 HTTP 地址而不是
   `command` 启动的本地进程。

也可以直接检查服务：

```powershell
curl.exe http://127.0.0.1:47821/healthz

$body = @{
  jsonrpc = "2.0"
  id = 1
  method = "initialize"
  params = @{
    protocolVersion = "2025-06-18"
    capabilities = @{}
    clientInfo = @{ name = "curl"; version = "1" }
  }
} | ConvertTo-Json -Depth 6 -Compress
curl.exe -s http://127.0.0.1:47821/mcp -H "Content-Type: application/json" `
  -H "Accept: application/json, text/event-stream" --data-binary $body
```

`/healthz` 只返回服务名、版本与 `ok`；MCP 协议只在 `/mcp` 提供。

## 协议与传输

- **传输**：无状态 Streamable HTTP。对 `/mcp` 的 `POST` 请求返回普通 `application/json`
  响应（单个 JSON-RPC 对象或批量数组），不打开 SSE 流；`GET`/`DELETE /mcp` 返回 `405`
  与 `Allow: POST`。不签发 `Mcp-Session-Id`，每次请求独立。
- **协议版本**：实现 `2025-06-18`、`2025-03-26` 与 `2024-11-05`。`initialize` 对已知版本
  回显客户端请求的版本；未知或更新的版本会收到本服务最新支持的 `2025-06-18`，由客户端
  决定是否继续。后续请求的 `MCP-Protocol-Version` 头若提供，必须是上述三个版本之一。
- **消息**：JSON-RPC 2.0，支持 `initialize`、`ping`、`tools/list`、`tools/call`、
  `resources/list`、`resources/templates/list`、`resources/read`，以及
  `notifications/initialized`、`notifications/cancelled` 等通知。支持 JSON-RPC 批量请求；
  只包含通知的请求或批量返回 `202 Accepted`、空响应体。
- **请求头**：`POST` 必须有 `Content-Type: application/json`；`Accept` 可为空或包含
  `application/json`、`text/event-stream`、`*/*`。Vessel 同时接受带 `charset` 的 JSON
  Content-Type。单个请求/批量上限 **4 MiB**，超过返回 `413`。
- **工具结果**：成功时返回 `content: [{"type":"text","text":"格式化 JSON"}]` 与
  `structuredContent: {...}`；两者表达同一个 JSON 对象，前者方便模型阅读，后者方便程序
  消费。工具失败返回 `isError: true` 和中文错误文本，这是正常完成的 JSON-RPC 调用；
  未知工具、非法参数外层结构、未知方法等才是 JSON-RPC `error`。
- **取消**：客户端可为进行中的 `tools/call` 发送 `notifications/cancelled`，`params.requestId`
  使用原请求 ID；关闭 HTTP 连接或取消请求上下文同样会取消上下文。启动、拉取、执行、
  构建、快照和打包等把上下文交给底层引擎，会在可中断点停止并清理任务标记/临时文件。
  镜像导出等少数纯本地复制不接收上下文，可能继续完成。无论如何，取消后都应先用只读
  工具核对实际状态；已发生的部分副作用不会自动回滚。

## 设置与持久化

「设置 → MCP 服务」提供：

- **启用本地 MCP 服务**开关、「保存 MCP 设置」按钮与运行状态徽标；
- **MCP 端口**输入框（1–65535，默认 `47821`）与「恢复默认端口」；
- 当前 Streamable HTTP 端点与「复制 MCP 地址」；
- 参数错误、端口被占用等内联错误和 Toast。

配置保存在工作区的 `mcp` 字段：

```json
{
  "version": 5,
  "mcp": {
    "enabled": true,
    "port": 47821
  }
}
```

- `state.json` 版本从 4 升至 5；旧工作区没有 `mcp` 字段时，加载时自动启用默认端口，
  用户原有实例、网络与设置不变。
- 保存是事务性的：端口不是数字或超出范围时直接拒绝；绑定新端口失败（例如被占用）时
  保留原来的设置，若旧服务原本在运行则自动恢复旧端口，并在设置页显示失败原因。
- 只在 Vessel 桌面进程运行期间监听。关闭窗口隐藏到托盘时 MCP 仍可用；从托盘退出
  Vessel 会先关闭监听并停止实例，再次启动时按保存的配置启动服务。
- 修改端口后需要让 MCP 客户端同步更新 URL。停用后端点不再接受连接。

## 工具参考

共 **39 个工具**，全部名为 `vessel_*`，与 README 的工具表及代码注册数量一致。`instance` 接受实例名称
（不区分大小写）或 ID；`network` 接受网络名称（不区分大小写）或 ID。工具参数拒绝未知字段，避免
拼写错误被静默忽略。
以下参数均用仓库内实际 JSON Schema 校验；表中列出常用项。

### 状态查看（只读）

| 工具 | 参数 | 说明 |
| --- | --- | --- |
| `vessel_get_overview` | 无 | 应用版本、平台、工作区/镜像/产物目录、注册表地址、MCP 运行状态、实例/网络/镜像/产物/构建数量与实例简表 |
| `vessel_list_instances` | 无 | 全部实例：配置、固定 IP、运行/忙碌状态、待重启标记、实时资源、启动命令状态、端口实际监听地址 |
| `vessel_get_instance` | `instance` | 单实例完整视图 |
| `vessel_list_networks` | 无 | 网络 ID/名称/子网/总出站规则/成员（含各自 IP 与运行状态） |
| `vessel_list_images` | 无 | 本地已转换镜像缓存：ID、引用、大小、转换时间 |
| `vessel_list_artifacts` | 无 | `.img`/`.snap`/`.vesselpack` 产物记录及文件当前是否存在 |
| `vessel_get_activity` | `limit`（1–100，默认 20） | 最近工作区操作记录，最新在前 |

实例视图中的 `effective_egress` 是网络总规则加实例自身规则的合并视图。
`restart_required: true` 表示实例正在运行且已有配置修改等待重启生效。
`runtime.usage` 为最近一次每秒采样的 CPU/内存/根盘数据；`runtime.startup` 包含镜像
`ENTRYPOINT`/`CMD` 自动执行命令、是否仍在运行、退出码、输出与起止时间；
`runtime.published` 是运行中实例实际监听的宿主端口。

### 实例生命周期与执行

| 工具 | 必填参数 | 可选参数 | 说明 |
| --- | --- | --- | --- |
| `vessel_create_instance` | `name` | `image`、`build_id`、`memory_mb`、`network`、`aliases`、`env`、`jit`、`start` | 新建实例，默认立即启动；`image` 与 `build_id` 互斥 |
| `vessel_start_instance` | `instance` | — | 启动已保存实例；已在运行则幂等返回，`already_running:true` |
| `vessel_stop_instance` | `instance` | — | 停止并释放内存/端口/PTY，保留配置与固定 IP；已停止则幂等返回 |
| `vessel_restart_instance` | `instance` | — | 停止再启动，使防火墙、端口、映射与启动命令重新加载 |
| `vessel_delete_instance` | `instance` | — | 停止并永久移除工作区记录；已生成产物保留 |
| `vessel_exec` | `instance`、`command` | `timeout_seconds`（1–600，默认 30） | 在运行实例内用 `/bin/sh -c` 非交互执行命令 |
| `vessel_clone_instance` | `instance` | `name` | 克隆配置为新实例并启动；别名不复制、IP 重分配、端口自动分配 |
| `vessel_restore_snapshot` | `artifact` | `as_new` | 恢复 .snap 到源实例（先停止）或新实例；内存与后台进程继续 |

`vessel_create_instance`：

- `name`：以字母或数字开头，可含字母、数字、点、下划线和连字符，最长 63 字符，全工作区
  唯一；同时作为内部网络主机名。
- `image`：OCI 引用（如 `alpine:3.22`）；省略且不传 `build_id` 时用内置 go-linux 基础系统。
- `build_id`：`vessel_build_image` 成功返回的构建记录 ID，直接用该构建的镜像启动。
- `memory_mb`：默认 256，允许 256–2048。
- `network`：网络名称或 ID；省略时加入 `default`；显式传空字符串或 `"none"` 不接入任何网络。
- `aliases`：字符串数组，例如 `["api","backend"]`，自动去重与校验。
- `env`：可选实例级环境变量字符串数组，每项 `KEY=value`；同名变量覆盖镜像 `ENV`，
  修改后需重启实例生效。可在 `vessel_get_instance` 返回的 `env` 字段查看。
- `jit`：`auto`（默认，arm64 Linux/macOS 宿主启用 BasicBlock JIT）、`no`、`region`
  或 `basic`；其他宿主按解释执行。
- `start`：默认 `true`；`false` 只保存配置，返回的 `started:false`，不消耗内存。

若启动失败，实例配置仍会保存并记录错误活动，工具返回 `isError`；修复问题后可直接用
`vessel_start_instance` 重试，不必重新创建。

`vessel_exec` 每次调用是独立进程，不保留上次的 `cd`、变量或后台作业。成功执行的 JSON：

```json
{
  "stdout": "mcp-ok",
  "stderr": "warn",
  "exit_code": 7,
  "duration_ms": 12,
  "truncated": false
}
```

命令非零退出码是正常结果，不是 `isError`；超时、实例未运行或执行失败才是工具错误。
输出有上限（约 1 MiB），达到上限时 `truncated` 可为 `true`。需要交互式输入时请使用
桌面「连接终端」。

### 网络、防火墙与映射

| 工具 | 必填参数 | 可选参数 | 说明 |
| --- | --- | --- | --- |
| `vessel_create_network` | `name` | `description` | 创建内部网络并自动分配独立 `/24` |
| `vessel_delete_network` | `network` | — | 删除空的非默认网络；`default` 或仍有成员时拒绝 |
| `vessel_add_egress_rule` | `effect`、`host` 及 `instance`/`network` 二选一 | `ports`、`allow_private` | 给实例或整个网络添加出站 allow/deny 规则 |
| `vessel_remove_egress_rule` | `rule_id` 及 `instance`/`network` 二选一 | — | 按 ID 移除一条规则 |
| `vessel_add_port_mapping` | `instance`、`guest_port` | `proto`、`host_ip`、`host_port` | 发布 TCP/UDP 实例端口到宿主机 |
| `vessel_remove_port_mapping` | `instance`、`port_id` | — | 移除映射，运行中立即关闭监听 |
| `vessel_add_mount` | `instance`、`host_path`、`guest_path` | `read_only`（默认 `true`）、`owner` | 映射宿主机绝对目录到 Linux 绝对路径 |
| `vessel_remove_mount` | `instance`、`mount_id` | — | 移除映射，不删除任一侧文件 |
| `vessel_set_registry` | `address` | — | 设置 Docker Hub 拉取/加速地址；空字符串恢复官方 |

**出站防火墙**

- `effect`：`allow` 或 `deny`。`host`：域名、通配符/域名、IP、CIDR 或 `*`。
- `ports`：1–65535 的整数数组；省略或空数组是所有端口。重复端口自动去重。
- `allow_private`：只对 allow 规则有意义，允许访问 loopback/私网地址；deny 规则忽略它。
- 两层规则合并：**任一 deny 优先；否则任一 allow 放行；否则默认拒绝**。无外网规则时仍可
  访问同一内部网络的成员；外部访问遵循规则，运行中实例的改动需重启加载。
- 对运行中实例添加/移除规则会置 `restart_required:true`。网络总规则修改会让所有运行中
  成员进入待重启状态，返回 `affected_running_instances` 与 `restart_required`。
- 规则 ID 从 `vessel_get_instance` 的 `egress` 或 `vessel_list_networks` 的 `egress`
  读取。`vessel_add_egress_rule` 返回新建的 `rule` 对象及 ID。

**端口映射**

- `proto` 默认 `tcp`，可选 `udp`；`host_ip` 默认 `127.0.0.1`；`host_port` 默认 0 自动选择。
- 实例运行中：立即调用宿主发布逻辑，返回 `published_now:true`、`port.id` 以及
  `port.live_endpoint`（实际绑定地址）；也出现在 `instance.runtime.published`。
- 实例已停止：只保存配置，`published_now:false`，没有 `live_endpoint`；下次启动时绑定。
- `host_port:0` 时存储的是自动选择策略，实际端口在每次启动/映射时可能变化；要稳定地址
  请指定固定宿主端口。`host_ip:"0.0.0.0"` 会把端口暴露到宿主可达网络，请谨慎使用。
- 同一实例重复的固定 `host_ip + host_port + proto` 会被拒绝；端口已被其它进程占用时
  发布失败且不会写入无效配置。

**文件夹映射**

- `host_path` 必须是宿主机上已经存在的目录绝对路径；`guest_path` 以 `/` 开头且不能为 `/`；
  同一实例内清理后的 `guest_path` 不能重复。
- `read_only` 默认 `true`；只有显式 `"read_only":false` 才允许客户机修改或删除宿主目录
  中的文件。无论哪种模式都不删除宿主文件。
- `owner` 可选，格式 `UID:GID`（也可只填 UID，GID 默认同 UID）；留空是 go-linux 默认
  1000:1000。需要切换非默认用户并对挂载文件 chmod 的服务可设置，例如 MySQL 的
  `mysql` 用户通常是 `999:999`。
- 不自动重启；运行中实例返回 `restart_required:true`，调用 `vessel_restart_instance`
  后客户机才可访问。

### 镜像、构建与产物

| 工具 | 必填参数 | 可选参数 | 说明 |
| --- | --- | --- | --- |
| `vessel_pull_image` | `image` | — | 拉取含 `linux/arm64` 的 OCI 镜像并转换为本地缓存 |
| `vessel_remove_image` | `image` | — | 按引用或缓存 ID 从缓存移除镜像 |
| `vessel_export_image` | `image` | — | 把已缓存镜像导出为 `.img` 产物 |
| `vessel_build_image` | `name`、`vesselfile` | `context_dir`、`args`、`allow_network`、`memory_mb` | 保存/更新 Vesselfile 配方并构建镜像 |
| `vessel_snapshot_instance` | `instance` | — | 为运行中实例创建 `.snap` 完整内存快照 |
| `vessel_import_image` | `path` | `ref` | 导入本地 tar / OCI 布局 / .img 到镜像缓存 |
| `vessel_list_files` | `instance` | `path` | 列举 guest 目录（默认 /） |
| `vessel_read_file` | `instance`、`path` | — | 读取 guest 文本文件（≤128 KiB） |
| `vessel_tag_image` | `image`、`ref` | — | 给缓存镜像添加新引用 |
| `vessel_prune_images` | — | — | 清理未被实例/配方引用的缓存镜像 |
| `vessel_apply_spec` | `yaml` | — | 应用 vessel.yaml 声明式规格 |
| `vessel_export_spec` | — | — | 导出工作区为 vessel.yaml |
| `vessel_list_templates` | — | — | 列出内置模板库 |
| `vessel_apply_template` | `template` | — | 应用内置模板 |
| `vessel_pack_runtime` | `instance` | — | 生成可携带 `.vesselpack` 运行时包 |

- **拉取/移除/导出**：`vessel_pull_image` 成功后返回 `pulled` 与最新 `images` 列表，并更新
  桌面镜像缓存。`vessel_remove_image` 不删除已有 `.img` 或运行时包，也不影响运行中实例
  已打开的镜像句柄。`vessel_export_image` 只导出已缓存镜像，不会联网拉取；返回
  `artifact`（含实际 `path`、`size_bytes`）。实例启动优先使用本地缓存，只有缓存缺失时
  才联网拉取；显式 `vessel_pull_image` 仍会请求注册表刷新引用。
- **Vesselfile 构建**：`name` 最长 64 字符；同名（不区分大小写）会更新现有配方并产生
  一条新的构建记录，不会覆盖旧镜像文件。`context_dir` 是 COPY 的源根目录，省略时是
  Vessel 进程当前工作目录；`args` 是字符串到字符串的对象；`allow_network` 默认 `false`；
  `memory_mb` 默认 512、允许 256–2048。
- 构建成功返回 `recipe_id`、`build_id`、`image_file`、`image_digest`、`image_size_bytes`、
  `steps`、`base`、`duration_ms`、`config`（ENV/WORKDIR/USER/EXPOSE/ENTRYPOINT/CMD）
  与 `log`（超过约 64 KiB 只返回尾部，`log_truncated:true`）。完整日志在构建记录中。
- 构建失败返回 `isError`，文本包含失败原因、构建记录 ID 与最近日志；失败记录仍保留在
  工作区，可在桌面「打包 → 构建」中查看和删除。将成功返回的 `build_id` 传给
  `vessel_create_instance` 即可直接启动；镜像 CMD/ENTRYPOINT 会自动运行，输出在实例的
  `runtime.startup` 中。
- 当前 Vesselfile v1 支持 `FROM`、`ARG`、`ENV`、`WORKDIR`、`RUN`、`COPY`、`USER`、
  `EXPOSE`、`CMD`、`ENTRYPOINT`；不支持多阶段构建、`COPY --from`、heredoc、缓存层等。
  客户机是模拟 arm64，且基础系统没有包管理器；需要 `apk` 等工具时请 `FROM alpine:3.22`
  这类真实镜像并拉取。构建期默认禁止外网，只有 `allow_network:true` 才允许 RUN 出站。
- **快照**只支持运行中实例，产物为工作区 `artifacts/` 下的 `.snap`，包含完整内存与进程
  状态；外部镜像、宿主机映射和网络连接不会进入快照，只可由相同 go-linux 构建读取。
  当前没有 MCP 快照恢复工具。
- **运行时包**对运行或停止的实例都可生成，记录在产物列表。文件是 ZIP，包含
  `manifest.json`、README，使用 OCI/构建镜像时还含 `image.img`；基础系统不带镜像。
  宿主文件夹映射、固定 IP 与来源路径不会进入包，导入时重新分配。MCP 当前不提供包导入。

## 常见工作流

### 创建内置实例并运行命令

```json
{"name": "demo", "memory_mb": 256}
```

```json
{"instance": "demo", "command": "uname -a; cat /etc/os-release"}
```

用 `vessel_get_instance` 可以确认 `running:true`、固定 IP、启动命令输出与实时资源；
不再需要时用 `vessel_delete_instance` 清理。

### 构建服务镜像、启动并发布端口

1. `vessel_build_image` 传入带 `ENTRYPOINT`/`CMD` 的 Vesselfile，可参考
   [HTTP 服务示例](../examples/http-server/README.md)。`COPY` 的源文件必须在
   `context_dir` 内。
2. `vessel_create_instance` 传入返回的 `build_id` 与实例名；不要同时传 `image`。
3. `vessel_add_port_mapping` 传入实例与 `guest_port`，从返回的 `port.live_endpoint`
   或 `instance.runtime.published` 得到宿主实际地址。
4. 在宿主访问并验证服务。需要外网出站时再添加 allow 规则并重启实例；新规则不会自动
   应用于已运行的客户机。

### 修改运行中实例

防火墙、文件夹映射和已停止实例的端口修改可能返回 `restart_required:true`。可先批量
完成这些修改，再调用一次 `vessel_restart_instance`。运行中的端口添加/移除会立即改变
宿主监听；固定 IP、实例配置与内存以外的持久化数据在重启后保留。

## 安全边界

- **stdio 传输**：`vessel --mcp-stdio` 以无头模式在 stdin/stdout 上提供同一套
  工具（换行分隔 JSON-RPC），适合把 Vessel 作为子进程启动的客户端：
  `{"mcpServers":{"vessel":{"command":"/path/to/vessel","args":["--mcp-stdio"]}}}`。
  工作区与桌面应用相同（可用 `VESSEL_DATA_DIR` 指定），只读模式设置同样生效；
  令牌鉴权不适用于 stdio（本地管道即信任边界）。不要与桌面应用同时对同一
  工作区写入。
- 只绑定 IPv4 回环 `127.0.0.1`，不监听局域网/公网接口。`Host` 必须是
  `127.0.0.1`/`localhost`/`::1` 且端口与当前监听端口一致；带 `Origin` 的请求只接受
  同端口的回环 HTTP(S) 来源，其他浏览器来源直接 `403`，以防 DNS 重绑定与跨源网页调用。
- 可选 Bearer 访问令牌鉴权与只读模式（「设置 → MCP 服务」）：开启令牌后每个
  请求必须携带 `Authorization: Bearer <令牌>`，否则 401；只读模式下
  tools/list 只暴露查询类工具、写工具调用被拒绝。没有用户隔离或速率限制；
  未开启令牌时，能访问本机回环端口的本地进程拥有与操作桌面
  Vessel 相同的控制能力，包括在实例里执行命令、读写显式映射的宿主目录、发起拉取等。
  不要把端口反向代理到不可信网络，也不要把此服务当作多租户 API。
- `vessel_exec`、读写挂载、构建/运行不可信代码和发布到 `0.0.0.0` 都可能影响宿主资源；
  Vessel/go-linux 不是抗恶意代码的强隔离沙箱。默认映射只读、默认禁止构建期外网；谨慎
  显式关闭这些保护。
- MCP 工具产生的所有变更与桌面操作一样写入活动记录（`vessel_get_activity` 可读），
  但不会保存模型的对话内容。服务不提供直接读取任意宿主文件或工作区外的通用文件 API；
  读取客户机文件仅限已启动实例及其显式文件夹映射。

## 代码与测试

- `internal/mcp/`：独立于 UI 的 JSON-RPC 2.0/MCP 分发与 Streamable HTTP 处理器、Origin/Host
  校验、工具错误封装、取消与协议测试，无第三方 MCP SDK 依赖。
- `internal/app/mcp_service.go`：应用生命周期中的监听、停止、状态与设置保存。
- `internal/app/mcp_backend.go`、`mcp_tools.go`、`mcp_lifecycle.go`、`mcp_config_tools.go`、
  `mcp_package_tools.go`：通过 UI 线程同步派发读写工作区状态，耗时操作在请求 goroutine
  调用运行引擎；`internal/app/mcp_guide.go` 提供初始化说明与 `vessel://guide` 资源。
- `internal/app/mcp_service_test.go`：真实 loopback HTTP 端点测试，包括所有工具注册、工作区配置 CRUD、
  真实 go-linux 实例的创建/exec/端口/映射/快照/打包/重启/启停、真实 Vesselfile 构建与
  从构建启动，以及设置页的启停、非法端口和端口占用回滚。

```powershell
go test -count=1 ./internal/mcp ./internal/core
go test -count=1 -run 'TestMCP' -v ./internal/app
```
