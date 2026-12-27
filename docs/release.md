# Vessel 发布清单

本文档记录 Vessel 的发布流程与发布前必须完成的检查。路线图见
[roadmap.md](roadmap.md)，工程结构见 [architecture.md](architecture.md)。

## 版本规则

- 语义化版本，git tag 形如 `v0.2.0`；预发布用 `v0.2.0-beta.1`，
  GitHub Release 会自动标记为 prerelease。
- 版本号的唯一事实来源是 tag。发布工作流把版本注入三处：
  `mygo build -version`（安装包与包名）、
  `MYGO_LDFLAGS=-X vessel/internal/core.AppVersion=<version>`
  （应用内与 MCP 报告的版本）。
- 仓库内的默认值（`internal/core.AppVersion`、`mygo.json` 的
  `version`）只供开发构建使用，发布前与新版本同步一次即可。

## 发布前检查

1. **CI 全绿**：main 最新提交的 CI（Ubuntu/Windows vet、测试、
   交叉构建、govulncheck）通过。
2. **Windows 冒烟**（主要实测平台，约两分钟）：
   - 打开/关闭新建实例、网络、构建对话框，AutoFocus 与关窗后焦点正常；
   - 终端、网络、挂载、包管理页的图标按钮可点、tooltip 正常；
   - 终端输入空格、按空格触发按钮；
   - 托盘菜单打开、隐藏到托盘、退出；
   - 创建并启动一个实例，终端可连接，端口发布可达。
3. **CHANGELOG**：把 `[Unreleased]` 内容整理成新版本段落并注明日期。
4. **许可证门槛**：确认发行包包含 `resources/THIRD-PARTY.md` 与
   `resources/licenses/` 全部文本；GPL-2.0-only 组件（内嵌内核 /
   BusyBox）的源码提供方式已在 THIRD-PARTY.md 中说明。合规评审
   结论见 [compliance.md](compliance.md)；组件或许可证变化时先更新
   文档再发布。`scripts/check-licenses.sh` 会在 CI 与 Release 中
   自动校验许可证文本完整性。
5. **工作区兼容**：用上一正式版创建的工作区升级打开，实例与设置
   不丢失；状态版本迁移有测试覆盖。

## 发布步骤

```sh
# 1. 同步仓库内默认版本号（internal/core.AppVersion、mygo.json），
#    整理 CHANGELOG，提交并推送，等待 CI 全绿。
# 2. 打 tag 并推送，Release 工作流自动完成其余工作：
git tag v0.2.0
git push origin v0.2.0
```

`.github/workflows/release.yml` 会：

1. 在 Ubuntu 上跑 vet 与全部测试；
2. 用 `mygo build` 交叉构建 Windows amd64（免安装包）与 Linux amd64
   应用包，注入版本号；
3. 用 `scripts/package-release.sh` 收集资产：Windows zip、Linux
   tar.gz / deb / rpm（mygo 产物）、`SHA256SUMS.txt`；
4. 从 CHANGELOG 提取该版本段落作为 Release 说明，创建 GitHub
   Release 并上传资产。

也可以在 GitHub Actions 页面手动触发 Release 工作流做演练：填入版本号，
它只构建并上传 workflow artifact，不创建 Release。

## 发布后

- 下载 Release 资产，在干净的 Windows 机器上解压运行一次，核对
  设置页显示的版本号与 SHA256。
- 把 CHANGELOG 新增一个空的 `[Unreleased]` 段落。
- 如发现阻断问题：修复后发补丁版，不移动已发布的 tag。

## 本地打包演练

```sh
make package-windows VERSION=0.2.0
make package-linux VERSION=0.2.0
scripts/package-release.sh 0.2.0   # 资产收集到 dist/release/
```
