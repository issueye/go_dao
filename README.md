# Vessel

**在桌面里创建、连接、联网并打包真正的 Linux。**

Vessel 是一个使用 **Go + MyGo + Onevra** 构建的本地 Linux 运行时管理工作台。它把
[goccy/go-linux](https://github.com/goccy/go-linux) 的内嵌 Linux 内核做成一个可视化桌面应用：
无需 root、Docker、WSL 或 KVM，就能创建一台拥有独立内核的 Linux 实例、打开集成终端、
配置内部网络与出站防火墙、发布端口、映射宿主机文件夹，并把运行时导出成可携带的文件。

![Vessel 概览：实例、网络与打包](docs/screenshots/23-full-window.png)

> 上图由 `ui.NewTester` 无头渲染，不包含系统窗口标题栏；实际窗口还会显示 Onevra
> Shell 的悬浮标题栏与侧栏折叠控件。更多预览见 [docs/screenshots](docs/screenshots)。

## 能做什么

| 能力 | 在 Vessel 里 |
| --- | --- |
| **新建 Linux** | 从内置 go-linux 基础系统即开即用，或填写 OCI 镜像引用（如 `alpine:3.22`）。可设置内存（256 MB–2 GB）、内部网络、别名与 JIT 模式。名称同时作为网络主机名。 |
| **连接 Linux** | 启动实例后打开「连接终端」会自动建立**真正的 PTY `/bin/sh` 会话**：go-linux 的 `Cmd.Terminal` 在 guest 中分配伪终端，MyGo 终端插件（libghostty-vt）渲染屏幕并编码键盘输入。支持持久 shell（`cd` / `export` 保留）、方向键与命令历史、Tab 补全、Ctrl+C、全屏程序、窗口 resize、快捷命令、断开/重新连接和清空。 |
| **网络管理** | 创建、选择、删除内部网络；同一网络中的实例可按名称或别名互访。为实例添加允许/拒绝的出站规则（域名、通配符、IP、CIDR、端口、私网许可），以及把实例的 TCP/UDP 端口发布到宿主机。 |
| **文件夹映射** | 在实例详情的「文件夹」页把一个宿主机文件夹映射到 Linux 内的绝对路径（例如 `/work`）。可选只读（默认）或读写；映射在重启后生效。 |
| **打包** | 拉取并转换 `linux/arm64` OCI 镜像；用 Vesselfile（类 Dockerfile 文本配方）构建新镜像；导出 `.img` 转换镜像；为运行中的实例创建 `.snap` 完整内存快照；生成可导入的 `.vesselpack` 运行时包（配置 + 可选镜像）。 |
| **工作区** | 实例、网络、动态、产物与外观设置自动持久化到本地 `state.json`；重启应用后可以再次启动已保存的实例。 |
| **其他** | 活动记录、产物在文件夹中显示、浅色/深色/跟随系统、可调整宽度的网络列表、错误内联反馈与 Toast、复制路径等。 |

### 界面截图

| 新建 Linux | 连接终端 |
| --- | --- |
| ![新建 Linux 对话框](docs/screenshots/03-create-dialog.png) | ![连接终端并执行命令](docs/screenshots/09-terminal-output.png) |

| 实例网络：出站规则与端口 | 网络管理：内部网络与成员 |
| --- | --- |
| ![实例网络页](docs/screenshots/11-machine-network.png) | ![网络管理页](docs/screenshots/14-networks-lab.png) |

| 文件夹映射 | 添加文件夹映射 |
| --- | --- |
| ![实例文件夹映射页](docs/screenshots/11b-machine-folders.png) | ![添加文件夹映射](docs/screenshots/11c-mount-dialog.png) |

| 打包：运行时包 | 深色主题 |
| --- | --- |
| ![打包页](docs/screenshots/17-packages-runtime.png) | ![深色主题概览](docs/screenshots/24-full-window-dark.png) |

## 快速开始

### 环境

- Go **1.27.3+**（`go.mod` 使用该语言版本；旧工具链通过 `GOTOOLCHAIN=auto` 自动下载即可）
- 宿主：已在 **Windows amd64** 上实际运行验证；macOS / Linux 由 go-linux 支持，Vessel
  的纯 Go 归档和代码可交叉构建，**Linux 图形界面尚未在本机实测**。
- 仅支持包含 **`linux/arm64`** 变体的 OCI 镜像；客户机 CPU 始终是模拟的 arm64。
- 无 cgo：`CGO_ENABLED=0` 可构建。

### 直接运行

```powershell
go run .
```

首次运行会在系统用户数据目录下创建 `Vessel/workspace/`。开发或演示时可以把工作区放到
项目目录内，实现完全隔离：

```powershell
$env:VESSEL_DATA_DIR = "$PWD\.vessel-dev"
go run .
```

工作区布局：

```text
<workspace>/
  state.json          # 实例、网络、产物、动态、外观
  images/             # 转换后的 OCI 镜像缓存；导入包的 image.img 也在这里
  artifacts/          # .img / .snap / .vesselpack
```

### 构建与打包

```powershell
# MyGo 原生应用包（Windows；自动包含 resources/ 里的图标、许可证与第三方声明）
go tool mygo build -platform windows/amd64 -skip-installer

# 任意宿主交叉编译纯 Go 可执行文件
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags="-s -w" -o dist/vessel-linux-amd64 .

# Linux 应用包（需要 GTK 等桌面运行库的 Linux 宿主；可交叉构建）
go tool mygo build -platform linux/amd64
```

仓库里的 `mygo.json`、`resources/icon.png` 和 `resources/THIRD-PARTY.md` 已配置好
MyGo 的应用包。Windows 构建产物位于 `dist/windows-amd64/`。

## 使用指南

### 1. 新建 Linux

点击侧栏或页面右上角的「新建 Linux」。在对话框里：

1. **实例名称**：例如 `edge-gateway`。它同时是内部网络中的主机名。
2. **OCI 镜像引用（可选）**：留空使用内置 go-linux 基础系统；填写 `alpine:3.22` 等
   引用会先拉取并转换镜像。常用镜像有快捷按钮。
3. **内存**、**内部网络**、**处理器加速**、**网络别名**。
4. 点击「创建并启动」。创建后直接进入实例详情；内存快照仅对运行中的实例可用。

JIT 选项（Region / BasicBlock）只在 arm64 Linux / macOS 宿主生效，其他宿主自动使用
解释器。Vessel 还会为所有实例启用 go-linux 的地址空间随机化。

### 2. 连接 Linux

实例详情 →「连接终端」。如果实例未运行，页面提供「启动实例」；运行中的实例会自动建立
真正的 **PTY `/bin/sh` 会话**。

- 连接使用 go-linux 的 `Cmd.Terminal` 在 guest 中分配伪终端（PTY），屏幕由 MyGo 终端插件
  （libghostty-vt）解析和渲染，输入由它按终端模式编码后写入 PTY。
- 连接成功后终端自动获得焦点，直接在控制台里输入命令即可；点击控制台也会让它获得焦点。
- 这是持久的交互式 shell：`cd /tmp`、`export FOO=bar` 等状态会在后续命令中保留，并支持
  方向键 / 命令历史、Tab 补全、Ctrl+C、`read` 等交互式输入、全屏程序和窗口 resize
  （SIGWINCH）。
- 「快捷命令」按钮向 PTY 发送常用诊断命令；「断开会话」关闭 PTY 和终端模拟器。`exit`
  或连接结束时页面会显示「重新连接 PTY 终端」；实例启停、重启时旧会话也会关闭。
- 首次用 `go run` / `go test` 打开终端时，MyGo 会按插件说明下载 libghostty-vt 原生库到
  缓存；`mygo build` 的打包版会把对应平台的库放进资源，不需要另装终端依赖。

### PTY 测试程序

[`cmd/vessel-pty-test`](cmd/vessel-pty-test/README.md) 是一个可放进 Linux/arm64 guest
的 Go 测试程序。已构建的静态可执行文件在 `dist/arm64-pty-test/vessel-pty-test`：
它会检查 stdin/stdout/stderr 是否都是 TTY，打印终端尺寸和 `TERM`，并演示颜色、宽字符、
回车重绘、窗口 resize（SIGWINCH）和捕获 Ctrl+C（SIGINT）。输入 `help` 可查看命令；
输入 `exit` 退出。

可以先把文件放到宿主文件夹映射中挂进实例，或复制到 guest 的 `/tmp` 后执行
`chmod +x /tmp/vessel-pty-test && /tmp/vessel-pty-test`。

### HTTP 端口发布测试程序

[`cmd/vessel-http-test`](cmd/vessel-http-test/README.md) 是一个在 guest 里监听
`0.0.0.0:8080` 的 Go HTTP 测试服务；已构建的 linux/arm64 静态文件在
`dist/arm64-http-test/vessel-http-test`。在 guest 中运行后，到实例详情 →「网络」→
「端口映射」添加一条 TCP 映射（宿主 IP 用 `127.0.0.1` 仅本机可访问，用 `0.0.0.0`
可让局域网访问；实例端口填 `8080`，宿主端口可填 `0` 自动选择），然后从宿主访问：

```powershell
curl.exe http://127.0.0.1:18080/healthz
curl.exe http://127.0.0.1:18080/api/info
```

`/` 是状态页，`/api/info` 返回 JSON 诊断，`/api/echo?message=hello` 回显，`/slow?ms=2000`
测试长请求；服务默认记录每个请求的 remote address 和耗时（Ctrl+C 优雅停止）。

### 3. 网络管理

- **内部网络**：侧栏「网络」→ 新建网络。网络成员在实例「网络」页切换归属；内部同名网络
  由 go-linux 的进程内网络栈提供，成员可通过 `实例名:端口` 或别名互相访问。默认网络不能删除，
  有成员的普通网络也不能删除。
- **出站防火墙**：实例详情「网络」→「出站防火墙」→「添加规则」。
  - 允许 / 拒绝；主机可写 `example.com`、`*.example.com`、IP、CIDR 或 `*`。
  - 端口用逗号分隔；留空表示全部端口。
  - 允许规则可勾选「允许访问私网地址」。
  - **默认拒绝**，拒绝规则优先。
- **端口映射**：实例详情「网络」→「端口映射」→「添加端口」。
  - 默认监听 `127.0.0.1`，宿主端口填 `0` 会自动选一个空闲端口。
  - 实例停止时监听关闭；再次启动时按配置恢复。
- 网络成员关系或出站规则的修改会显示「未应用」提示；点击「立即重启」后生效。

### 4. 文件夹映射

实例详情 →「文件夹」→「添加文件夹映射」：

1. 填**宿主机文件夹**的绝对路径，或点「浏览…」选择目录。
2. 填 **Linux 内路径**，例如 `/work` 或 `/data/project`。不能是根目录 `/`，不能包含逗号。
3. **只读挂载（推荐）** 默认开启；关闭后 Linux 可以修改、删除这个宿主文件夹里的文件。
4. 点击「添加映射」。运行中的实例会显示「立即重启」才能生效。

挂载在实例启动时建立，停止即消失；映射范围只限所选目录，go-linux 会阻止 `..` 和符号链接
越出该目录。读写挂载会真实写回宿主机。运行时包不会携带宿主路径，导入后需要重新添加。

### 5. 打包

侧栏「打包」包含四个分类：

| 分类 | 说明 |
| --- | --- |
| **镜像** | 输入引用拉取 OCI 镜像（自动选 `linux/arm64` 并转换缓存）；可把缓存中的镜像导出为 `.img`。`.img` 可直接交给 go-linux 的 `oci.Read`。 |
| **内存快照** | 选择一个运行中的实例创建 `.snap`：包含客户机完整内存、进程和文件状态。只支持生成/导出；当前界面**不提供**从快照恢复的入口。 |
| **运行时包** | 生成 `.vesselpack`；「选择 .vesselpack…」可导入。导入会校验格式与镜像、解出 `image.img`，并创建一条新的**未启动**实例记录。 |
| **构建** | 用 Vesselfile 写配方：在临时 go-linux 构建机里执行 `RUN` / `COPY` 等指令，导出修改后的 rootfs 为新的 `.img`。 |

### Vesselfile 构建

「打包 → 构建 → 新建 Vesselfile」。一个可运行的配方示例：

```dockerfile
FROM vessel-base
WORKDIR /app
COPY ./hello.txt /app/hello.txt
RUN echo ready > /app/ready.txt
EXPOSE 8080
CMD ["sh"]
```

- 支持 `FROM`、`ARG`、`ENV`、`WORKDIR`、`RUN`、`COPY`、`USER`、`EXPOSE`、
  `CMD`、`ENTRYPOINT`。`FROM vessel-base` 是内置 BusyBox 基础系统；其他 FROM
  引用使用现有 OCI 镜像缓存（自动拉取 `linux/arm64`）。
- 构建在一次性 go-linux guest 中执行：无用户宿主挂载、不加入内部网络、不发布端口。
  构建期外网默认关闭，需要在对话框里显式勾选；勾选后构建期允许访问外网。
- `COPY` 的源路径相对构建上下文目录（留空时是 Vessel 的当前工作目录）；拒绝 `..`、
  绝对路径和逃出上下文的符号链接。目录源复制的是其内容。
- `CMD` / `ENTRYPOINT` 在 v1 中只写入镜像元数据，**不会自动启动**；Vessel 的实例仍然
  启动后进入终端。`EXPOSE` 也只记录建议，不自动创建端口映射。
- 每次成功构建产生新的 `image.img`（工作区 `builds/<result-id>/`）。在构建卡片点
  「用此构建创建实例」会打开已预填镜像来源的「新建 Linux」对话框；建成的实例与
  OCI 镜像实例走同一套启动/终端/网络流程。
- 构建失败保留步骤日志与错误，不留下半成品镜像。当前 v1 还不支持多阶段构建、
  `COPY --from`、`COPY --chown`、`RUN --mount`、heredoc、缓存层和 Docker Registry
  推送。

设计说明见 [docs/design/vesselfile.md](docs/design/vesselfile.md)。

`.vesselpack` 是一个 ZIP：

```text
manifest.json    # vessel.runtime/v1；实例配置、出站规则、端口、来源网络名称
image.img        # 可选；该实例使用 OCI 镜像时附带，base 系统不附带
README.txt       # 人读说明与 GPL 提示
```

**文件夹映射不会进入运行时包**：宿主路径只在当前机器有意义，`manifest.json` 会省略它并
记录 `omittedMounts` 数量；导入后需要重新添加映射。

「打包产物」列表会聚合当前工作区里的所有产物，并可「在文件夹中显示」。产物格式与
go-linux 构建版本绑定（当前固定为 `v0.1.2-0.20261214005452-3d98a3e2f75b`）。

### 6. 设置

- 外观：跟随系统 / 浅色 / 深色（Onevra 暖色主题；设置随工作区保存）。
- 查看工作区、镜像缓存、产物目录，一键复制路径或打开目录。
- 查看运行时组件版本、GPL 提示与第三方许可证。

## 结构

```text
.
├── main.go                    # MyGo App 生命周期、窗口、Shell、主题
├── app.go / actions.go       # 应用状态、异步任务、全部业务动作
├── views_*.go                # 概览 / 实例 / 终端 / 网络 / 文件夹 / 打包 / 动态 / 设置
├── dialogs*.go               # 新建、规则、端口、文件夹、网络、删除确认对话框
├── widgets.go / sidebar.go   # Onevra 组件封装与 Shell 侧栏
├── internal/core/            # 不依赖 UI 的运行时核心
│   ├── manager.go            # go-linux 实例生命周期、Exec、端口发布、HostDir 挂载
│   ├── pty.go                # 持久 PtySession：go-linux Cmd.Terminal + io.ReadWriteCloser / Resize
│   ├── vesselfile*.go        # Vesselfile 解析、临时构建机、COPY、rootfs → OCI → .img
│   ├── images.go             # OCI 缓存、拉取、导出
│   ├── snapshot.go / pack.go # 快照与 .vesselpack
│   ├── store.go / validate.go# 持久化与输入验证
├── ui_*_test.go              # ui.NewTester 无头 UI 测试 + 预览渲染
├── mygo.json                 # MyGo 打包配置
└── resources/                # 图标、THIRD-PARTY.md、许可证文本
```

### 运行时分层

```text
Vessel views (MyGo + Onevra components)
        │  UI-thread state, dialogs, toasts
        ▼
app actions ── job(key, work, done) ── UI thread via Window.Update
        │  copies of core.MachineSpec
        ▼
core.Manager
  ├─ go-linux Machine: New / Exec / Publish / Snapshot / Close; Command + Terminal (PTY) for PtySession
  ├─ Mount: OpenHostDir + HostDir.Close
  ├─ oci: Pull / Open / List / Remove / Image.WriteTo / Read
  └─ network: linux.Network + net.Allow / net.Deny policies
        ▼
workspace/state.json   images/   artifacts/
```

UI 线程只做状态和渲染；启动、镜像拉取、命令执行、快照、导出、打包、导入都在后台
goroutine 中完成，再通过 `Window.Update` 回到 UI 线程。`app.job` 带有 key 去重，避免
同一操作被重复触发。无头测试里 `goAsync` 是同步实现，因此不依赖真实时间等待。

## 验证

```powershell
$env:GOTOOLCHAIN="go1.27.3"
go vet ./...
go tool mygo vet .
go test -count=1 -timeout 10m ./...
$env:CGO_ENABLED="0"; go test -count=1 -timeout 10m ./...

# 生成 README 中的预览截图
$env:VESSEL_WRITE_PREVIEWS="1"; go test -run TestVisualPageTour -count=1 .
```

已完成的验证：

- `go test ./...` 全部通过。`internal/core` 的集成测试会在本机启动真实的 go-linux
  基础系统实例，验证 Exec、停止/再次启动、网络主机名与重名冲突、端口发布/取消、快照、
  `.vesselpack` 生成/导入、恶意格式拒绝，以及 **读写/只读宿主文件夹映射**（宿主文件在 guest 中可读、读写映射的修改会落盘、只读映射拒绝写入）和运行时包不带宿主路径。
- PTY 终端核心测试验证：真实终端（`stty size` / `tty` / `$TERM`）、窗口 resize（`stty size`
  反映 SIGWINCH）、`cd` / `export` 跨命令保留、`read` 交互输入、Ctrl+C 后 shell 继续可用、
  `Close` 结束会话后可重新打开，且关闭终端不影响实例运行。
- Vesselfile 测试：解析器单测（续行、引号、行号错误、非法指令/变量）；真实 go-linux
  构建 `FROM vessel-base` + `ARG`/`ENV`/`WORKDIR`/`RUN`/`COPY` + `CMD` 的镜像，
  再从新实例读回文件、环境和工作目录；失败 RUN 不留镜像，`COPY ../outside` 被拒绝，
  目录 COPY 和相对目标路径通过；`ui.NewTester` 覆盖了「新建 Vesselfile → 构建 →
  用此构建创建实例 → 启动读回文件」整条 UI 流程。
- HTTP 测试服务端到端验证：在 go-linux guest 中运行 linux/arm64 的 `vessel-http-test`，
  通过 Vessel 的端口发布将 guest `8080` 映射到宿主 `127.0.0.1:<随机端口>` 后，从宿主
  `GET /healthz` 得到 200 `ok`，`/api/info` 返回 `hostname=http-e2e` / `linux/arm64`，
  `/api/echo` 回显正确，guest 日志中能看到宿主请求；另一个默认网络内的实例
  `GET http://http-e2e:8080/healthz` 也得到 `ok`。
- 无头 UI 测试通过 `ui.NewTester` 驱动真实按钮和文本输入：新建并启动实例、终端快捷
  命令与键入命令、连接后自动聚焦并在控制台直接输入、同一个 PTY 中 `cd` / `export` 保留、断开会话与重新连接、创建/删除网络、添加规则并重启应用、添加/删除端口、创建快照与运行时包、
  添加文件夹映射并重启应用、只读挂载、删除映射、删除实例确认框、外观切换、侧栏导航；
  在默认尺寸渲染全部页面，并在最小尺寸下渲染概览和实例页。
- `go vet ./...`、`go tool mygo vet .` 无输出。
- 纯 Go 交叉构建：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ...` 成功。
- MyGo CLI 成功构建 `dist/windows-amd64/Vessel.exe`（约 67.4 MB，包含资源、许可证与
  `ghostty-vt.dll`；Linux 包同理带 `libghostty-vt.so`）。
- `go tool mygo build -platform linux/amd64` 成功产出 Linux 可执行文件、`.deb`、`.rpm`、
  `.tar.gz`、`PKGBUILD` 与 `install.sh` 到 `dist/linux-amd64/`（仅构建，未在 Linux 桌面上运行）。
- 早期单命令终端版本做过原生 Windows 窗口手工冒烟：通过 UI 创建 `native-box` 并启动，
  再进入终端执行 `uname -a; echo native-ok`，得到 `Linux native-box ... aarch64 Linux` 与 `native-ok`。
- 核心探针实际拉取了 `alpine:3.22`，启动并执行 `cat /etc/alpine-release` 得到 `3.22.8`；
  生成并重新导入含 `image.img` 的运行时包后，第二个实例也能启动并读出 `3.22.8`。

未完成的验证：

- **Linux 图形界面未在本机实测**（已交叉编译；需要真实 Linux 桌面/GTK 环境）。
- arm64 宿主上的 JIT 实际加速路径未验证（当前开发机为 Windows amd64，只能解释执行）。
- 原生文件选择框「选择 .vesselpack…」的点击路径依赖桌面环境，未由无头测试覆盖；其底层
  `ImportRuntimePack` 已经核心测试覆盖。
- 文件夹映射的「浏览…」系统目录选择器和新增的「文件夹」页未在原生窗口里手测；其
  HostDir 数据通路与对话框交互已由核心集成测试和 `ui.NewTester` 覆盖。
- PTY 版「连接终端」未再次在原生窗口里手测；go-linux PTY 核心路径与 MyGo 终端插件页交互由
  核心集成测试和 `ui.NewTester` 覆盖。
- 出站防火墙访问真实互联网的成功/失败规则未做端到端网络测试；规则构造有单元测试。
- 没有独立安全审计；不要把它当成多租户不可信代码的强隔离边界。

## 安全边界与已知限制

- **不是强沙箱**：go-linux 在同一进程中运行 Linux 内核与翻译器；Windows 宿主还没有
  内存 guard，只有尽力而为的保护。需要强隔离时请再加外部 VM / 进程边界。
- **默认安全**：Vessel 不传递宿主环境变量，默认不挂载任何宿主目录；添加文件夹映射时
  默认只读。出站默认拒绝；内部网络仅进程内可达；并开启地址空间随机化。JIT 默认关闭。
- **文件夹映射范围**：读写映射允许 Linux 修改或删除所选宿主文件夹内的文件；只读映射
  拒绝写入。无论哪种模式，go-linux 的 HostDir 都会把访问限制在该目录内，阻止 `..` 和
  符号链接逃逸。不要把含敏感文件的目录映射给不可信代码。
- **arm64 only**：不能运行 amd64 镜像或程序；客户机 CPU 是模拟的。
- **许可证**：go-linux 的自身代码是 MIT，但嵌入的 `linuxwasm2go` 内核 / BusyBox 是
  **GPL-2.0-only**。分发 Vessel 二进制或包含内核的产物前，请先完成许可证合规评审；
  详见 [THIRD-PARTY.md](THIRD-PARTY.md) 和 [resources/THIRD-PARTY.md](resources/THIRD-PARTY.md)。
- **快照恢复**：当前 UI 只生成 `.snap`，不提供恢复界面；快照只由相同 go-linux 构建读取。
  外部镜像、挂载和网络连接不会进入快照。
- **单网络**：一个实例同一时刻只加入一个内部网络。
- **镜像来源**：界面只支持从 registry 拉取 OCI 镜像并转换缓存；不提供本地 Docker
  archive 导入。OCI 镜像必须包含 `linux/arm64` 变体。
- **网络语义**：go-linux 的网络栈仅 IPv4、仅出站（Publish 例外），不实现完整 Docker
  API、volume、docker build 等。
- **Python/PowerShell 只是开发脚本**：程序运行时只需要 Go 构建产物，不依赖外部 Python。

## 许可

Vessel 自身源代码：MIT，见 [LICENSE](LICENSE)。

第三方组件、完整许可证文本与 GPL-2.0-only 提示：见 [THIRD-PARTY.md](THIRD-PARTY.md)，
以及 [resources/THIRD-PARTY.md](resources/THIRD-PARTY.md) 和 `resources/licenses/`。
本文档不构成法律意见。
