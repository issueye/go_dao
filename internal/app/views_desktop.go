package app

import (
	"context"
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"
	"vessel/internal/formatx"
)

// desktopState is one instance's desktop tab view state. The bitmap
// is kept across rebuilds and updated in place by the refresh ticker
// (see attachWindow), so showing frames does not rebuild the view
// tree; only empty<->frame transitions refresh.
type desktopState struct {
	bitmap    *mygoui.Bitmap
	img       *image.RGBA
	w, h      int
	hasFrame  bool
	focused   bool
	rect      ui.Rect // picture box as last painted, for pointer mapping
	wheelRest float32 // accumulated precise scroll remainder, in clicks
	// One-click desktop install progress (job "desktop-install:<id>").
	installStage string
	installLog   string
	installErr   string
	// Installed-desktop probe for the current boot: template
	// instances (and same-boot one-click installs) start Xorg
	// directly instead of offering an install.
	probeBoot time.Time
	probeDone bool
}

func (a *app) desktop(id string) *desktopState {
	if a.desktops == nil {
		a.desktops = map[string]*desktopState{}
	}
	ds, ok := a.desktops[id]
	if !ok {
		ds = &desktopState{}
		a.desktops[id] = ds
	}
	return ds
}

// desktopActive reports whether the desktop tab of a running,
// display-enabled instance is on screen (the refresh ticker's gate).
func (a *app) desktopActive() (string, bool) {
	if a.page != pageMachine || a.machineTab != machineTabDesktop {
		return "", false
	}
	m := a.machine(a.machineID)
	if m == nil || !m.DisplayEnabled() || !a.isRunning(m.ID) {
		return "", false
	}
	return m.ID, true
}

// refreshDesktopFrame pulls one frame into the kept bitmap. It runs
// on the UI thread (ticker via postUI, or the view build headless).
// Frame copies ~2-3 MB at 1024x768; at the ticker's 10 Hz that is
// the price of no vsync/damage tracking in the device layer.
func (a *app) refreshDesktopFrame(id string) {
	ds := a.desktop(id)
	f, ok := a.engine.DisplayFrame(id)
	if !ok {
		if ds.hasFrame {
			ds.hasFrame = false
			a.refresh()
		}
		return
	}
	img := frameToRGBA(f, ds.img)
	ds.img = img
	ds.w, ds.h = f.Width, f.Height
	if ds.bitmap == nil {
		ds.bitmap = mygoui.NewBitmap(img)
	} else {
		ds.bitmap.Update(img)
	}
	if !ds.hasFrame {
		ds.hasFrame = true
		a.refresh()
	}
}

// frameToRGBA converts an XRGB8888/ARGB8888 frame (B,G,R,X/A bytes)
// into an opaque RGBA image, reusing dst when the size matches.
func frameToRGBA(f core.DisplayFrame, dst *image.RGBA) *image.RGBA {
	if dst == nil || dst.Bounds().Dx() != f.Width || dst.Bounds().Dy() != f.Height {
		dst = image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
	}
	for y := 0; y < f.Height; y++ {
		src := y * f.Stride
		out := y * dst.Stride
		for x := 0; x < f.Width; x++ {
			i := src + x*4
			o := out + x*4
			if i+2 >= len(f.Pixels) || o+3 >= len(dst.Pix) {
				return dst
			}
			dst.Pix[o] = f.Pixels[i+2]
			dst.Pix[o+1] = f.Pixels[i+1]
			dst.Pix[o+2] = f.Pixels[i]
			dst.Pix[o+3] = 255
		}
	}
	return dst
}

// desktopPointerNorm maps a point in the picture box to normalised
// 0..1 guest coordinates, accounting for contain-fit letterboxing.
// Points in the letterbox clamp to the nearest edge.
func desktopPointerNorm(rect ui.Rect, frameW, frameH int, x, y float32) (float64, float64) {
	if rect.W <= 0 || rect.H <= 0 || frameW <= 0 || frameH <= 0 {
		return 0, 0
	}
	scale := math.Min(float64(rect.W)/float64(frameW), float64(rect.H)/float64(frameH))
	pw, ph := float64(frameW)*scale, float64(frameH)*scale
	ox, oy := (float64(rect.W)-pw)/2, (float64(rect.H)-ph)/2
	nx := (float64(x) - ox) / pw
	ny := (float64(y) - oy) / ph
	return math.Max(0, math.Min(1, nx)), math.Max(0, math.Min(1, ny))
}

func (a *app) machineDesktopTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	outer := ui.Column(c).Grow(1).MinHeight(0).FillWidth().Padding(t.Space(1), 0, t.Space(4), 0).Gap(t.Space(2))
	outer.Children(func() {
		if !m.DisplayEnabled() {
			box := panel(c)
			box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
			box.Children(func() {
				a.iconTile(c, lucide.Images(), "neutral", 58)
				components.Text(c, "未启用桌面").FontSize(paperPx(t, paperTextSection)).FontWeight(600)
				components.Text(c, "启用后实例会获得 framebuffer（/dev/fb0）和键盘/鼠标设备，guest 里运行 Xorg 等图形程序即可在这里显示和操作。启用在下次启动实例时生效。").
					FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(110)).Wrap()
				enable := a.primaryButton(c, "启用桌面", lucide.Images())
				if enable.Clicked() {
					a.setMachineDisplay(m.ID, true)
				}
			})
			return
		}
		if !st.Running {
			box := panel(c)
			box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
			box.Children(func() {
				a.iconTile(c, lucide.PowerOff(), "neutral", 58)
				components.Text(c, "实例未运行").FontSize(paperPx(t, paperTextSection)).FontWeight(600)
				w, h := m.DisplaySize()
				components.Text(c, fmt.Sprintf("桌面已启用（%d×%d）。启动实例并在 guest 里运行图形程序后，画面会出现在这里。", w, h)).
					FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(110)).Wrap()
				start := a.primaryButton(c, "启动实例", lucide.Play())
				start.Disabled(a.machineBusy(m.ID))
				if start.Clicked() {
					a.startMachine(m.ID)
				}
				disable := paperButton(c, "停用桌面", nil, components.ButtonGhost)
				if disable.Clicked() {
					a.setMachineDisplay(m.ID, false)
				}
			})
			return
		}

		// Headless tests have no ticker; pull one frame in the build.
		// On a real window the 10 Hz ticker does this and this call is
		// a cheap no-op once a frame exists.
		ds := a.desktop(m.ID)
		if !ds.hasFrame {
			a.refreshDesktopFrame(m.ID)
		}
		if !ds.hasFrame {
			a.maybeStartInstalledDesktop(m, st, ds)
			box := panel(c)
			box.Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3))
			box.Children(func() {
				components.Spinner(c, components.SpinnerRing).Size(20, 20).Label("等待 guest 画面")
				components.Text(c, "等待 guest 画面…").FontSize(paperPx(t, paperTextSection)).FontWeight(600)
				components.Text(c, "实例已运行，但还没有程序打开 /dev/fb0。guest 里需要运行 Xorg 等图形程序才有画面。").
					FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(110)).Wrap()
				a.desktopInstallSection(c, m, ds)
			})
			return
		}

		components.Text(c, fmt.Sprintf("%d×%d · 点击画面后键鼠转发到 guest · 无 GPU 加速，软件渲染", ds.w, ds.h)).
			FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
		box := ui.Box(c).FillWidth().Grow(1).MinHeight(0).Clip().
			Radius(t.Radius*1.6).Border(1, t.Border).Background(ui.Hex("#000000"))
		box.Draw(func(p *ui.Painter, r ui.Rect) { ds.rect = r })
		box.Children(func() {
			img := mygoui.Image(ds.bitmap)
			view := ui.Wrap(c, img.Element)
			view.Fill().AutoFocus()
			a.wireDesktopInput(view.Real(), m.ID, ds)
		})
	})
}

// wireDesktopInput forwards pointer/key/wheel events of the picture
// element to the guest. Handlers re-register on every rebuild; the
// retained element keeps the latest (OnPointer chains, so guard by
// only wiring once per element identity is unnecessary in practice:
// rebuilds create fresh elements in this compat layer).
func (a *app) wireDesktopInput(el mygoui.Element, id string, ds *desktopState) {
	move := func(x, y float32) {
		nx, ny := desktopPointerNorm(ds.rect, ds.w, ds.h, x, y)
		a.engine.DisplayMovePointer(id, nx, ny)
	}
	el.OnPointerMove(func(x, y float32) { move(x, y) })
	el.OnPointer(func(ev mygoui.PointerEvent) {
		move(ev.X, ev.Y)
		var btn uint16
		switch ev.Button {
		case 0:
			btn = core.DisplayButtonLeft
		case 1:
			btn = core.DisplayButtonRight
		case 2:
			btn = core.DisplayButtonMiddle
		default:
			return
		}
		switch ev.Kind {
		case mygoui.PointerPress:
			a.engine.DisplaySendTabletButton(id, btn, true)
		case mygoui.PointerRelease, mygoui.PointerCancel:
			a.engine.DisplaySendTabletButton(id, btn, false)
		}
	})
	el.OnScroll(func(ev mygoui.ScrollEvent) bool {
		// DY positive scrolls down; guest wheel positive is up.
		clicks := -ev.DY / 40
		if ev.Precise {
			ds.wheelRest += clicks
			whole := int(ds.wheelRest)
			if whole == 0 {
				return true
			}
			ds.wheelRest -= float32(whole)
			a.engine.DisplayWheel(id, whole)
			return true
		}
		n := int(math.Round(float64(clicks)))
		if n == 0 && ev.DY != 0 {
			if ev.DY > 0 {
				n = -1
			} else {
				n = 1
			}
		}
		if n != 0 {
			a.engine.DisplayWheel(id, n)
		}
		return true
	})
	el.OnKey(func(ev mygoui.KeyEvent) bool {
		code, ok := linuxKeyCode(ev.Code)
		if !ok {
			return false
		}
		a.engine.DisplaySendKey(id, code, true)
		return true
	})
	el.OnKeyUp(func(ev mygoui.KeyEvent) bool {
		code, ok := linuxKeyCode(ev.Code)
		if !ok {
			return false
		}
		a.engine.DisplaySendKey(id, code, false)
		return true
	})
	el.OnFocus(func(in bool) {
		ds.focused = in
		if !in {
			a.engine.DisplayReleaseAllInput(id)
		}
	})
}

// setMachineDisplay toggles the display offer in the spec. It takes
// effect at the next instance start.
func (a *app) setMachineDisplay(id string, enabled bool) {
	m := a.machine(id)
	if m == nil {
		return
	}
	if enabled {
		m.Display = &core.DisplaySpec{Enabled: true, Width: 1024, Height: 768}
	} else {
		m.Display = nil
		delete(a.desktops, id)
	}
	a.saveState()
	if a.isRunning(id) {
		a.toast(components.ToastInfo, "桌面设置已保存", "重启实例后生效。")
	}
	a.refresh()
}

func displaySummary(m *core.MachineSpec) string {
	if !m.DisplayEnabled() {
		return "未启用"
	}
	w, h := m.DisplaySize()
	return fmt.Sprintf("已启用 · %d×%d", w, h)
}

// desktopInstallSection is the way out of the waiting state: Alpine
// instances get a one-click install+start of the desktop stack;
// other images (including the go-linux base system) are told to use
// an Alpine instance, with a prefilled create dialog as the shortcut.
func (a *app) desktopInstallSection(c *ui.Context, m *core.MachineSpec, ds *desktopState) {
	t := c.Theme()
	a.desktopTemplateSection(c)
	if a.busy("desktop-start:" + m.ID) {
		components.Text(c, "正在检测并启动已安装的桌面…").
			FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).Wrap()
		return
	}
	if !core.IsAlpineImage(m.ImageRef) {
		if rec, stale := a.desktopTemplateRecord(); rec != nil && !stale {
			// Template path above is the way out; the generic
			// Alpine hint would only duplicate it.
			return
		}
		components.Text(c, "当前镜像（"+m.ImageText()+"）没有可一键安装的桌面栈。用 alpine:3.22 新建实例并启用桌面后，可在这里一键安装并启动桌面。").
			FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(110)).Wrap()
		btn := a.primaryButton(c, "新建桌面实例（alpine:3.22）", lucide.Plus())
		if btn.Clicked() {
			a.openCreateDesktopDialog()
		}
		return
	}
	installing := a.busy("desktop-install:" + m.ID)
	btn := a.primaryButton(c, "安装并启动桌面", lucide.Download())
	btn.Disabled(installing)
	if btn.Clicked() && !installing {
		a.installDesktop(m.ID)
	}
	hint := "在 guest 里用 apk 安装 xorg-server、jwm、xterm、Firefox ESR 等（下载约 231MB，模拟 CPU 下需要几分钟），然后启动桌面（浏览器在开始菜单里）。需要实例能访问 Alpine 仓库，浏览器上网还需要放行任意站点 80/443。"
	if allowed, denied := core.EgressVerdict(a.effectiveEgress(m), core.AlpineRepoHost, 443); denied {
		hint += "当前出站规则拒绝访问 " + core.AlpineRepoHost + "，请先在「网络」页移除或修改该拒绝规则。"
	} else if !allowed {
		hint += "当前未放行 " + core.AlpineRepoHost + "，点击后会自动添加出站放行规则并重启实例使之生效。"
	}
	if webAllowed, webDenied := core.EgressWebVerdict(a.effectiveEgress(m)); webDenied {
		hint += "当前出站规则拒绝任意站点网页访问（80/443），浏览器将无法上网，请先在「网络」页移除或修改该拒绝规则。"
	} else if !webAllowed {
		hint += "点击后还会自动添加允许任意站点 80/443 的出站规则（浏览器上网用），与仓库放行同一次重启生效。"
	}
	if core.NeedsDesktopMemoryUpgrade(m.MemoryMB) {
		hint += fmt.Sprintf("当前实例内存 %dMB 低于桌面安装所需的 %dMB，点击后会自动提升内存并重启实例。", m.MemoryMB, core.DesktopMinMemoryMB)
	}
	components.Text(c, hint).
		FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(110)).Wrap()
	if installing || ds.installStage != "" {
		stage := ds.installStage
		if installing {
			stage = "正在" + stage + "…"
		}
		components.Text(c, stage).FontSize(paperPx(t, paperTextBody)).FontWeight(600).TextAlign(ui.Center).Wrap()
	}
	if ds.installErr != "" {
		components.Text(c, ds.installErr).FontSize(paperPx(t, paperTextLabel)).TextColor(t.Danger).TextAlign(ui.Center).MaxWidth(t.Space(130)).Wrap()
	}
	if ds.installLog != "" {
		components.Text(c, ds.installLog).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).MaxWidth(t.Space(130)).Wrap()
	}
}

// installDesktop runs the guest install off the UI thread; the job
// key guards against duplicate runs for the same instance. The
// guest network is deny-by-default and small instances OOM-kill
// apk, so unmet preconditions (repo egress allow, minimum memory)
// are applied together with one restart; a matching deny rule
// cannot be overridden and is reported instead.
func (a *app) installDesktop(id string) {
	m := a.machine(id)
	if m == nil {
		return
	}
	ds := a.desktop(id)
	allowed, denied := core.EgressVerdict(a.effectiveEgress(m), core.AlpineRepoHost, 443)
	webAllowed, webDenied := core.EgressWebVerdict(a.effectiveEgress(m))
	if denied || webDenied {
		what := core.AlpineRepoHost
		if webDenied && !denied {
			what = "任意站点网页访问（80/443）"
		}
		ds.installStage = ""
		ds.installErr = "出站规则拒绝访问 " + what + "（拒绝优先，自动放行无效）。请先在「网络」页移除或修改该拒绝规则，再重试。"
		a.toast(components.ToastError, "桌面安装失败", ds.installErr)
		a.refresh()
		return
	}
	// Preconditions applied in one restart: egress allow for the
	// Alpine repo and at least DesktopMinMemoryMB of RAM (below
	// that apk is OOM-killed, exit 137, because the guest overlay
	// tmpfs is 80% of RAM).
	needRule := !allowed
	needWebRule := !webAllowed
	needMemory := core.NeedsDesktopMemoryUpgrade(m.MemoryMB)
	restart := needRule || needWebRule || needMemory
	restartStage := "重启实例"
	var spec core.MachineSpec
	if restart {
		if a.machineBusy(id) {
			ds.installErr = "实例正忙（启动/停止/重启中），请稍后再试。"
			a.refresh()
			return
		}
		var parts []string
		if needMemory {
			parts = append(parts, fmt.Sprintf("提升内存至 %dMB", core.DesktopMinMemoryMB))
			m.MemoryMB = core.DesktopMinMemoryMB
		}
		if needRule {
			parts = append(parts, "放行 Alpine 仓库")
			rule := core.EgressRule{ID: core.NewID("rule"), Effect: "allow", Host: core.AlpineRepoHost, Ports: []int{443}}
			m.Egress = append(m.Egress, rule)
			a.record("network", "info", "为 "+m.Name+" 添加出站规则",
				"允许 "+rule.Host+" · "+core.FormatPorts(rule.Ports)+"（桌面安装自动添加）")
		}
		if needWebRule {
			parts = append(parts, "放行网页出站 80/443")
			rule := core.EgressRule{ID: core.NewID("rule"), Effect: "allow", Host: "*", Ports: append([]int(nil), core.WebEgressPorts...)}
			m.Egress = append(m.Egress, rule)
			a.record("network", "info", "为 "+m.Name+" 添加出站规则",
				"允许任意站点 · "+core.FormatPorts(rule.Ports)+"（桌面浏览器上网，桌面安装自动添加）")
		}
		restartStage = strings.Join(parts, "、") + "并重启实例"
		a.dirty[id] = true
		if needMemory {
			a.record("machine", "info", "为 "+m.Name+" 提升内存",
				fmt.Sprintf("桌面安装需要至少 %dMB，已自动提升（重启生效）", core.DesktopMinMemoryMB))
		}
		a.dropTerminalSession(id)
		spec = cloneMachineSpec(*m)
	}
	ds.installErr = ""
	ds.installLog = ""
	ds.installStage = "准备"
	post := a.postUI
	if post == nil {
		post = func(fn func()) { fn() }
	}
	progress := func(stage, output string) {
		post(func() {
			ds.installStage = stage
			if output != "" {
				ds.installLog = lastLines(output, 6)
			}
			a.refresh()
		})
	}
	a.job("desktop-install:"+id, func() (any, error) {
		if restart {
			progress(restartStage, "")
			if err := a.engine.Stop(id); err != nil {
				return nil, err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			_, err := a.engine.Start(ctx, spec)
			cancel()
			if err != nil {
				return nil, err
			}
			deadline := time.Now().Add(time.Minute)
			for !a.engine.Running(id) {
				if time.Now().After(deadline) {
					return nil, fmt.Errorf("实例重启后未进入运行状态")
				}
				time.Sleep(200 * time.Millisecond)
			}
		}
		err := a.engine.InstallDesktop(context.Background(), id, progress)
		return nil, err
	}, func(_ any, err error) {
		if err != nil {
			ds.installErr = err.Error()
			ds.installStage = ""
			a.toast(components.ToastError, "桌面安装失败", err.Error())
			return
		}
		if restart {
			delete(a.dirty, id)
			delete(a.probes, id)
			delete(a.probeErrs, id)
			a.ensureProbe(id)
		}
		ds.installStage = "桌面已启动，等待画面"
		a.toast(components.ToastSuccess, "桌面已启动", "Xorg + jwm 已在 guest 里运行，画面随后出现。")
	})
}

// desktopTemplateRecipe finds the managed desktop-template build
// recipe, if it has been created.
func (a *app) desktopTemplateRecipe() *core.BuildRecipe {
	for i := range a.state.BuildRecipes {
		if a.state.BuildRecipes[i].Name == core.DesktopTemplateRecipeName {
			return &a.state.BuildRecipes[i]
		}
	}
	return nil
}

// desktopTemplateRecord returns the latest successful template
// build and whether it is stale (package list or configs changed
// since it was built, by template hash).
func (a *app) desktopTemplateRecord() (rec *core.BuildRecord, stale bool) {
	recipe := a.desktopTemplateRecipe()
	if recipe == nil {
		return nil, false
	}
	for i := len(a.state.BuildRecords) - 1; i >= 0; i-- {
		b := &a.state.BuildRecords[i]
		if b.RecipeID == recipe.ID && b.Status == "success" && b.ImageFile != "" {
			stale = core.DesktopTemplateMarker(b.Config) != core.DesktopTemplateHash() ||
				recipe.Vesselfile != core.DesktopImageVesselfile()
			return b, stale
		}
	}
	return nil, false
}

// desktopTemplateSection is the template-image way out of the
// waiting state: build once (one ~231MB download), then every new
// desktop instance boots with the stack preinstalled.
func (a *app) desktopTemplateSection(c *ui.Context) {
	t := c.Theme()
	recipe := a.desktopTemplateRecipe()
	rec, stale := a.desktopTemplateRecord()
	building := recipe != nil && a.busy("vbuild:"+recipe.ID)
	switch {
	case building:
		msg := "正在构建桌面镜像模板…"
		if p := a.buildProgress[recipe.ID]; p != nil && p.Message != "" {
			msg = "正在构建桌面镜像模板：" + p.Message
		}
		components.Text(c, msg).FontSize(paperPx(t, paperTextBody)).FontWeight(600).
			TextAlign(ui.Center).MaxWidth(t.Space(120)).Wrap()
		components.Text(c, "构建在临时 guest 里下载并预装桌面栈（约 231MB），只需这一次；完成后新建桌面实例零下载。").
			FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(110)).Wrap()
	case rec != nil && !stale:
		components.Text(c, fmt.Sprintf("桌面镜像模板已就绪（%s 构建，%s）。用它新建的桌面实例预装 jwm + Firefox，启动后直接出画面，不再下载。",
			rec.FinishedAt.Format("2006-01-02 15:04"), formatx.Bytes(rec.ImageSize))).
			FontSize(paperPx(t, paperTextBody)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(120)).Wrap()
		btn := a.primaryButton(c, "新建桌面实例（模板镜像）", lucide.Plus())
		if btn.Clicked() {
			a.openCreateDesktopDialog()
		}
	case rec != nil && stale:
		components.Text(c, "桌面镜像模板已过期：桌面包单或配置已变化，旧镜像与当前版本不一致。重建后新建实例才会用上新版本（重建需重新下载约 231MB）。").
			FontSize(paperPx(t, paperTextBody)).TextColor(t.Danger).TextAlign(ui.Center).MaxWidth(t.Space(120)).Wrap()
		btn := a.primaryButton(c, "重建桌面镜像模板", lucide.Hammer())
		if btn.Clicked() {
			a.buildDesktopTemplate()
		}
		old := paperButton(c, "仍用旧模板新建实例", nil, components.ButtonGhost)
		if old.Clicked() {
			a.openCreateDesktopDialogFromTemplate(rec.ID)
		}
	default:
		btn := a.primaryButton(c, "构建桌面镜像模板（装一次反复用）", lucide.Hammer())
		if btn.Clicked() {
			a.buildDesktopTemplate()
		}
		hint := "把 jwm + Firefox 桌面栈预装进镜像：构建时下载一次约 231MB，之后新建桌面实例直接用模板镜像，重启也不再重下。构建需要外网访问 Alpine 仓库。"
		if recipe != nil {
			if last := a.latestBuildRecord(recipe.ID); last != nil && last.Status == "failed" {
				hint = "上次模板构建失败：" + last.Error + "。" + hint
			}
		}
		components.Text(c, hint).
			FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(t.Space(110)).Wrap()
	}
}

// buildDesktopTemplate creates or refreshes the managed template
// recipe from the current package list and starts its build.
func (a *app) buildDesktopTemplate() {
	id := a.ensureDesktopTemplateRecipe()
	a.startBuild(id)
	a.refresh()
}

func (a *app) ensureDesktopTemplateRecipe() string {
	recipe := a.desktopTemplateRecipe()
	now := time.Now()
	if recipe == nil {
		a.state.BuildRecipes = append(a.state.BuildRecipes, core.BuildRecipe{
			ID: core.NewID("build"), CreatedAt: now,
		})
		recipe = &a.state.BuildRecipes[len(a.state.BuildRecipes)-1]
	}
	recipe.Name = core.DesktopTemplateRecipeName
	recipe.Vesselfile = core.DesktopImageVesselfile()
	recipe.ContextDir = ""
	recipe.Args = nil
	recipe.AllowNetwork = true
	recipe.NoCache = false
	recipe.MemoryMB = core.DesktopMinMemoryMB
	recipe.UpdatedAt = now
	id := recipe.ID
	a.saveState()
	return id
}

// maybeStartInstalledDesktop probes a waiting instance once per
// boot: template images (and same-boot installs) already carry
// the stack, so start Xorg directly instead of offering an
// install. A not-installed result just leaves the install
// section in place.
func (a *app) maybeStartInstalledDesktop(m *core.MachineSpec, st core.RuntimeStatus, ds *desktopState) {
	if ds.probeDone && ds.probeBoot.Equal(st.BootedAt) {
		return
	}
	if a.busy("desktop-start:"+m.ID) || a.busy("desktop-install:"+m.ID) {
		return
	}
	ds.probeBoot = st.BootedAt
	ds.probeDone = false
	id := m.ID
	post := a.postUI
	if post == nil {
		post = func(fn func()) { fn() }
	}
	a.job("desktop-start:"+id, func() (any, error) {
		installed, err := a.engine.DesktopInstalled(context.Background(), id)
		if err != nil || !installed {
			return installed, err
		}
		err = a.engine.StartDesktop(context.Background(), id, func(stage, output string) {
			post(func() {
				ds.installStage = stage
				if output != "" {
					ds.installLog = lastLines(output, 6)
				}
				a.refresh()
			})
		})
		return installed, err
	}, func(v any, err error) {
		ds.probeDone = true
		installed, _ := v.(bool)
		switch {
		case err != nil && installed:
			ds.installStage = ""
			ds.installErr = err.Error()
			a.toast(components.ToastError, "桌面启动失败", err.Error())
		case err == nil && installed:
			ds.installStage = "桌面已启动，等待画面"
		default:
			// Not installed (or probe failed): the install
			// section below is the way out.
			ds.installStage = ""
		}
		a.refresh()
	})
}

// openCreateDesktopDialog opens the create dialog prefilled for a
// desktop instance: Alpine image, display on, enough memory.
func (a *app) openCreateDesktopDialog() {
	if rec, stale := a.desktopTemplateRecord(); rec != nil && !stale {
		a.openCreateDesktopDialogFromTemplate(rec.ID)
		return
	}
	a.openCreateDialog()
	a.createForm.ImageRef = "alpine:3.22"
	a.createForm.Display = true
	a.createForm.DesktopEgress = true
	if a.createForm.MemoryMB < core.DesktopMinMemoryMB {
		a.createForm.MemoryMB = core.DesktopMinMemoryMB
	}
	a.refresh()
}

// openCreateDesktopDialogFromTemplate prefills a desktop instance
// from a built template image: display on, enough memory, and
// the desktop egress allows (repo + web) from the first boot.
func (a *app) openCreateDesktopDialogFromTemplate(recordID string) {
	a.openCreateDialog()
	a.createForm.BuildID = recordID
	a.createForm.ImageRef = ""
	a.createForm.Display = true
	a.createForm.DesktopEgress = true
	if a.createForm.MemoryMB < core.DesktopMinMemoryMB {
		a.createForm.MemoryMB = core.DesktopMinMemoryMB
	}
	a.refresh()
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
