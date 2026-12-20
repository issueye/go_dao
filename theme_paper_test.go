package main

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPaperThemeTokens pins Vessel's theme to the values of Bowel's default
// skin (skins/paper/skin.json) and the lime accent preset it resolves on each
// paper (docs/design/index.html). If Bowel changes its paper skin, change the
// palette in theme_paper.go and this contract together.
func TestPaperThemeTokens(t *testing.T) {
	type token struct {
		name      string
		got, want ui.Color
	}
	light := PaperTheme(false, ui.Preferences{})
	dark := PaperTheme(true, ui.Preferences{})
	if light.Dark || !dark.Dark {
		t.Fatalf("Dark flags: light=%v dark=%v", light.Dark, dark.Dark)
	}
	checks := []token{
		// Light paper: warm white ground, a lighter card face, ink, hairlines.
		{"light paper", light.Background, ui.Hex("#f6f4ef")},
		{"light card", light.Surface, ui.Hex("#fbfaf7")},
		{"light hairline", light.Border, ui.Hex("#1514131c")},
		{"light ink", light.Text, ui.Hex("#151413")},
		{"light mute", light.TextMuted, ui.Hex("#8b877e")},
		// Lime on paper is the deeper olive-lime with dark ink on it.
		{"light accent", light.Accent, ui.Hex("#7a9e00")},
		{"light on-accent", light.AccentText, ui.Hex("#0e1900")},
		{"light signal", light.Danger, ui.Hex("#e2462b")},
		{"light good", light.Success, ui.Hex("#2c9a5a")},
		{"light warn", light.Warning, ui.Hex("#cf8a12")},
		{"light inverse", light.Inverse, ui.Hex("#151413")},
		{"light inverse text", light.InverseText, ui.Hex("#f6f4ef")},

		// Dark graphite paper, never blue-black.
		{"dark paper", dark.Background, ui.Hex("#171615")},
		{"dark card", dark.Surface, ui.Hex("#201f1d")},
		{"dark hairline", dark.Border, ui.Hex("#f4f3ee1c")},
		{"dark ink", dark.Text, ui.Hex("#f3f1ec")},
		{"dark mute", dark.TextMuted, ui.Hex("#8e8a82")},
		// Lime on graphite is the bright lime with dark olive text.
		{"dark accent", dark.Accent, ui.Hex("#ddfb4c")},
		{"dark on-accent", dark.AccentText, ui.Hex("#434d14")},
		{"dark signal", dark.Danger, ui.Hex("#ff5a3c")},
		{"dark good", dark.Success, ui.Hex("#3fc07a")},
		{"dark warn", dark.Warning, ui.Hex("#f0a630")},
		{"dark inverse", dark.Inverse, ui.Hex("#f3f1ec")},
		{"dark inverse text", dark.InverseText, ui.Hex("#171615")},
	}
	for _, c := range checks {
		if !samePaperColor(c.got, c.want) {
			t.Errorf("%s = %+v, want %+v", c.name, c.got, c.want)
		}
	}
	for name, th := range map[string]*ui.Theme{"light": light, "dark": dark} {
		if th.Radius != paperRadiusCtl {
			t.Errorf("%s radius = %v, want Bowel's control radius %v", name, th.Radius, paperRadiusCtl)
		}
		if th.Font != paperSans {
			t.Errorf("%s font = %q, want %q", name, th.Font, paperSans)
		}
		if th.Spacing != 4 {
			t.Errorf("%s spacing = %v, want 4", name, th.Spacing)
		}
		if th.InactiveAccent != th.Accent {
			t.Errorf("%s inactive accent = %+v, want the accent %+v", name, th.InactiveAccent, th.Accent)
		}
		if th.SurfaceHover.A != 255 || th.SurfacePressed.A != 255 {
			t.Errorf("%s hover/pressed surfaces should be opaque: %+v %+v", name, th.SurfaceHover, th.SurfacePressed)
		}
	}
}

// samePaperColor compares the sRGB bytes a widget draws. Calculated ink
// (skinInkOn) carries a wide-gamut representation alongside the same bytes.
func samePaperColor(a, b ui.Color) bool {
	return a.R == b.R && a.G == b.G && a.B == b.B && a.A == b.A
}

func paperLuminance(c ui.Color) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= .04045 {
			return s / 12.92
		}
		return math.Pow((s+.055)/1.055, 2.4)
	}
	return .2126*channel(c.R) + .7152*channel(c.G) + .0722*channel(c.B)
}

func paperContrast(a, b ui.Color) float64 {
	la, lb := paperLuminance(a), paperLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + .05) / (lb + .05)
}

// TestPaperThemeContrast enforces the contrast rules Bowel's skin checker
// applies to the paper skin: ink readable on paper, softer ink for prose,
// mute still legible as a label, and calculated ink readable on a lime fill.
func TestPaperThemeContrast(t *testing.T) {
	for name, p := range map[string]*paperPalette{"light": &paperLight, "dark": &paperDark} {
		if got := paperContrast(p.ink, p.paper); got < 7 {
			t.Errorf("%s ink on paper = %.2f:1, want >= 7:1", name, got)
		}
		if got := paperContrast(p.ink2, p.paper); got < 4.5 {
			t.Errorf("%s ink2 on paper = %.2f:1, want >= 4.5:1", name, got)
		}
		if got := paperContrast(p.mute, p.paper); got < 3 {
			t.Errorf("%s mute on paper = %.2f:1, want >= 3:1", name, got)
		}
		if got := paperContrast(p.mute, p.card); got < 3 {
			t.Errorf("%s mute on card = %.2f:1, want >= 3:1", name, got)
		}
		if got := paperContrast(p.onAccent, p.accent); got < 4.5 {
			t.Errorf("%s ink on accent = %.2f:1, want >= 4.5:1", name, got)
		}
		if got := paperContrast(p.ink, p.card); got < 7 {
			t.Errorf("%s ink on card = %.2f:1, want >= 7:1", name, got)
		}
		// A dark paper also needs its bright ink to work on a brighter card.
		if p.dark {
			if got := paperContrast(p.ink, p.paper2); got < 7 {
				t.Errorf("dark ink on paper2 = %.2f:1, want >= 7:1", got)
			}
		}
	}
}

// TestPaperThemeFollowsDesktopPreferences checks the accessibility behaviour
// Onevra's theme had: text scaling grows the base size, high contrast
// strengthens borders, secondary text and the focus ring.
func TestPaperThemeFollowsDesktopPreferences(t *testing.T) {
	base := PaperTheme(false, ui.Preferences{})
	scaled := PaperTheme(false, ui.Preferences{TextScale: 1.25})
	if scaled.FontSize <= base.FontSize {
		t.Fatalf("text scale did not grow base size: base=%v scaled=%v", base.FontSize, scaled.FontSize)
	}
	if got, want := paperPx(scaled, paperTextPage), paperPx(base, paperTextPage)*1.25; math.Abs(float64(got-want)) > .001 {
		t.Errorf("scaled page title = %v, want %v", got, want)
	}
	hc := PaperTheme(false, ui.Preferences{HighContrast: true})
	if hc.Border.A <= base.Border.A {
		t.Errorf("high contrast border alpha = %d, want > %d", hc.Border.A, base.Border.A)
	}
	if hc.TextMuted == base.TextMuted {
		t.Error("high contrast did not strengthen secondary text")
	}
	if hc.Focus.A != 255 {
		t.Errorf("high contrast focus alpha = %d, want opaque", hc.Focus.A)
	}
	darkHC := PaperTheme(true, ui.Preferences{HighContrast: true})
	if darkHC.Border.A <= PaperTheme(true, ui.Preferences{}).Border.A {
		t.Error("dark high contrast did not strengthen borders")
	}
}

// TestPaperFacesRegistered makes sure the editorial typography is actually
// available to MyGo, not only named in the theme.
func TestPaperFacesRegistered(t *testing.T) {
	have := map[string]bool{}
	for _, f := range ui.FontFamilies() {
		have[f.Name] = true
	}
	for _, want := range []string{"Raise Sans", "IBM Plex Mono", "Jost"} {
		if !have[want] {
			t.Errorf("font family %q is not registered", want)
		}
	}
	if !strings.Contains(paperSans, "Raise Sans") || !strings.HasPrefix(paperMono, "IBM Plex Mono") {
		t.Fatalf("theme faces drifted: sans=%q mono=%q", paperSans, paperMono)
	}
}

func TestUsagePairFormatting(t *testing.T) {
	if got := usagePair(21*1<<20, 241*1<<20, 9); got != "21.0/241.0 MB · 9%" {
		t.Errorf("same-unit usage = %q", got)
	}
	if got := usagePair(512*1<<10, 1<<30, 50); got != "512.0 KB / 1.00 GB · 50%" {
		t.Errorf("mixed-unit usage = %q", got)
	}
}
