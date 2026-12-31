package app

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"
	ui "vessel/internal/uikit"

	"vessel/internal/core"
)

func TestLinuxKeyCodeMapping(t *testing.T) {
	cases := map[mygoui.KeyCode]uint16{
		mygoui.CodeKeyA:         30,
		mygoui.CodeKeyZ:         44,
		mygoui.CodeDigit1:       2,
		mygoui.CodeDigit0:       11,
		mygoui.CodeEnter:        28,
		mygoui.CodeEscape:       1,
		mygoui.CodeSpace:        57,
		mygoui.CodeArrowUp:      103,
		mygoui.CodeArrowLeft:    105,
		mygoui.CodeF1:           59,
		mygoui.CodeF12:          88,
		mygoui.CodeShiftLeft:    42,
		mygoui.CodeShiftRight:   54,
		mygoui.CodeControlLeft:  29,
		mygoui.CodeControlRight: 97,
		mygoui.CodeAltLeft:      56,
		mygoui.CodeSuperLeft:    125,
		mygoui.CodeDelete:       111,
		mygoui.CodeNumpadEnter:  96,
	}
	for code, want := range cases {
		got, ok := linuxKeyCode(code)
		if !ok || got != want {
			t.Errorf("linuxKeyCode(%v) = %d,%v want %d,true", code, got, ok, want)
		}
	}
	if _, ok := linuxKeyCode(mygoui.CodeAudioVolumeUp); ok {
		t.Error("media key should be unmapped")
	}
	if _, ok := linuxKeyCode(mygoui.CodeUnknown); ok {
		t.Error("unknown key should be unmapped")
	}
	// No two physical keys collapse onto one evdev code.
	seen := map[uint16]mygoui.KeyCode{}
	for code, ev := range linuxKeyCodes {
		if prev, dup := seen[ev]; dup {
			t.Errorf("evdev %d mapped from both %v and %v", ev, prev, code)
		}
		seen[ev] = code
	}
}

func TestFrameToRGBA(t *testing.T) {
	// 2x1, stride padded to 12: red, green (B,G,R,X).
	f := core.DisplayFrame{Width: 2, Height: 1, Stride: 12, Format: core.DisplayFormatXRGB8888,
		Pixels: []byte{0, 0, 255, 0, 0, 255, 0, 0, 9, 9, 9, 9}}
	img := frameToRGBA(f, nil)
	if got := img.Pix[:8]; string(got) != string([]byte{255, 0, 0, 255, 0, 255, 0, 255}) {
		t.Fatalf("pixels = %v", got)
	}
	// Reuse with same size, replace on size change.
	if again := frameToRGBA(f, img); again != img {
		t.Fatal("same-size frame should reuse buffer")
	}
	bigger := core.DisplayFrame{Width: 4, Height: 4, Stride: 16, Pixels: make([]byte, 64)}
	if again := frameToRGBA(bigger, img); again == img || again.Bounds().Dx() != 4 {
		t.Fatal("size change should realloc")
	}
}

func TestDesktopPointerNorm(t *testing.T) {
	// Box 800x600, frame 800x600: no letterbox.
	nx, ny := desktopPointerNorm(ui.Rect{W: 800, H: 600}, 800, 600, 400, 300)
	if nx != 0.5 || ny != 0.5 {
		t.Fatalf("center = %v,%v", nx, ny)
	}
	// Box wider than frame: letterbox left/right clamps.
	nx, _ = desktopPointerNorm(ui.Rect{W: 1000, H: 600}, 800, 600, 0, 300)
	if nx != 0 {
		t.Fatalf("letterbox left = %v, want 0", nx)
	}
	nx, _ = desktopPointerNorm(ui.Rect{W: 1000, H: 600}, 800, 600, 500, 300)
	if nx != 0.5 {
		t.Fatalf("letterboxed center = %v, want 0.5", nx)
	}
}

func TestDesktopTabEmptyStates(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{ID: "m1", Name: "desk", MemoryMB: 512}}
	a := newTestApp(t, st)
	a.page = pageMachine
	a.machineID = "m1"
	a.machineTab = machineTabDesktop
	tt := ui.NewTester(testView(a), 1140, 820)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("桌面") {
		t.Fatalf("desktop tab label missing: %v", tt.Texts())
	}
	if !tt.HasText("未启用桌面") || !tt.HasText("启用桌面") {
		t.Fatalf("disabled empty state missing: %v", tt.Texts())
	}

	// Enabled but stopped.
	a.state.Machines[0].Display = &core.DisplaySpec{Enabled: true, Width: 1024, Height: 768}
	tt.Frame()
	if !tt.HasText("实例未运行") {
		t.Fatalf("stopped empty state missing: %v", tt.Texts())
	}
}

// Waiting-state way out: base system offers a prefilled desktop
// instance; Alpine offers one-click install (here not running, so
// it must fail with a clear error rather than hang).
func TestDesktopInstallSection(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{ID: "m1", Name: "base", MemoryMB: 512}}
	a := newTestApp(t, st)
	m := &a.state.Machines[0]
	ds := a.desktop("m1")
	view := func(c *ui.Context) {
		a.applyTheme(c)
		ui.Column(c).Children(func() { a.desktopInstallSection(c, m, ds) })
	}
	tt := ui.NewTester(view, 900, 600)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("新建桌面实例（alpine:3.22）") {
		t.Fatalf("base image should offer new desktop instance: %v", tt.Texts())
	}
	if err := tt.Click("新建桌面实例（alpine:3.22）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.createOpen || a.createForm.ImageRef != "alpine:3.22" || !a.createForm.Display || a.createForm.MemoryMB < 1024 {
		t.Fatalf("create form not prefilled: open=%v form=%+v", a.createOpen, a.createForm)
	}
	a.createOpen = false

	m.ImageRef = "alpine:3.22"
	// Preconditions met (memory + repo egress) so the click goes
	// straight to the install, which fails on the stopped instance.
	m.MemoryMB = core.DesktopMinMemoryMB
	m.Egress = []core.EgressRule{{ID: "r1", Effect: "allow", Host: core.AlpineRepoHost, Ports: []int{443}}}
	tt.Frame()
	if !tt.HasText("安装并启动桌面") {
		t.Fatalf("alpine should offer one-click install: %v", tt.Texts())
	}
	if err := tt.Click("安装并启动桌面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ds.installErr == "" {
		t.Fatal("install on stopped instance should report an error")
	}
}

// A deny rule for the Alpine repo cannot be overridden by the
// auto-allow: installDesktop must report it and add nothing.
func TestInstallDesktopDenyRule(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m1", Name: "linux-01", ImageRef: "alpine:3.22", NetworkID: core.DefaultNetworkID,
		Egress: []core.EgressRule{{ID: "r1", Effect: "deny", Host: "*.alpinelinux.org"}},
	}}
	a := newTestApp(t, st)
	a.installDesktop("m1")
	ds := a.desktop("m1")
	if ds.installErr == "" {
		t.Fatal("deny rule must produce an install error")
	}
	if len(a.machine("m1").Egress) != 1 {
		t.Fatalf("no rule may be added under deny, got %v", a.machine("m1").Egress)
	}
	if a.busy("desktop-install:m1") {
		t.Fatal("no install job may start under deny")
	}
}

// Template states in the waiting section: none offers a build,
// fresh offers create-from-template with prefilled form, stale
// prompts a rebuild instead of silently using the old image.
func TestDesktopTemplateSection(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{ID: "m1", Name: "base", MemoryMB: 512}}
	a := newTestApp(t, st)
	m := &a.state.Machines[0]
	ds := a.desktop("m1")
	view := func(c *ui.Context) {
		a.applyTheme(c)
		ui.Column(c).Children(func() { a.desktopInstallSection(c, m, ds) })
	}
	tt := ui.NewTester(view, 900, 700)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("构建桌面镜像模板（装一次反复用）") {
		t.Fatalf("no template should offer a build: %v", tt.Texts())
	}

	// ensureDesktopTemplateRecipe registers the managed recipe
	// with the generated Vesselfile and build settings.
	id := a.ensureDesktopTemplateRecipe()
	recipe := a.desktopTemplateRecipe()
	if recipe == nil || recipe.ID != id || recipe.Vesselfile != core.DesktopImageVesselfile() ||
		!recipe.AllowNetwork || recipe.MemoryMB != core.DesktopMinMemoryMB {
		t.Fatalf("template recipe wrong: %+v", recipe)
	}
	if rec, _ := a.desktopTemplateRecord(); rec != nil {
		t.Fatal("no successful build yet, record must be nil")
	}

	// Fresh successful build: create-from-template prefill.
	a.state.BuildRecords = append(a.state.BuildRecords, core.BuildRecord{
		ID: "rec1", RecipeID: id, Status: "success", ImageFile: "/tmp/x.img",
		Config: core.VesselfileImageConfig{Env: []string{
			core.DesktopTemplateEnvKey + "=" + core.DesktopTemplateHash()}},
	})
	if rec, stale := a.desktopTemplateRecord(); rec == nil || stale {
		t.Fatalf("fresh record misread: rec=%v stale=%v", rec, stale)
	}
	tt.Frame()
	if !tt.HasText("新建桌面实例（模板镜像）") {
		t.Fatalf("fresh template should offer create: %v", tt.Texts())
	}
	if err := tt.Click("新建桌面实例（模板镜像）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.createOpen || a.createForm.BuildID != "rec1" || !a.createForm.Display ||
		!a.createForm.DesktopEgress || a.createForm.MemoryMB < core.DesktopMinMemoryMB {
		t.Fatalf("template create form not prefilled: open=%v form=%+v", a.createOpen, a.createForm)
	}
	a.createOpen = false

	// Stale build (old hash): prompt rebuild, do not silently
	// offer the old image as the primary path.
	a.state.BuildRecords[0].Config.Env = []string{core.DesktopTemplateEnvKey + "=0000000000000000"}
	if _, stale := a.desktopTemplateRecord(); !stale {
		t.Fatal("old-hash record must read stale")
	}
	tt.Frame()
	if !tt.HasText("重建桌面镜像模板") || tt.HasText("新建桌面实例（模板镜像）") {
		t.Fatalf("stale template must prompt rebuild: %v", tt.Texts())
	}
}
