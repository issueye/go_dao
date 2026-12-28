# Vessel 主题/皮肤映射盘点：MyGo 0.11 → 1.0（去 Onevra 化第二步）

盘点日期：2026-12-28。范围：`internal/app` 非测试代码的 Theme 使用，
对照 MyGo v1.0.0-beta.17 的 `ui.Theme` / `style.Palette` / `style.Color`
（module cache 源码实测）。本文只做映射盘点，不改代码。

## 结论先行

1. **主题令牌面几乎零损失**：1.0 的 `ui.Theme` 是 0.11 的超集——旧 31 个
   字段一个不少，新增 5 个（`BorderStrong`、`MenuHighlight`、
   `MenuHighlightText`、`DisabledOpacity`、`TooltipWarm`）；
   `Space(n)` / `Rem(n)` 方法签名不变。`skinTheme()` 的赋值逻辑可原样保留，
   只需把颜色类型从 `ui.Color` 换成 `style.Color`。
2. **不需要保留兼容层 Theme 结构体**。app 用到的 27 种 `t.*` 令牌中，
   19 种颜色有 `style.Palette` 同名令牌（304 处），7 种是 Theme 字段/方法
   （409 处），仅 `InactiveAccent`（1 处）是「Theme 有字段、Palette 无令牌」。
3. **真正的迁移工作不在令牌名，而在取值时机**：0.11 每帧重建，
   `t.Space(3)`、`t.Radius*1.6`、`paperPx(t, …)` 这类构造期烘焙值每帧刷新；
   1.0 保留式下它们在元素创建时冻结。颜色改走 Palette 令牌可自动跟随主题，
   指标/字体类烘焙值必须改样式绑定（`func()` 值）或靠信号重建子树。
4. **17 套皮肤数据原样保留**：`resources/skins/*/skin.json` 与
   `internal/skinpack` 零改动；`skinPalette`/`skinDef` 作为数据层保留
   （字段类型换 `style.Color`），无 Palette 槽位的皮肤专属令牌
   （ink2、glow、route 等）经 `ui.ThemeKey` 挂到 Theme 上，不要用
   `style.LightDark` 逐皮肤造对（全局注册表上限 224 对，见风险 4）。

## 1. 现状盘点

### 1.1 `t.*` 令牌频次

方法：`grep -rhoE '\bt\.[A-Z][A-Za-z0-9]+' internal/app --include='*.go'`
排除 `*_test.go`，再剔除同名误报（模板工具的 `t.ID/Name/Category/
Description/YAML` 8 处、终端句柄的 `t.Done/Close` 3 处）。
`c.Theme()` 共 95 处、分布 24 个文件，惯用法是函数开头 `t := c.Theme()`。

| 令牌 | 频次 | 类别 | 令牌 | 频次 | 类别 |
| --- | ---: | --- | --- | ---: | --- |
| `t.Space(n)` | 354 | 方法 | `t.SurfaceHover` | 4 | 颜色 |
| `t.TextMuted` | 171 | 颜色 | `t.Danger` | 4 | 颜色 |
| `t.Radius` | 42 | 指标字段 | `t.SurfacePressed` | 3 | 颜色 |
| `t.Border` | 36 | 颜色 | `t.Warning` | 3 | 颜色 |
| `t.Background` | 22 | 颜色 | `t.AccentText` | 2 | 颜色 |
| `t.Text` | 20 | 颜色 | `t.AccentPressed` | 2 | 颜色 |
| `t.Surface` | 13 | 颜色 | `t.Focus` | 2 | 颜色 |
| `t.Accent` | 10 | 颜色 | `t.Scrollbar` | 2 | 颜色 |
| `t.Success` | 6 | 颜色 | `t.AccentHover` | 1 | 颜色 |
| `t.Rem(n)` | 5 | 方法 | `t.InactiveAccent` | 1 | 颜色（无令牌） |
| `t.Dark` | 5 | 布尔字段 | `t.Selection` | 1 | 颜色 |
| | | | `t.Inverse` / `t.InverseText` | 1 / 1 | 颜色 |
| | | | `t.Spacing` / `t.Font` / `t.FontSize` | 1 / 1 / 1 | 指标字段（仅 skinTheme 写入） |

合计 **714 处、27 种、25 个文件**。高频文件：`views_machine.go` 95、
`widgets.go` 92、`views_networks.go` 71、`views_packages.go` 55、
`views_overview.go` 55、`views_terminal.go` 39、`views_skins.go` 33。

写入侧只有一处：`theme_skins.go:skinTheme()` 写 25 个字段
（Dark、全部颜色、Radius、Spacing、Font，及高对比/文本缩放分支里的
Border/TextMuted/Focus/Scrollbar/FontSize），其余全是读取。
`theme_active.go:currentTheme()` 每帧由 sidebar Shell 的 `Theme` 回调
（`themeForFrame`）或测试的 `applyTheme()` 安装；
`setSkin()` = 存状态 + `syncNativeAppearance()`
（`mygo.Theme.SetSource(effectiveAppearance())`）+ `refresh()` 失效重绘。

### 1.2 Theme 之外的皮肤令牌（无 Palette 槽位）

这些不经 `ui.Theme`、由 `activeSkin()` / `def.pal(dark)` 直读
（`activeSkin()` 7 处，`paperInk2/skinGlow/skinDisplay` 合计 14 处）：

- 调色板字段直读：`.ink` 37、`.paper` 34、`.route` 16、`.good` 10、
  `.warn` 9、`.signal` 8、`.mute` 7、`.glow` 7、`.accent` 5、`.paper2` 3、
  `.ink2` 2、`.hover/.hair/.card` 各 2、`.sheet/.hair2/.faint` 各 1。
  其中 paper/card/ink/mute/hair/hover/signal/good/warn 已映射进 Theme，
  **paper2、sheet、ink2、faint、hair2、glow、route[5] 没有 Theme 字段**，
  服务于皮肤氛围画（`skin_art.go` 537 行 Painter 绘制）、幽灵按钮 ink2、
  主按钮光晕、画廊预览与终端配色（`currentTerminalColors`）。
- `Look` 字段：`Round` 4、`Display` 3、`Font` 2、`Console` 1 处直读；
  `Label/Caps/Pick/Tags/Marker` 目前只在数据里（machine/samaritan 两套），
  app 未消费。
- 纸墨排版常量（`theme_paper.go`）：`paperPx(t, …)` 243 处，
  字号阶梯 paperText*、字距 paperTrack*、圆角阶梯 paperRadius*（仅
  `paperRadiusCtl=7` 被 skinTheme 用作 Radius 基数，其余阶梯基本未用，
  视图里是 `t.Radius*1.3/1.4/1.6/1.7` 现场派生）。
- 颜色类型面：`ui.Color` 37、`ui.Hex` 38、`ui.Transparent` 7、`ui.RGB` 6、
  `ui.Oklch` 3（`skinInkOn` 的 OKLCH 计算）；派生色
  `t.Text.Alpha(…)` 6 处、`t.Accent.Alpha(…)` 1 处，`toneColors` 对
  成功/警告/危险色做 `fg.Alpha(0.11)`。

## 2. MyGo 1.0 主题 API 对照

- **`ui.Theme`**（`ui/theme.go`）：36 字段 = 旧 31 + 新增 5（见结论 1）。
  颜色字段类型由 `ui.Color` 改为 `style.Color`；`Space/Rem` 实现与旧版
  逐字相同（Spacing≤0 按 4，FontSize≤0 按系统默认 13/14）。
  新增 `WithAccent/WithPreferences` 保留，另有 `Resolve(c)` 把令牌色
  解析成具体色。
- **`style.Palette`**（`style/color.go`）：22 个颜色令牌
  `Background, Surface, SurfaceHover, SurfacePressed, Border, Text,
  TextMuted, Accent, AccentHover, AccentPressed, AccentText, Danger,
  Warning, Success, Selection, Focus, Scrollbar, BorderStrong, Inverse,
  InverseText, MenuHighlight, MenuHighlightText`。
  样式里写 `s.Background(s.Palette.Surface)` 即在绘制时按当前窗口主题
  解析，主题变化自动重绘、无需绑定。注意 Palette **没有**
  `InactiveAccent`，也没有 Dark/Radius/Spacing/Font 等指标。
- **`style.Color`**：`Hex/RGB/RGBA/Oklch/Transparent/Alpha/Mix/Over`
  与旧 `ui.Color` 同名同义（`Over` 由「假定不透明底」放宽为标准
  source-over，对现有 `hover.Over(paper)` 结果不变）。两处语义差：
  零值是「未设置」而非透明（`Transparent` 是带 set 标记的零色）；
  令牌色的 `R/G/B` 无意义、`A` 是乘数，`Mix/Over` 对令牌色按黑色算
  （文档明示，须先 `Theme.Resolve`），`Alpha` 对令牌色正常。
- **安装/切换**（`ui/engine.go`、`ui/themed.go`、`ui/theme_key.go`）：
  `Context.SetTheme(t)` 固定主题、不再跟随系统（nil 恢复）；
  `Context.SetThemes(light, dark)` 让窗口按系统外观在两套间切换；
  `ui.Themed(v)` 给子树挂主题，`v` 可为 `*Theme`/`func() *Theme`/
  `*Signal[*Theme]`/`*Memo[*Theme]`，变化时自动重绘该子树；
  `ui.NewThemeKey[T]()` 给 Theme 挂组件库自有值（`With/Lookup`，
  副本经 WithAccent/WithPreferences 保留）。
  `Context.Theme()` 读取被主题信号跟踪：在绑定/memo/effect 里读会随
  主题变化重跑，在视图函数体里读只是取当前值。
- **桌面偏好**：`Context.Preferences()` 仍在（HighContrast/TextScale/
  Accent 等），读取被偏好信号跟踪。关键差异：`SetThemes` 的两套主题
  **不**自动套 `WithPreferences`（只有内置 Light/DarkTheme 才套），
  高对比/文本缩放须像现在一样在 `skinTheme` 里自己烘焙。

## 3. 逐令牌映射方案

### 3.1 直接对应 Palette 令牌（19 种、304 处）— 推荐改法

`TextMuted Border Background Text Surface Accent Success SurfaceHover
Danger SurfacePressed Warning AccentText AccentPressed Focus Scrollbar
AccentHover Selection Inverse InverseText` 全部同名：
样式属性里 `t.TextMuted` → `s.Palette.TextMuted`，
`t.Border` → `s.Palette.Border`，以此类推。收益是颜色不再烘焙进元素，
换肤只触发引擎重绘（见 §4），元素不重建。
`Alpha` 派生可保留：`s.Palette.Text.Alpha(0.08)`、`toneColors` 的
`fg.Alpha(0.11)`（fg 改为 Palette 令牌）均合法。
**禁止**对令牌色 `Mix/Over`（按黑算）——现有代码没有这种写法
（Mix/Over 只出现在 skinTheme 内部的具体色上），迁移时守住即可；
确需混合时在绑定里 `c.Theme().Resolve(s.Palette.X).Mix(…)`。

不需要改成令牌的场合：Painter 自绘（skin_art、终端）拿具体色更直接，
继续从 `skinPalette` 取；`skinTheme` 内部赋值本来就是具体色。

### 3.2 Theme 字段/方法保留（7 种、409 处）— 改取值方式，不改名

| 令牌 | 频次 | 1.0 方案 |
| --- | ---: | --- |
| `t.Space(n)` | 354 | Spacing 恒为 4（skinTheme 写死），`Space(n)=4n` 与皮肤无关，可直接写数值/`s.Gap(12)`；若保留公式，须放进样式绑定 `s.Gap(func() float32 { return ui.Current().Theme().Space(3) })` 才跟随 Spacing 变化 |
| `t.Radius`（含 `*1.3~1.7` 派生） | 42 | 随皮肤 Round 变（0 ~ 11.2），**构造期烘焙会冻结**。改绑定：`s.Radius(func() float32 { return ui.Current().Theme().Radius * 1.6 })`（NumberValue 接受 `func() float32`）；或把整棵视图放 DynamicOn(皮肤信号) 重建（见 §4 取舍） |
| `t.Rem(n)` / `paperPx(t, px)` | 5 / 243 | FontSize 只随桌面 TextScale 变。`s.FontSize(func() float32 { … })` 绑定，或接受「改系统文本缩放需重启/重建页面」；paperPx 公式（px/14×FontSize）不变 |
| `t.Dark` | 5 | 绑定/effect 内读 `c.Theme().Dark` 自动跟踪；视图体里读是快照，单调色板皮肤与氛围画分支须改走皮肤信号 |
| `t.Spacing/Font/FontSize` | 各 1 | 仅 skinTheme 写入，字段同名同义，原样保留 |

注：1.0 中 Theme 的 Radius/Spacing/Font 变化时，引擎会 restyle 内置
控件（`restyleAll`）并按需 dirtyLayout/dirtyText——**内置控件自动跟随，
app 自己烘焙的数值不会**。这是本步最容易漏的一类。

### 3.3 仅 Theme 字段、无 Palette 令牌（1 种）

`t.InactiveAccent`（skinTheme 写入 `= accent`，保持非活动窗口不褪色）：
字段在 1.0 保留，赋值原样；app 侧无读取点，无需令牌。

### 3.4 新增字段的取舍（5 个）

- `BorderStrong`：零值默认 = Border 向 Text 混 25%，对纸墨发丝线
  （ink 11%）偏重。建议 skinTheme 显式设为 `p.ink.Alpha(.28)` 量级
  （复选框/单选框描边），或接受默认并在皮肤画廊目检。
- `MenuHighlight/MenuHighlightText`：零值默认 = Accent/AccentText，
  即菜单/Select 高亮变强调色填充，与现行 Onevra 的 hover 面风格不同。
  建议显式设为 `SurfaceHover/Text` 保持行 hover 观感（主题注释正是
  为此留的口）。
- `DisabledOpacity/TooltipWarm`：零值即旧行为（0.5 / 2⁄3 延迟），不设。

### 3.5 skinTheme 赋值映射（不变，仅换类型）

`Background=paper, Surface=card, SurfaceHover=hover.Over(paper),
SurfacePressed=paper.Mix(ink,.09), Border=hair, Text=ink, TextMuted=mute,
Accent/AccentText/AccentHover/AccentPressed/InactiveAccent/Focus/
Selection/Scrollbar` 由 accent 预设 + `skinInkOn` 派生，
`Danger=signal, Warning=warn, Success=good, Inverse=ink, InverseText=paper,
Radius=7×Round, Spacing=4, Font=skinFace(Look.Font)`，
高对比与 TextScale 分支照旧。机械改动：`ui.Color→style.Color`、
`ui.Hex→style.Hex`、`ui.Transparent→style.Transparent`、
`ui.RGB→style.RGB`、`ui.Oklch→style.Oklch`（app 内合计约 91 处，
含 skin_art/terminal），`parseSkinColor/skinContrast/skinOklch/skinInkOn`
算法不动（读 R/G/B 的是具体色，不受令牌语义影响）。
一处需改写法：`widgets.go` 的 `transparent := ui.Color{}` 在 1.0 是
「未设置」而非透明，须写 `style.Transparent`；同理任何
`== ui.Transparent` 比较要改 `IsSet()`/A 判断（现代码无此比较，
`accent.A > 0`、`glow.A > 0` 的具体色判断可保留）。

### 3.6 皮肤专属令牌（无槽位）— 数据层保留 + ThemeKey

`skinDef/skinPalette` 结构体保留（这是数据层，不是兼容层 Theme），
字段类型换 `style.Color`。挂载方式二选一：

- **推荐 `ui.ThemeKey[*skinDef]`**：`skinTheme` 返回
  `skinKey.With(t, def)`，氛围画/ink2/glow/route/Display 字体/
  Console 等从 `skinKey.Lookup(c.Theme())` 取，天然随主题切换、
  弹窗/菜单等浮层也继承（Themed 子树同理）。可逐步淘汰
  `activeSkinPtr` 全局原子指针（保留式下多窗口/预览子树会串话，
  皮肤画廊的预览正是每卡一套皮肤）。
- 备选 `style.LightDark(light, dark)` 把 ink2/glow 等做成自适应色：
  绘制时按 Dark 选边、无需绑定；但每对占全局注册表一格（上限 224，
  超出退化为浅色），17 套 × 约 8 个专属色 ≈ 136 对、再加自定义皮肤
  与 accent 派生极易溢出，且换肤时现造新对会持续泄漏注册表。
  仅适合极少数全局色，不适合皮肤系统。

终端主题（`terminal.Theme` 的 Foreground/Background/Cursor/Selection
等，`views_terminal.go` 的 `th.*`）与 ui.Theme 无关，继续由
`currentTerminalColors()` 从暗色调色板派生；换肤时需主动给已打开的
终端重设主题（见 §4）。

### 3.7 关于已存在的兼容层 Theme（internal/uikit/native/types.go）

该层自带 `Theme` 结构体（20 个颜色字段 + 私有 spacing/radius），
与真实 1.0 主题有三处不一致，若沿用须先修，否则皮肤映射会失真：

- `Radius()` 是方法而非字段，app 的 `t.Radius*1.6` 等 42 处无法原样
  承载；且零值回退 8，与 skinTheme 的 `7×Round`（方角皮肤为 0）冲突。
- `Rem(v)=16v` 写死，与真实 FontSize（macOS 13 / 其他 14，再乘
  TextScale）不符，`paperPx` 的 14 基准会被放大。
- `Color.Alpha` 是 `A=255a` 覆盖而非乘现有 alpha，与旧/新语义都不同，
  半透明色（hair/hover/glow）叠 Alpha 会变实。
- `Context.SetTheme` 只存值 + Invalidate 重建，不安装到真实
  `ui.Context`，1.0 原生控件（Button/Select/Dialog 等）不会跟随皮肤。

结论：主题面不要走兼容层结构体，直接用真实 `ui.Theme` +
`style.Palette`；兼容层若保留即时模式重建路线（整树 Dynamic），
也应把皮肤 Theme 同步 `SetThemes/SetTheme` 到窗口，并让
`t.*` 读取转发真实 Theme。

## 4. 皮肤切换如何触发重绘（1.0）

现状：`setSkin` 存状态 → `SetSource(外观)` → `refresh()` 全帧重建，
每帧 `themeForFrame` 现造一个 `*ui.Theme`。1.0 下分三层：

1. **安装主题**（引擎自动重绘）：双调色板皮肤用
   `c.SetThemes(skinTheme(def,false,prefs), skinTheme(def,true,prefs))`
   并继续 `mygo.Theme.SetSource(effectiveAppearance())` 管原生窗口
   外观与系统跟随；单调色板皮肤（7 套仅暗色：phosphor、neon、dusk、
   aurora、obsidian、mrrobot、machine）两边传同一套，或 `SetTheme`
   固定。引擎 `setTheme` 的失效粒度：颜色变 → 全树 dirtyPaint；
   Font/FontSize 变 → +dirtyText/dirtyLayout；Spacing/Radius 变 →
   restyleAll + dirtyLayout。Palette 令牌色与内置控件因此自动更新，
   无需信号、无需重建元素。
2. **烘焙值与自绘**（需信号）：`t.Radius` 派生、`paperPx` 字号、
   Display 字体、氛围画（Painter 闭包捕获 def/pal）、终端主题、
   `activeSkin()` 读者，都不随 SetThemes 自动变。方案：
   - 样式数值改 `func()` 绑定读 `ui.Current().Theme()`（主题信号
     跟踪，变化只重算该属性）——Radius 42 处、paperPx 243 处是主体，
     机械但量大；Spacing 恒 4，`t.Space(n)` 可直接折算成常数免绑。
   - 结构性分支（氛围画开关、Console 描边、终端配色）用一个
     `skinSig *ui.Signal[string]`（皮肤 id）+ `ui.DynamicOn(skinSig.Get, …)`
     只重建受影响子树；`setSkin` 里 `skinSig.Set(id)` 与 SetThemes
     同步执行。整树 DynamicOn 重建最省事但会丢焦点/滚动/输入状态，
     只建议作为兼容层即时模式路线的过渡（native 层现已整树 Dynamic，
     该路线下烘焙值靠 Invalidate 刷新，但仍须把主题装进真实窗口，
     见 §3.7）。
   - 皮肤画廊预览卡用 `ui.Themed(skinTheme(def,…))` 包每张卡，
     替代现在的手工取色预览；Themed 接受信号，预览与切换可共用。
3. **缓存 Theme 对象**：引擎按指针判等（同指针不重绘、Themed 同指针
   直接返回），`skinTheme` 现在每帧新造指针。1.0 下须按
   (皮肤 id, dark, prefs) 缓存/memo 化，否则每次安装都全树重绘+
   restyle，且 `Signal[*Theme]` 的相等判断失效。偏好变化
   （高对比/TextScale）时重造并重装——在 effect 里读
   `c.Preferences()` 即可被偏好信号唤醒；桌面 Accent 偏好按现状
   被皮肤 accent 覆盖，不套 WithPreferences 的 accent 部分。

## 5. 17 套皮肤数据是否可原样保留

可以，零数据改动：

- `internal/app/resources/skins/<id>/skin.json` 17 套
  （paper、broadsheet、phosphor、neon、blueprint、sakura、shanshui、
  celadon、dunhuang、dusk、aurora、obsidian、riso、mrrobot、machine、
  samaritan、christmas）与 `internal/skinpack` 解析层不依赖 MyGo，
  原样保留；其中 10 套双调色板、7 套仅暗色（见 §4 名单），无仅浅色。
- accent 预设表（`skinAccentPresets` 明暗修正）、`skinFace` 字体表、
  Round 系数、glow、route 五色、Look 的 Caps/Console/Pick/Tags/Marker
  全部是数据/纯函数，照搬。
- 自定义皮肤（`skin_import.go`/`skin_editor.go`/`loadCustomSkins`）
  走同一 `resolveSkinDef`，同样只受颜色类型改名影响。
- 需改的只有承载类型：`skinPalette` 字段、`parseSkinColor` 返回值、
  `paperLight/paperDark` 字面量、`skin_art.go` 的 Painter 取色
  （Painter 本身在 1.0 的 API 变化属视图层迁移，不在主题面）。

## 6. 风险与验证清单

1. **烘焙指标冻结**（最高）：Radius 派生 42 处、paperPx 243 处、
   Display 字体在换肤后不更新，表现为「颜色换了、圆角/字号没换」。
   验证：paper（Round 1）↔ sakura（1.6）↔ phosphor（0）来回切，
   目检卡片/按钮圆角与标题字体；改 TextScale 后字号阶梯。
2. **令牌色 Mix/Over 按黑算**：迁移中新写的派生色若对 Palette 令牌
   Mix 会得到近黑。守则：令牌只 Alpha，混合先 Resolve 或用具体色。
3. **零色语义**：`style.Color{}` 是未设置（样式里等于不设该属性），
   透明须 `style.Transparent`；幽灵按钮边框、氛围画渐变止点等
   7 处 Transparent 用法逐一核对。
4. **LightDark 注册表上限 224 对**：不要用它承载皮肤专属色（§3.6）。
5. **Theme 指针 churn**：未缓存时每次 SetThemes 全树重绘/restyle，
   皮肤画廊滚动/切换卡顿；缓存后注意 prefs 变化要失效缓存。
6. **新字段默认观感**：MenuHighlight 默认强调色填充、BorderStrong
   默认混色，与 Onevra 现观感不同，须显式设定或接受并目检
   （Select/菜单/复选框）。
7. **Radius 语义放大**：1.0 内置控件圆角以 Radius=6 为基准等比缩放
   （菜单 8、segment 4 随之动），skinTheme 给的 0~11.2 对控件的
   影响比 0.11 更大，sakura（11.2）与方角皮肤（0）需目检控件形态。
8. **偏好不自动跟随**：SetThemes 不套 WithPreferences，高对比/
   TextScale 靠 skinTheme 烘焙 + 偏好 effect 重装；漏了则改系统
   设置不生效（现状是每帧现造所以自动生效，迁移后是回归点）。
9. **全局 activeSkinPtr**：保留式 + Themed 预览下会串话，迁到
   ThemeKey 或皮肤信号后删除；终端已打开时换肤要重设 terminal 主题。
10. **测试面**：`theme_paper_test.go`（对比度契约）、
    `ui_skins_test.go`、`ui_smoke_test.go` 依赖 `PaperTheme/applyTheme`；
    1.0 Tester 下改用 SetThemes/Themed 安装，断言值不变。

工作量估计（仅主题/皮肤面，不含视图保留式重写）：类型改名与
skinTheme 搬运约半天；Palette 令牌替换 304 处随视图迁移顺带完成；
Radius/paperPx 绑定化是主要增量（约 285 处，多为机械改写）；
安装/缓存/信号/ThemeKey 约 200 行新代码 + 上述目检清单。
