# Vessel 工程结构

本文档记录 Vessel 的代码分层、依赖方向和新增功能时应落在哪一层。它补充
[README](../README.md) 的使用说明；具体功能行为以 README 和各专题文档为准。

## 分层

```text
cmd/vessel/main.go              进程入口，只负责启动 internal/app
        │
        ▼
internal/app                    桌面应用层
  ├─ app / actions / views      UI 状态、页面、对话框与用户动作
  ├─ theme / skins / widgets    外观、皮肤与自绘部件
  ├─ tray                       系统托盘
  ├─ mcp_*                      MCP 工具的业务后端与服务生命周期
  └─ resources/                 编译进二进制的字体、皮肤与托盘图标
        │                         │
        ▼                         ▼
internal/core                 internal/mcp
运行时与领域核心               MCP 协议层
实例、镜像、网络、PTY、         JSON-RPC、Streamable HTTP、
Vesselfile、快照、运行时包       工具注册与传输校验
        │
        ▼
third_party/go-linux           本地兼容分支（见其 FORK.md）
```

根目录的 `resources/` 与 `internal/app/resources/` 用途不同：

- `resources/` 是 MyGo 打包时随应用分发的图标、许可证、第三方声明和可选
  `.img` 镜像。
- `internal/app/resources/` 是 Go 代码通过 `//go:embed` 编译进二进制的字体、
  皮肤数据与托盘图标。它们与使用它们的代码放在同一包下，避免嵌入路径依赖
  仓库根目录布局。

## 依赖规则

1. `cmd/vessel/main.go` 只依赖 `internal/app`，不承载业务逻辑。
2. `internal/app` 可以依赖 `internal/core`、`internal/mcp`、MyGo 和 Onevra。
3. `internal/core` 不依赖桌面 UI、MyGo 或 Onevra。它只描述和操作运行时，
   因此可以被 UI、MCP 后端以及未来的 CLI 或守护进程复用。
4. `internal/mcp` 只实现协议与传输，不依赖 `internal/app` 或
   `internal/core`。具体的 Vessel 工具在 `internal/app` 中注册。
5. `third_party/go-linux` 是兼容分支，不在其中加入 Vessel 的业务逻辑；
   对上游的偏离必须记录在 `third_party/go-linux/FORK.md`。

如果一个新功能需要跨层，优先把可测试的规则和状态变化放进
`internal/core`，再由 `internal/app` 负责呈现、确认对话框和错误提示。
MCP 工具应调用同一套 core 能力，不要复制一份业务实现。

## 状态与运行时

- 持久状态在工作区的 `state.json` 中，由 `internal/core.Store` 原子写入；
  实例、网络、规则、映射、产物和外观都以规格（spec）形式保存。
- 运行中的进程、PTY、端口监听和资源采样只存在于
  `internal/core.Manager` 的内存中，不写入状态文件。
- `internal/app` 的 `app` 结构只在 UI 线程修改。耗时工作通过带 key 去重的
  后台 job 执行，结果再回到 UI 线程更新状态。
- MCP 请求通过 UI 线程读写工作区状态；耗时引擎操作在请求上下文中执行，
  并支持取消通知。

## 新增功能放哪里

| 需求 | 首选位置 |
| --- | --- |
| 实例、网络、镜像、构建或打包规则 | `internal/core`，并补核心测试 |
| 页面、对话框、快捷操作或提示文案 | `internal/app` 的 `views_*`、`dialogs_*`、`actions_*` |
| 新的 MCP 工具 | `internal/app` 的 `mcp_*_tools.go`，协议能力才进 `internal/mcp` |
| 皮肤、字体或自绘部件 | `internal/app` 的 `theme_*`、`skin_*`、`widgets.go` |
| 随安装包分发的文件 | 根目录 `resources/` |
| 编译进二进制的静态数据 | `internal/app/resources/` |

`internal/app` 内部仍是一个包，这是刻意的阶段性选择：UI 状态、MCP 后端和
主题目前共享同一个 `app` 对象。等这些边界的接口稳定后，再把主题或 MCP
后端拆成子包；不要为了目录好看而提前导出大量内部字段。

## 开发与验证

常用命令统一收在 `Makefile`：

```sh
make fmt        # 格式化自有 Go 代码（不含 third_party）
make check      # gofmt 检查、go vet、mygo vet、全部测试
make build      # 当前平台的纯 Go 可执行文件
make package-windows
make package-linux
```

GitHub Actions 在 Ubuntu 与 Windows 上运行 vet 和测试，并在 Ubuntu 上交叉
构建 Linux / Windows amd64 可执行文件。Windows 仍是主要实测平台；Linux
图形界面需要在真实桌面环境中单独验收，CI 构建通过不等于 GUI 已实测。

## MyGo 版本策略

Vessel 跟随 MyGo 的最新**稳定版**。MyGo 1.0 预发布版把 `ui` 从即时模式
换成了保留式、信号驱动的引擎，Onevra 当前版本仍面向旧 API；在 Onevra
完成适配前，不要把 MyGo 升到 1.0 预发布版。升级稳定版时至少运行
`make check`，并确认 `go tool mygo build` 的打包路径没有变化。

Onevra v0.2026.19 面向 MyGo v0.10，其 `IconButton` 在 Draw 闭包中捕获
元素句柄，与 MyGo v0.11 的句柄过期规则冲突；Vessel 因此在
`internal/app/widgets.go` 维护了等价的本地 `iconButton`。Onevra 适配
v0.11 后可以评估换回。


## internal/app 子包拆分（阶段四）

`internal/app` 约 1.7 万行、70 余文件。拆分按依赖方向增量进行，
每步保持全量测试通过，不做大爆炸重构：

1. 已抽取纯函数叶子包：`internal/formatx`（显示格式化）、
   `internal/fuzzy`（命令面板匹配）、`internal/skinpack`
   （皮肤包解析与校验，app 只做调色板解析与注册）。
2. MCP 层：schema 助手与使用指南已移入 `internal/mcp`，实例/网络
   解析移入 `internal/core`；工具实现与 app 状态（state/engine/
   toast/record）在 onUI 闭包内强耦合，完整接口化需先把状态访问
   收敛为 Host 接口，收益待评估。视图层保持在 app 内。
3. 原则：新纯逻辑直接进叶子包；app 只保留状态、动作与视图。
