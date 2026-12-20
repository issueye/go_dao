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
| **连接 Linux** | OCI 镜像（包括 Vesselfile 构建的镜像）定义了 `ENTRYPOINT` / `CMD` 时，实例启动即自动执行，输出显示在概览与终端中；运行中的启动命令可直接连接查看，结束后自动回放输出并进入 **真正的 PTY `/bin/sh` 会话**：go-linux 的 `Cmd.Terminal` 在 guest 中分配伪终端，MyGo 终端插件（libghostty-vt）渲染屏幕并编码键盘输入。支持持久 shell（`cd` / `export` 保留）、方向键与命令历史、Tab 补全、Ctrl+C、全屏程序、窗口 resize、快捷命令、断开/重新连接和清空。 |
| **网络管理** | 创建、选择、删除内部网络；每个网络自动划分子网，成员各自获得固定 IP（一键复制），可按 IP、实例名或别名互访。每个网络有统一的总出站防火墙，实例也可添加自己的规则，两层合并判定允许/拒绝（域名、通配符、IP、CIDR、端口、私网许可）；还可把实例的 TCP/UDP 端口发布到宿主机。 |
| **实例列表与监控** | 「实例」页以带表头的紧凑列表展示实例，支持搜索与按运行状态筛选；运行中的实例直接提供「停用」，并每秒采样 CPU、内存和硬盘使用率，以数值、进度条显示在实例列表、概览及实例详情中。 |
| **文件夹映射** | 在实例详情的「文件夹」页把一个宿主机文件夹映射到 Linux 内的绝对路径（例如 `/work`）。可选只读（默认）或读写；映射在重启后生效。 |
| **环境变量** | 在实例详情的「环境变量」页用每行 `KEY=value` 设置实例级变量：同名覆盖镜像 ENV，对启动命令、终端和 Exec 生效；运行中的实例保存后点「立即重启」应用。 |
| **打包** | 拉取并转换 `linux/arm64` OCI 镜像；用 Vesselfile（类 Dockerfile 文本配方）构建新镜像；导出 `.img` 转换镜像；为运行中的实例创建 `.snap` 完整内存快照；生成可导入的 `.vesselpack` 运行时包（配置 + 可选镜像）。 |
| **MCP 服务** | 内置本地 Model Context Protocol 服务（默认 `http://127.0.0.1:47821/mcp`，Streamable HTTP，仅回环）。AI 客户端可通过 28 个工具查看实例与实时资源、创建/启停/删除 Linux、执行命令、管理网络与出站防火墙、发布端口、映射文件夹、拉取/导出镜像、用 Vesselfile 构建并从构建启动，以及生成快照和运行时包。设置页可启停、改端口并查看状态。详见 [MCP 服务文档](docs/mcp.md)。 |
| **工作区** | 实例、网络、动态、产物与外观设置自动持久化到本地 `state.json`；重启应用后可以再次启动已保存的实例。 |
| **皮肤与外观** | 完整的皮肤库：「系统 → 外观」以四列卡片陈列 Bowel 的全部 **17 套内置皮肤**（纸墨、报刊、荧光屏、霓虹、蓝图、樱、山水、青瓷、敦煌、暮色、极光、黑曜、孔版、黑客军团、The Machine、Samaritan、圣诞）。每张卡片是用目标皮肤自己的色板、字体、圆角与背景氛围画出的 Vessel 实时缩影；点选后整个工作区、对话框与终端配色立即切换，选择保存到 `state.json`。十套同时有浅色/深色纸面，七套固定深色；高对比度与文字缩放自动跟随系统。见[皮肤功能说明](docs/design/bowel-skins.md)与[纸墨主题分析](docs/design/bowel-paper-theme.md)。 |
| **其他** | 系统托盘图标与动态菜单、关闭窗口最小化到托盘、单实例运行、活动记录、产物在文件夹中显示、浅色/深色/跟随系统、可调整宽度的网络列表、错误内联反馈与 Toast、复制路径与 IP 等。 |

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

Windows 下也可以直接双击仓库根目录的 `build.bat`，或在终端中运行：

```powershell
.\build.bat              # 编译 dist\windows-amd64\Vessel.exe，结束时等待按键
.\build.bat --clean      # 先清理旧的 Windows 构建再编译
.\build.bat --no-pause   # 不等待按键，适合脚本或 CI
```

脚本会自动切换到仓库根目录，并在需要时下载 `go.mod` 指定的 Go 工具链；编译失败时以
非零状态码退出。

### 把 `.img` 镜像一起分发

把已导出的 `.img` 放进 `resources/images/`，`mygo build` 会自动把它带到两个平台的发行
目录和安装包里的 `images/` 子目录。`.img` 很大且属于本机数据，不进入 git（已在
`.gitignore` 忽略）。

Windows 下 `build.bat` 会在打包前自动调用暂存脚本：默认从 Vessel 工作区的
`%APPDATA%\Vessel\workspace\artifacts` 取所有 `.img` 并清掉旧的暂存 `.img`。也可指定
其他来源目录。打包完成后它还会重新生成
`dist/windows-amd64/Vessel-windows-amd64.zip`（包含 `images/`）：

```powershell
$env:VESSEL_BUNDLE_IMAGE_DIR = 'D:\my-images'
.\build.bat --no-pause
```

跨平台构建或手动暂存：

```powershell
.\scripts\stage-images.ps1 -Clean
.\scripts\stage-images.ps1 -Source D:\my-images -Clean
go tool mygo build -platform windows/amd64,linux/amd64 -skip-installer
.\scripts\make-windows-zip.ps1
```

产物会出现在 `dist/windows-amd64/images/` 和 `dist/linux-amd64/images/`；Linux 的
tar.gz / deb / rpm 由 `mygo build` 自动打入，Windows 的 zip 由
`make-windows-zip.ps1`（`build.bat` 会自动调用）重新生成。它们是随安装包分发的镜像
文件，不会自动导入 Vessel 的镜像缓存或实例列表。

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

### 环境变量设置

实例详情 →「环境变量」。每行一个 `KEY=value`（空行和 `#` 注释会忽略），保存后即可在
实例的 ENTRYPOINT/CMD、`Exec` 命令和「连接终端」的 `/bin/sh` 里读到。

- 这是**实例级变量的持久化**；同名变量会覆盖镜像自带的 `ENV`，清空后保存则恢复使用
  镜像的 `ENV`。不会继承宿主进程的环境变量。
- 修改运行中的实例会显示「环境变量已修改，重启实例后生效」，点「立即重启」应用；
  停止的实例在下一次启动时生效。
- `KEY` 只能包含字母、数字、下划线且不能以数字开头，值不能包含换行。终端专用的
  `TERM` / `COLORTERM` / `LANG` 仍由 Vessel 的终端会话设置。

### 实例内置 curl

Vessel 为 Linux 实例内置了静态 `curl`，启动后可直接在终端或 `Exec` 中使用，无需在镜像里
安装或允许构建期外网：

```sh
curl --version
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://www.baidu.com/
curl -I https://www.baidu.com/
```

- 版本为 **curl 8.24.0**（`aarch64`、musl、OpenSSL，静态链接，内置 Mozilla CA 证书包），
  支持 HTTP/1.1、HTTP/2、HTTPS、压缩、重定向、`-o`、`-H`、`-d` 等常用能力。
- 启动实例时，Vessel 在运行内存中把 `/usr/bin/curl` 写入 guest 文件系统，再启动镜像的
  `ENTRYPOINT`/`CMD`，因此启动命令和交互式 shell 都能直接调用。不会改写镜像文件本身，
  停止后注入内容随内存释放，下次启动重新提供。
- 如果镜像已经自带可执行的 `curl`，Vessel 保留镜像自己的版本，不覆盖。
- 访问实例自身或同一内部网络不需要外网规则；访问外部地址仍遵循实例的出站防火墙，例如
  先添加允许 `www.baidu.com` 全部端口的规则。HTTPS 证书校验由内置 CA 包完成。
- 二进制来自 [stunnel/static-curl](https://github.com/stunnel/static-curl) `8.24.0`，
  SHA-256 `da4d3e5d72771f45c864a72fb90c4bbd283339acd5a113a08066de74821c7da4`。许可证与
  第三方声明位于 [`resources/licenses/curl/`](resources/licenses/curl/)。

### 托盘图标与托盘菜单

Vessel 运行后在系统通知区域（macOS 为菜单栏）显示 Vessel 图标，使用项目图标缩小的
32×32 PNG（[`resources/tray.png`](resources/tray.png)），不依赖当前工作目录。

- **关闭窗口＝隐藏到托盘**：点击窗口关闭按钮只会隐藏主窗口，正在运行的 Linux 实例、
  终端会话与后台任务继续运行；再次启动 Vessel 会唤醒已运行实例的窗口，不会产生第二个
  进程或争用同一工作区。系统注销/关机仍会正常退出。
- 悬停提示实时显示运行中的实例数量，例如 `Vessel · 2 个实例运行中`；实例启动、停止、
  被删除或切换网络后，托盘菜单会自动更新，无需重启应用。
- 托盘菜单提供：
  - **显示主窗口**：还原最小化/隐藏的窗口并聚焦。
  - **新建 Linux…**：显示主窗口并打开新建实例对话框。
  - **运行状态**：显示「N 个实例运行中 · 共 M 个」。
  - **每个实例的子菜单**：名称为 `实例名 · 运行状态 · IP`；可「打开详情」，运行中的
    实例可「连接终端」「重启实例」「停止实例」，已停止的实例可「启动实例」。操作与
    主窗口按钮使用同一套引擎、持久化与后台任务，不阻塞托盘交互。
  - **退出 Vessel**：真正关闭窗口、销毁托盘图标并停止所有实例后退出进程。
- 如果宿主桌面环境无法创建托盘图标，Vessel 会记录错误并退回普通窗口行为：关闭窗口
  即退出，不会让应用无界面地留在后台。

### 实例列表与资源监控

- 侧栏「实例」页使用单一面板列表而不是独立卡片：表头下方每个实例一行，以细分隔线区分；
  每行展示名称、状态、固定 IP（带复制）、镜像、内存配额、网络、实际生效的出站规则数、
  端口映射情况、JIT 模式和创建时间。
- 运行中的实例行提供「连接」「停用」「详情」；「停用」直接停止实例并释放内核、内存与
  端口，配置和固定 IP 保留，可再次启动。已停止实例提供「启动」「详情」。概览实例行也
  提供同样的「停用」按钮和资源监控。
- 每个运行中的实例由 `core.Manager` 内置的后台采样器每秒采集一次：
  - **CPU**：读取 Guest `/proc/stat` 聚合 CPU 行的累计 jiffies，按相邻两次采样的
    非空闲增量 / 总增量计算利用率（0–100%，首轮建立基线，之后每秒刷新）。
  - **内存**：读取 Guest `/proc/meminfo`，已用 = `MemTotal − MemAvailable`（无
    `MemAvailable` 时退回 `MemFree + Buffers + Cached`），同时记录总量和百分比。
  - **硬盘**：执行 Guest `stat -f /` 读取根文件系统块大小、总块数、空闲块数，计算已用
    容量、总容量和百分比。vessel-base 与 OCI 镜像的根文件系统实际位于实例内存中，这里
    反映的是 Guest 视角的根盘使用量，不包含宿主其它磁盘。
- 三个指标显示为 `CPU xx.x%`、`内存 已用 / 总量 · 百分比`、`硬盘 已用 / 总量 · 百分比`，
  每个指标带进度条；实例停止后采样立即结束，不再显示实时数据。宿主窗口打开且有实例
  运行时每秒自动重绘；采样在后台 goroutine 中进行，不会阻塞终端、托盘或 UI 操作。

### 修改 OCI 拉取地址

「设置 → OCI 镜像拉取地址」可修改 `oci.Pull` 拉取 Docker Hub 镜像时访问的注册表或镜像
加速地址；「打包 → 镜像」的拉取区域也会显示当前地址并提供「修改拉取地址」快捷入口。

- **留空**（或点「恢复官方地址」）使用官方 `registry-1.docker.io`。
- 支持裸主机 `mirror.example.com`、`mirror.example.com:5443/hub`，或完整
  `https://mirror.example.com/hub`、`http://127.0.0.1:5000` 及路径前缀。裸主机默认
  HTTPS，`localhost` / `127.0.0.1` / `::1` 默认 HTTP；禁止在地址中携带账号密码、查询串。
- 该地址只重定向 Docker Hub 引用：`alpine:3.22`、`docker.io/library/alpine:3.22` 等会
  请求 `<地址>/v2/library/alpine/manifests/3.22`；显式指定其他注册表的引用（如
  `ghcr.io/owner/name:tag`）仍然直连原注册表。
- 保存前会规范化并校验地址，成功后立即应用到当前引擎并持久化到工作区 `state.json` 的
  `registry` 字段；对「拉取镜像」、Vesselfile 的 `FROM`、缓存缺失时的启动补拉以及运行时包
  再次拉取镜像均生效。地址无效时保留原设置并显示错误，不会写入状态。

**启动优先使用本地镜像缓存。** 实例引用的镜像已经在缓存中（或已经导出过 `.img` 产物）时，
再次启动不会访问注册表；只有缓存缺失或无法打开时才联网拉取。Vesselfile 的 `FROM` 也遵循
同样的缓存优先规则。显式点击「拉取镜像」仍会询问注册表以刷新 tag。导出 `.img` 本身只是
写出一份产物文件，不会改写实例的镜像引用，也不需要先重新导入缓存才能启动。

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

- **内部网络与固定 IP**：侧栏「网络」→ 新建网络。网络成员在实例「网络」页切换归属。
  - Vessel 为每个内部网络自动分配一个 `172.30.x.0/24` 子网：默认网络是
    `172.30.0.0/24`，之后创建的网络依次取下一个空闲 `/24`（最多 256 个网络）。
    这些地址只在 Vessel 进程内有效，不会出现在宿主网卡上。
  - 每个加入网络的实例按顺序获得该子网的低位主机地址（`172.30.x.1`、`.2`……，最多
    254 个成员），并显示在实例列表、概览和「网络」页。地址随工作区保存，停止再启动
    保持不变；切换到其他网络时释放旧地址并在新网络取得地址，退出网络后不保留 IP。
    概览的实例行用独立的 IP 徽标显示地址，实例列表、详情和网络成员列表也在 IP 旁提供
    复制按钮，点击即可复制完整 IP 并弹出确认提示。
  - 对应地址同时配置为 Guest `eth0` 上的 `/32` 地址，可在终端用
    `ip -4 addr show dev eth0` 查看。同一网络的成员可以 `ping <IP>`，或用
    `<IP>:端口`、`实例名:端口`、`别名:端口` 访问彼此（成员间 TCP 与 ICMP Echo；UDP
    不通过内部网络转发）。
  - 尚未接入网络或已退出网络的实例不占用 IP；已停止但仍是成员的实例保留地址，下次启动
    继续使用。旧工作区打开时会自动补齐子网和地址并写回状态文件。
  - 默认网络不能删除，有成员的普通网络也不能删除。
- **出站防火墙分两层**：
  - **网络总出站防火墙**：侧栏「网络」→ 选择网络 →「总出站防火墙」→「添加总规则」。
    规则对整个网络生效，包括没有配置实例级规则的成员。任何网络总规则变更后，运行中的
    成员会标记为待应用，在实例「网络」页点「立即重启」后生效；已停止成员下次启动生效。
  - **实例出站防火墙**：实例详情「网络」→「出站防火墙」→「添加规则」。只作用于该实例；
    该页也会只读展示所属网络的总规则，便于确认最终策略。
  - 启动实例时两层规则合并为同一份出站策略：**任一层命中拒绝规则即拒绝；否则命中任一
    允许规则即允许；两层都没有命中时默认拒绝**。因此总允许可让全体成员访问同一目标，
    总拒绝也可否决成员自己的允许规则。
  - 两层规则语法相同：允许 / 拒绝；主机可写 `example.com`、`*.example.com`、IP、
    CIDR 或 `*`；端口用逗号分隔，留空表示全部端口；允许规则可勾选「允许访问私网地址」。
  - Windows 宿主上还会代发规则允许的 IPv4 ICMP Echo：只有**端口留空**的允许规则覆盖
    `ping`，按域名允许的规则只覆盖该域名解析出的地址；指定端口只约束 TCP/UDP。宿主的
    路由或代理拒绝、超时 ICMP 时，Guest 仍会看到正常的丢包，不会伪造回复。
  - Vessel 使用的 [go-linux 本地兼容分支](third_party/go-linux/FORK.md) 只把实际分配给
    内部成员的地址视为内网地址。宿主代理的 fake-IP DNS（例如 `198.18.1.x`）与
    go-linux 的内部地址池重叠时，未分配的地址会继续按出站规则处理，不再被误拒绝。
- **端口映射**：实例详情「网络」→「端口映射」→「添加端口」。
  - 默认监听 `127.0.0.1`，宿主端口填 `0` 会自动选一个空闲端口。
  - 已有映射右侧的铅笔按钮可直接编辑协议、监听地址、宿主端口和实例端口并保留原 ID；
    运行中的实例会立即关闭旧监听并发布新端口，新端口绑定失败会恢复原监听。
  - 实例停止时监听关闭；再次启动时按配置恢复。
- 网络成员关系、实例规则或所属网络总规则的修改会显示「未应用」提示；点击「立即重启」
  后生效。

### 4. 文件夹映射

实例详情 →「文件夹」→「添加文件夹映射」：

1. 填**宿主机文件夹**的绝对路径，或点「浏览…」选择目录。
2. 填 **Linux 内路径**，例如 `/work` 或 `/data/project`。不能是根目录 `/`，不能包含逗号。
3. **只读挂载（推荐）** 默认开启；关闭后 Linux 可以修改、删除这个宿主文件夹里的文件。
4. **guest 属主 UID:GID（可选）** 留空时挂载文件在 guest 中统一报告为 `1000:1000`；
   如果镜像里的程序会切换到别的用户并对挂载文件 `chmod`（例如 MySQL 的 `mysql` 用户），
   把这里填成该用户的 UID:GID，例如 `999:999`。
5. 点击「添加映射」。运行中的实例会显示「立即重启」才能生效。
   已有映射右侧的铅笔按钮可直接编辑宿主机路径、Linux 路径、访问权限和 guest 属主，
   保留原映射 ID，无需删除后重新添加；修改后同样需要重启实例生效。

挂载在实例启动时建立，停止即消失；映射范围只限所选目录，go-linux 会阻止 `..` 和符号链接
越出该目录。读写挂载会真实写回宿主机。**映射会完全替换 Linux 中原本的同名目录，不会与
镜像里的原有文件合并**：例如映射 `/etc/mysql` 会隐藏镜像自带的 `/etc/mysql/conf.d`，
MySQL 会因此报 `Can't read dir of '/etc/mysql/conf.d/'`；这种情况应删除该映射，或只在
宿主目录中补齐所需文件。运行时包不会携带宿主路径，导入后需要重新添加。
guest 属主是 Vessel 的 [go-linux 本地兼容分支](third_party/go-linux/FORK.md) 新增的挂载级
设置，会改变该挂载中所有文件在 guest 里报告的 UID/GID；`chown` 仍按上游语义被接受但不
生效。对于需要在挂载目录中 `chmod` 的服务，设置正确属主后即可工作。例：MySQL 官方
镜像的 `mysql` 用户是 `999:999`，在 `/var/lib/mysql` 的读写映射里填 guest 属主
`999:999` 后，`ca.pem` 的初始化权限设置可以通过。已用
`arm64v8/mysql:26.10.0-oracle` 实测：初始化成功，建库写入数据，停止后再启动数据仍在。

HostDir 仍然会替换整个同名目录而不是合并，所以 `/etc/mysql` 这类镜像配置目录仍应避免
覆盖；需要修改权限或属主的服务优先检查是否需要填 guest 属主，不需要时保持留空。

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
  引用优先使用现有 OCI 镜像缓存，缓存缺失时才自动拉取 `linux/arm64`。
- 构建在一次性 go-linux guest 中执行：无用户宿主挂载、不加入内部网络、不发布端口。
  构建期外网默认关闭，需要在对话框里显式勾选；勾选后构建期允许访问外网。
- `COPY` 的源路径相对构建上下文目录（留空时是 Vessel 的当前工作目录）；拒绝 `..`、
  绝对路径和逃出上下文的符号链接。目录源复制的是其内容。
- `CMD` / `ENTRYPOINT` 是镜像的启动程序：用构建结果（或其他 OCI 镜像）启动实例时，
  Vessel 按镜像的 `USER`、`ENV`、`WORKDIR` 自动执行一次 `ENTRYPOINT + CMD`，无需先打开
  终端。命令的 PTY 输出保留最近 256 KiB 并显示在实例概览的「启动命令」面板；命令以
  非零状态退出时也会显示退出码。
  - 短命令（例如 `CMD ["cat", "/app/hello.txt"]`）：启动时执行并结束；之后连接终端会先
    回放它的输出，再进入同工作目录（如 `/app`）的交互式 `/bin/sh`，实例继续运行。
  - 常驻命令（例如 `ping` 或服务器）：连接终端时直接附着到该进程，从第一行输出开始回放
    并持续显示实时输出；输入会送到该进程（`Ctrl+C` 可中断）。断开终端只停止查看，不会
    结束启动命令；再次连接可重新查看。
  - 未定义 `ENTRYPOINT` / `CMD` 的纯 `vessel-base` 实例仍直接进入 `/bin/sh`。
  `EXPOSE` 仍只记录建议，不自动创建端口映射。
  - 自动化回归测试 `TestVesselfileHTTPServerRunsAndAnswersPublishedPort` 会构建一个以
    `sh -c` 循环运行 BusyBox `nc -l -p 8080` 的 HTTP 服务镜像，启动后经宿主端口映射
    `GET /healthz` 校验 200 与正文，并确认终端附着/分离不影响常驻服务继续响应。
- 每次成功构建产生新的 `image.img`（工作区 `builds/<result-id>/`）。在构建卡片点
  「用此构建创建实例」会打开已预填镜像来源的「新建 Linux」对话框；建成的实例与
  OCI 镜像实例走同一套启动/终端/网络流程。
- 构建失败保留步骤日志与错误，不留下半成品镜像。当前 v1 还不支持多阶段构建、
  `COPY --from`、`COPY --chown`、`RUN --mount`、heredoc、缓存层和 Docker Registry
  推送。

设计说明见 [docs/design/vesselfile.md](docs/design/vesselfile.md)。

完整的可运行示例见 [`examples/http-server`](examples/http-server/README.md)：它先把
[`cmd/vessel-http-server`](cmd/vessel-http-server/main.go) 交叉编译为 guest 的
`linux/arm64` 静态服务，再用 [Vesselfile](examples/http-server/Vesselfile) 把程序放进
镜像，并由自动执行的 `CMD ["/app/vessel-http-server"]` 在实例启动时监听 `8080`。

`.vesselpack` 是一个 ZIP：

```text
manifest.json    # vessel.runtime/v1；实例配置、出站规则、端口、来源网络名称
image.img        # 可选；该实例使用 OCI 镜像时附带，base 系统不附带
README.txt       # 人读说明与 GPL 提示
```

**文件夹映射不会进入运行时包**：宿主路径只在当前机器有意义，`manifest.json` 会省略它并
记录 `omittedMounts` 数量；导入后需要重新添加映射。

**网络 IP 不属于运行时包**：导入实例时由目标工作区重新分配地址，不会与来源实例冲突。

「打包产物」列表会聚合当前工作区里的所有产物，并可「在文件夹中显示」。产物格式与
go-linux 构建版本绑定（当前固定为 `v0.1.2-0.20261214005452-3d98a3e2f75b`）。

### 6. 设置

- **皮肤库**：侧栏「系统 → 外观」或设置页的「浏览皮肤」进入外观页。十七套 Bowel 内置
  皮肤按图库顺序排成四列卡片；预览里的三颗小胶囊、「Vessel」大字与十四根路由色均衡条
  都由该皮肤自己的 `paper/card/ink/route/glow` 与展示字体现场绘制。选中卡片有强调色描边，
  固定深色的皮肤标有「仅深色」。点一下即可切换整个界面：配色、正文与展示字体、圆角
  系数、强调色与计算出的按钮墨色、大字/主按钮的辉光、背景氛围与终端配色都会跟随。
  ![皮肤库：纸墨为当前皮肤](docs/screenshots/25-appearance-gallery.png)
- **纸墨（默认）**：暖白纸与暖石墨两套纸面、墨色文字、半透明细线，以及只留给主操作、
  打开的开关、进度与焦点的青柠强调色（浅色纸面收敛为较深的橄榄青柠并配深色文字，
  深色石墨上是明亮青柠配深橄榄文字）。报刊、樱、山水等有两套纸面；荧光屏、霓虹、暮色、
  极光、黑曜、黑客军团与 The Machine 固定为深色。终端在任何皮肤下都保持深色，并取当前
  皮肤的深色调色板。高对比度与文字缩放自动跟随系统。
- **明暗偏好**：设置页与外观页都可在「跟随系统 / 浅色 / 深色」间选择。固定深色的皮肤
  会忽略显示偏好但记住选择，切回报刊、纸墨等双外观皮肤时恢复。皮肤与偏好都保存在当前
  工作区。功能说明、十七套对照表与全部预览见
  [docs/design/bowel-skins.md](docs/design/bowel-skins.md)；纸墨的令牌与设计原则见
  [docs/design/bowel-paper-theme.md](docs/design/bowel-paper-theme.md)。
- MCP 服务：查看运行状态与 Streamable HTTP 端点、启用/停用、修改端口（默认 `47821`）、复制客户端地址；详见下文。
- 查看工作区、镜像缓存、产物目录，一键复制路径或打开目录。
- 查看运行时组件版本、GPL 提示与第三方许可证。

### MCP 服务

Vessel 在桌面进程内提供一个本地 **MCP（Model Context Protocol）** 服务，让支持
Streamable HTTP 的 AI 客户端直接操作当前工作区里的真实 Linux 实例与配置。它不是外部
脚本或另一套数据：MCP 调用与界面按钮共用 `core.Manager`、工作区状态和后台任务锁，
变更会立即显示在界面、写入 `state.json` 并记录到「动态」。

- **地址与协议**：默认 `http://127.0.0.1:47821/mcp`，无状态 Streamable HTTP，JSON-RPC 2.0。
  支持 MCP `2025-06-18`、`2025-03-26`、`2024-11-05`；`POST /mcp` 返回普通 JSON，
  `GET`/`DELETE` 返回 `405`，通知返回 `202` 无需会话。`GET /healthz` 可用于检查存活。
- **默认开启、仅本机**：全新工作区与从 v4 升级的旧工作区默认启用；只监听 IPv4 回环
  `127.0.0.1`，并校验 `Host` 与 `Origin` 防止 DNS 重绑定和跨源网页请求。没有内置
  身份认证，本机进程均等同桌面控制权限，不要反向代理到不可信网络。
- **设置**：「设置 → MCP 服务」可切换启用、修改端口（1–65535）、恢复默认端口、复制
  端点，并显示「运行中 / 未运行 / 已停用」和错误。保存立即生效并持久化到 `state.json`
  的 `mcp` 字段（`StateVersion = 5`）；端口被占用等绑定失败不会覆盖原设置，原本运行的
  服务会恢复到旧端口。关闭窗口隐藏到托盘时服务继续运行；从托盘退出即关闭监听。

客户端配置示例（不同客户端的字段可能略有差异，以各自文档为准）：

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

**28 个工具**（`vessel_*`，参数与返回示例详见 [docs/mcp.md](docs/mcp.md)）：

| 分类 | 工具 |
| --- | --- |
| 查看 | `vessel_get_overview`、`vessel_list_instances`、`vessel_get_instance`、`vessel_list_networks`、`vessel_list_images`、`vessel_list_artifacts`、`vessel_get_activity` |
| 实例与命令 | `vessel_create_instance`、`vessel_start_instance`、`vessel_stop_instance`、`vessel_restart_instance`、`vessel_delete_instance`、`vessel_exec` |
| 网络与配置 | `vessel_create_network`、`vessel_delete_network`、`vessel_add_egress_rule`、`vessel_remove_egress_rule`、`vessel_add_port_mapping`、`vessel_remove_port_mapping`、`vessel_add_mount`、`vessel_remove_mount`、`vessel_set_registry` |
| 镜像、构建与产物 | `vessel_pull_image`、`vessel_remove_image`、`vessel_export_image`、`vessel_build_image`、`vessel_snapshot_instance`、`vessel_pack_runtime` |

- `vessel_exec` 返回 `stdout` / `stderr` / `exit_code` / `duration_ms` / `truncated`；命令非零
  退出是正常结果而非工具错误，超时（1–600 秒，默认 30）或实例未运行才是 `isError`。
- 防火墙规则或文件夹映射添加到运行中实例后返回 `restart_required: true`，用
  `vessel_restart_instance` 后生效；运行中的端口添加/移除立即作用于宿主监听。
- `vessel_build_image` 保存或更新同名配方并产生新构建记录，返回 `build_id`、镜像路径、
  摘要与日志；可把 `build_id` 传给 `vessel_create_instance` 直接启动并观察自动运行的
  `ENTRYPOINT`/`CMD`。
- 工具成功返回 `structuredContent` JSON 与对应的文本内容；业务失败返回
  `isError:true` 与可读原因。长操作响应 `notifications/cancelled` 并尽可能取消底层工作。
- 初始化说明与 `vessel://guide` 资源为模型提供操作指南、错误处理、推荐工作流与安全边界。

## 结构

```text
.
├── .gitignore                                # 本地开发数据、构建产物与暂存 .img 的忽略规则
├── README.md                                 # 项目说明（本文件）
├── main.go                                   # MyGo App 生命周期、单实例锁、工作区 bootstrap 与 Shell 窗口
├── fonts.go                                  # 内嵌并注册 Raise Sans、IBM Plex Mono 与 Jost（SIL OFL 1.1）
├── theme_paper.go                            # 纸墨参考令牌、通用字号/字重/圆角与默认主题入口
├── theme_skins.go                            # 17 套皮肤注册表：解析内嵌皮肤包、取墨算法、skinTheme 映射、大字光晕
├── theme_active.go                           # 当前皮肤安装、固定深色的原生外观同步与 setSkin
├── skin_art.go                               # 各皮肤的静态程序化背景氛围（同时用于卡片预览）
├── app.go                                    # app 状态、UI 线程绑定、带 key 去重的后台 job、Toast 与状态保存
├── actions.go                                # 实例、网络、出站规则、端口、镜像缓存与外观的界面动作
├── actions_builds.go                         # Vesselfile 构建配方/构建记录对话框与构建任务
├── actions_mounts.go                         # 文件夹映射对话框、宿主目录选择、编辑与删除
├── actions_packages.go                       # 快照、运行时包导入导出、镜像导出与 oci 拉取地址
├── actions_terminal.go                       # PTY 终端会话连接、断开、输入与清屏
├── forms.go                                  # 对话框/构建进度/探针/终端状态结构与索引辅助
├── views.go                                  # 页面分发与统一滚动布局
├── views_overview.go                         # 概览页：运行总览、实例行与实时资源
├── views_machines.go                         # 实例列表页：搜索、状态筛选与行内操作
├── views_machine.go                          # 实例详情：概览/网络/文件夹/打包页签与启动命令面板
├── views_env.go                              # 实例「环境变量」页签与保存校验
├── views_mounts.go                           # 实例「文件夹」页签与映射行
├── views_networks.go                         # 网络页：网络列表、详情与总出站规则
├── views_packages.go                         # 打包页：镜像、快照、运行时包与产物列表
├── views_builds.go                           # 打包「构建」页签与构建配方卡片
├── views_terminal.go                         # 「连接终端」页签、快捷命令与连接状态
├── views_activity.go                         # 动态页与按类型过滤
├── views_settings.go                         # 设置页：外观、MCP 服务、工作区路径与许可证
├── views_skins.go                            # 外观页：皮肤库卡片墙、实时缩影与明暗偏好面板
├── dialogs.go                                # 新建实例、规则、端口、网络与删除确认对话框
├── dialogs_builds.go                         # 新建 Vesselfile 对话框
├── dialogs_mounts.go                         # 添加/编辑文件夹映射对话框
├── widgets.go                                # 跟随皮肤的自绘部件与 Onevra 封装：面板、标题、按钮、图标底、资源条与格式化
├── sidebar.go                                # Shell 侧栏导航、标题与计数
├── tray.go                                   # 托盘图标、动态托盘菜单与隐藏到托盘
├── mcp_service.go                            # MCP 监听生命周期、设置保存与端口失败回滚
├── mcp_backend.go                            # 工具后端：UI 线程同步派发、参数 Schema 与实例/网络/产物视图
├── mcp_tools.go                              # MCP 服务装配 + 7 个只读工具
├── mcp_lifecycle.go                          # 6 个实例生命周期工具（含 vessel_exec）
├── mcp_config_tools.go                       # 9 个网络、防火墙、端口、文件夹映射与注册表工具
├── mcp_package_tools.go                      # 6 个镜像、快照、运行时包与 Vesselfile 构建工具
├── mcp_guide.go                              # MCP initialize 说明与 vessel://guide 资源
├── internal/core/                            # 不依赖 UI 的运行时核心：18 个实现文件 + 17 个 *_test.go
│   ├── types.go                              # 工作区状态与实例/网络/规则/端口/映射/产物模型、版本与常量
│   ├── store.go                              # state.json 读写、损坏备份、默认状态与旧版本迁移、ID 与查找
│   ├── validate.go                           # 实例/网络名称、别名、MCP 端口、出站规则、端口与映射校验
│   ├── env.go                                # 实例级 KEY=value 环境变量的解析、校验与格式化
│   ├── manager.go                            # go-linux 实例生命周期、Exec、端口发布、HostDir 挂载与出站策略合并
│   ├── images.go                             # OCI 镜像缓存、拉取、导出与 oci.Pull 注册表地址设置
│   ├── ipam.go                               # 内部网络子网与实例固定 IP 的分配、迁移与租约修复
│   ├── mount_owner.go                        # 文件夹映射 guest 属主 UID:GID 的解析、校验与格式化
│   ├── curl.go                               # 向实例注入内置静态 curl（镜像已有则保留）
│   ├── pty.go                                # 持久 PtySession：go-linux Cmd.Terminal + io.ReadWriteCloser / Resize
│   ├── workload.go                           # ENTRYPOINT/CMD 自动执行、输出缓存、终端附着与回放
│   ├── usage.go                              # Guest CPU / 内存 / 根盘使用率每秒采样的解析与追踪
│   ├── snapshot.go                           # 运行中实例的完整内存快照（.snap）
│   ├── pack.go                               # .vesselpack 运行时包的生成与导入校验
│   ├── vesselfile.go                         # Vesselfile 解析：指令、变量展开与错误行号
│   ├── vesselfile_build.go                   # 一次性构建机执行 RUN/COPY 等步骤并导出新 rootfs
│   ├── vesselfile_copy.go                    # COPY 源解析与构建上下文边界校验
│   ├── vesselfile_oci.go                     # 构建结果写回 OCI 镜像并导出 .img
│   └── assets/curl-linux-arm64               # 内置静态 curl 8.24.0（arm64、musl、OpenSSL）
├── internal/mcp/                             # 独立、零第三方 SDK 的 MCP 协议层
│   ├── server.go                             # JSON-RPC 2.0、initialize/tools/resources/取消
│   ├── server_test.go                        # 协议协商、工具列表、资源、取消与 HTTP 传输测试
│   └── transport.go                          # 无状态 Streamable HTTP、Host/Origin/体积校验
├── cmd/                                      # 放进 guest 的测试程序与示例服务
│   ├── vessel-http-server/                   # 示例 HTTP 服务：由 Vesselfile 构建镜像并自动启动
│   ├── vessel-http-test/                     # 监听 0.0.0.0:8080 的 HTTP 端口发布测试服务（含 README）
│   └── vessel-pty-test/                      # PTY/TTY、resize、颜色与 Ctrl+C 交互测试（含 README）
├── scripts/                                  # 发行前辅助脚本
│   ├── stage-images.ps1                      # 把导出的 .img 暂存到 resources/images/ 供 mygo 打包
│   └── make-windows-zip.ps1                  # 重新生成含 images/ 的 Windows zip
├── docs/                                     # 文档与无头渲染的界面截图
│   ├── mcp.md                                # MCP 连接、协议、工具参考、工作流与安全说明
│   ├── design/vesselfile.md                  # Vesselfile v1 设计说明
│   ├── design/bowel-paper-theme.md           # Bowel 默认主题分析及其在 Vessel 的落地对照
│   ├── design/bowel-skins.md                 # 皮肤功能：17 套皮肤、解析规则、背景氛围、切换与持久化
│   └── screenshots/                          # 界面预览；skins/ 为 17 套皮肤应用到工作区的图鉴
├── examples/http-server/                     # 可运行的 Vesselfile HTTP 服务示例（Vesselfile + README）
├── third_party/go-linux/FORK.md              # 本地 go-linux 兼容分支（挂载 guest 属主等）的改动说明
├── ui_*_test.go                              # ui.NewTester 无头 UI 测试 + 预览渲染
├── mcp_service_test.go                       # 真实 loopback 端点上的 28 个 MCP 工具集成测试
├── tray_test.go                              # 托盘图标与托盘菜单行为测试
├── mygo.json                                 # MyGo 打包配置
├── build.bat                                 # Windows 一键编译脚本
├── go.mod                                    # Go 模块声明、依赖与 go-linux 本地分支 replace
├── go.sum                                    # 依赖校验和锁定
├── LICENSE                                   # Vessel 自身源代码的 MIT 许可证
├── THIRD-PARTY.md                            # 第三方组件声明与 GPL 提示
└── resources/                                # 图标、第三方声明、许可证、fonts/ 三族字体、skins/ 17 套 MIT 皮肤数据与 images/ 说明
```

### 运行时分层

```text
Vessel views (MyGo + Onevra components)
        │  UI-thread state, dialogs, toasts
        ▼
app actions / MCP backend ── job(key, work, done) / runOnUI
        │  copies of core.MachineSpec；MCP 状态读写经 UI 线程，耗时工作不占用 UI
        ▼
core.Manager
  ├─ go-linux Machine: New / Exec / Publish / Snapshot / Close; Command + Terminal (PTY) for PtySession
  ├─ Mount: OpenHostDir + HostDir.Close
  ├─ oci: Pull / Open / List / Remove / Image.WriteTo / Read
  └─ network: linux.Network + net.Allow / net.Deny policies
        ▼
workspace/state.json   images/   artifacts/

外部 MCP 客户端 ──POST /mcp──► internal/mcp (JSON-RPC)
                                   │ 仅 127.0.0.1，校验 Host/Origin
                                   ▼
                             mcpBackend ── onUI 读写工作区；引擎长操作可取消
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
- 实例环境变量测试：`KEY=value` 文本解析、重复键与非法键；`Exec` 与 PTY 都能读到变量；
  实例变量覆盖镜像 `ENV`；`ui.NewTester` 验证「环境变量」页保存、重启提示、「立即重启」
  及重启后从 `Exec` 读回变量，并确认非法内容不会写入状态。
- 挂载属主测试：go-linux fork 的集成测试验证 `Mount.Owner=999:999` 后挂载文件报告该
  UID/GID 且该用户可 `chmod`；Vessel core 测试验证 `MountSpec.Owner` 传到 guest；
  无头 UI 测试验证「添加文件夹映射」里的 guest 属主输入、规范化与非法值拒绝。另用
  `arm64v8/mysql:26.10.0-oracle` 实测：`/var/lib/mysql` 读写映射 + guest 属主
  `999:999`，MySQL 初始化成功，建库写入数据，停止并再次启动后查询仍得到 `vessel-ok`。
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
  直接编辑文件夹/端口映射并保留原 ID、校验重复或非法值，以及运行中端口编辑的立即重绑
  和绑定失败时恢复旧监听。
  在默认尺寸渲染全部页面，并在最小尺寸下渲染概览和实例页。
- `go vet ./...`、`go tool mygo vet .` 无输出。
- MCP 协议/传输测试：`internal/mcp` 覆盖版本协商、能力声明、工具列表与 Schema、文本/结构化
  结果、工具错误与 panic 隔离、匿名/批量 JSON-RPC、资源读取、`notifications/cancelled`
  取消、202 通知、400 解析/非法请求、413 体积上限、415/406、405、Host 伪造、跨源/错误
  端口 Origin 拒绝等。
- MCP 服务集成测试通过真实 loopback HTTP 端点驱动：28 个工具全部注册；创建/校验/删除
  网络与出站规则、停止状态实例配置、端口映射、文件夹映射、注册表地址、活动与错误路径；
  真实 go-linux 实例的创建、非零退出 `vessel_exec`、实时端口发布/移除、挂载待重启、
  `.snap` 快照、`.vesselpack` 运行时包、重启后只读挂载生效、幂等启停与运行中删除；
  真实 Vesselfile 构建失败记录、同名配方成功重建、从 `build_id` 创建实例并读回文件和
  自动启动输出；`notifications/cancelled` 实际中断运行中的 guest `sleep` 且实例继续可用；
  设置页禁用、非法端口、重新启用真实端点以及占用端口时的事务性回滚。
- 核心测试新增 MCP 默认开启、旧 v4 工作区迁移、禁用偏好往返持久化、端口范围规范化与校验。
- 纯 Go 交叉构建：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ...` 成功。
- MyGo CLI 成功构建 `dist/windows-amd64/Vessel.exe`（约 78.2 MB，包含资源、许可证与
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
- 出站规则有单元测试；带宿主代理 fake-IP 的环境已实测域名 DNS、HTTP 与 ICMP Echo
  按规则放行或拒绝。真实互联网的可达性仍取决于宿主网络与代理。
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
  archive 导入；导出的 `.img` 是用于 go-linux `oci.Read` / 分发的产物，不会自动注册为
  实例镜像来源。实例启动和 Vesselfile 构建优先使用本地缓存，缓存缺失才联网拉取。
  OCI 镜像必须包含 `linux/arm64` 变体。
- **网络语义**：go-linux 的网络栈仅 IPv4、仅出站（Publish 例外）；Windows 宿主上允许的
  ICMP Echo 由宿主代发，其余 ICMP 类型及非 Windows 宿主的 ICMP 代发仍未实现。不提供完整
  Docker API、volume、docker build 等。
- **Python/PowerShell 只是开发脚本**：程序运行时只需要 Go 构建产物，不依赖外部 Python。
- **MCP 范围**：只提供本地 Streamable HTTP 端点（默认开启），没有 stdio 子命令、OAuth/令牌
  或远程访问；当前不通过 MCP 提供运行时包导入、快照恢复、删除构建配方或切换外观。
  工具是同步请求/响应，不是 MCP 异步任务扩展；耗时操作可发送取消通知。不要将未鉴权的
  本地端点暴露到网络。

## 许可

Vessel 自身源代码：MIT，见 [LICENSE](LICENSE)。

第三方组件、完整许可证文本与 GPL-2.0-only 提示：见 [THIRD-PARTY.md](THIRD-PARTY.md)，
以及 [resources/THIRD-PARTY.md](resources/THIRD-PARTY.md) 和 `resources/licenses/`。
本文档不构成法律意见。
