# Changelog

本文件记录 Vessel 的重要变更，格式参考
[Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循
[语义化版本](https://semver.org/lang/zh-CN/)。发布流程见
[docs/release.md](docs/release.md)。

## [Unreleased]

### 新增

- go-linux fork 新增 framebuffer 与 evdev 输入宿主设备（最小验证，
  未接桌面 UI）：Config.Display 开启后 guest 有 /dev/fb0 与键盘/
  鼠标/平板，宿主可读帧、注入输入；快照保存显示状态。
- 实例桌面页签：实例可启用桌面（创建时勾选或桌面页启用，
  1024×768，重启生效，vessel.yaml 用 display 声明），guest
  运行 Xorg 等图形程序后画面以 10 Hz 显示，键鼠/滚轮转发到
  guest（绝对坐标平板 + 物理键位映射）。无 GPU 加速。
- 桌面等待状态给出路：Alpine 实例可一键「安装并启动桌面」
  （guest 内 apk 安装 xorg-server/jwm/xterm 并启动，带阶段
  进度与失败原因）；基础系统等非 Alpine 镜像提示并提供预填
  alpine:3.22 + 启用桌面 + 足够内存的新建桌面实例入口。
- 桌面一键安装自动补出站放行：guest 网络默认拒绝，安装前
  检查 Alpine 仓库（dl-cdn.alpinelinux.org:443）是否放行，
  未放行则自动添加实例出站规则、保存并重启实例后继续安装；
  有拒绝规则命中时明示原因、不假装能装。
- 桌面一键安装自动补内存：实例内存不足时 apk 会被 guest
  OOM 杀死（退出码 137，真机 512MB 装 llvm20-libs 时复现，
  overlay tmpfs 占内存 80%），安装前自动提升至所需内存，
  与出站放行同一次重启生效；
  137 失败提示改为明示疑似内存不足。
- 桌面栈换轻量组合：openbox+font-dejavu+xsetroot 换
  jwm（任务栏+开始菜单）+font-misc-misc/font-cantarell，根窗口背景由
  jwm 配置提供；Alpine 3.22 aarch64 闭包 107→96 包、
  下载约 109→103MB（mesa/llvm 为 xorg-server 依赖占大头）；
  本地实测 1024MB 可装完并出画面，内存下限 2048→1024MB。
- 桌面栈加 Firefox ESR：包单加 firefox-esr、ca-certificates
  与中文小字体 font-wqy-zenhei，jwm 开始菜单加 Firefox 项
  （不自动启动，软件渲染+关沙箱启动参数）；闭包 96→164 包、
  下载约 103→231MB。安装前置条件再加网页出站放行
  （任意站点 80/443，拒绝规则优先时明示），内存下限
  因浏览器提升至 2048MB。
- 桌面镜像模板：桌面等待状态与打包页可一键构建预装桌面栈
  的镜像（Vesselfile FROM alpine:3.22，包单与配置复用一键
  安装的同一来源），构建时下载一次约 231MB；之后新建桌面
  实例默认用模板镜像（预填启用桌面、2048MB 与仓库/网页
  出站放行），启动后桌面页检测到已装桌面直接启动 Xorg+jwm，
  不再每次重启重下。包单或配置变化时模板指纹变化，旧镜像
  明示过期并提示重建。普通 Alpine 实例仍可一键安装。

- 皮肤编辑器：外观页以当前皮肤为模板克隆，修改名称、id、
  主题色、圆角与浅/深调色板主要颜色（带色块预览），保存为
  自定义皮肤并立即应用；校验与导入一致。
- 出站规则命中计数：规则行显示本次运行的命中次数（名称解析
  与连接各计一次，拒绝优先时只计拒绝规则）；网络页汇总成员
  命中，MCP 实例视图 egress 带 hits。go-linux fork 的
  AllowPolicy/DenyPolicy 新增 Hits()。
- 终端搜索：终端页 Ctrl/Cmd+F（或标题栏查找按钮）打开查找栏，
  在屏幕与滚动历史中高亮匹配，显示计数，Enter/上下按钮跳转，
  关闭后清除高亮。
- 多网络支持：实例可同时加入多个内部网络（主网络 + 附加
  网络），每网络独立固定 IP 与别名，出站规则合并所有所属
  网络；实例详情页可勾选附加网络，vessel.yaml 用 networks
  列表声明，MCP 创建参数 networks 同步支持。go-linux fork
  新增 NetworkConfig.Joins。
- 应用内更新检查：启动时查询 GitHub 最新正式版，有新版本时
  toast 提示并在设置页显示下载入口；只通知、不自动下载，
  可在设置页关闭或手动立即检查。

### 变更

- 升级 MyGo 至 v1.0.0-beta.17 并彻底移除 Onevra：先以
  `internal/uikit` 边界层隔离组件库，再以保留模式兼容层承接
  原即时模式调用，界面行为保持不变。
- 工程目录整理为 `cmd/vessel` + `internal/app`。

### 修复

- 对话框控件溢出弹窗右侧：uikit Dialog 此前丢弃原生 panel、
  自建 Column 设宽，内层宽于 panel 的 MaxWidth；改为内容建在
  原生 panel 上，所有对话框一并修复。
- 下拉无法显示：uikit Select 此前是点击循环切换的简化版，
  改为 MyGo 原生真下拉（点击打开选项、点选回写），10 处
  调用形态不变。

- 运行时包预览与导入不一致：含重复 manifest.json/image.img
  条目的 .vesselpack 此前预览读第一份、导入读最后一份，可
  造假预览；现预览与导入共用同一解析路径、重复条目直接
  拒绝，预览同时明示端口映射、出站规则、开机自启、重启
  策略与健康检查，来源工作区的网络成员关系不再随包恢复。
- Vesselfile COPY 嵌套符号链接逃逸：目录内符号链接此前未做
  构建上下文校验，`COPY .` 可把上下文外文件（如 ~/.ssh）打进
  镜像；现与顶层源路径一致，解析到上下文外直接报错。
- 按钮需要多次点击才生效：点击在构建途中被处理、旧刷新路径
  只重绘不重建，界面看似无响应；现消费点击后再重建一帧，
  单次点击即时生效（Windows 实机验收待做）。
- 发布打包漏收 Linux 包：打包脚本改为从 `dist/linux-amd64/`
  收集，且任一平台包缺失时直接报错，不再静默跳过；Linux 包
  随下一个版本发布，不回填 v0.2.0。脚本进一步断言 Linux
  tar.gz/deb/rpm 三格式齐全且文件名带本次版本号，旧包残留
  直接报错；合成资产测试接入 CI（真实 mygo 打包待
  Release dry-run 确认）。

## [0.2.0] - 2026-12-27

### 新增

- 长期路线图（docs/roadmap.md）与发布工程：tag 触发的 Release 工作流、
  打包脚本、发布清单。
- MCP 层接口化起步：schema 助手与指南移入 internal/mcp，
  实例/网络解析移入 internal/core。
- 子包拆分继续：皮肤包解析与校验抽取为 internal/skinpack，
  app 只保留调色板解析与注册。
- 阶段四子包拆分起步：抽取 internal/formatx（显示格式化）与
  internal/fuzzy（命令面板匹配）两个纯函数叶子包，拆分路线写入
  docs/architecture.md。
- 开机自启：设置页开关注册登录自启（Windows 注册表 Run 项、
  macOS LaunchAgent、Linux autostart 桌面文件）；实例可标记
  「随 Vessel 启动」（创建表单或 vessel.yaml autoStart），
  应用启动时自动拉起。
- .vesselpack 分享增强：打包可填说明并剥离环境变量值（保护
  密钥，键保留）；manifest 记录镜像 SHA-256，导入时校验防损坏/
  篡改；导入前先预览清单（实例/镜像/说明）再确认。
- 皮肤导入：外观页可导入 Bowel 格式 skin.json 自定义皮肤
  （校验 id 与调色板，与内置重名自动加 custom- 前缀），保存在
  工作区 skins 目录、启动自动加载，可删除（当前皮肤回退纸墨）。
- 健康检查与自动重启：实例可配置健康检查命令（间隔/连续失败
  阈值）与重启策略（失败时/总是），监控循环探活、检测意外停止，
  带冷却与每小时上限的自动重启；创建表单、实例详情与
  vessel.yaml（restart/healthcheck）均可配置。
- CLI：vessel list/create/rm/exec/images/pull/apply/
  export-spec/templates/apply-template/version 无头子命令，
  与桌面共享工作区；exec 为一次性启动执行并透传退出码。
  见 docs/cli.md。
- 模板库：8 个内置模板（Alpine/Python/Node/PostgreSQL/Redis/
  Nginx/Web+数据库组合/隔离沙盒），规格页画廊一键应用或填入
  编辑器；MCP 新增 vessel_list_templates / vessel_apply_template
  （共 39 个工具）。
- vessel.yaml 声明式规格：网络与实例按名称 upsert（保留 ID/IP，
  不删除未声明条目），严格解析；打包页新增「声明式规格」标签
  （应用/导出/保存），MCP 新增 vessel_apply_spec /
  vessel_export_spec（共 37 个工具），格式见 docs/spec.md。
- MCP stdio 传输：`vessel --mcp-stdio` 无头模式在
  stdin/stdout 提供同一套工具，只读模式设置同样生效。
- MCP 鉴权与只读模式：设置页可开启 Bearer 访问令牌（256 位
  自动生成，可复制/更换，更换立即失效旧令牌）与只读模式
  （只暴露查询类工具，写调用被拒绝）。
- 镜像管理增强：缓存总占用、每个镜像的引用者（实例/构建配方）
  与全部引用展示、一键清理未使用镜像、给缓存镜像打标签；
  MCP 新增 vessel_tag_image / vessel_prune_images（共 35 个工具）。
- Vesselfile 构建缓存：相同基础镜像、指令、构建参数与 COPY
  源内容命中整构建缓存，跳过构建机直接复用镜像；构建对话框与
  MCP no_cache 可禁用，允许外网的构建不使用缓存。
- 命令面板：Ctrl/Cmd+K（或侧边栏按钮）打开，模糊搜索页面、
  新建实例与每台实例的打开/终端/文件/启动/停止/重启/克隆/快照
  动作，支持拼音关键词、方向键与 Enter。
- 文件浏览器：实例详情新增「文件」标签，浏览 guest 目录、预览
  文本（128 KiB 截断）、下载到产物目录、上传本地文件、删除；
  MCP 新增 vessel_list_files / vessel_read_file（共 33 个工具）。
- 多终端标签页：每台实例最多 8 个独立 PTY shell 标签，可新建、
  切换、关闭；首个标签仍可附着镜像启动命令，其余标签为独立 shell。
- 本地镜像导入：打包页与 MCP vessel_import_image 可导入 docker
  save tar、OCI 布局目录与 .img 文件到镜像缓存并记录引用
  （MCP 工具增至 31 个）；go-linux fork 增加 oci.LoadAs /
  LoadConverted。
- 快照恢复与实例克隆：.snap 可恢复到源实例或恢复为新实例
  （打包页、MCP vessel_restore_snapshot），内存与后台进程继续；
  实例详情与 MCP vessel_clone_instance 一键克隆配置（别名不复制、
  IP 重新分配、端口自动分配）。
- 分发合规评审：docs/compliance.md 盘点全部组件许可证与 GPL
  义务履行情况；THIRD-PARTY.md 补 Go 依赖表与 GPL 书面源码要约；
  scripts/check-licenses.sh 校验许可证文本完整性并接入 CI 与
  Release，发行说明自动附 GPL 源码声明。
- 处理器加速默认改为自动：arm64 Linux/macOS 宿主默认启用
  BasicBlock JIT（此前默认解释执行），其他宿主仍用解释器；新建实例
  表单与 MCP `jit` 参数新增 auto/no 区分，显式 no 强制解释执行。
  Exec 输出捕获的宿主侧缓冲同步优化。定位结论：amd64 上 Exec 大
  输出瓶颈是 guest 解释执行而非通道传输，见 docs/benchmarks.md。
- 性能基准套件：core 微基准、UI 渲染基准与门控的运行时基准
  （实例启停、Exec 延迟与吞吐），每周 CI 定时跑并留档，基线见
  docs/benchmarks.md。
- 日志落盘与崩溃诊断：运行日志写入工作区 `logs/vessel.log` 并自动
  轮转，panic 生成脱敏崩溃报告，后台任务 panic 不再拖垮应用；设置页
  新增「日志与诊断」，可导出不含状态与环境变量的诊断包；MCP 工具调用
  记录审计日志（工具名、耗时、结果，不记录参数）。

### 变更

- MyGo 升级到 v0.11.1；应用层代码重组到 `internal/app`，根目录只保留
  薄入口；新增 GitHub Actions CI、Makefile、架构与贡献文档。
- Onevra `IconButton` 换成本地 `iconButton`，修复 MyGo v0.11 下关闭
  对话框时元素句柄过期导致的 panic。
- 字体与皮肤许可证随安装包分发（`resources/licenses/`）。

## [0.1.0] - 2026-12-20

首个功能闭环版本：

- 本地 Linux 实例的创建、启停、删除与资源监控，PTY 终端与启动命令
  自动执行、输出回放。
- 内部网络、固定 IP 与别名、双层出站防火墙、TCP/UDP 端口发布、
  文件夹映射、环境变量。
- OCI 镜像拉取转换、Vesselfile 构建、`.img` 导出、`.snap` 快照、
  `.vesselpack` 运行时包。
- 内置 MCP 服务（28 个工具，Streamable HTTP，仅回环）。
- Bowel 纸墨主题与 17 套内置皮肤、系统托盘、单实例运行。
