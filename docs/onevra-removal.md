# Vessel 去 Onevra 化评估（2026-12-28）

背景：MyGo 1.0（beta.17）把即时模式 UI 换成保留式信号引擎，
Onevra v0.2026.19（最新）未适配，升级即编译失败
（ui.Color / ui.Selection / ui.Handle undefined）。
去 Onevra 化是 Vessel 升 MyGo 1.0 的前置条件。

## 依赖面（实测）

- 引用文件 41 个，import 67 处，仅 3 个包：
  `components`（41）、`icons/lucide`（21）、`shells/sidebar`（5）
- components 符号 46 种，调用约 700 处；高频：
  Text 260、Toast* 180、TextBox 62、Button* 44、Spinner 40、
  Badge 37、Icon 13、Select 10、Dialog 16、Checkbox 8、Tabs 10、Switch 4
- lucide 图标 61 种
- sidebar Shell：窗口骨架（run.go 一处装配 + HeaderHeight 4 处）
- internal/app 共 17,685 行；直接使用 MyGo ui 符号 45 种
  （已有本地 iconButton 先例，widgets.go）

## 替换策略

不逐个重写调用点，先建兼容层 `internal/uikit`，保持 components.* 同名同签名，
用 MyGo 1.0 原生 ui 实现；调用点只改 import 路径。

| 类别 | 符号 | 难度 | 说明 |
| --- | --- | --- | --- |
| 文本/徽标/按钮 | Text/Badge/Button*/Icon | 低 | MyGo 1.0 原生对应物齐全 |
| 输入 | TextBox/Select/Checkbox/Switch | 中 | 状态模型从即时改为信号，需适配层持有状态 |
| 反馈 | Toast*/Dialog/AlertDialog/Spinner/Progress | 中 | 全局队列改信号驱动 |
| 导航 | Tabs/Sidebar Shell | 中高 | 骨架重写，17 套皮肤令牌映射 |
| 图标 | lucide 61 种 | 低 | 图标数据可 vendoring，渲染走 MyGo SVG |

皮肤系统：skinpack 已独立，调色板解析在 app 层；
去 Onevra 后主题令牌直接映射 MyGo 1.0 主题，17 套皮肤数据不变。

## 工作量估计

- uikit 兼容层：46 符号，约 2,500–3,500 行，含测试
- sidebar 骨架重写：约 600 行
- 调用点 import 切换 + 信号状态适配：41 文件机械修改 + 重点文件手工
- 全量测试（128 个测试函数）回归 + Windows 冒烟
- 合计约 1–2 周专注开发；风险集中在 Dialog/Select/Toast 的交互细节
  与终端、命令面板的键盘焦点行为

## 备选

1. 等 Onevra 适配 1.0：零成本，时间不可控；Vessel 停留在 v0.11.1
2. Fork Onevra 自行适配：改动在上游组件内部，长期维护负担大
3. 去 Onevra 化（本文）：一次投入，之后 MyGo 升级不再受制于人，
   且可引入 mygo-tsx 写新页面

建议：路线图阶段四既定「MyGo 1.0 迁移（等 Onevra 适配）」，
改为「去 Onevra 化 → MyGo 1.0」分两步，每步全量测试兜底，
先兼容层后升版，任一步可停。

## 第二步进展（2026-12-28 实测）

- MyGo 1.0 beta.17 无即时模式兼容：ui.Column(c).FillWidth() 等
  0.11 链式 API 全部失效，视图层须按保留式信号引擎重写，
  不是换 import 可完成。
- 规模：internal/app 74 文件 17,685 行；ui.* 调用 419 处、
  components.* 调用 393 处、Element 链式方法约 1,400 处。
- 非 UI 包（core/mcp/formatx/fuzzy/skinpack）在 beta.17 下编译通过，
  迁移面仅 internal/app + internal/uikit。
- MyGo 1.0 原生组件齐全：Button/PrimaryButton/Checkbox/Switch/
  Badge/Spinner/Tabs/Dialog/Select/TextInput/Sidebar/ToastViewport，
  uikit 46 符号均有对应物，无需自研绘制。
- 已建 internal/uikit/native 独立 module（MyGo beta.17）先行验证
  原生组件层，编译+vet 通过；app 迁移完成后并入 uikit。
- 图标：实际使用 lucide 58 种，1.0 ui.MustParseSVG 可直接承载
  vendoring 的 SVG 数据（Onevra/lucide 均为 MIT）。
- 剩余主体：74 个 app 文件逐个改保留式（状态改 Signal、
  Children 闭包保留、样式改 style 包、终端 Canvas/Painter、
  命令面板 Shortcut、Dialog/Select/Toast 信号化），
  估计仍为 1–2 周；建议按视图分批、每批 ui.Tester 无头测试，
  最后切 go.mod 并移除 Onevra。
