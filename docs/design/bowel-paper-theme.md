# 纸墨入港：Bowel 的默认主题如何落到 Vessel

Vessel 的默认外观取自 [Bowel](https://github.com/21stware/bowel) 的默认皮肤
**纸墨（paper）**。本文先拆解那套主题，再逐项说明它在 Vessel 里的落点：颜色、
字体、字号、控件、状态色与终端。通用主题引擎在
[`theme_skins.go`](../../internal/app/theme_skins.go)，纸墨的参考令牌与字号常量在
[`theme_paper.go`](../../internal/app/theme_paper.go)，自绘部件在 [`widgets.go`](../../internal/app/widgets.go)，
契约测试见 [`theme_paper_test.go`](../../internal/app/theme_paper_test.go)。

> 纸墨是 Vessel 的默认，也是通用皮肤引擎的第一个实例。Bowel 另外十六套内置皮肤、
> 皮肤库卡片页面、固定深色外观与程序化背景氛围见配套文档
> [**《皮肤》**](bowel-skins.md)。下文的令牌、青柠解析、字体与颜色纪律是所有皮肤共同
> 遵守的纸墨基准。

## 1. 为什么是「纸墨」，而不是某一套配色

Bowel 的主题系统叫 **皮肤（skins）**：一个皮肤包是一份数据，包含浅色与深色调色板、
字体、圆角倍率和可选的装饰图层；内置十七套，另有社区皮肤库。各皮肤改变的是「整张界面
怎么画」，不改交互和布局。其中 `paper` 是默认，也是最小、最克制的一套：它的标签是
`default`、`quiet`，自述是「暖白纸面与墨色，安静的报刊排版」。

因此这里移植的不是 Bowel 的某个功能页或某一套花哨皮肤，而是它**日常状态的视觉身份**：

- 纸是暖的，墨是暖的，深色是暖石墨而不是蓝黑；
- 一处只有一个青柠色主操作，其余全是纸、墨与半透明细线；
- 颜色留给状态（正常、警告、失败），不拿来装饰普通图标和标签；
- 层级来自字号、字重、字距和留白，不来自阴影、渐变或霓虹光晕；
- 字有编辑感：标题大而紧，正文安静，地址与日志用等宽字。

Bowel 自己把规范写成可执行契约（`docs/design/index.html`，由 `ui_design.go` 和
`ui_design_test.go` 对照检查）；默认皮肤的值在 `skins/paper/skin.json`，默认主题色
「青柠」在 `ui.go` 的 `accentPresets`、`accentHex` 与 `inkOn`。下面的取值均来自这些
位置，Vessel 的测试把关键值钉住，Bowel 改版时可以据此同步。

## 2. 调色板：纸、墨、细线、青柠与信号色

### 2.1 纸墨令牌

| 角色 | 令牌 | 浅色 · 暖白纸 | 深色 · 暖石墨 | 在 Vessel 里的典型位置 |
| --- | --- | --- | --- | --- |
| 纸面（窗口底） | `paper` | `#f6f4ef` | `#171615` | 页面背景、卡片内嵌行 |
| 次级底 | `paper2` | `#efece5` | `#1c1b1a` | Bowel 的次级分区；MyGo 无独立字段，Vessel 以 `paper` 与 `ink` 的混合派生悬停、按下底 |
| 卡片、控件面 | `card` | `#fbfaf7` | `#201f1d` | 面板、统计卡、侧栏、次要按钮 |
| 浮层 | `sheet` | `#fdfcf9` | `#242321` | Bowel 浮层的亮面；MyGo 无独立字段，Onevra 对话框与弹出层由 `Surface` 等字段自行派生 |
| 主墨 | `ink` | `#151413` | `#f3f1ec` | 标题、正文、值、反色 Toast |
| 次墨 | `ink2` | `#3b3936` | `#cfccc5` | 正文段落、次级句、安静按钮文字 |
| 灰墨 | `mute` | `#8b877e` | `#8e8a82` | 说明、表头、时间、占位文字、项目符号 |
| 淡墨 | `faint` | `#c2bdb2` | `#4d4a45` | 只做图形标记，不承载需要阅读的字 |
| 细线 | `hair` | `#151413` @ 11% | `#f4f3ee` @ 11% | 卡片、输入框、分隔线 |
| 更轻的线 | `hair2` | `#151413` @ 6% | `#f4f3ee` @ 6% | 行间线、轻底色；Vessel 的墨色轻底取 6–7% |
| 悬停 | `hover` | `#151413` @ 3.5% | `#f4f3ee` @ 4% | 合成到纸面上作为 `SurfaceHover` |
| 信号 | `signal` | `#e2462b` | `#ff5a3c` | 失败、拒绝、删除、断开（`Danger`） |
| 正常 | `good` | `#2c9a5a` | `#3fc07a` | 运行中、健康（`Success`） |
| 警告 | `warn` | `#cf8a12` | `#f0a630` | 需重启、风险、未运行（`Warning`） |

细线是半透明的墨，不是独立的冷灰：换深浅色时它随纸温变化，叠在不同底上也自然。
纸与墨的对比度在明暗两套里都不低于 7:1，`ink2` 不低于 4.5:1，`mute` 不低于 3:1；
这些和 Bowel 皮肤检查器的门槛一致，并写进了 `TestPaperThemeContrast`。

### 2.2 青柠不是一种固定的绿

Bowel 的主题色预设是青柠 `#DDFB4C`。它是一个**填充色**：若直接放在浅色纸上，
它几乎和白纸一样亮，既不能当细线也不能承载白字。因此 Bowel 做了两层解析，Vessel
原样沿用：

| 纸面 | 填充 `Accent` | 其上的文字 `AccentText` | 说明 |
| --- | --- | --- | --- |
| 浅色暖纸 | `#7a9e00` 较深的橄榄青柠 | `#0e1900` 近黑墨绿 | 深一档的青柠才能在纸上立住；其上用深色字，对比 ≥ 4.5:1 |
| 深色石墨 | `#ddfb4c` 明亮青柠 | `#434d14` 深橄榄墨 | 石墨上青柠很亮，用深橄榄字而非纯黑或白，免得像贴在界面上的贴纸 |

应用品牌标记（侧栏的 Vessel 方块）是例外：它像 Bowel 的应用图标一样，在两种外观里都
保持明亮青柠 `#ddfb4c` 配暖墨图形；真正受主题色约束的是纸面上的**控件**。

青柠只出现在：主按钮、打开的开关、进度条、当前页签的指示、焦点环、文本选择的底色，
以及首页导语里很小的大写引题与步骤编号（相当于 Bowel 的 `accentLine` 文字用法）。
`AccentHover` / `AccentPressed` 是青柠向其上墨色分别混合 10% / 20%，所以按下时浅色
青柠略沉、深色青柠向橄榄收一点。非活动窗口的 `InactiveAccent` 仍是青柠，不淡成外来
灰色。

### 2.3 颜色纪律

Bowel 设计规范的五条原则里，与视觉直接相关的三条被逐项翻译进了 Vessel：

1. **正常时安静。** 图标底不再是四张统计卡四种彩色。普通对象（实例总数、内部网络、
   打包产物、镜像缓存、构建配方、活动里的普通信息）一律用墨色轻底或淡墨底；只有运行
   中的实例/状态用绿色，未运行用中性灰。
2. **一处只有一个主按钮。** 主按钮才是青柠实底；次要操作是卡片色底加一条细线，安静
   操作是 `ink2` 纯文字。Vessel 的按钮因此从 Onevra 的样式换成 `paperButton`：平面、
   无投影、无悬停光效，只在按下时换成纸面上压下的底色。
3. **选中用中性，不用主题色。** 侧栏选中项的图标改为墨色，网络列表选中的卡片由原来的
   青柠浅染改为 7% 墨色底加 18% 墨色细边；青柠留给主操作与焦点。分段控件、页签等
   Onevra 组件保留自身交互形态，其选中态由组件库自己决定；Vessel 自绘的选择面按纸墨
   规范执行。

另外，产物的种类（镜像 / 内存快照 / 运行时包）原来分别用主题强调、警告琥珀、成功绿来
区分，那其实是把状态色当成了分类装饰。现在它们统一为中性徽标与淡墨图标，种类由文字和
图形说明；琥珀只留给「读写映射」这类确有风险的状态，红绿只留给拒绝/允许、运行/停止等
真实状态。

## 3. 字体：Raise Sans 与 IBM Plex Mono

Bowel 的纸墨皮肤 `look.font = sans`，对应它自己的界面字体栈
`Raise Sans, PingFang SC, system-ui`。Raise Sans 基于 Figtree 与思源系中文字体，覆盖
Vessel 界面需要的中文与拉丁文；等宽处使用 IBM Plex Mono 的常规、中等、半粗、粗四个
字重。两族字体都是 SIL Open Font License 1.1，许可证与字体一起放在
[`internal/app/resources/fonts/`](../../internal/app/resources/fonts/)；后来为 The Machine 的大字又加入了
Jost（同一许可证），详见[皮肤文档](bowel-skins.md)。

Vessel 之前依赖系统字体。这里把两族字体随程序嵌入（`fonts.go` 的 `go:embed` 加
`ui.RegisterFont`），所以 `go run ./cmd/vessel`、打包版和无头预览的排版完全一致，不依赖开发机
碰巧装了什么字体。`Theme.Font` 指向 `Raise Sans, PingFang SC, system-ui`；所有地址、
端口、镜像名、路径、环境变量、构建配方、Vesselfile 编辑框与终端标题都显式使用
`IBM Plex Mono, SF Mono, Menlo, monospace`。终端模拟器自身的屏幕输出仍由终端插件渲染。

字体首次加载失败只记录日志，界面会按字体栈回退到系统中文字体与系统等宽字体，功能不受
影响；`TestPaperFacesRegistered` 保证正常构建中 Raise Sans、IBM Plex Mono 与 Jost
都已注册。

## 4. 字号、字重、字距与几何

Bowel 的桌面字号只有八档，字重只有 400 / 500 / 600。Vessel 原来有 `.57rem` 到
`.2rem` 的零碎取值和 550、560、650、700、750 等中间字重，现在收敛为同一套令牌
（`theme_paper.go` 的 `paperText*`、`paperTrack*`、`paperRadius*`）：

| 令牌 | 像素（14 px 基准） | 字重 / 处理 | Vessel 中的用途 |
| --- | --- | --- | --- |
| `textDisplay` | 34 | 600，字距 −0.6 | 首页大标题、四张统计卡的大数字 |
| `textPage` | 24 | 600，字距 −0.6，行高 1.2 | 页面标题、实例详情名称 |
| `textTitle` | 22 | 600 | 品牌字、网络详情名称 |
| `textSection` | 18 | 600，行高 1.2 | 面板分节标题、对话框标题、空状态与运行状态标题 |
| `textRow` | 14 | 600 | 实例/网络/构建配方/文件映射等一行的名称 |
| `textBody` | 12.5 | 400；按钮 500、主按钮 600 | 按钮文字、句子、说明段落、值 |
| `textMeta` | 12 | 400 / 500 / 600 按角色 | 计数、IP、端口、时间、提示、统计卡说明 |
| `textLabel` | 11 | 600 小标签，字距 0.6–1.5 | 表头、统计卡标签、监控标签、侧栏小字、日志 |

`paperPx(t, px)` 把设计像素换算为 `Theme.FontSize` 的比例值，因此系统「文字大小」放大时
所有字号跟着放大；高对比度时细线加强到 55% 墨色、灰墨向墨色靠拢 40%、焦点环不透明，
和原先主题跟随系统偏好的行为一致。

几何沿用 Bowel 的圆角梯度：控件半径 `radiusCtl = 7` 写入 `Theme.Radius`，Vessel 原有
的派生系数自然得到近似 `radiusCard = 10`、`radiusPanel = 12`、`radiusLarge = 14` 的
卡片与面板圆角；主按钮、输入框、下拉框、徽标等 Onevra 控件直接使用 `t.Radius` 或各自
的胶囊半径。整体比原先 Onevra 的 8 px 控件半径略收紧，更接近 Bowel 纸墨的「内层圆角
小于外层」的平行弧线。

## 5. 映射到 MyGo / Onevra

`PaperTheme(dark, prefs)` 从 `ui.LightTheme()` / `ui.DarkTheme()` 出发，改写为：

| `ui.Theme` 字段 | 浅色取值 | 深色取值 | Bowel 对应 |
| --- | --- | --- | --- |
| `Background` | `#f6f4ef` | `#171615` | `paper` |
| `Surface` | `#fbfaf7` | `#201f1d` | `card` |
| `SurfaceHover` | `hover` 合成到 `paper` | 同左 | `hover.Over(paper)` |
| `SurfacePressed` | `paper` 混 9% `ink` | 同左 | 按下时的沉纸 |
| `Border` | `#1514131c` | `#f4f3ee1c` | `hair` |
| `Text` / `TextMuted` | `#151413` / `#8b877e` | `#f3f1ec` / `#8e8a82` | `ink` / `mute` |
| `Accent` / `AccentText` | `#7a9e00` / `#0e1900` | `#ddfb4c` / `#434d14` | 青柠的明暗解析 |
| `Danger` / `Warning` / `Success` | `#e2462b` / `#cf8a12` / `#2c9a5a` | `#ff5a3c` / `#f0a630` / `#3fc07a` | `signal` / `warn` / `good` |
| `Selection` / `Focus` | 青柠 @ 25% / 55% | 同左 | `accentLine` 透明档 |
| `Inverse` / `InverseText` | `ink` / `paper` | 同左 | 反色 Toast 与提示 |
| `Radius` / `Spacing` / `Font` | 7 / 4 / Raise Sans 栈 | 同左 | 纸墨 `look` |

`sidebar.NewShell` 的 `Theme` 选项是 `app.themeForFrame`：它按当前选中的皮肤构造
主题并交给 Shell，原生窗口与无头测试的 `app.applyTheme` 共用同一逻辑；
`PaperTheme(dark, prefs)` 现在只是 `skinTheme(skinByID("paper"), dark, prefs)` 的
默认皮肤便捷入口。于是：

- **Onevra Shell 与控件**自动换肤：侧栏与内容区的底、细分隔、按钮、输入框、下拉菜单、
  分段页签、徽标、开关、进度条、对话框与 Toast 都从 `c.Theme()` 取色。开关打开时是
  青柠底白/深色圆点，焦点环是青柠；警告、危险、成功徽标分别取 `warn`、`signal`、
  `good` 的浅染。
- **Vessel 自绘部件**（`widgets.go`、`sidebar.go`、各 `views_*.go`、`dialogs*.go`）
  改读同一组令牌：`panel`、`pageHeading`、`sectionHeading`、`paperButton`、`iconTile`、
  `statCard`、`notice`、`emptyState`、`keyValueRow`、`bullet`、`usageStrip`、侧栏品牌块
  与页脚。`paperInk2(t)` 给安静按钮取次墨。

### 5.1 资源条的排版修正

统计卡的三个数变大、监控值的字体换成更宽的 Plex Mono 后，原先「标签 + 数值」挤在
同一行的资源条在窄窗口会省略内存或硬盘数字。现在每个指标是三行小数据块：淡墨图标加
小标签在上，等宽读数独立一行，下方是细进度条。读数把共享单位只写一次，例如
`21.9/241.2 MB · 9%`（`usagePair`），在 884 px 的最小预览宽度和实例详情的窄列里都
完整可读，不再出现省略号。

### 5.2 终端

终端在任何皮肤与浅/深工作区里都保持深色，并取当前皮肤的**深色调色板**；纸墨下是
Bowel 深色纸墨的色值：石墨底 `#171615`、
暖墨文字 `#f3f1ec`、灰墨说明 `#8e8a82`、青柠光标 `#ddfb4c` 配深橄榄光标下文字
`#434d14`、选择底为 25% 青柠。窗口三点的红黄绿改自深色 `signal` / `warn` / `good`，
标题栏与快捷命令条用暖白低透明度叠层和 Plex Mono，和侧栏、面板的纸墨语言一致。
切换到霓虹、荧光屏、报刊等皮肤时，终端底、文字、光标与状态点也随之改变。

## 6. 没有照搬的部分

- **皮肤包只作数据读取。** 十七套内置包的 `skin.json` 按包内 MIT 声明原样带入；
  没有引入 Bowel 的应用程序代码（其代码使用另一套非商业许可）、mihomo 依赖或内部
  skinpack 渲染器，Vessel 仍是独立的纯 Go 应用。社区皮肤库、下载与从文件夹导入不在
  本次范围内。
- **Bowel 的信息架构与页面造型。** 路由总控、地图、节点抽屉、手机/TV 布局都不属于
  Vessel；Vessel 保留自己的页面、导航、对话框与工作流，只改变它们被如何绘制。
- **Bowel 的装饰图层与动效。** 纸墨本身没有纹理或光晕；其他皮肤的底纹由
  [`skin_art.go`](../../internal/app/skin_art.go) 用 MyGo 画笔画成静态、确定的程序化氛围，不是
  Bowel 纹理/粒子渲染器的逐像素移植。没有引入帧动画、鼠标跟随光效或额外粒子系统；
  保留 MyGo/Onevra 的控件过渡与减弱动态效果支持。
- **字体按用途携带三族。** Raise Sans 与 IBM Plex Mono 服务纸墨及大多数皮肤，Jost
  只服务需要它作展示字的皮肤；未捆绑 Georgia、Futura 等宿主字体，它们按 Bowel 的
  字体栈回退。

## 7. 如何验证

```powershell
go test -run 'TestPaper|TestUsagePairFormatting' -count=1 -v ./internal/app   # 纸墨令牌、对比度、偏好、字体
go test -run 'TestBuiltinSkinPacks|TestSkinTheme|TestSkinGallerySelection' -count=1 -v ./internal/app   # 皮肤功能
$env:VESSEL_WRITE_PREVIEWS = '1'
go test -run 'TestEmptyOverviewSmoke|TestOverviewWithMachineSmoke|TestDialogsOpenSmoke|TestVisualPageTour' -count=1 ./internal/app
go test -count=1 -timeout 10m ./...
go vet ./...
go tool mygo vet .
```

写预览的测试会重新生成 [`docs/screenshots/`](../screenshots/) 下的浅色、深色与最小尺寸预览；
其中 [`23-full-window.png`](../screenshots/23-full-window.png) 与
[`24-full-window-dark.png`](../screenshots/24-full-window-dark.png) 最适合对照本文：
浅色是橄榄青柠主按钮与暖白纸，深色是明亮青柠与暖石墨，二者都只在主操作处出现大片
颜色。
