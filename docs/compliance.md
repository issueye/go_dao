# 分发合规评审清单

本文是 Vessel 首次公开发布前的许可证合规评审记录：盘点随包分发的
全部组件、各自许可证、义务履行方式与剩余缺口。它不是法律意见；
标注「需法务确认」的条目在正式发布前应由专业人士复核。

评审日期：2026-12-27。评审范围：`main` 当前代码与 Release 工作流
产出的 Windows/Linux 发行包。

## 结论摘要

- Vessel 自有代码为 MIT（根目录 `LICENSE`）。
- 发行包内含 GPL-2.0-only 组件：经 wasm2go 翻译为 Go 的 Linux
  内核与 BusyBox（`linuxwasm2go`），静态链接进同一二进制。这是
  全部合规风险的来源，其余组件均为宽松许可证（MIT / BSD /
  Apache-2.0 / OFL-1.1）。
- 现有履行方式：发行包随附 `resources/THIRD-PARTY.md` 与
  `resources/licenses/` 全部许可证文本，其中给出了 GPL 组件
  精确版本与对应源码的公开地址（unkernel 发布、Linux 稳定提交、
  BusyBox 与 Alpine aports、linux-wasm 翻译工具链）。
- 剩余硬缺口只有两项：① GPL 源码提供声明需在发行说明中显式
  给出（已补，见下）；② 「翻译为 Go 后静态链接」是否使 Vessel
  自有代码成为 GPL 衍生作品，存在解释空间，需法务确认（见
  「核心法律问题」）。

## 组件盘点

### GPL 组件（重点）

| 组件 | 版本 | 许可证 | 形态 | 源码位置 |
| --- | --- | --- | --- | --- |
| Linux 内核（含 unkernel 补丁与 arch/wasm） | v7.3.8 | GPL-2.0-only | wasm2go 翻译为 Go 后静态链接 | THIRD-PARTY.md 给出 stable 提交与 unkernel 补丁树 |
| BusyBox（Alpine busybox-static） | 1.37.0-r31 | GPL-2.0-only | initramfs 内静态二进制，随内核翻译 | busybox.net + Alpine aports 精确提交 |
| unkernel kw 层程序 | v0.3.0-261207 | GPL-2.0-or-later | initramfs 内，随内核翻译 | unkernel 发布与源码树 |
| linuxwasm2go 翻译产物 | v0.2.0 | GPL-2.0-only（整体） | Go 模块静态链接 | linux-wasm v0.2.0 工具链与输入 wasm 哈希 |

### 宽松许可证组件

| 组件 | 许可证 | 义务 | 履行方式 |
| --- | --- | --- | --- |
| go-linux（含 Vessel 本地 fork） | MIT | 保留版权与许可声明 | `licenses/go-linux-LICENSE.txt`；fork 改动记录在 `third_party/go-linux/FORK.md` 并随源码仓库公开 |
| MyGo / Onevra / Lucide 图标 | MIT | 同上 | `licenses/` 对应文本 |
| Go 运行时与标准库、golang.org/x/* | BSD-3-Clause | 保留声明 | `licenses/go-LICENSE.txt` |
| ebitengine/purego | Apache-2.0 | 保留声明与 NOTICE（如有） | THIRD-PARTY.md 依赖表 |
| klauspost/compress、ulikunitz/xz、cloudflare/circl、ProtonMail/go-crypto | BSD-3-Clause | 保留声明 | THIRD-PARTY.md 依赖表 |
| go-text/typesetting | Unlicense / BSD | 保留声明 | THIRD-PARTY.md 依赖表 |
| go.digitalxero.dev/rpm | MIT | 保留声明 | THIRD-PARTY.md 依赖表 |
| musl、Zig libc/compiler_rt | MIT | 保留声明 | `licenses/musl-COPYRIGHT.txt`、`zig-LICENSE.txt` |
| 静态 curl 及其依赖（OpenSSL 等 14 项） | curl/MIT/BSD 等 | 保留声明 | `licenses/curl/` 逐项文本 |
| Ghostty libghostty-vt（经 MyGo 终端插件） | MIT | 保留声明 | THIRD-PARTY.md 说明 |
| Raise Sans / IBM Plex Mono / Jost 字体 | SIL OFL-1.1 | 随附许可证；不得单独出售字体；保留字体名限制 | `licenses/*-OFL.txt` |
| Bowel 皮肤包 ×17 | MIT | 保留声明 | `licenses/bowel-skins-NOTICE.txt` |

Go 依赖的完整版本以 `go.mod` 为准；上表只列实际链接进发行
二进制的模块（测试专用依赖不分发）。

## GPL 义务履行核对

以 GPL-2.0 第 3 条（分发目标代码）为准：

- [x] **随附许可证全文**：`resources/licenses/unkernel-GPL-2.0.txt`
  随发行包分发，设置页可打开 THIRD-PARTY.md。
- [x] **对应源码可得**：THIRD-PARTY.md 给出每个 GPL 组件的精确
  版本、提交哈希与输入文件 SHA-256，第三方可据此取得与二进制
  完全对应的源码，并用公开的 linux-wasm 工具链复现翻译过程。
- [x] **显式源码提供声明**：THIRD-PARTY.md 增加书面声明，承诺
  自分发之日起三年内应要求提供对应源码（GPL-2.0 §3(b) 的
  书面要约）；Release 工作流在发行说明末尾自动附上同一声明。
- [x] **修改声明**：Vessel 对 go-linux 的修改记录在 FORK.md；
  对内核/BusyBox 本身无修改（修改的是 MIT 的 go-linux 宿主层）。
- [ ] **法务确认衍生作品边界**：见下节。这是发布前唯一未闭环项。
- [ ] **商标与名称**：Linux® 为 Linus Torvalds 注册商标；发行
  材料中仅作描述性使用，不暗示背书。发布前复查 README 与商店
  页面文案。

## 核心法律问题（需法务确认）

内核经 wasm2go 翻译为 Go 源码后与 Vessel 自有代码静态链接为
单一二进制。两种读法：

1. **聚合/独立作品读法**：内核与 BusyBox 是独立程序，Vessel 通过
   go-linux 的系统调用式接口驱动它们，类似在同一介质上分发
   独立程序（mere aggregation），Vessel 自有代码保持 MIT，
   只需履行 GPL 组件自身的源码提供义务。go-linux 上游自身
   采用 MIT 并以此方式分发，支持这一读法。
2. **衍生作品读法**：翻译产物是内核的衍生作品，静态链接使
   整个二进制成为 GPL 覆盖的组合，Vessel 自有代码在分发时
   需按 GPL-2.0 提供源码。Vessel 源码本就公开在 GitHub，
   实际额外义务主要是许可证标注与不得附加限制。

风险缓释（无论哪种读法都成立）：Vessel 源码公开、GPL 组件源码
精确可得、许可证全文随包、书面源码要约齐备。若法务采读法 2，
补救动作是把发行包整体标注为 GPL-2.0-only 并保留各组件原
许可证声明，自有代码仓库可继续以 MIT 授权（双重授权）。

## 发布前检查（已自动化部分）

- `scripts/check-licenses.sh`：校验 `resources/THIRD-PARTY.md`
  与 `resources/licenses/` 必需文本齐全且非空，THIRD-PARTY.md
  含源码提供声明。CI 与 Release 工作流均会运行，缺失即失败。
- Release 工作流在发行说明末尾自动追加 GPL 源码提供声明与
  THIRD-PARTY.md 指引。
- 人工项：法务确认上节问题；复查商标文案；确认发行包内
  `resources/` 确实包含 licenses 目录（手动演练 Release 时
  解包核对一次）。

## 持续义务

- 升级 linuxwasm2go / unkernel / BusyBox / curl 时，同步更新
  THIRD-PARTY.md 的版本、提交与哈希，并跑 check-licenses。
- 新增 Go 依赖或内嵌二进制时，先在本表登记许可证再合并。
- 源码要约自每个版本分发之日起三年内有效；下架旧版本不解除
  已分发版本的要约。
