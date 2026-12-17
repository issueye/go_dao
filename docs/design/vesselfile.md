# Vesselfile 设计稿

> 状态：v1 已实现（2026-12-17）。本稿保留为设计基线；最初仅保存的 CMD/ENTRYPOINT
> 已按用户反馈改为在实例启动时自动执行，实现差异见文末。

给 Vessel 增加一个类似 Dockerfile 的构建功能：用一个文本文件描述 Linux
实例的环境，由 Vessel 在临时 guest 中执行，产出一个可反复用来新建实例的镜像。
不依赖 Docker、Podman、BuildKit 或 WSL。

## 1. 目标

- 一个纯文本 `Vesselfile` 就能表达基础镜像、安装、复制文件、工作目录和环境变量。
- 构建是真实执行的：`RUN` 在 Linux/arm64 guest 中运行，失败会让构建失败。
- 结果是普通的 Vessel 镜像文件（转换后的 `.img`），可以直接：
  - 用来创建新实例；
  - 导出；
  - 随 `.vesselpack` 一起打包。
- 构建过程独立于用户正在运行的实例；不修改基础镜像，不把临时构建机留在工作区。
- 没有构建时网络也能工作；需要 `apk add` 等网络动作时必须由用户显式开启。
- 第一版只做“构建一个单阶段镜像”，不做完整 Dockerfile 兼容。

## 2. 非目标（v1）

- 多阶段构建（`FROM ... AS`、`COPY --from`）。
- `RUN --mount`、cache mount、heredoc、BuildKit 专有语法。
- `ADD`（远程 URL / 自动解包）、`VOLUME`、`HEALTHCHECK`、`STOPSIGNAL`、
  `ONBUILD`、`SHELL`。
- 层缓存、增量重建、构建并发度调优。
- Docker Registry 推送、签名、sbom、多架构镜像。
- 完整的容器编排（重启策略、健康检查驱动重建、依赖编排等）。`CMD` / `ENTRYPOINT`
  最初只作为元数据；当前实现会在实例启动时自动运行一次的语义见文末「v1 实现记录」。

不支持的行为要**解析时报错**并指到行号，不能悄悄忽略。

## 3. 用户流程

1. 在「打包 → 构建」点「新建构建」。
2. 填名称、`Vesselfile` 文本、构建上下文目录；如有 `ARG`，填构建参数；决定是否
   允许构建时访问外网。
3. 点「开始构建」：
   - 先做完整解析和静态校验，不合法直接报行号；
   - 缺基础镜像时先拉取 `linux/arm64` 镜像（使用现有镜像缓存）；
   - 显示步骤进度和日志：`[3/8] RUN apk add --no-cache ...`；
   - 可取消；取消会销毁临时构建机并删除未完成的产物。
4. 成功后显示结果摘要：耗时、镜像大小、步骤数、基础镜像、ENV/WORKDIR/USER/
   EXPOSE、最终命令（只存元数据），可「用此构建创建实例」「导出镜像」
   「查看日志」「重新构建」。
5. 从构建创建实例时，复用现有新建实例对话框，只是镜像来源变成该构建结果；
   实例的 `MachineSpec.ImageFile` 指向构建产出的 `image.img`。

「打包」页的现有分类是镜像 / 快照 / 运行时包；建议新增一个「构建」分类。

## 4. Vesselfile 文件格式

### 4.1 基本规则

- 默认文件名 `Vesselfile`（无扩展名，大小写不敏感）；界面选择的构建上下文目录
  默认取文件所在目录。
- 一行一条指令，`#` 开头是注释；支持行尾 `\` 续行。
- 指令关键字不区分大小写，文档和示例使用大写。
- 一条指令的参数可以用双引号/单引号包住空格；`CMD`、`ENTRYPOINT`、`RUN`
  也支持 JSON 数组形式，例如 `CMD ["/app/server", "--port", "8080"]`。
- 变量展开：`${NAME}` 和 `$NAME` 从之前声明的 `ARG` / `ENV` 取值。展开用于
  `ENV` 的值、`WORKDIR`、`COPY` 路径、`USER`、`EXPOSE`、`CMD`、`ENTRYPOINT`。
  未声明的变量在解析期报错。`RUN` 内部的变量由 `/bin/sh -c` 自己展开。
- `ARG` 在 v1 只能出现在 `FROM` 之后；默认值可被界面上的构建参数覆盖。
  构建参数会写进构建记录和日志（不是秘密通道）。
- 文件大小上限建议 64 KiB、最多 128 条指令，避免误贴超大文本卡死解析器。

### 4.2 v1 指令集

| 指令 | 语义 |
| --- | --- |
| `FROM <ref>` | 第一条非注释指令，且只允许一条。普通镜像引用走 OCI 镜像缓存；保留专用值 `FROM vessel-base` 表示 go-linux 内置 BusyBox 基础系统。`FROM local:<build>` 留到后续。 |
| `ARG NAME[=default]` | 声明构建参数；同名参数覆盖默认值；不写入最终镜像的 ENV。 |
| `ENV KEY=value [KEY2=value2]` | 向后持久化的环境变量；后续 RUN 可见，也写入结果镜像的 Config.Env。要求 `KEY=value` 形式，RHS 可含已声明变量。 |
| `WORKDIR <dir>` | 设置后续 RUN/COPY/CMD 的工作目录；相对路径相对当前值，默认继承基础镜像，最终默认 `/`。目录不存在时创建。最终写入 Config.WorkingDir。 |
| `RUN <command>` / `RUN ["exe","arg"]` | 在构建 guest 中执行一次。shell 形式用 `/bin/sh -c`；exec 形式直接执行。非零退出码让构建失败。每次执行有超时和输出上限。 |
| `COPY <src>... <dst>` | 从宿主构建上下文复制文件或目录到 guest。src 必须是上下文内的相对路径；拒绝 `..`、绝对路径和逃出上下文的符号链接。保留常见权限位；目标目录规则接近 Docker（多源或 dst 以 `/` 结尾时视为目录）。 |
| `USER <name-or-uid>[:group]` | 设置后续 RUN 的用户；最终写入 Config.User。 |
| `EXPOSE <port>[/tcp|/udp] ...` | 只记录建议的暴露端口（默认 tcp），写入 Config.ExposedPorts；不会自动创建端口映射。创建实例时可以作为建议显示，由用户确认是否添加。 |
| `CMD [...]` / `ENTRYPOINT [...]` | 写入结果镜像的 Config，并在用该镜像启动实例时自动执行。JSON 数组形式对应 Exec，字符串形式对应 `/bin/sh -c`。 |
| `LABEL k=v ...` | 可选，仅作信息记录；如果 v1 来不及做就明确拒绝。 |

凡是表中的“可选”或依赖基础镜像行为的细节，都要有单测/集成测试确认后才算承诺。

### 4.3 示例

```dockerfile
# Vesselfile
FROM alpine:3.22

ARG APP_DIR=/app
ENV PORT=8080 TZ=UTC

RUN apk add --no-cache ca-certificates tzdata
WORKDIR ${APP_DIR}
COPY ./server /app/server
RUN chmod +x /app/server

USER 1000:1000
EXPOSE 8080/tcp
CMD ["/app/server", "-addr", "0.0.0.0:8080"]
```

构建结果中的 `/app/server` 会在新实例启动时自动运行；其输出可在实例概览和终端查看。

## 5. 构建模型

### 5.1 解析和计划

`internal/core/vesselfile` 是纯函数式解析/校验层：

- 输出 `Plan`：基础镜像、指令列表、ARG 声明、每条指令的源行号、原始文本；
- 诊断带行号/列号，例如 `Vesselfile:7: unknown instruction "RUNN"`；
- 在拉镜像或启动构建机前完成所有语法、变量和路径静态校验；
- `Plan` 是确定性的；同一输入得到同一文本摘要，供以后做缓存键。

### 5.2 临时构建机

- 用 `golinux.New` 从基础镜像启动一台**临时** machine：
  - 不加入用户的内部网络、不发布端口、不挂载任何宿主目录；
  - 默认无外网；recipes 可以显式开一个构建期 egress 设置
    （复用现有 `EgressRule` 的校验/编辑器；规则只活到构建结束）；
  - 内存默认 512 MiB（可在构建设置里调，沿用实例的内存选项）；
  - 环境隔离：不传宿主环境变量，`HOME`/`PATH` 等来自基础镜像或 guest 默认值。
- 构建状态保存在 builder 的 Go 结构中：当前 env map、workdir、user、arg、
  exposed ports、cmd/entrypoint。
- 每个 RUN 用 `vm.Command("/bin/sh","-c",command)` 或 exec 形式，并以
  `Cmd.Env`/`Cmd.Dir`/`Cmd.User` 覆盖为当前构建状态；stdout/stderr 收集到构建日志。
  非零退出码、超时、取消都让构建失败，并把步骤号/退出码写进结果。
- `COPY` 由宿主侧读出上下文，生成 tar 后用 `Machine.CopyTo` 写入 guest；
  `RUN` 看不到宿主目录，只能看到已经 COPY 进去的内容。
- `WORKDIR` 创建目录、`ENV/WORKDIR/USER/EXPOSE/CMD` 更新构建状态，不需要额外 guest 命令。
- 每条 RUN 完成后清理该步骤残留的后台进程，再做一次 `sync`，保证快照时没有
  进程还在写文件。若清理不掉，构建失败而不是把半写入状态封进镜像。

建议上限（常量集中定义，后续可调）：每条 RUN 10 分钟、总构建 30 分钟、日志保留
末尾 4 MiB；内存限制沿用 `golinux.Limits`。超时/取消会调用构建 context 取消，
关闭临时 machine，清理临时目录。

### 5.3 从 rootfs 到可复用镜像

这是实现前最需要做技术验证的一段。v1 目标是生成**干净的 rootfs 镜像**，不把
`go-linux` 的内存快照当镜像用：

1. 构建完成后，用 go-linux 的 `Machine.CopyFrom(ctx, "/", tarWriter)` 导出
   整个 guest 根文件系统（验证并排除 `/proc`、`/sys`、`/dev`、`/run` 等虚拟树，
   以及构建器自己的临时文件）。
2. 把 tar 写成一层 OCI layer，构造最小 OCI image layout，追加当前元数据为
   config：architecture=arm64、os=linux、Env、WorkingDir、User、ExposedPorts、
   Entrypoint、Cmd；再调用现有的 `oci.Load` 转换路径。
3. 把转换后的 image 用 `Image.WriteTo` 写到构建目录的 `image.img`，并记录
   SHA-256。`oci.Load` 走的是 Vessel 已有的镜像转换/缓存代码，不引入新运行时。
4. 结果 `ImageFile` 交给现有 `Manager.Start` 的 `openImage`（`oci.Read`）使用。
   `Manager` 的启动、终端、端口发布等路径不需要知道它来自 Vesselfile。

**需要先做 spike 的未知点**：`CopyFrom("/")` 对设备节点、扩展属性、硬链接、
whiteout、多字节文件名和权限位的实际表现；若它不适合做 OCI 层，就改用
`Machine.FS(ctx)` 遍历 rootfs 生成 tar。若两者都不能保真，则 v1 要明确列出
“不保留 xattr/设备节点”等限制，不能悄悄产出坏镜像。

结果不保留 Docker layer 缓存，也不包含临时构建机的内存。每次成功构建得到一个新
的 `image.img`。

### 5.4 失败与取消语义

- 解析错误：不创建任何 image，不启动 VM；显示行号。
- 拉取失败 / 构建机启动失败 / RUN 非零退出：记录失败结果、步骤号、
  日志路径，删除临时 `.img`，关闭构建机。
- 取消：`context.CancelFunc` 终止当前 RUN，关闭构建机，删除未完成的产物。
- 应用重启：进行中的构建不会恢复；启动时把它们标记为 `interrupted`，只保留日志。
- 清理：只删除 `workspace/builds/<临时>/`；不碰任何已有用户实例。
- 同一配方同时只允许一个构建任务；不同配方可以各自跑（共用 `Manager` 的资源限制）。

## 6. 数据模型与存储

### 6.1 新增 State

`StateVersion` 从 1 升到 2；旧状态按缺省值读入即可，无需写迁移脚本。

```go
type BuildRecipe struct {
    ID          string
    Name        string
    Vesselfile  string   // 最近一次保存的文本
    ContextDir  string   // 宿主上的绝对目录；不进入运行时包
    Args        map[string]string
    AllowNet    bool     // 或复用 []EgressRule 的构建期规则
    Egress      []EgressRule
    CreatedAt   time.Time
    UpdatedAt   time.Time
    LastResult  string   // BuildResult.ID
}

type BuildResult struct {
    ID         string
    RecipeID   string
    Status     string    // success / failed / cancelled / interrupted
    Step       int       // 失败时的 1-based 步骤
    Error      string
    ImageFile  string    // 成功时 image.img 的绝对路径
    ImageDigest string
    ImageSize  int64
    LogFile    string
    StartedAt  time.Time
    FinishedAt time.Time
    Config     BuildImageConfig // Env, WorkingDir, User, ExposedPorts, Cmd, Entrypoint
}
```

（字段名/嵌套还可再收敛，重点是：配方是用户可编辑的，结果是不可变的构建记录；
结果不由 `Artifacts` 混存，打包页的构建分类单独显示。）

### 6.2 文件布局

```text
workspace/
  builds/
    <result-id>/
      image.img       # 成功时：可由 oci.Read 读取的转换镜像
      build.log       # 文本日志（截断到末尾 4 MiB）
      lock.json       # 规范化指令、base ref/digest、args 摘要、镜像 sha256、时间
```

- 删除一个仍被 `MachineSpec.ImageFile` 引用的结果时，不直接删文件：先提示哪些
  实例正在使用，要求先删除这些实例或确认让它们失效。
- 删除配方不自动删除历史结果；可选「清理未引用的构建」。
- `.vesselpack` 不变：构建实例的 `ImageFile` 本来就是普通镜像文件，现有打包逻辑
  会把 `image.img` 放进包里。ContextDir 不会进运行时包（和宿主文件夹一样是本地路径）。
- `Artifacts` 历史可以记录构建成功/导出的路径，方便现有「动态」和导出 UI 复用。

## 7. UI 草案（实现按此扩展，不另起一套对话框框架）

「打包」页增加「构建」分类：

- 列表卡片：名称、FROM、最后状态/时间、结果大小；按钮「构建」「编辑」「删除」
  「用此构建创建实例」。
- 新建/编辑对话框：
  - 名称、构建上下文目录（可「浏览…」）、`Vesselfile` 多行文本框；
  - 可折叠的高级项：ARG、构建内存、构建期网络（默认关闭）、构建期 egress 规则；
  - 底部主按钮「保存并构建」。
- 构建中详情：步骤列表（待执行/运行/成功/失败）、当前步骤耗时、滚动日志尾部、
  「取消构建」。
- 成功结果摘要：基础镜像、耗时、镜像大小、digest、Config 摘要（ENV/WORKDIR/USER/
  EXPOSE/CMD）；「用此构建创建实例」「导出镜像」「查看日志」「重新构建」。
- 新建实例：
  - 镜像来源第三类「构建结果」，选择已有成功结果；`EXPOSE` 显示的端口只是建议，
    不自动写 `Ports`；
  - 默认把 `ImageFile` 设为该结果 `image.img` 的绝对路径；内存、网络、别名等和
    现有逻辑一样。
  - 构建结果没有可用成功镜像时，该入口禁用。

## 8. 安全边界

- 构建机没有用户宿主文件夹挂载，不加入用户内部网络、不发布端口；宿主环境变量
  不进入 guest。构建上下文只有在 `COPY` 时由宿主读入 guest。
- `RUN` 本来就是执行任意代码；构建仍受 guest 的资源限制。`COPY` 源路径严格限制
  在上下文目录内，拒绝 `..`、绝对路径、逃出上下文的符号链接。
- 构建期外网默认关闭；打开是显式选项。`FROM` 拉取基础镜像用宿主现有 OCI 缓存/
  网络路径，和构建期 egress 是两件事，UI 要分开写清楚。
- `ARG`/`ENV` 会持久化到记录/日志，不提供 secret 机制；文档明确不允许放密码。
- `Vesselfile` 和普通 Dockerfile 一样是可信用户输入，不是安全边界。

## 9. 验证计划

- 解析器单测：续行/注释/引号/JSON 数组/大小写/未知指令/未定义变量/`COPY` 路径逃逸，
  全部带行号。
- 构建核心集成测试（真实 go-linux，不用 mock）：
  - `FROM vessel-base` + `RUN` 写文件 + `COPY` 文件 → 新 image 能启动，文件读回一致；
  - ENV、WORKDIR、USER 在后续 RUN 和结果实例里生效；
  - RUN 失败/取消：结果含步骤号和日志，无残留构建机/临时镜像；
  - COPY 绝对路径、`..`、越界 symlink 拒绝；
  - 结果可 `PackRuntime`，导入后用新实例启动并读到文件；
  - EXPOSE 只生成元数据，不自动发布端口。
- UI 无头测试：新建配方→解析错误显示行号→构建成功摘要→用构建创建实例→删除保护。

## 10. 分阶段

1. **Spike**：确认 rootfs 导出 → OCI → `oci.Load` → `Manager.Start` 能完整跑通，
   记录元数据保真限制。失败就调整 5.3，不能带着未知继续。
2. **MVP**：解析器 + `FROM`/`RUN`/`COPY`/`ENV`/`WORKDIR`，临时构建机，
   结果镜像、BuildResult、核心集成测试；UI 最小「构建」页（新建、构建、日志、
   用结果创建实例）。
3. **补全**：`ARG`、`USER`、`EXPOSE`、`CMD`/`ENTRYPOINT` 元数据，编辑器体验、
   结果导出/删除保护、文档。
4. **后续**：缓存/增量、`FROM local:<build>` 派生构建、多阶段构建。（自动 CMD 已提前实现。）

## 11. 需要用户确认的取舍

以下按**推荐默认值**写；确认后先做 Spike 和 MVP：

1. 构建结果做成独立 `.img` 镜像（推荐，能导出/打包/新建实例），而不是只保存一台
   实例的内存快照。
2. v1 指令范围为 `FROM`、`ARG`、`ENV`、`WORKDIR`、`RUN`、`COPY`、`USER`、
   `EXPOSE`、`CMD`、`ENTRYPOINT`；`CMD` 只作元数据，不自动启动。
3. 构建期外网默认关闭；需要 `apk add` 时在构建设置里显式开启。
4. 默认文件名 `Vesselfile`，构建上下文默认是文件所在目录。
5. UI 放到「打包 → 构建」新分类，不新增顶级导航。

如果需要更强的一点：是否要第一版就支持 `FROM local:<build>` 派生构建，还是先只用
OCI 镜像引用和 `FROM vessel-base`。（推荐先不做，等基本构建稳定再加。）

## 12. v1 实现记录

- 核心实现在 `internal/core/vesselfile.go`（解析）、`vesselfile_build.go`（执行）、
  `vesselfile_copy.go`（COPY）、`vesselfile_oci.go`（rootfs → OCI → `.img`）。
- 构建期网络暂时简化成构建对话框里的一个**允许外网**开关（勾选即 `AllowAll`），
  尚未把 `EgressRule` 编辑器接进构建设置。
- 构建记录（成功/失败、日志、最终 ImageFile 和镜像 Config）保存在
  `State.BuildRecords`，镜像文件位于 `workspace/builds/<result-id>/image.img`；
  暂未单独写 `build.log` / `lock.json` 文件。
- `StateVersion` 升为 2；旧工作区加载时自动补齐，不会丢失原有实例/网络/产物。
- 其余按本稿实现：`FROM`/`ARG`/`ENV`/`WORKDIR`/`RUN`/`COPY`/`USER`/`EXPOSE`/
  `CMD`/`ENTRYPOINT`，无宿主挂载的临时构建机，以及 `ui.NewTester` 的构建→创建实例
  端到端测试。
- **后续修正（自动执行 CMD/ENTRYPOINT）**：`Manager.Start` 通过 go-linux 的
  `Machine.Entrypoint()` 在实例启动时自动运行镜像的 `ENTRYPOINT + CMD`，沿用镜像的
  `WORKDIR`、`USER` 与 `ENV`。启动程序运行在 guest PTY 中，`internal/core/workload.go`
  保留最近 256 KiB 的合并输出并保存退出码；概览页新增「启动命令」面板显示命令、状态与
  输出。终端连接时，若命令仍运行则附着并回放历史输出，`Ctrl+C` 可中断，断开只分离不
  结束进程；若命令已退出，则先回放输出，再进入交互式 `/bin/sh`。纯 `vessel-base` 或没有
  `ENTRYPOINT`/`CMD` 的镜像保持原行为。实现与回归测试见
  `internal/core/workload.go`、`internal/core/workload_test.go` 和 `internal/core/pty.go`。
- **HTTP 服务回归测试**：`TestVesselfileHTTPServerRunsAndAnswersPublishedPort` 用
  `FROM vessel-base` 构建一个以 `CMD ["sh", "-c", "... nc -l -p 8080 ..."]` 为启动命令
  的镜像，验证实例启动即运行服务、`EXPOSE` 之外的显式端口映射可经宿主
  `GET /healthz` 得到 200 与预期正文、断开终端后常驻进程继续服务并能响应第二次请求。
