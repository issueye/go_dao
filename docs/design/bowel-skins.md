# 皮肤：把 Bowel 的整套外观搬进 Vessel

Vessel 现在有完整的**皮肤功能**：侧栏「系统 → 外观」打开皮肤库，十七套 Bowel 内置
皮肤以卡片墙陈列，每张卡片都是 Vessel 自己的一幅实时缩影；点一下，整个工作区的纸面、
墨色、字体、圆角、强调色、光晕与背景氛围立即换成那套皮肤的样子，并写入工作区
`state.json`。默认仍是 `paper`（纸墨）。

![皮肤库 · 纸墨](<../screenshots/25-appearance-gallery.png>)

![皮肤库 · 选中暮色后的深色界面](<../screenshots/26-appearance-gallery-dusk.png>)

## 1. 十七套皮肤

顺序、中文名、说明与强调色都来自各皮肤包的 `skins/<id>/skin.json`。L/D 表示两套纸面，
D 表示固定深色。

| # | 标识 | 名称 | 纸面 | 强调色 | 字体与圆角 | 气质 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `paper` | 纸墨 | L / D | `#DDFB4C` 青柠 | Raise Sans，1.0 | 暖白纸或暖石墨，安静的报刊排版 |
| 2 | `broadsheet` | 报刊 | L / D | `#B3261E` 朱红 | Raise Sans 正文 + Georgia/Songti 衬线大标题，0.3 | 新闻纸、细栏线、锐利小圆角 |
| 3 | `phosphor` | 荧光屏 | D | `#46F08A` 荧光绿 | IBM Plex Mono，0 | 绿色荧光老终端、扫描线、大字与主按钮发光 |
| 4 | `neon` | 霓虹 | D | `#FF3FA4` 品红 | Raise Sans，1.3 | 深夜紫底，品红与青的柔光 |
| 5 | `blueprint` | 蓝图 | L / D | `#FFD166` 琥珀 | Raise Sans，0.25 | 工程蓝网格、角括线 |
| 6 | `sakura` | 樱 | L / D | `#E45A8A` 樱粉 | Raise Sans，1.6 | 樱花粉、大圆角、飘落花瓣 |
| 7 | `shanshui` | 山水 | L / D | `#C8372D` 朱砂 | Raise Sans + 衬线大标题，0.8 | 宣纸、雾中远山与一方朱印 |
| 8 | `celadon` | 青瓷 | L / D | `#3E9C82` 青绿 | Raise Sans + 衬线大标题，1.25 | 粉青釉色与细开片 |
| 9 | `dunhuang` | 敦煌 | L / D | `#1E8573` 石绿 | Raise Sans + 衬线大标题，0.6 | 壁画土黄、石青石绿与朱砂矿彩 |
| 10 | `dusk` | 暮色 | D | `#FF9E7A` 暖橘 | Raise Sans + 衬线大标题，1.2 | 靛蓝夜空沉向地平线一线暖光 |
| 11 | `aurora` | 极光 | D | `#5FF0B0` 极光绿 | Raise Sans，1.1 | 深蓝夜空垂下的绿与紫帷幕、几点星 |
| 12 | `obsidian` | 黑曜 | D | `#FF7A1A` 余烬橙 | Raise Sans，0.5 | 纯黑、细框线与一点暖橙余光 |
| 13 | `riso` | 孔版 | L / D | `#FF48A0` 荧光粉 | Raise Sans，0.8 | 孔版印刷：米白纸、蓝墨、粉网点 |
| 14 | `mrrobot` | 黑客军团 | D | `#E0242B` fsociety 红 | IBM Plex Mono，0 | 近黑终端、冷灰等宽字、红色大字辉光 |
| 15 | `machine` | The Machine | D | `#F2E02A` 监控黄 | IBM Plex Mono 正文 + Jost 大字，0 | 黑底白字监控画面、黄角框与方格 |
| 16 | `samaritan` | Samaritan | L / D | `#E3202B` 机器红 | IBM Plex Mono，0 | 浅灰/墨绿细网格与红十字准星 |
| 17 | `christmas` | 圣诞 | L / D | `#C8302A` 冬青红 | Raise Sans + Didot/Georgia 衬线大标题，1.1 | 松林或奶油底、彩灯花环与雪花 |

当前内置皮肤只取 Bowel 的十七套**内置**包，不包含社区皮肤库与只在图库里的计算器、
点阵、高达、涂装、合成器、暖陶等额外包；也不支持从文件夹或网络导入新皮肤。这与
Bowel 自己「内置的在上、下载的在下」的分层对应，Vessel 当前只实现内置那一层。

![报刊 · 浅色工作区](<../screenshots/27-broadsheet-light-workspace.png>)

![报刊 · 深色工作区](<../screenshots/28-broadsheet-dark-workspace.png>)

全部十七套应用到 Vessel 概览页的图鉴在 [`docs/screenshots/skins/`](../screenshots/skins/)。

## 2. 一套皮肤由什么决定

`internal/app/resources/skins/<id>/skin.json` 是 Bowel 内置皮肤包的原样副本（各包声明 MIT，
详见 [`internal/app/resources/skins/NOTICE.txt`](../../internal/app/resources/skins/NOTICE.txt)）。Vessel 在编译时用
`go:embed` 嵌入，启动时解析成 [`theme_skins.go`](../../internal/app/theme_skins.go) 里的 `skinDef`：

- **两套或一套调色板**：`paper`/`paper2`/`card`/`sheet` 四层纸面，`ink`/`ink2`/`mute`/`faint`
  四级墨，`hair`/`hair2`/`hover` 半透明线与悬停，`signal`/`good`/`warn` 状态色，
  `route` 五个路由标记色，以及可选 `glow`。颜色写法支持 `#rrggbb` 与 `#rrggbb@透明度`。
- **`look`**：正文与大字字体、圆角倍率 `round`，以及 Bowel 的 `pick`/`tags`/`marker`/
  `caps`/`console` 等控件修饰标记。Vessel 用到了字体、`round`、`console`（发光主按钮
  例外）与 `display` 大字分支；`pick`/`tags`/`marker` 属于 Bowel 自绘控件的交互形态，
  Vessel 的控件由 MyGo/Onevra 提供，不按这些字段重画。
- **`accent`**：该皮肤的主题色预设。与 Bowel 一样，选择皮肤就同时选择它的强调色；
  预设按纸面解析（见下），其它颜色直接用原值并由 `skinInkOn` 计算其上墨色。
- **固定外观**：只有 `dark` 的七套（荧光屏、霓虹、暮色、极光、黑曜、黑客军团、
  The Machine）无论桌面或用户偏好浅色都画深色；同时有 `light` 与 `dark` 的十套跟随
  「跟随系统 / 浅色 / 深色」偏好。

## 3. 从调色板到整个界面

`skinTheme(def, dark, prefs)` 是 Bowel `themeOf` + `accentTheme` 的通用版本，把一套皮肤
写成 MyGo `ui.Theme`：

| `ui.Theme` | 来自皮肤包 |
| --- | --- |
| `Background` / `Surface` | `light` 或 `dark` 块的 `paper` / `card` |
| `SurfaceHover` / `SurfacePressed` | `hover` 叠到 `paper`；`paper` 与 `ink` 混 9% |
| `Border` / `Text` / `TextMuted` | `hair` / `ink` / `mute` |
| `Accent` / `AccentText` / `AccentHover` / `AccentPressed` | 皮肤 `accent` 经预设解析，墨色由 `skinInkOn` 计算，悬停按下向墨色混 10% / 20% |
| `Danger` / `Warning` / `Success` | `signal` / `warn` / `good` |
| `Selection` / `Focus` / `Scrollbar` | 强调线 25% / 55%；`ink` 的 30% |
| `Inverse` / `InverseText` | `ink` / `paper`，反色 Toast 与提示 |
| `Radius` | `7 × look.round`：报刊约 2.1 的利落小角，纸墨 7，樱 11.2，等宽终端皮肤为 0 直角 |
| `Font` | `look.font` 对应的字体栈：Raise Sans、IBM Plex Mono、Jost、Georgia/Songti、系统圆体等 |

`skinInkOn`（[`theme_skins.go`](../../internal/app/theme_skins.go)）移植了 Bowel 的取墨算法：在填充色
上比较黑白对比度；亮底用带一点色相的近白或该色相的深色；深底让文本保持 4.5:1 以上，
一般目标 7:1。因此霓虹的品红按钮是深墨字，报刊的朱红按钮是暖白字，极光的薄荷绿按钮是
深绿字，而不是统一写死黑白。测试
`TestSkinThemesReadableOnTheirOwnPaper` 对每一套调色板执行 Bowel 皮肤检查器的门槛：
`ink` 对纸 ≥ 7:1、`ink2` ≥ 4.5:1、`mute` ≥ 3:1，并检查每个强调色上的计算墨色。

目前内置皮肤都是浅色底配深墨或深色底配浅墨；播放器式的深底浅字、亮底深字均由计算得出。

### 3.1 字体

[`fonts.go`](../../internal/app/fonts.go) 现在内嵌三族 SIL OFL 1.1 字体：

- **Raise Sans**：纸墨、报刊、霓虹、蓝图、樱、山水、青瓷、敦煌、暮色、极光、黑曜、
  孔版、圣诞等 `sans` 皮肤的正文与大字基础，含中文字形。
- **IBM Plex Mono**：`mono` / `plex` 皮肤（荧光屏、黑客军团、The Machine、Samaritan）
  的整体字体，以及所有皮肤里地址、端口、镜像名、日志、路径等等宽数据。
- **Jost**：The Machine 的大字展示面（`display = jost`）。

Bowel 的 `serif`（Georgia → Songti SC → serif）、`rounded`、`din`、`futura`、`didot`
使用宿主字体栈：例如大字的拉丁文在 Windows 上由 Georgia 呈现衬线，中文缺字时按
MyGo 的字体回退显示；没有的系统字体自然落到 Raise Sans。这与 Bowel 的「桌面有哪套
就用哪套，没有就落到后备字体」一致。

### 3.2 发光与展示字体

有 `glow` 的皮肤（荧光屏、霓虹、极光、黑客军团、圣诞）通过 `skinDisplay` 把大字换成
`sans` 之外的 `display` 字体并加一层字晕；非 `console` 皮肤的主按钮也用 `Shadow` 加
同强调色的柔光。`console` 皮肤（The Machine、Samaritan、黑客军团）的主按钮保持平面，
但大字仍发光，保持 Bowel `lit`/`disp` 的分工。纸墨、报刊等不发光，只有字号、字重与
字距。

## 4. 背景氛围

Bowel 把许多皮肤的底纹写成绘制层、图片或粒子；Vessel 不复刻它的图层渲染器，而是在
[`skin_art.go`](../../internal/app/skin_art.go) 用 MyGo 画笔为每套皮肤画一套**程序化氛围**，既用于
皮肤库缩略图，也真正铺在工作区背后（`app.content` 的 `paintSkinAtmosphere`）：

| 皮肤 | 工作区与卡片里画出的质感 |
| --- | --- |
| 纸墨 | 无纹理，纯纸面（`paper` 不进入氛围绘制） |
| 报刊 | 暖色新闻纸上极淡的横向纸纹 |
| 荧光屏 | 绿色径向泛光、每 3 px 一条 CRT 扫描线、顶部荧光带 |
| 霓虹 | 左下品红、右上青蓝的径向霓虹雾 |
| 蓝图 | 深浅两档工程网格、四角琥珀括线 |
| 樱 | 粉与青的柔光底、按固定种子散落的旋转花瓣、细小光点 |
| 山水 | 三层半透明墨色远山（贝塞尔山脊渐入雾中）与预览里的朱印 |
| 青瓷 | 釉色泛光与分叉的细开片纹 |
| 敦煌 | 土黄与石绿柔光、矿彩斑点 |
| 暮色 | 靛蓝到暖紫的纵向渐变与底部地平线暖光 |
| 极光 | 深蓝底上的绿、紫、青径向帷幕、星点与十字亮星 |
| 黑曜 | 近黑底、右下橙色余烬柔光与极细框线 |
| 孔版 | 右上粉色、左下蓝色的半色调网点，密度向中心渐隐 |
| 黑客军团 | 冷黑底、红色顶光、细扫描线 |
| The Machine | 黑底细网格、扫描线、黄色角括号与小黄方块 |
| Samaritan | 细网格与少量红十字准星，预览中还有交点小十字 |
| 圣诞 | 深松绿或奶油底上的暖光、飘雪与横跨顶部的彩灯花环（红、金、绿、紫交替） |

氛围只在内容区背后绘制并完全忽略输入；卡片、面板与对话框仍是可读的实色面，所以
在霓虹、极光、孔版这类纹理较强的皮肤里文字对比度不下降。关闭动画或没有动画帧时，
这些图案都是静态确定的（固定种子），不会闪烁；辉光也不会随指针移动。

## 5. 皮肤库页面

入口有两处：侧栏「系统 → 外观」，或「设置 → 外观」面板右上角的「浏览皮肤」。
页面本身也由当前皮肤绘制，换成暮色后连画廊的纸面也是靛蓝到暖橘的渐变，见上图。

- 四列卡片墙，按 Bowel 图库顺序排列；每张卡片是一个可聚焦、可键盘激活的按钮。
- 卡片预览不是静态图片：它由目标皮肤自己的 `paper/card/ink/route/glow` 与 `display`
  字体现场画出——顶部三颗小胶囊、居中的「Vessel」大字、底部用该皮肤五个路由色画的
  十四根小均衡条，背景则使用同一套 `paintSkinAtmosphere`。双外观皮肤在深色界面里
  预览自己的深色调色板，在浅色界面里预览浅色，固定深色皮肤始终预览深色。
- 选中卡片有强调色描边和淡墨底，名称加粗；固定外观的卡片在名字旁有「仅深色」小字。
- 卡片下方一行写当前皮肤的说明与标识、圆角系数。
- 再往下是「明暗外观」偏好面板：跟随系统 / 浅色 / 深色。选择固定深色皮肤时这里仍可
  保存偏好，但界面保持皮肤自己的深色；切回报刊、纸墨等双外观皮肤时恢复该偏好。

## 6. 切换、持久化与代码落点

- **状态**：[`internal/core/types.go`](../../internal/core/types.go) 的 `State` 新增
  `Skin string`（JSON `skin`），新工作区默认 `"paper"`；`NormalizeState` 把旧工作区缺失
  的字段或未知标识归一为 `paper`。无需提升 `StateVersion`，旧 `state.json` 可直接读取。
- **切换**：[`theme_active.go`](../../internal/app/theme_active.go) 的 `setSkin(id)` 写入状态、保存、
  同步原生窗口明暗并立即重画。`app.themeForFrame` 是 Shell 的 `Theme` 回调；
  `app.applyTheme` 给无头测试共用同一逻辑。固定深色皮肤会通过 `effectiveAppearance`
  把原生窗口的 `mygo.Theme.SetSource` 一并设为 `dark`，切回双外观皮肤则恢复用户偏好。
- **绘制**：[`widgets.go`](../../internal/app/widgets.go) 的 `paperButton`、`iconTile`、`statCard`、
  `notice`、`emptyState`、`usageStrip` 等都读 `c.Theme()`；有光晕的皮肤给大字加
  `TextShadow`、给主按钮加 `Shadow`。终端
  [`views_terminal.go`](../../internal/app/views_terminal.go) 的 `currentTerminalColors()` 取当前皮肤
  的深色调色板：纸墨仍是石墨配青柠，霓虹变成深紫配品红，荧光屏是绿色显像管，报刊取
  深棕纸与可读的暖红光标。终端在浅色工作区里也保持深色。
- **画廊**：[`views_skins.go`](../../internal/app/views_skins.go) 的 `viewAppearance` 与 `skinCard`。
  [`skin_art.go`](../../internal/app/skin_art.go) 同时供给预览与主界面背景。
- **侧栏**：[`sidebar.go`](../../internal/app/sidebar.go) 在「系统」下增加「外观」项；`views.go`
  分发 `pageAppearance`。

![主界面示意 · 暮色](<../screenshots/skins/dusk.png>)

## 7. 验证

```powershell
go test -run 'TestBuiltinSkinPacks|TestSkinThemesReadableOnTheirOwnPaper|TestSkinThemeLookTokens' -count=1 -v ./internal/app
go test -run 'TestSkinSelectionPersistsAndDrivesNativeAppearance|TestSkinGallerySelection|TestTerminalFollowsSkin' -count=1 -v ./internal/app
go test -run 'TestSkinDefaultsAndNormalization|TestSkinPersistsInWorkspace' -count=1 -v ./internal/core
$env:VESSEL_WRITE_PREVIEWS = '1'
go test -run 'TestSkinGallerySelection|TestSkinCatalogPreviews' -count=1 ./internal/app
go test -count=1 -timeout 10m ./...
```

`TestBuiltinSkinPacks` 确认十七套内置包全部加载、顺序与标识正确、十套双纸面七套固定
深色；`TestSkinCatalogPreviews` 在没有原生窗口的 MyGo Tester 里把每套皮肤实际画一遍
概览页（并写出图鉴）；`TestSkinGallerySelection` 在无头界面里真正点击「暮色」「极光」
「报刊」卡片，检查状态、原生明暗回调与设置页偏好。
