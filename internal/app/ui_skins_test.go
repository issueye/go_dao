package app

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

// TestBuiltinSkinPacks loads all seventeen of Bowel's built-in packs from the
// embedded MIT data and checks their essential shape.
func TestBuiltinSkinPacks(t *testing.T) {
	all := skins()
	if len(all) != 17 {
		t.Fatalf("loaded %d skins, want Bowel's 17 built-ins", len(all))
	}
	wantOrder := []string{"paper", "broadsheet", "phosphor", "neon", "blueprint", "sakura", "shanshui", "celadon",
		"dunhuang", "dusk", "aurora", "obsidian", "riso", "mrrobot", "machine", "samaritan", "christmas"}
	doubles, fixedDark := 0, 0
	for i, def := range all {
		if def.ID != wantOrder[i] {
			t.Errorf("skin %d = %q, want %q", i, def.ID, wantOrder[i])
		}
		if def.Name == "" || def.Note == "" {
			t.Errorf("skin %s lacks name or note", def.ID)
		}
		if !skinValid(def.ID) || skinByID(def.ID) != def {
			t.Errorf("skin %s is not reachable by id", def.ID)
		}
		if skinByID("no-such-skin") != all[0] {
			t.Error("unknown skin does not fall back to paper")
		}
		if def.Light != nil && def.Dark != nil {
			doubles++
			if def.fixed() != "" {
				t.Errorf("skin %s has both palettes but claims fixed %q", def.ID, def.fixed())
			}
		} else if def.Dark != nil && def.Light == nil {
			fixedDark++
			if def.fixed() != "dark" || def.pal(false) != def.Dark {
				t.Errorf("skin %s should be fixed dark", def.ID)
			}
		} else {
			t.Errorf("skin %s has no usable palette", def.ID)
		}
	}
	if doubles != 10 || fixedDark != 7 {
		t.Errorf("palette mix = %d double, %d dark-only; want 10 and 7", doubles, fixedDark)
	}
	if len(core.DefaultSkin) == 0 || !core.KnownSkin(core.DefaultSkin) || !core.KnownSkin("christmas") || core.KnownSkin("nope") {
		t.Error("persisted skin ids disagree with UI registry")
	}
}

// TestSkinThemesReadableOnTheirOwnPaper applies Bowel's skin-checker contrast
// floor to every palette, and verifies the accent fill carries readable ink
// in every appearance.
func TestSkinThemesReadableOnTheirOwnPaper(t *testing.T) {
	for _, def := range skins() {
		for _, dark := range []bool{false, true} {
			p := def.pal(dark)
			if p == nil || p.dark != (def.Light == nil || dark) {
				continue
			}
			label := def.ID
			if dark {
				label += "/dark"
			} else {
				label += "/light"
			}
			if got := skinContrast(p.ink, p.paper); got < 7 {
				t.Errorf("%s ink on paper = %.2f, want >= 7", label, got)
			}
			if got := skinContrast(p.ink2, p.paper); got < 4.5 {
				t.Errorf("%s ink2 on paper = %.2f, want >= 4.5", label, got)
			}
			if got := skinContrast(p.mute, p.paper); got < 3 {
				t.Errorf("%s mute on paper = %.2f, want >= 3", label, got)
			}
			th := skinTheme(def, dark, ui.Preferences{})
			if th.Accent.A == 0 {
				t.Errorf("%s has no accent colour", label)
				continue
			}
			// skinInkOn searches in 5% lightness steps and keeps a 4.45 floor
			// for quantisation, as Bowel's own accent calculation does.
			if got := skinContrast(th.Accent, th.AccentText); got < 4.45 {
				t.Errorf("%s accent ink = %.2f, want >= 4.45 (accent %+v on %+v)", label, got, th.Accent, th.AccentText)
			}
			if got := skinContrast(p.ink, p.card); got < 7 {
				t.Errorf("%s ink on card = %.2f, want >= 7", label, got)
			}
		}
	}
}

func TestSkinThemeLookTokens(t *testing.T) {
	// Paper resolves lime differently on each ground.
	paper := skinByID("paper")
	pl := skinTheme(paper, false, ui.Preferences{})
	pd := skinTheme(paper, true, ui.Preferences{})
	if !samePaperColor(pl.Accent, ui.Hex("#7a9e00")) || !samePaperColor(pd.Accent, ui.Hex("#ddfb4c")) {
		t.Fatalf("paper accents = %+v / %+v", pl.Accent, pd.Accent)
	}
	// Single-palette packs keep their graphite/neon grounds even when the
	// frame asked for light.
	for _, id := range []string{"phosphor", "neon", "dusk", "aurora", "obsidian", "mrrobot", "machine"} {
		def := skinByID(id)
		th := skinTheme(def, false, ui.Preferences{})
		if !th.Dark || !samePaperColor(th.Background, def.Dark.paper) {
			t.Errorf("%s should stay dark on a light frame: dark=%v bg=%+v want %+v", id, th.Dark, th.Background, def.Dark.paper)
		}
	}
	// Two-palette serif pack follows the frame and whose rounding is small.
	broadsheet := skinByID("broadsheet")
	bl := skinTheme(broadsheet, false, ui.Preferences{})
	bd := skinTheme(broadsheet, true, ui.Preferences{})
	if bl.Dark || !bd.Dark {
		t.Error("broadsheet should follow the frame's light/dark state")
	}
	if !samePaperColor(bl.Background, ui.Hex("#efe7d4")) || !samePaperColor(bd.Background, ui.Hex("#1a1814")) {
		t.Errorf("broadsheet papers = %+v / %+v", bl.Background, bd.Background)
	}
	if math.Abs(float64(bl.Radius-2.1)) > .001 {
		t.Errorf("broadsheet control radius = %v, want 7 * 0.3 = 2.1", bl.Radius)
	}
	if skinDisplayFont(broadsheet) != skinFaceSerif {
		t.Errorf("broadsheet display face = %q, want serif", skinDisplayFont(broadsheet))
	}
	// Neon rounds generously and carries its own accent.
	neon := skinTheme(skinByID("neon"), false, ui.Preferences{})
	if math.Abs(float64(neon.Radius-9.1)) > .001 {
		t.Errorf("neon radius = %v, want 9.1", neon.Radius)
	}
	if !samePaperColor(neon.Background, ui.Hex("#0d0a1f")) || !samePaperColor(neon.Accent, ui.Hex("#FF3FA4")) {
		t.Errorf("neon ground/accent = %+v / %+v", neon.Background, neon.Accent)
	}
	if skinByID("neon").Dark.glow.A == 0 {
		t.Error("neon should carry a glow")
	}
	// Console packs are square and monospaced; The Machine uses Jost for
	// display type and IBM Plex Mono for running text.
	machine := skinByID("machine")
	mt := skinTheme(machine, true, ui.Preferences{})
	if mt.Radius != 0 || mt.Font != skinFacePlex {
		t.Errorf("machine radius/font = %v/%q", mt.Radius, mt.Font)
	}
	if skinDisplayFont(machine) != skinFaceJost {
		t.Errorf("machine display face = %q, want Jost", skinDisplayFont(machine))
	}
	if skinByID("mrrobot").Look.Font != "mono" || !skinByID("mrrobot").Look.Console {
		t.Error("mrrobot should be mono console")
	}
}

// TestSkinSelectionPersistsAndDrivesNativeAppearance covers choosing skins
// and how fixed-appearance packs interact with the saved preference.
func TestSkinSelectionPersistsAndDrivesNativeAppearance(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	var applied []string
	a.setTheme = func(v string) { applied = append(applied, v) }
	if a.currentSkinID() != "paper" || a.effectiveAppearance() != "system" {
		t.Fatalf("fresh app skin/appearance = %q/%q", a.currentSkinID(), a.effectiveAppearance())
	}
	a.setSkin("dusk")
	if a.state.Skin != "dusk" || applied[len(applied)-1] != "dark" {
		t.Fatalf("choosing dusk: state skin=%q applied=%v", a.state.Skin, applied)
	}
	// The preference is still remembered while a fixed-dark skin overrides it.
	a.setAppearance("light")
	if a.state.Appearance != "light" || applied[len(applied)-1] != "dark" {
		t.Fatalf("fixed dusk appearance: pref=%q applied=%v", a.state.Appearance, applied)
	}
	a.setSkin("broadsheet")
	if applied[len(applied)-1] != "light" {
		t.Fatalf("switching to dual broadsheet should restore saved light preference, applied=%v", applied)
	}
	a.setAppearance("dark")
	if applied[len(applied)-1] != "dark" {
		t.Fatalf("broadsheet dark preference not applied: %v", applied)
	}
	a.setSkin("unknown-skin")
	if a.state.Skin != "broadsheet" {
		t.Fatalf("unknown skin changed state to %q", a.state.Skin)
	}
	// The choice is durable.
	a.saveState()
	loaded, err := a.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Skin != "broadsheet" || loaded.Appearance != "dark" {
		t.Fatalf("reloaded skin/appearance = %q/%q", loaded.Skin, loaded.Appearance)
	}
}

// TestSkinGallerySelection drives the real headless UI: the gallery lists
// every pack, clicking a card switches the whole frame to that skin, and the
// previews are written for the documentation when requested.
func TestSkinGallerySelection(t *testing.T) {
	a := newTestApp(t, visualSeededState())
	var applied string
	a.setTheme = func(v string) { applied = v }
	tt := ui.NewTester(fullTestView(a), 1380, 1000)
	settle(tt)
	a.openPage(pageAppearance)
	settle(tt)
	for _, def := range skins() {
		if !tt.HasText(def.name()) {
			t.Errorf("gallery does not list %s (%s)", def.name(), def.ID)
		}
	}
	if !tt.HasText("内置皮肤 · 17 套") {
		t.Error("gallery count missing")
	}
	saveSkinPreview(t, tt, "25-appearance-gallery")
	if err := tt.Click("纸墨"); err != nil {
		t.Logf("note: 纸墨 label click: %v", err)
	}
	if a.state.Skin != "paper" {
		t.Fatalf("clicking 纸墨 gave skin %q", a.state.Skin)
	}
	if err := tt.Click("暮色"); err != nil {
		t.Fatalf("click 暮色 card: %v", err)
	}
	settle(tt)
	if a.state.Skin != "dusk" || applied != "dark" {
		t.Fatalf("after choosing 暮色: skin=%q applied=%q", a.state.Skin, applied)
	}
	saveSkinPreview(t, tt, "26-appearance-gallery-dusk")
	if err := tt.Click("极光"); err != nil {
		t.Fatalf("click 极光 card: %v", err)
	}
	settle(tt)
	if a.state.Skin != "aurora" || applied != "dark" {
		t.Fatalf("after choosing 极光: skin=%q applied=%q", a.state.Skin, applied)
	}
	if err := tt.Click("报刊"); err != nil {
		t.Fatalf("click 报刊 card: %v", err)
	}
	settle(tt)
	if a.state.Skin != "broadsheet" || applied != "system" {
		t.Fatalf("after choosing 报刊: skin=%q applied=%q", a.state.Skin, applied)
	}
	// Settings keeps its quick preference controls and links to the gallery.
	a.openPage(pageSettings)
	settle(tt)
	if !tt.HasText("浏览皮肤") {
		t.Error("settings appearance panel lost its gallery entry")
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("choose dark on settings: %v", err)
	}
	settle(tt)
	if a.state.Appearance != "dark" || a.state.Skin != "broadsheet" {
		t.Fatalf("settings preference: appearance=%q skin=%q", a.state.Appearance, a.state.Skin)
	}
	if err := tt.Click("概览"); err != nil {
		t.Fatalf("navigate after skin choice: %v", err)
	}
	settle(tt)
	if a.page != pageOverview {
		t.Fatalf("page = %q", a.page)
	}
	saveSkinPreview(t, tt, "27-broadsheet-light-workspace")
	// The native entry follows state.Appearance through mygo.Theme; the
	// headless Tester is told the frame's appearance directly.
	tt.SetDark(true)
	settle(tt)
	saveSkinPreview(t, tt, "28-broadsheet-dark-workspace")
}

func saveSkinPreview(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if os.Getenv("VESSEL_WRITE_PREVIEWS") == "" {
		return
	}
	dir := filepath.Join("..", "..", "docs", "screenshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestSkinCatalogPreviews renders the workspace in every built-in skin. It
// is both a paint smoke test for all palettes and atmospheres and, when
// VESSEL_WRITE_PREVIEWS is set, the illustrated catalogue under
// docs/screenshots/skins/.
func TestSkinCatalogPreviews(t *testing.T) {
	a := newTestApp(t, visualSeededState())
	defer activeSkinPtr.Store(skinByID("paper"))
	for _, def := range skins() {
		a.state.Skin = def.ID
		tt := ui.NewTester(fullTestView(a), 1380, 940)
		settle(tt)
		if !tt.HasText("概览") || !tt.HasText("最近动态") || !tt.HasText("实时资源") && !tt.HasText("edge-gateway") {
			t.Errorf("skin %s did not draw the workspace", def.ID)
		}
		if os.Getenv("VESSEL_WRITE_PREVIEWS") == "" {
			continue
		}
		dir := filepath.Join("..", "..", "docs", "screenshots", "skins")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, def.ID+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTerminalFollowsSkin checks the console palette under every skin: it
// stays dark, keeps readable text and gives the cursor a mark that stands
// out on that pack's dark paper.
func TestTerminalFollowsSkin(t *testing.T) {
	defer activeSkinPtr.Store(skinByID("paper"))
	for _, def := range skins() {
		activeSkinPtr.Store(def)
		tc := currentTerminalColors()
		want := def.pal(true)
		if !samePaperColor(tc.bg, want.paper) || !samePaperColor(tc.text, want.ink) {
			t.Errorf("%s terminal ground/text do not come from its dark palette", def.ID)
		}
		if got := skinContrast(tc.text, tc.bg); got < 7 {
			t.Errorf("%s terminal text contrast = %.2f, want >= 7", def.ID, got)
		}
		if got := skinContrast(tc.accent, tc.bg); got < 3 {
			t.Errorf("%s terminal cursor contrast = %.2f, want >= 3", def.ID, got)
		}
		th := vesselTerminalTheme()
		if th.Background != tc.bg || th.Foreground != tc.text || th.Cursor != tc.accent {
			t.Errorf("%s terminal theme drifted from its colours", def.ID)
		}
	}
	activeSkinPtr.Store(skinByID("paper"))
	if tc := currentTerminalColors(); !samePaperColor(tc.bg, ui.Hex("#171615")) || !samePaperColor(tc.accent, ui.Hex("#ddfb4c")) {
		t.Errorf("paper terminal = %+v, want graphite and lime", tc)
	}
}
