# Vessel 去 Onevra 化第二步：复杂交互盘点（MyGo 0.11 → 1.0）

基线：HEAD `57a9f84`（第一步完成、`internal/uikit` 别名转发 Onevra 的状态）。
对照：`mygo v0.11.1` + Onevra `source v0.2026.19/components`（旧）与
`mygo v1.0.0-beta.17` 的 `ui/`、`style/`、`ui/command/`、`plugins/terminal/`（新）。
重点文件 10 个、2,172 行：`dialogs.go`、`dialogs_builds.go`、`dialogs_mounts.go`、
`palette.go`、`views_terminal.go`、`actions_terminal.go`、`forms.go`、`widgets.go`、
`sidebar.go`、`views.go`。Tabs/Split 在重点文件内为 0 处，文中单列其在
`internal/app` 其余文件的用法（各 6/1 处），因为适配方式与重点文件共用同一套状态模型。

## 0. 结论先行

1. **兼容层不能保持旧签名。** 旧 API 的状态是裸指针（`*bool`/`*string`/`*T`/`*int`/`*float32`），
   靠每帧重建时读写；1.0 原生组件只收 `*ui.Signal[T]`。兼容层若内部建 Signal 再与裸指针同步，
   外部写入（预置按钮改 `f.ImageRef`、打开对话框时整结构体赋值重置表单、异步回调改状态）
   没有信号可触发同步，必然丢更新。**状态必须信号化，调用点必须改类型**；
   兼容层只能保留「名字 + 视觉」，不能保留「指针 + 轮询」。
2. **轮询式事件全部消失**：`Clicked()`（重点文件 34 处、全 app 157 处）、`Changed()`（5/8）、
   `Submitted()`（2/7）、`Hovered()`（3/5）、`Pressed()`（2/3）、`IsDisabled()`、
   `c.Shortcut(...) bool`（重点文件 6 处、全 app 亦 6 处）均无对应物，
   一律改回调：`OnClick` / `OnSubmit` / `OnTextKey` / `OnHover` / `ui.Shortcut(mods,key,fn)` /
   `Element.OnKey`，或样式状态 `style.Hover/Pressed/Disabled/Checked`。
3. **`Children(fn)` 只执行一次**，不是每帧。重点文件里所有 `if` 分支、列表循环、
   「读当前值决定长相」的代码都要改成绑定：`ui.Show(cond, then, otherwise)`、
   `ui.For(items, key, row)`、`ui.Dynamic/DynamicOn`、`ui.Text(func() string)`、
   `style.Dynamic(func() style.Attr)`、`Disabled(func() bool)` 等。
   这意味着 `a.refresh()`（invalidate 重建）失效：**普通字段的修改在 1.0 里不可见**，
   凡是视图读的状态（`a.page`、`a.jobs`、`a.state.Machines`、表单、终端标签、搜索计数……）
   都必须先信号化，否则界面静默不更新——这是本步最大的隐性工作量，不在组件本身。
4. 好消息：**终端插件几乎零改动**（见 §5），命令面板有原生 `ui/command.Palette` 可选（见 §6），
   Dialog/AlertDialog/Select/Tabs/Split/Toast/Sidebar 均有原生对应物，
   无需自研绘制；风险集中在键盘焦点路由顺序变化与状态信号化的覆盖面。

适配方式图例：**信号化**＝状态改 `*Signal[T]` 后直接用原生组件；
**兼容层模拟**＝在 `internal/uikit` 用原生原语拼出旧视觉/旧名字，签名仍须改；
**重写**＝调用点逻辑按保留式重组（回调/绑定/Show/For）。

## 1. 全局范式差异（所有文件共用）

| 方面 | 0.11 即时模式（现状） | 1.0 beta.17 保留式 | 适配 |
| --- | --- | --- | --- |
| 构建入口 | `func(c *ui.Context)`，每帧全量重建；`ui.Column(c)`、`components.Text(c, s)` 处处传 `c` | `ui.View(func())`，组件函数无参；`ui.Column()`、`ui.Text(s)`；需要时 `ui.Current()` 取 `*Context` | 重写：删 `c` 参数链 |
| 子树 | `el.Children(func(){...})` 每帧执行，`if/for` 直接写 | `Children` 只跑一次；条件用 `Show`，列表用 `For(items,key,row)`，整块重做用 `Dynamic/DynamicOn(key,fn)` | 重写 |
| 状态 | 裸字段 + 指针传组件；`a.refresh()` invalidate | `*ui.Signal[T]`（`Get/Peek/Set/Update/Notify`，零值可用、**用后不可拷贝**）；`Memo` 派生；`Store[T]` 结构体分部跟踪 | 信号化 |
| 事件 | 构建时轮询 `Clicked()/Changed()/Submitted()/Hovered()/Pressed()` | 回调 `OnClick/OnHover(in bool)/OnFocus(in bool)/OnKey(KeyEvent) bool/OnPointer`；输入 `OnSubmit/OnTextKey` | 重写 |
| 样式 | Element 链式方法 `FillWidth().Padding().Background().Border(1,c).Radius()` 等（重点文件约数百处） | `el.Style(style.Width(style.Fill), style.Padding(...), style.Background(...), style.BorderWidth(1), style.BorderColor(...), style.Radius(...))`；状态样式 `style.Hover/Pressed/Focused/Disabled/Checked/GroupHover`；动态 `style.Dynamic(fn)`、`style.When(cond,...)` | 重写（机械） |
| 颜色/主题 | `ui.Color`、`ui.Hex/RGB/RGBA`、`c.Theme()` 返回 `*ui.Theme`（字段为 `ui.Color`），`t.Space(n)/t.Rem(n)/t.Radius` | `style.Color`、`style.Hex/RGB/RGBA/Transparent`、`style.Palette.*` 主题令牌（随主题自动跟随）；`ui.Theme` 字段同名但为 `style.Color`，`Space/Rem/Radius` 仍在；`c.Theme()` 仍在。注意零值 `style.Color{}` 是「未设置」，透明须用 `style.Transparent`；`Palette` 色 `Mix/Over` 前须 `Theme.Resolve` | 信号化/机械替换；皮肤令牌映射到 `Palette` 或自有 `style.Color` |
| 尺寸 | `c.Size() (w,h float32)` 每帧读 | `c.Size() Reader[Size]`，在 `style.Dynamic`/绑定里 `Get()`；`el.Size() Reader[Size]` | 绑定化 |
| 身份 | `el.Key("palette-"+title)` 是构建身份；`ui.Handle`+`Bind` 跨帧引用 | `el.Key(k)` 只是自动化/插件命名（同父重名会告警），**不是**调和身份；列表身份靠 `For` 的 key 函数；跨时引用直接保留 `ui.Element` 值或 `el.Ref(&el2)`，元素消失后方法自动 no-op，`el.Valid()` 可查 | 重写 |
| 焦点 | `AutoFocus()`、`Handle.Focus(c)`（可先于绑定请求、隐藏时等待） | `AutoFocus()` 仍在（首次布局时聚焦）；`el.Focus(options...)` 无参版；`FocusBind(sig,value)` 信号化焦点；无「预先请求、等元素出现」的 pending 语义 | 见 §4 Handle/Focus |
| 剪贴板 | `c.WriteClipboard(s)` | `c.WriteClipboard(text)` 同名（`ui.Current()` 取 c） | 直通 |
| 异步回 UI | `a.postUI`（`win.Update`）、`a.job` 完成回调改字段 + `refresh()` | `Window.Update/Invalidate` 仍在；`c.Post(fn)`；回调里改 Signal 即自动更新，`refresh()` 应删除或只保留托盘同步 | 信号化 |

## 2. 组件逐项盘点

计数为「重点文件 / 全 internal/app（非测试）」。

### 2.1 Dialog（7 / 7）——信号化 + 局部重写

旧：`components.Dialog(c, open *bool, DialogOptions{Label, DisableBackdropClose,
DisableEscapeClose, Inset, WindowDragHeight, DisableWindowDrag}, build func(panel ui.Element)) ui.Element`。
用法：7 个对话框（新建实例/出站规则/端口/网络/Vesselfile 构建/文件夹映射/命令面板）
在 `buildDialogs` 里每帧无条件调用，`open` 为 `a.xxxOpen bool`；
panel 在回调里按 `panel.Width(min(500~780, w-84)).Padding(...).Gap(...)` 定宽；
仅新建实例用了 `DisableBackdropClose/DisableEscapeClose: busy`；
关闭靠回调里直接写 `a.xxxOpen=false`（含清理 `mountEditID/portEditID`）。
对话框内容每帧重读状态：标题/说明随编辑对象变、`f.Err` 条件显示、busy 时 spinner+禁用按钮。

新：`ui.Dialog(open *Signal[bool], fn func(panel Element))`，另有无外观的
`ui.DialogBase(open, func(backdrop, panel Element))` 与按值打开的 `ui.DialogFor[T](item *Signal[T], fn func(v T, panel Element))`。

差异与适配：

- `open` 信号化；`fn` **每次打开时执行一次**、关闭即销毁内容，不再每帧重读。
  标题/说明/错误/busy/条件字段必须改绑定：`ui.Text(func() string)`、`ui.Show`、
  `Disabled(func() bool)`。`busy` 来自 `a.jobs map`，须先信号化（见 §7）。
- 无 `Label` 选项：`panel.Label("新建 Linux")`（同时是无障碍名）。
- 无 `DisableBackdropClose/DisableEscapeClose`：官方做法是 `ui.Watch(open.Get, ...)`
  在 busy 时把 `open` 写回 `true`，层保持原样（内容与焦点不丢）。
  注意与程序化关闭的先后：`closeCreateDialog` 已有 busy 守卫，成功路径须确保
  job 先清 busy 再 `open.Set(false)`，否则 Watch 会把成功关闭也拒绝。
- 宽度：默认 panel 280~560 DIP、backdrop 内边距 24；给 panel 显式 `style.Width(620)`
  可超过 560，`style.MaxWidth` 封顶。要保留 `min(620, w-84)` 的精确行为，
  用 `style.Dynamic` 读 `c.Size().Get().Width` 计算；只用 `Width+MaxWidth(Percent)` 则边距变为 48。
- 焦点：打开时焦点进第一个可聚焦元素（除非某元素 `Focus()/AutoFocus()` 先占），
  Tab 在对话框内循环，关闭后焦点回打开前的元素；对话框外的窗口快捷键在打开期间等待
  （影响命令面板 Ctrl+K 再按关闭，见 §6）。
- 嵌套层（Select 的 Popup 在 Dialog 内）由原生层系统处理，旧的「外层才播退出动画」
  等 Onevra 细节消失，视觉需重新验收。

### 2.2 AlertDialog（2 / 2）——信号化，语义有三处变化

旧：`components.AlertDialog(c, open *bool, AlertDialogOptions{DialogOptions, Title, Message,
ConfirmLabel, CancelLabel, HideCancel}) DialogResult`，返回值轮询：
`DialogConfirmed/DialogCancelled/DialogNone`；backdrop/Esc 视为取消；
确认是 Primary 按钮、取消在前。用法：删除实例/删除网络，
确认后读 `a.deleteMachineID/deleteNetworkID` 执行，取消则清 ID。

新：`ui.AlertDialog(open *Signal[bool], title, message, buttons ...AlertButton)`，
`AlertButton{Label, Destructive, OnClick}`；点按钮先关再跑 `OnClick`；Esc 关闭且不选任何按钮；
**backdrop 点击什么都不做**；默认按钮是最后一个非 Destructive 者（获焦点、Enter 触发、Accent 填充），
Destructive 只染 Danger 文字色且永不为默认。

适配：删除确认应写 `AlertButton{Label:"取消"}, AlertButton{Label:"确认删除", Destructive:true, OnClick:...}`。
语义变化须确认接受：① Enter 默认落在「取消」而非旧的确认（更安全，但行为变了）；
② 确认按钮不再是 Primary 填充；③ backdrop 点击不再关闭。
另：`OnClick` 在 `open.Set(false)` 之后执行，若同时用 `Watch(open)` 清理 ID，
可能先于 `OnClick` 清掉目标——**打开时捕获 id/name 到闭包**（或用 `DialogFor` 以 ID 为 item），
不要在回调里再读 `a.deleteMachineID`。

### 2.3 TextBox（19 / 31）+ TextArea（1 / 3）——信号化，Leading* 需兼容层模拟

旧：`components.TextBox(c, value *string, TextBoxOptions{Multiline, ReadOnly, LeadingIcon *ui.SVG,
LeadingText string}) ui.Element`，链式 `Label/Placeholder/AutoFocus/FillWidth/Grow/MinWidth`，
轮询 `Changed()/Submitted()`。重点文件用法：表单字段 17 处、命令面板查询 1 处、终端查找 1 处；
`LeadingIcon` 用了搜索/云下载/地球/网络/文件夹等图标，`LeadingText: ":"` 1 处（端口）；
`Multiline/ReadOnly` 在重点文件未用。`ui.TextArea(c, &f.Vesselfile)` 1 处（构建对话框，
`Label/Font/FontSize/FillWidth/Height(150)/Placeholder`）。

新：`ui.TextInput(value *Signal[string]) *TextInputElement`、
`ui.TextArea(value *Signal[string]) *TextAreaElement`；方法
`Placeholder(v)`、`OnSubmit(fn)`、`OnTextKey(fn func(TextKey) bool)`、`ReadOnly(v)`、
`Password(v)`（仅单行）、`Search()`、`AutoComplete(kind)`、`Lines(min,max)`（TextArea）；
`Label/AutoFocus/Style/Disabled` 走嵌入的 `Element`。另有
`ui.SearchField(query)`（自带放大镜+清除按钮，Esc 清空）和 `TextInputBuffer(*TextBuffer)`。

适配：

- 值信号化是硬要求（见 §0.1）。`Changed()` 改为 `Watch(value.Get, ...)` 或直接让下游读信号；
  `Submitted()` 改 `OnSubmit`。终端查找的 `Changed→term.Search(q)` 用 `Watch`，
  但注意 Watch 首次也会 apply，需防重复触发或接受幂等。
- `LeadingIcon/LeadingText` 无原生选项。兼容层模拟：`TextInput(...).Children(...)`
  放绝对定位图标/前缀文本 + `Style(style.Padding(..., 左内边距))`，
  即原生 `SearchField` 的实现方式；或 `DrawOver(func(p *Painter, r Rect))` 用
  `p.Icon(svg, rect, color)`/`p.RichText` 画（Onevra 旧实现即如此）。
  前者随主题/字体缩放更稳，推荐前者。命令面板与终端查找可直接评估 `SearchField`，
  但它多了清除按钮且 Esc 先清空，与现有行为不同，需产品确认。
- 输入法组字期间 Enter 不提交、不触发快捷键（原生保证），拼音选词不会误执行命令——
  这是相对旧轮询的明确改善，验收时覆盖中文输入。

### 2.4 Select（7 / 10）——信号化，推荐 SelectBase 保真

旧：`components.Select[T comparable](c, selected *T) *SelectParts[T]`，
`sel.Trigger`（Element，链式 `Label/FillWidth/Children`，轮询 `Changed()`）、
`sel.Popup(func(panel ui.Element))`、`sel.Item(value) ui.Element`（再 `Children` 填内容）。
重点文件 7 处：内存/JIT/自动重启/构建内存用**临时 `idx int`**（每帧由字段算出、
`Trigger.Changed()` 时写回字段）；内部网络/规则行为/协议直接绑 `*string` 字段。
Trigger 与 Item 内容都是富文本（如「名称 · N 个成员」「%d MB」），无 SearchField 用法。

新：三档——
`ui.Select(selected *Signal[string], options)`（纯字符串选项）、
`ui.SelectNamed(selected, options, name func(string) string)`（值与显示名分离）、
`ui.SelectBase[T comparable](selected *Signal[T]) *SelectParts[T]`
（`Trigger Element`、`Popup(fn)`、`Item(value) Element`、`Open()/Close()`，无外观、自己填内容）；
另有 `SelectBaseOpen`（外部持有 open 信号）、`SelectBaseMultiple`、`Combobox`。

适配：**7 处全部用 `SelectBase`**，与旧结构几乎同构（Trigger/Popup/Item 名字不变），
兼容层只需补 Trigger/Popup/Item 的皮肤样式。信号化后可顺手消掉临时 idx 模式：
内存直接 `SelectBase(&f.MemoryMB)`（`Signal[int]`，Item 值即 256/512/1024/2048），
JIT/自动重启直接绑 `Signal[string]` 字段、Item 值即 `"" / "no" / "on-failure"` 等，
`Changed()` 写回逻辑整体删除。键盘行为原生齐全：Enter/Space/上下打开，
上下/Home/End/首字母移动，Enter/Space/点击选择，Esc/外部点击关闭，Tab 直接移走不选，
关闭后焦点回 Trigger。注意 Popup 内容在打开时构建，选项列表（如网络成员数）
读信号即可保持新鲜；旧代码每帧重建 Popup 的假设不再成立。

### 2.5 Checkbox（4 / 8）/ Switch（1 / 4）——信号化直通

旧：`components.Checkbox(c, checked *bool, label string) ui.Element`；
`components.Switch(c, on *bool, label string, options ...SwitchOptions{HideLabel, Compact})`。
重点文件：自动启动、允许私网、构建期网络/无缓存（Checkbox），只读挂载（Switch，选项未用）。
状态被同帧其他 UI 读取（如 `f.ReadOnly` 决定提示文字颜色、`f.Effect=="allow"` 决定是否显示 Checkbox）。

新：`ui.Checkbox(checked *Signal[bool], label string) Element`、
`ui.Switch(on *Signal[bool], label string) Element`（另有三态 `CheckboxState`、
无外观 `CheckboxBase/SwitchBase`）。签名除指针改信号外一致，label 为普通 string（不可绑定）。
适配：信号化直通；联动显示改 `Show`/`style.Dynamic` 读同一信号。
视觉差异：原生 Switch 是 36×20 轨道+140ms 滑钮，无 Onevra 的拖拽玻璃透镜；
Checkbox 为 Accent 填充方框。若要保皮肤，用 Base + 自绘 `Draw`，属兼容层模拟，优先级低。

### 2.6 Tabs（0 / 6）——信号化，variant 拆成两个组件

旧：`components.Tabs(c, selected *int, variant TabsVariant, labels ...string) ui.TabsParts`，
`TabsUnderline`（实例详情 7 页签、打包 5 页签）与 `TabsSegmented`
（活动过滤、实例过滤、设置/外观的明暗三选）两种；后者两处是临时 `idx` + 前后比较触发
`setAppearance`。选中后靠同帧 `switch a.machineTab` 切内容。

新：`ui.Tabs(selected *Signal[int], labels ...string) *ChoiceElement`（下划线式）、
`ui.Segmented(selected *Signal[int], labels ...string) *ChoiceElement`（分段式），
`Choice(i)` 取单个页签元素（禁用/样式），`ui.TabPanels(selected, panels ...func())` 切内容；
无外观版 `TabsBase/SegmentedBase`。`TabsHighlight` 变体无对应（本仓未用）。
适配：信号化；内容切换用 `TabPanels` 或 `DynamicOn(selected.Get, ...)`——
注意切页签会销毁重建面板（滚动位置、终端视图元素随之重建，终端靠插件内部状态续命，见 §5）；
临时 idx 改为常驻 `Signal[int]` + `Watch`，Watch 首次 apply 须防误触发 `setAppearance`，
或用可写 `Memo` 由外观信号派生。键盘：左右/Home/End 移动且焦点跟随选择，原生齐全。

### 2.7 Split（0 / 1）——信号化直通

旧：`components.Split(c, size *float32, first, second func(), options ...SplitOptions{
Orientation, FirstMin, SecondMin, Default}) *SplitControl`（`Changed()/Label()/AutoFocus()`）。
唯一用法：网络页 `&a.networkSplit`（初值 260）、`FirstMin:210, SecondMin:360, Default:260`，
返回值只链了布局方法，未用 `Changed/Label/AutoFocus`。

新：`ui.Split(size *Signal[float32], first, second func()) *SplitElement`，
另有 `SplitVertical/SplitPercent/SplitVerticalPercent`；方法
`Limits(SplitLimits{FirstMin,FirstMax,SecondMin,SecondMax})`、`LimitsFunc`、`Reset(v)`（双击恢复）、
`Second()`、`Collapsed(v)`、`Gap(v)`、`Handle(v)`、`Label(v)`。
适配：`ui.Split(&a.networkSplit, ...).Limits(ui.SplitLimits{FirstMin:210, SecondMin:360}).Reset(260)`，
信号化直通。注意每侧有 40 DIP 硬下限（本用法不受影响）；
窗口侧边栏骨架也可复用 Split+Collapsed 替代 Onevra Shell 的拖拽/折叠（见 §2.11）。

### 2.8 ScrollView（1 / 4）——直通（仅纵向）

旧：`components.ScrollView(c, ScrollViewOptions{Axes}) ui.Element`
（`ScrollVertical/Horizontal/Both`，底层即 `ui.Scroll/ScrollHorizontal/ScrollBoth`）。
4 处全是默认纵向：`scrollPage`（views.go）、实例页签、网络列表/详情双栏；
链式 `Fill()/FillWidth().Grow(1).MinHeight(0)` 后 `Children(build)`。

新：`ui.ScrollView() Element` 只有纵向（`Overflow: Scroll`）；
横向/双向用普通元素 `Style(style.Overflow(style.ScrollX / style.ScrollBoth))`；
滚动条样式 `el.ScrollbarStyle/ScrollbarInsets/Scrollbars/KeepScrollbars`，
位置跟踪 `el.TrackScroll(*ScrollState)`、`el.ScrollTo/ScrollIntoView`。
适配：直通 + 样式改 `style.Width(style.Fill)/Grow/MinHeight`。
保留式下滚动位置绑在元素身份上：页面用 `DynamicOn` 切换会重建 ScrollView、位置归零；
若需跨页签保留，用常驻 `ScrollState` + `TrackScroll`（旧即时模式靠构建位置隐式保留，
迁移后需逐页确认是否可接受归零）。

### 2.9 Toast（重点文件仅常量与 `a.toast` 调用）——重写投递，兼容层模拟外观

旧：`components.Toasts(c, ToastOptions{Placement, Inset})` 由 Shell 挂载
（`ToastBottomEnd`）；投递走 MyGo 0.11 的 `c.AddToast(ui.Toast{ID, Title, Description,
Type, Timeout, Action, OnAction, OnClose, Data})`。本仓封装为
`a.toast(kind, title, description)`（全 app 180 处调用，重点文件含终端/复制 IP），
先入队 `pendingToasts`，在 `content()` 构建时 `flushToasts(c)` 两次刷入；
`kind` 是字符串常量 `ToastInfo/Success/Warning/Error = "info"/"success"/"warning"/"error"`，
Timeout 固定 6s，不用 Action/Data。Onevra 外观：类型图标、关闭按钮、堆叠扇形展开。

新：`c.AddToast(ui.Toast{ID, Title, Description, Type, Timeout, Action, OnAction, OnClose}) string`
（**`Data` 字段已删**）、`c.Toast(msg)`、`c.ToastAction(msg,label,fn)`、`c.CloseToast(id)`；
外观定制 `ui.ToastViewport(func(v Element))`（只定位）或
`ui.ToastViewportBase(viewport, func(t ToastParts))`（`t.Root/ActionButton()/CloseButton()/Dismiss()` 全自绘）。
原生默认外观：底部居中、Inverse 底色、仅 `Type=="error"` 染 Danger、**无关闭按钮**、
success/warning/info 不分色、最多显示最新 3 条（旧的排队等待、悬停/焦点暂停计时保留）。

适配：投递重写——`content()` 不再每帧跑，`pendingToasts+flushToasts` 队列失效；
在视图创建时保存 `*ui.Context`，`a.toast` 直接 `ctx.AddToast`（须保证 UI 线程，
现有调用点多在 UI 回调/job 完成回调，逐个核对；后台线程调用须经 `postUI/c.Post`）。
外观兼容层模拟：`ToastViewportBase` 自绘行（类型色/图标/关闭按钮）+ viewport 定位到右下，
或接受原生外观但须产品确认 success/warning 不分色、无关闭按钮。180 处调用点签名可不变
（`a.toast(kind,title,desc)` 保留），这是少数能真正保签名的封装。

### 2.10 Canvas / Painter（重点文件 0 处直接绘制）——见 §5 终端节

重点文件不直接用 `Canvas/Painter`：终端绘制在插件内部，皮肤氛围绘制在
`skin_art.go`/`app.go`/`views_skins.go`（`el.Draw(func(pt *ui.Painter, r ui.Rect))` 2 处）。
`ui.Canvas` 本仓未用。方法清单与签名变化见 §5.2。

### 2.11 Sidebar 与 Shell（sidebar.go 全文件）——重写骨架，导航信号化

旧：两层——`components.Sidebar(c)` + `SidebarSection(c, label, fn)` +
`SidebarItemWithSlots(c, label, selected bool, leading, trailing func(c, size))`
（`item.Clicked()` 触发 `onClick`，selected 由 `a.page` 每帧算出，trailing 是计数文本）；
外层骨架是 Onevra `shells/sidebar.NewShell(ShellOptions{Title, Width/Height/Min*,
LeftWidth:244, LeftMinWidth:212, LeftMaxWidth:310, StateKey, Theme func(c) *Theme,
Left, Content, ContentTitle, Toasts, LeftToggleTrailing})`，
`sidebar.HeaderHeight(c)` 在 sidebar.go/views.go 等 4 处用作顶部内边距。

新：`ui.Sidebar(selected *Signal[string], fn func()) Element`（树形导航，
上下/Home/End/首字母定位，焦点在侧边栏整体）、
`ui.SidebarSection(title, open *Signal[bool], fn)`（`open=nil` 常开）、
`ui.SidebarItem(id string, icon *SVG, label) Element`（`Children` 可加 `ui.Badge(text)` 计数）、
`ui.Badge(text)`。**没有 Shell 对应物**：窗口用 `mygo.NewWindow(WindowOptions{
TitleBarStyle: TitleBarHidden, StateKey, ... Content: ui.View(...)})`，
骨架自组：`ui.Split(&leftWidth, left, content).Limits(...).Reset(244).Collapsed(&leftHidden)`，
标题栏区用 `c.TitleBar() Reader[TitleBar]`（Height/Left/Right）替代 `HeaderHeight`，
拖拽区 `el.DragWindow()`，最大化按钮 `el.MaximizeButton()`（Windows snap layouts）。

适配与风险：

- 导航选中从「每帧算 bool + Clicked 回调」变为 `selected *Signal[string]` 为源：
  `a.page` 信号化后与 selected 同步（实例详情页 `pageMachine` 仍高亮「实例」，
  需映射层：selected 写 `"machines"` 而 page 写详情，二者不能简单共用一个信号）。
- 原生 SidebarItem 选中态是 Accent 填充（聚焦时）/SurfacePressed（未聚焦），
  与 Vessel「中性色块+墨色图标、不用 lime」的皮肤规则冲突；`Style` 覆盖顺序需实测，
  覆盖不了则用 `SidebarBase` 类无外观原语自绘（但键盘导航只认原生 SidebarItem，
  自绘 item 不进上下键序列）——这是 sidebar.go 的主要取舍点。
- Shell 附带行为要逐项补齐：侧边栏折叠动画与 toggle 位置、ContentTitle 浮动标题栏、
  macOS vibrancy/Windows Mica 与自绘 caption 按钮、Toast 挂载点、Theme 每帧回调
  （改为信号驱动的主题切换）。`run.go` 的装配（不在重点文件内）与 sidebar.go/views.go
  的 `HeaderHeight` 内边距要一起改。

### 2.12 其余重点文件组件

| 组件 | 旧签名与用法 | 1.0 对应 | 适配 |
| --- | --- | --- | --- |
| Text（76/260） | `components.Text(c, s) *TextControl`，链式 `FontSize/FontWeight/TextColor/SingleLine/Wrap/LetterSpacing/LineHeight/Font/Grow/Width` | `ui.Text(s \| func() string \| *Signal[string]) Element` + `Style(style.FontSize/FontWeight/TextColor/SingleLine(true)/LetterSpacing/LineHeight/Font(...))`；动态文本直接传函数/信号 | 机械重写；静态文案可由 uikit 封装保名 |
| Icon（9/13） | `components.Icon(c, lucide.X())`，链式 `Size/TextColor/Shrink`；图标源 `*ui.SVG` | `ui.Icon(svg) Element` + `Style(style.Width/Height/TextColor/NoShrink(true))`；`ui.MustParseSVG` 仍在，lucide 数据 vendoring 不变 | 机械 |
| Button 体系（widgets.go） | 自研 `paperButton/iconButton` 建在 `ui.ButtonBase(c)` 上，构建时读 `Pressed()/Hovered()/IsDisabled()` 定色，`Clicked()` 触发；`components.ButtonVariant`（Primary/Secondary/Ghost/Outline）仅作枚举；`components.Tooltip(c, anchor, text)` | `ui.ButtonBase() Element` + `OnClick`；定色改 `style.Hover/Pressed/Disabled` 状态样式（或 `Draw` 里 `p.Hovered()/p.Pressed()/p.Disabled()`）；`b.Tooltip(text)`；原生 `ui.Button/PrimaryButton(label).OnClick(fn)` 可作底座但皮肤色需覆盖 | 重写 widgets.go；`paperButton(c,label,icon,variant) Element` 的**返回值形态可保留**，但内部改回调后调用点 `if b.Clicked()` 必须改 `b.OnClick(...)`——即按钮 API 需增加 onClick 参数或返回后链式注册，34 处 Clicked 逐个改 |
| Badge（2/17） | `components.Badge(c, text, BadgeOptions{Tone, Icon})` | `ui.Badge(text)` 无 tone/icon | 兼容层模拟：自绘 pill（Row+Icon+Text）保 tone |
| Spinner（2/20） | `components.Spinner(c, SpinnerRing).Size/Label` | `ui.Spinner() Element` + `Style(Width/Height)` + `Label`；无 variant | 直通，视觉验收 |
| Progress（1/3） | `components.Progress(c, fraction float64).Label` | `ui.ProgressBar(value)`（float/信号/函数，负值=不确定态）+ `Label` | 信号化：usage 数据须信号化才刷新 |
| Divider/Spacer/Box/Row/Column | `ui.Divider(c)/Spacer(c)/Box(c)/Row(c)/Column(c)` + 链式布局 | `ui.Divider()/Spacer()/Box()/Row()/Column()` + `Style`；Row 默认横向居中对齐 | 机械 |

## 3. 表单状态（forms.go）

`forms.go` 本身无组件调用，但定义了全部表单结构体（`machineForm/egressForm/portForm/
mountForm/networkForm/buildForm`，纯 string/int/bool 字段 + `Err string`）与
`terminalState{viewHandle ui.Handle, searchOpen bool, searchQuery string, ...}`。
迁移要点：

- 字段改信号：`Name ui.Signal[string]` 等（零值可用）或 `*ui.Signal[string]` 指针字段。
  **整结构体赋值重置**（`a.createForm = machineForm{...}` 等 8 处）与 Signal「用后不可拷贝」
  冲突：拷贝已用信号会串扰订阅。须改 `reset()` 逐字段 `Set`，或表单改为指针常驻只重置字段。
- `Err`、条件字段（`BuildID` 非空切换镜像来源区、`Effect` 决定 Checkbox 显隐、
  `ReadOnly` 决定提示色）都读信号，用 `Show`/`Text(func)`/`style.Dynamic` 绑定。
- 提交逻辑（actions*.go）读字段改 `Peek()`；校验写 `Err.Set(...)`。
- 另一种形态：对话框 `fn` 每次打开执行，可在打开时以当前值种子创建局部信号、
  提交时回写——但 Err/busy/外部预置（克隆、构建结果注入）跨打开周期存在，
  不如表单字段常驻信号化干净。`Store[machineForm]` 不推荐：`TextInput` 只收
  `*Signal[string]`，`Store.Field` 给的是 `*Store[E]`，接不上。

## 4. Shortcut / Key / Handle / Focus

### 4.1 旧 API 与用法

- `c.Shortcut(mods, key) bool`：构建时轮询本帧是否按下。6 处：
  命令面板 `Cmd+K`/`Ctrl+K` 开关、`KeyDown/KeyUp` 移选（palette.go）；
  终端 `Cmd+F`/`Ctrl+F` 开关查找（views_terminal.go）。
  `ui.Cmd` 是平台快捷键修饰符（macOS=Super，其余=Ctrl），故非 mac 上两条 K/F 判断重复、
  mac 上 Cmd 与 Ctrl 都可触发。`ui.Key`/`ui.Modifiers`（Shift/Ctrl/Alt/Super/Cmd）在 1.0
  **定义不变**，`KeyK/KeyF/KeyUp/KeyDown/KeyEscape/KeyEnter` 同名同值。
- `ui.Handle`：仅终端一处。`terminalState.viewHandle ui.Handle`，
  `terminal.View(c, term).Bind(&ts.viewHandle)` 绑定，
  `ts.viewHandle.Focus(c)` 4 处（关查找/清空/快捷命令/查找栏关闭后把焦点还给终端）。
  Handle 语义：跨构建引用、可先于绑定请求焦点、隐藏时等待。
- `AutoFocus()`：重点文件 8 处（各对话框首字段、命令面板输入、终端查找输入、终端视图）。

### 4.2 1.0 对应与适配

- 窗口级：`ui.Shortcut(mods, key, fn)`——在组件存活期间注册，焦点元素先消费、
  文本输入中只触发带修饰符的组合。元素级：`el.OnShortcut(mods,key,fn)`、
  `el.OnKey(func(KeyEvent) bool)`（返回是否消费，冒泡到父级）、
  输入框内 `OnTextKey`、浮层内 `el.OverlayShortcut(mods,key,fn)`（在窗口快捷键之前、
  顶层浮层优先）。`KeyEvent{Key, Code, Physical, Mods, Repeat}`。
- `Handle` 已删除：保留 `ui.Element` 值本身（`view.Ref(&ts.viewEl)`），
  `ts.viewEl.Focus()` 还焦；元素已销毁时自动 no-op，`Valid()` 可查。
  失去 pending 语义：若还焦时终端视图元素尚不存在（如刚切换标签/查找栏同批重建），
  `Focus()` 静默无效。终端场景的还焦都在点击回调里、视图已存在，风险低；
  但标签切换后靠 `AutoFocus` 的时机要实测，必要时用 `FocusBind(sig, tabID)` 信号化。
- `AutoFocus()` 保留，语义为首次布局时聚焦并滚动到可见；对话框内与
  「焦点进第一个可聚焦元素」的默认行为叠加，逐对话框确认落点
  （如新建实例应落在名称框而非关闭按钮——旧代码靠 AutoFocus 保证，新代码同样需要）。

## 5. 终端绘制（views_terminal.go / actions_terminal.go）

### 5.1 插件 API：几乎零改动

Vessel 不自绘终端网格，绘制全在 `plugins/terminal` 内部。两版对照：

| API | 0.11 | 1.0 beta.17 | 影响 |
| --- | --- | --- | --- |
| 视图 | `terminal.View(c *ui.Context, t *Terminal) ui.Element` | `terminal.View(t *Terminal) ui.Element` | 删 `c`；尺寸/焦点改 `Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))` + `AutoFocus()` |
| 创建 | `terminal.New(Options{Conn, Theme, DarkTheme, NoExitMessage, Padding, OnExit})` | 同名字段全保留（新增 CursorPainter/OnSearch/OnResize 等可选字段） | 直通 |
| 主题 | `terminal.Theme{Foreground, Background, Cursor, CursorText, Selection, SelectionText, Palette [16]ui.Color}`，`DarkTheme()` | 字段同名，颜色类型 `ui.Color → style.Color` | `vesselTerminalColors` 与皮肤调色板改 `style.Color` |
| 会话 | `Load() error`、`Done() <-chan struct{}`、`Close() error`、`Send([]byte)`、`ClearScreen() bool` | 同签名 | 直通 |
| 查找 | `Search(string)`、`SearchNext()`、`SearchPrevious()`、`EndSearch()`、`SearchStatus() SearchStatus{Text, Total, Selected, Searching}` | 同签名；另可经 `Options.OnSearch func(SearchStatus)` 推送 | 见下 |
| 键绑定 | `Options.Keybinds/NoDefaultKeybinds/OnKey`，默认绑定表 | 同表同义（mac Cmd+K 清屏、Ctrl+Shift+K 清屏等） | 见 §6 冲突 |

真正的改动在外围保留式重组：

- 终端页三态（未运行/连接中/未连接/已连接）、查找栏、快捷命令条、标签栏
  全是构建时 `if` + 循环 + `Clicked()`：改 `Show/DynamicOn` + `For(tabs, id, row)` + `OnClick`。
  标签身份用 `ts.id` 作 For key（旧 `ButtonBase.Key("term-tab-"+id)` 的身份语义由 For 接管）。
- `ts.searchOpen/searchQuery`、标签列表/active、连接状态、connectErr 全部信号化；
  查找计数旧靠每帧读 `SearchStatus()`，新须用 `Options.OnSearch` 把状态写入信号
  （`New` 时捕获 `ts`），否则计数不刷新。
- `a.jobs[terminalConnectKey]` 决定连接中面板：jobs 信号化（§7）。
- 断开/退出回调（`OnExit → postUI → onTerminalExited`）改信号后，
  注意终端视图元素随 Show 分支销毁/重建时插件 `viewOf` 的续命与焦点恢复，须实测：
  切标签、开/关查找栏、切到其他页签再回来，PTY 输出与滚动位置应不丢。

### 5.2 Painter 方法清单

终端插件内部绘制（两版实际调用，括号内为次数）：

- 0.11：`Fill`(20)、`Clip`(9)、`StrokePath`(5)、`Glyphs`(3)、`Scale`(2)、
  `FillPath`(2)、`ImageRegion`(2)、`Theme`(1)、`Stroke`(1)、`Scrollbar`(1)。
- 1.0：`Fill`(20)、`Clip`(10)、`StrokePath`(5)、`Glyphs`(4)、`Scale`(3)、
  `Theme`(3)、`FillPath`(2)、`ImageRegion`(2)、`Border`(1)、`Preferences`(1)、`Scrollbar`(1)。
  即插件已自行适配（`Stroke(r,c,radius,width)` → `Border(r,c,width,radius)`，参数序不同）。

Vessel 自有绘制（`skin_art.go`，经 `app.go`/`views_skins.go` 的 `Draw` 回调）实际调用：
`Fill`(31)、`Line`(20)、`FillRadialGradient`(3)、`FillGradient`(2)、
`FillPath`(1)、`StrokePath`(1)、`Clip`(1)。签名变化：

| 方法 | 0.11 | 1.0 | 适配 |
| --- | --- | --- | --- |
| `Fill(r, c, radius)` / `Line(x0,y0,x1,y1,w,c)` / `FillPath(path,c)` / `StrokePath(path,w,c)` / `Clip(r,radius,fn)` / `FillGradient/FillRadialGradient(r,g,radius)` | 颜色 `ui.Color` | 颜色 `style.Color`，其余不变；`ui.Rect/ui.Path/ui.LinearGradient/ui.RadialGradient/ui.GradientStop` 仍在 ui 包，渐变色字段改 `style.Color` | 机械替换颜色类型 |
| `Stroke(r, c, radius, width)` | 有 | **已删**，改 `Border(r, c, width, radius)` | 本仓未用；Onevra 内部用过，不迁移 |
| `Transform(t Transform, ox, oy, fn)` | 有 | `Transform(m Matrix, fn)` | 本仓未用（花瓣旋转已放弃） |
| `Text(x,y,s,size,c)` / `MeasureText` | 有 | `Text(l *TextLayout, x, y, c)`，另有 `ShapeText/ShapeRichText/TextSpans/TextColored` | 本仓未用；LeadingText 若走 DrawOver 需用新签名 |
| `Icon(svg, r, c)` / `RichText(x,y,w,spans...)` / `Shadow(...)` / `Glyphs(...)` / `Scale()` / `Theme()` / `Now()` / `AnimationFrame()` / `Visible()` | 有 | 同名（颜色改 `style.Color`；`ImageRegion` 的 options 改可变参） | 直通 |
| 新增 | — | `Hovered()/Pressed()/Disabled()`（Draw 内读状态）、`ReduceMotion()`、`RepaintAfter/RepaintNext`、`Border`、`FillRadii/ShadowRadii/InsetShadow` 等 | 可替代 widgets.go 的构建时状态轮询 |

`ui.Canvas`（`NewCanvas/Bitmap/Size/Draw(p, fn)`）两版同签名，本仓未用，无需处理；
皮肤氛围若想缓存静态层可用 Canvas，但属优化、非迁移必需。
`Draw/DrawOver(func(p *Painter, r Rect))` 两版同名，保留式下 Draw 回调在重绘时执行，
读信号须用 `Untrack/Peek` 或配合 `Effect(... Repaint())`，不能假设每帧重跑。

## 6. 命令面板键盘处理（palette.go）

### 6.1 现状行为清单

- 开关：构建时轮询 `Cmd+K || Ctrl+K`，开着则关、关着则开（清空 query、index=0）。
- 输入：`TextBox(&paletteQuery, LeadingIcon: Search)` + `AutoFocus`；
  `Submitted()`（Enter）执行当前项；query 变化靠每帧重算 `filterPaletteCommands`
  （fuzzy.Score 排序，含拼音 keywords），index 只做上界钳制、**不清零**。
- 移动：`c.Shortcut(0, KeyDown/KeyUp)` 在 Dialog 内容构建时轮询，index ±1（不循环）；
  列表最多渲染 12 条且**不滚动**——index 可移出可见区（>12 时选中项不可见，Enter 仍执行它）。
- 鼠标：行 `ButtonBase.Key("palette-"+title)`，`Hovered()` 把 index 设为该行，
  `Clicked()` 执行；选中行以 Surface 背景+边框标示；副标题右对齐；底部提示行
  「↑↓ 选择 · Enter 执行 · Esc 关闭」；Esc/backdrop 靠 Dialog 默认关闭。
- 执行：先关面板、清 query/index，再 `cmd.run()`，最后 `refresh()`。

### 6.2 1.0 两条路线

**路线 A（推荐评估）：原生 `ui/command.Palette`。**
`command.NewState()`（`Open/Query *Signal`，可设 Label/Placeholder/EmptyText/Width/Height）、
`command.Palette(state, items, choose func(id string))`，
`Item{ID, Title, Detail, Keywords, Shortcut, Disabled}`，items 可为切片/函数/信号/memo。
原生保证：输入框常驻焦点、上下/PageUp/PageDown 移动并滚动跟随、Enter/点击选择、
Esc/外部点击关闭、子序列模糊匹配+精确/词界优先排序、虚拟列表、active-descendant 无障碍。
代价/差异：排序算法换成原生（拼音 keywords 仍可放 `Keywords`，但排名与 fuzzy.Score 不同，
需回归常用查询）；副标题从右对齐变为标题下 `Detail`；无底部提示行、无 hover 改选
（点击仍可）；高度固定 320 列表区（可调）而非最多 12 条；命令需稳定唯一 ID
（现 `paletteCommand` 无 ID，标题可能重名，如网络名与页面命令，须补 ID 映射到 run 闭包）。

**路线 B：保留自研，信号化重写。**
`open/query/index` 改信号；`ui.Shortcut(ui.Cmd, ui.KeyK, toggle)` 与
`ui.Shortcut(ui.Ctrl, ui.KeyK, toggle)` 注册开关；Dialog 内输入框
`OnSubmit` 执行，容器 `OnKey` 处理 Up/Down（或输入框 `OnTextKey`），
列表 `For` + 行 `OnHover/OnClick`，选中样式 `style.Dynamic` 读 index 信号；
顺带修 12 条不滚动与 query 变化不清零两个旧问题（或明确保持）。

**两条路线共同的键盘路由风险（最大风险之一）：**

1. **对话框打开期间，外部注册的窗口快捷键等待**（Dialog 文档明示）。
   现行为「开着再按 Ctrl+K 关闭」在 1.0 默认不成立：开关快捷键注册在 Dialog 外会被模态层挡住。
   要保留 toggle，须在面板内再注册 `OverlayShortcut(Cmd/Ctrl, K, close)`，
   或接受只用 Esc/backdrop 关闭。原生 Palette 同样如此。
2. **终端聚焦时 Ctrl+K/Ctrl+F 的归属翻转。** 0.11 终端视图文档：键先到窗口/元素快捷键，
   再到终端 keybinds 与程序——故现 Ctrl+K 开面板、Ctrl+F 开查找能抢在 shell 之前。
   1.0 终端文档：键先到 `Options.OnKey` → keybinds → **程序**，剩下的才到窗口快捷键。
   Ctrl+K（shell 删到行尾）、Ctrl+F（前进一字）会被程序消费，窗口快捷键收不到；
   macOS 上 Cmd+K 还与终端默认 keybind「清屏」冲突（performable）。
   对策：在终端 `Options.OnKey` 里拦截 Cmd/Ctrl+K 与 Cmd/Ctrl+F 并转交 app
   （返回 true 消费），或给终端加 `Keybinds` 解绑 Cmd+K；查找开关同理。
   这是必须在真机终端里验收的项，无头测试覆盖不到焦点路由全貌。
3. 输入框内 Up/Down：原生 TextInput 会用方向键移光标，面板的移选处理须在
   `OnTextKey/OnKey` 中明确消费并返回 true，且不破坏组字状态。

## 7. 状态信号化清单（重点文件牵连的 app 状态）

组件之外，以下普通字段被重点文件视图读取，迁移时必须先信号化（或提供版本号信号 + `Notify`）：

- 导航：`a.page`、`a.machineID/machineTab`、各过滤/页签索引、`a.networkSplit`。
- 对话框：9 个 `xxxOpen bool` + 编辑对象 ID（`mountEditID/portEditID/buildEditing/
  deleteMachineID/deleteNetworkID/ruleMachine/ruleNetwork/portMachine/mountMachine`）
  + 6 个表单结构体（§3）。
- 命令面板：`paletteOpen/paletteQuery/paletteIndex`（或换 `command.State`）。
- 终端：`terms map` 的标签列表/active、每标签 `searchOpen/searchQuery/connectErr/
  attached/autoConnect`、搜索状态（经 OnSearch 写入信号）。
- 作业与数据：`a.jobs map`（busy 判定）、`a.state`（Machines/Networks/Artifacts 计数、
  Select 的网络选项、命令面板命令表）。`a.state` 建议 `Store[core.State]` 或
  「数据版本号 Signal + 派生 Memo」；命令表/选项列表用 `Memo` 派生，避免每帧重算的旧假设。
- 主题/皮肤：`c.Theme()` 每帧回调改为信号驱动；`paperPx/skinDisplay` 等读主题的
  辅助函数要改成在绑定/Style Dynamic 内读，或把主题做成信号传入。

## 8. 建议顺序

1. **状态层先行**：app 状态信号化（§7）+ 表单信号化与 `reset()`（§3），
   删除 `refresh()` 依赖；此步决定后面所有视图的写法。
2. **uikit 原生组件层**：Text/Icon/Badge/Spinner/Progress/Checkbox/Switch/ScrollView/
   Tabs/Segmented/Split 直通封装；TextBox 兼容层（LeadingIcon/LeadingText）；
   SelectBase 皮肤；Dialog/AlertDialog 封装（含 busy 拒绝关闭、panel 定宽/Label）；
   Toast 投递 + ToastViewportBase 外观。签名一律信号版，不保留指针版。
3. **widgets.go / sidebar.go / views.go 骨架**：paperButton/iconButton 改回调+状态样式；
   Shell 自组（WindowOptions+Split+TitleBar+DragWindow），导航 selected 信号与 page 映射；
   scrollPage 改 ScrollView+Style。
4. **对话框逐个迁移**（dialogs*.go）：Show/绑定替换条件分支，Select 消 idx，
   AutoFocus 落点与 busy 拒绝关闭逐个验收。
5. **命令面板**：先定路线 A/B（§6.2），再处理 toggle 与终端 OnKey 拦截。
6. **终端**：View 签名/主题色/Ref 还焦/OnSearch 信号化，标签 For 化；
   真机验收焦点路由（Ctrl+K/F、查找还焦、切标签续命）。
7. 每批用 `ui.Tester` 无头测试覆盖：对话框开/关/Esc/backdrop/busy 拒绝、
   Select 键盘选择、Tabs/Segmented 切换、面板上下+Enter、Toast 投递；
   键盘焦点与终端、窗口骨架（标题栏/折叠/拖拽）留 Windows/macOS 真机冒烟。

## 9. 最大风险排序

1. **状态信号化覆盖不全 → 界面静默不更新**（普通字段修改不可见，无编译错误）。
   缓解：§7 清单逐项核销；开发期留意 MyGo 对未跟踪读取的报告；Tester 断言交互后文本变化。
2. **键盘焦点路由变化**：模态挡窗口快捷键（面板 toggle）、终端先于窗口快捷键
   （Ctrl+K/F 被 shell 消费、mac Cmd+K 清屏冲突）。缓解：OverlayShortcut + 终端 OnKey 拦截，真机验收。
3. **表单整结构体赋值与 Signal 拷贝**：重置模式必须改，漏改会出现订阅串扰/旧值回魂。
4. **对话框内容只构建一次**：标题/错误/busy/条件字段漏绑定会停留在打开瞬间的值；
   AlertDialog 的 ID 捕获与默认按钮变化同属此类语义漂移。
5. **视觉保真**：Sidebar 选中态、Switch/Checkbox/Spinner/Toast 原生外观与皮肤规则的冲突，
   Select/Dialog 的玻璃材质消失；需逐项决定接受原生还是兼容层自绘，避免无边界打磨。
6. **滚动/焦点位置保留**：页签与页面切换重建元素后 ScrollView 位置、终端焦点、
   Select 打开状态的保留与旧行为不同，逐页确认。
