# Contributing to Vessel

## 环境

- Go 1.27.3 或更新版本（以 `go.mod` 为准；旧工具链可用
  `GOTOOLCHAIN=auto` 自动下载）
- Windows amd64 是主要实测平台；Linux / macOS 可交叉构建，Linux 图形界面
  需要在真实桌面环境验收

## 常用命令

```sh
make fmt            # 格式化自有 Go 代码
make check          # gofmt 检查、go vet、mygo vet、全部测试
make run            # 直接运行桌面应用
make build          # 当前平台可执行文件到 dist/
make package-windows
make package-linux
```

没有 GNU Make 时，`README.md` 的「验证」一节有等价的 PowerShell 命令；
Windows 也可以双击 `build.bat` 打包。

## 代码放哪里

先读 [docs/architecture.md](docs/architecture.md)。简要规则：

- 运行时规则和可测试的业务逻辑进 `internal/core`，不依赖 UI。
- 页面、对话框、主题、托盘和 MCP 工具后端进 `internal/app`。
- MCP 协议与传输进 `internal/mcp`，不依赖应用层。
- `third_party/go-linux` 是兼容分支，对上游的偏离记录在其 `FORK.md`。

## 提交前

1. 运行 `make check`，或至少 `go vet -p=2 ./...` 与相关包的测试。
2. 改动 UI 时跑 `internal/app` 的无头 UI 测试；改动运行时时跑
   `internal/core` 的集成测试。
3. 新增第三方资源时，同步更新 `THIRD-PARTY.md`，并把许可证文本放进
   `resources/licenses/` 随包分发。
4. MyGo 只跟随最新稳定版；1.0 预发布版的迁移条件见
   [docs/architecture.md](docs/architecture.md) 的版本策略。
