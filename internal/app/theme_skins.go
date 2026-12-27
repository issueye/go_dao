package app

// The skins of Bowel's built-in gallery, carried as data.
//
// Each embedded internal/app/resources/skins/<id>/skin.json is an unmodified copy of a
// built-in pack published by Bowel under the MIT license declared in the
// pack itself (see internal/app/resources/skins/NOTICE.txt). A pack is only data: its
// two palettes, its face choices, its corner rounding, optional glow and the
// accent preset it asks for. Vessel reads those visual tokens and ignores the
// pack's painted texture layers, which belong to Bowel's own renderer. The
// palette-to-MyGo mapping below is the general form of what theme_paper.go
// did for 纸墨 alone.

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/skins/*/skin.json
var skinPacks embed.FS

// builtinSkinOrder is Bowel's gallery order (the built-in list of its
// skin_pack.go), with its Chinese display names as published in each pack.
var builtinSkinOrder = []string{
	"paper", "broadsheet", "phosphor", "neon",
	"blueprint", "sakura", "shanshui", "celadon",
	"dunhuang", "dusk", "aurora", "obsidian",
	"riso", "mrrobot", "machine", "samaritan", "christmas",
}

// skinFaces are Bowel's face presets (internal/skinpack/pack.go). Missing
// desktop faces fall through the list to a bundled or system face, exactly
// as they do in Bowel. Jost joins Raise Sans and IBM Plex Mono in fonts.go.
const (
	skinFaceSans    = paperSans
	skinFaceMono    = "SF Mono, Menlo, IBM Plex Mono, PingFang SC, monospace"
	skinFacePlex    = "IBM Plex Mono, Raise Sans, PingFang SC, monospace"
	skinFaceJost    = "Jost, Raise Sans, PingFang SC, system-ui"
	skinFaceSerif   = "Georgia, Songti SC, serif"
	skinFaceDIN     = "DIN Alternate, Raise Sans, PingFang SC"
	skinFaceFutura  = "Futura, Raise Sans, PingFang SC"
	skinFaceRounded = "Arial Rounded MT Bold, Raise Sans, PingFang SC"
	skinFaceDidot   = "Didot, Bodoni 72, Georgia, Songti SC, serif"
)

var skinFaceNames = map[string]string{
	"sans":    skinFaceSans,
	"mono":    skinFaceMono,
	"plex":    skinFacePlex,
	"jost":    skinFaceJost,
	"serif":   skinFaceSerif,
	"din":     skinFaceDIN,
	"futura":  skinFaceFutura,
	"rounded": skinFaceRounded,
	"didot":   skinFaceDidot,
}

func skinFace(name string) string {
	if f, ok := skinFaceNames[name]; ok {
		return f
	}
	if name == "" {
		return skinFaceSans
	}
	return name
}

// skinLook is a pack's look block: the face of running text and display
// type, the rounding multiplier on Bowel's radii, and an optional halo.
type skinLook struct {
	Font    string  `json:"font"`
	Display string  `json:"display"`
	Label   string  `json:"label"`
	Round   float32 `json:"round"`
	Caps    bool    `json:"caps"`
	Console bool    `json:"console"`
	Pick    string  `json:"pick"`
	Tags    string  `json:"tags"`
	Marker  string  `json:"marker"`
}

// skinPaletteJSON is one light or dark block of a pack. Colours are written
// either as #rrggbb or as #rrggbb@opacity, as Bowel's skin format defines.
type skinPaletteJSON struct {
	Paper  string            `json:"paper"`
	Paper2 string            `json:"paper2"`
	Card   string            `json:"card"`
	Sheet  string            `json:"sheet"`
	Ink    string            `json:"ink"`
	Ink2   string            `json:"ink2"`
	Mute   string            `json:"mute"`
	Faint  string            `json:"faint"`
	Hair   string            `json:"hair"`
	Hair2  string            `json:"hair2"`
	Hover  string            `json:"hover"`
	Signal string            `json:"signal"`
	Good   string            `json:"good"`
	Warn   string            `json:"warn"`
	Glow   string            `json:"glow"`
	Route  map[string]string `json:"route"`
}

type skinPackJSON struct {
	ID     string            `json:"id"`
	Names  map[string]string `json:"names"`
	Notes  map[string]string `json:"notes"`
	Tags   []string          `json:"tags"`
	Accent string            `json:"accent"`
	Look   skinLook          `json:"look"`
	Light  *skinPaletteJSON  `json:"light"`
	Dark   *skinPaletteJSON  `json:"dark"`
}

// skinPalette is the resolved form of one palette block. paperPalette is
// kept as an alias for the default skin's contrast tests and documents.
type skinPalette struct {
	dark bool

	paper, paper2, card, sheet ui.Color
	ink, ink2, mute, faint     ui.Color
	hair, hair2, hover         ui.Color
	signal, good, warn         ui.Color
	glow                       ui.Color
	// accent and onAccent are filled only on the reference paper literals in
	// theme_paper.go; runtime palettes resolve their accent per appearance.
	accent, onAccent ui.Color
	// route holds Bowel's five default flow-group marks in the order the
	// gallery preview draws them. They are marks only, never UI chrome.
	route [5]ui.Color
}

type paperPalette = skinPalette

// skinDef is one registered pack.
type skinDef struct {
	ID     string
	Name   string
	Note   string
	Tags   []string
	Accent string
	Look   skinLook
	Light  *skinPalette
	Dark   *skinPalette
	Custom bool
}

func (d *skinDef) name() string { return d.Name }
func (d *skinDef) note() string { return d.Note }

// fixed is the appearance the skin keeps regardless of the desktop setting:
// "dark" or "light" for single-palette packs, "" for those with both.
func (d *skinDef) fixed() string {
	switch {
	case d.Light == nil:
		return "dark"
	case d.Dark == nil:
		return "light"
	}
	return ""
}

// pal picks the palette drawn on a light or dark frame.
func (d *skinDef) pal(dark bool) *skinPalette {
	if d.Light == nil {
		return d.Dark
	}
	if dark && d.Dark != nil {
		return d.Dark
	}
	return d.Light
}

func parseSkinColor(s string) (ui.Color, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return ui.Transparent, nil
	}
	alpha := float64(1)
	hex := s
	if i := strings.IndexByte(s, '@'); i >= 0 {
		hex = s[:i]
		v, err := strconv.ParseFloat(strings.TrimSpace(s[i+1:]), 64)
		if err != nil {
			return ui.Color{}, fmt.Errorf("skin colour %q: %w", s, err)
		}
		alpha = v
	}
	if len(hex) != 7 || hex[0] != '#' {
		return ui.Color{}, fmt.Errorf("skin colour %q: want #rrggbb or #rrggbb@alpha", s)
	}
	c := ui.Hex(hex)
	if alpha != 1 {
		c = c.Alpha(float32(alpha))
	}
	return c, nil
}

func resolveSkinPalette(in *skinPaletteJSON, dark bool) (*skinPalette, error) {
	if in == nil {
		return nil, nil
	}
	p := &skinPalette{dark: dark}
	fields := []struct {
		name string
		src  string
		dst  *ui.Color
	}{
		{"paper", in.Paper, &p.paper}, {"paper2", in.Paper2, &p.paper2},
		{"card", in.Card, &p.card}, {"sheet", in.Sheet, &p.sheet},
		{"ink", in.Ink, &p.ink}, {"ink2", in.Ink2, &p.ink2},
		{"mute", in.Mute, &p.mute}, {"faint", in.Faint, &p.faint},
		{"hair", in.Hair, &p.hair}, {"hair2", in.Hair2, &p.hair2}, {"hover", in.Hover, &p.hover},
		{"signal", in.Signal, &p.signal}, {"good", in.Good, &p.good}, {"warn", in.Warn, &p.warn},
		{"glow", in.Glow, &p.glow},
	}
	for _, f := range fields {
		c, err := parseSkinColor(f.src)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
		*f.dst = c
	}
	for i, id := range []string{"default", "ai", "media", "dev", "direct"} {
		c, err := parseSkinColor(in.Route[id])
		if err != nil {
			return nil, fmt.Errorf("route %s: %w", id, err)
		}
		p.route[i] = c
	}
	return p, nil
}

func loadSkinPacks() ([]*skinDef, error) {
	out := make([]*skinDef, 0, len(builtinSkinOrder))
	for _, id := range builtinSkinOrder {
		raw, err := skinPacks.ReadFile("resources/skins/" + id + "/skin.json")
		if err != nil {
			return nil, fmt.Errorf("skin %s: %w", id, err)
		}
		var pk skinPackJSON
		if err := json.Unmarshal(raw, &pk); err != nil {
			return nil, fmt.Errorf("skin %s: %w", id, err)
		}
		if pk.ID != id {
			return nil, fmt.Errorf("skin %s: pack names itself %q", id, pk.ID)
		}
		light, err := resolveSkinPalette(pk.Light, false)
		if err != nil {
			return nil, fmt.Errorf("skin %s light: %w", id, err)
		}
		dark, err := resolveSkinPalette(pk.Dark, true)
		if err != nil {
			return nil, fmt.Errorf("skin %s dark: %w", id, err)
		}
		if light == nil && dark == nil {
			return nil, fmt.Errorf("skin %s: no palette", id)
		}
		def := &skinDef{
			ID: id, Name: pk.Names["zh"], Note: pk.Notes["zh"], Tags: pk.Tags,
			Accent: pk.Accent, Look: pk.Look, Light: light, Dark: dark,
		}
		if def.Name == "" {
			def.Name = pk.Names["en"]
		}
		if def.Name == "" {
			def.Name = id
		}
		if def.Note == "" {
			def.Note = pk.Notes["en"]
		}
		if def.Look.Round <= 0 {
			// Zero is a real choice (square corners) for packs that state
			// it; an absent value means the format's default of 1.
			rawLook := map[string]json.RawMessage{}
			_ = json.Unmarshal(raw, &rawLook)
			if _, stated := rawLook["look"]; !stated {
				def.Look.Round = 1
			}
		}
		out = append(out, def)
	}
	return out, nil
}

var (
	skinDefs      []*skinDef
	skinByIDMap   map[string]*skinDef
	skinLoadErr   error
	activeSkinPtr atomic.Pointer[skinDef]
)

func init() {
	skinDefs, skinLoadErr = loadSkinPacks()
	if skinLoadErr != nil {
		// A broken embedded pack is a build mistake; keep running on paper
		// in a debug build rather than leaving the app without a theme.
		panic("vessel skins: " + skinLoadErr.Error())
	}
	skinByIDMap = make(map[string]*skinDef, len(skinDefs))
	for _, d := range skinDefs {
		skinByIDMap[d.ID] = d
	}
	activeSkinPtr.Store(skinByIDMap["paper"])
}

// skinByID returns the registered pack, falling back to 纸墨 for unknown ids.
func skinByID(id string) *skinDef {
	if d := skinByIDMap[id]; d != nil {
		return d
	}
	return skinByIDMap["paper"]
}

// skins returns the built-in gallery in order.
func skins() []*skinDef { return skinDefs }

// activeSkin is the pack the current frame is being drawn in. The shell and
// the headless harness set it when they install the frame's theme; widget
// helpers read it for display face, halo and quiet-button ink.
func activeSkin() *skinDef {
	if d := activeSkinPtr.Load(); d != nil {
		return d
	}
	if d := skinByIDMap["paper"]; d != nil {
		return d
	}
	return &skinDef{ID: "paper", Look: skinLook{Round: 1}}
}

// skinValid reports whether id names a built-in pack.
func skinValid(id string) bool { return skinByIDMap[id] != nil }

// skinAccentPresets mirrors Bowel's theme-colour presets (ui.go
// accentPresets): on some papers a preset is drawn in a neighbouring shade
// that reads on that ground. A skin's accent is its own preset, so choosing
// a skin chooses its accent with it.
var skinAccentPresets = []struct {
	hex, light, dark string
}{
	{"#DDFB4C", "#7A9E00", ""},
	{"#4B3BF5", "", "#7B6DFF"},
	{"#FF6A3D", "#E8552A", ""},
	{"#14B8A6", "#0E9F8F", ""},
	{"#FF5FA2", "#E54888", ""},
	{"ink", "", ""},
}

func skinAccentHex(a string, dark bool) string {
	for _, pr := range skinAccentPresets {
		if !strings.EqualFold(pr.hex, a) {
			continue
		}
		if dark && pr.dark != "" {
			return pr.dark
		}
		if !dark && pr.light != "" {
			return pr.light
		}
	}
	return a
}

func skinContrast(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		ch := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= .04045 {
				return s / 12.92
			}
			return math.Pow((s+.055)/1.055, 2.4)
		}
		return .2126*ch(c.R) + .7152*ch(c.G) + .0722*ch(c.B)
	}
	l1, l2 := lum(a), lum(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + .05) / (l2 + .05)
}

// skinOklch returns c in OKLCH: lightness 0 to 1, chroma and hue degrees.
func skinOklch(c ui.Color) (l, ch, h float32) {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= .04045 {
			return s / 12.92
		}
		return math.Pow((s+.055)/1.055, 2.4)
	}
	r, g, b := lin(c.R), lin(c.G), lin(c.B)
	lc := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	mc := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	sc := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	L := .2104542553*lc + .7936177850*mc - .0040720468*sc
	A := 1.9779984951*lc - 2.4285922050*mc + .4505937099*sc
	B := .0259040371*lc + .7827717662*mc - .8086757660*sc
	H := math.Mod(math.Atan2(B, A)*180/math.Pi+360, 360)
	return float32(L), float32(math.Hypot(A, B)), float32(H)
}

// skinInkOn is Bowel's inkOn: the text colour drawn on a fill.
//
//   - dark or light: whichever of black and white reads better on it;
//   - dark, and the skin's ink is a coloured dark that reads: that ink;
//   - dark otherwise: the fill's hue with a little chroma, lightness lowered
//     until it reads at 7:1 (or at 85% of black's contrast where black reads
//     less; never below 4.5:1);
//   - light: near white with a trace of the fill's hue, or plain white where
//     that trace would take it below 4.5:1.
func skinInkOn(fill, ink ui.Color) ui.Color {
	black, white := skinContrast(ui.RGB(0, 0, 0), fill), skinContrast(ui.RGB(255, 255, 255), fill)
	_, fc, fh := skinOklch(fill)
	if white > black {
		if t := ui.Oklch(.985, min(fc*.15, .025), fh); skinContrast(t, fill) >= 4.5 {
			return t
		}
		return ui.RGB(255, 255, 255)
	}
	if il, ic, _ := skinOklch(ink); il < .45 && ic >= .03 && skinContrast(ink, fill) >= 4.45 {
		return ink
	}
	want := math.Min(7, math.Max(4.5, black*.85))
	c := min(fc*.45, .08)
	for l := float32(.40); l > .10; l -= .005 {
		if t := ui.Oklch(l, c, fh); skinContrast(t, fill) >= want {
			return t
		}
	}
	return ui.Oklch(.10, c, fh)
}

// skinTheme is Bowel's themeOf plus accentTheme for a pack and appearance,
// expressed as Vessel's MyGo theme. It is the general form of PaperTheme.
func skinTheme(def *skinDef, dark bool, prefs ui.Preferences) *ui.Theme {
	if f := def.fixed(); f == "dark" {
		dark = true
	} else if f == "light" {
		dark = false
	}
	p := def.pal(dark)
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	t.Dark = dark

	// Ground and surfaces: paper / card / paper2, with ink-derived hairlines.
	t.Background = p.paper
	t.Surface = p.card
	t.SurfaceHover = p.hover.Over(p.paper)
	t.SurfacePressed = p.paper.Mix(p.ink, .09)
	t.Border = p.hair
	t.Text = p.ink
	t.TextMuted = p.mute

	// The skin's accent, resolved for the paper it is drawn on, with text
	// calculated to read on the fill.
	accent := ui.Transparent
	accentLine := p.ink
	if strings.EqualFold(def.Accent, "ink") {
		accent, accentLine = p.ink, p.ink
	} else if c, err := parseSkinColor(skinAccentHex(def.Accent, dark)); err == nil {
		accent = c
		accentLine = c
		if skinContrast(c, p.paper) < 2.2 {
			accentLine = p.ink
		}
	}
	onAccent := p.paper
	if accent.A > 0 {
		onAccent = skinInkOn(accent, p.ink)
	}
	t.Accent, t.AccentText = accent, onAccent
	t.AccentHover, t.AccentPressed = accent.Mix(onAccent, .10), accent.Mix(onAccent, .20)
	t.InactiveAccent = accent
	t.Focus = accentLine.Alpha(.55)
	t.Selection = accentLine.Alpha(.25)
	t.Scrollbar = p.ink.Alpha(.30)

	t.Danger, t.Warning, t.Success = p.signal, p.warn, p.good
	t.Inverse, t.InverseText = p.ink, p.paper

	radius := def.Look.Round
	if radius <= 0 {
		radius = 0 // square corners are intentional for console and machine skins
	}
	t.Radius = paperRadiusCtl * radius
	t.Spacing = 4
	t.Font = skinFace(def.Look.Font)

	if prefs.HighContrast {
		t.Border = p.ink.Alpha(.55)
		t.TextMuted = p.mute.Mix(p.ink, .40)
		t.Focus.A = 255
		t.Scrollbar = p.ink.Alpha(.60)
	}
	if s := prefs.TextScale; s > 0 && s != 1 {
		t.FontSize *= s
	}
	return t
}

// skinDisplayFont is the pack's face for large display type, if it differs
// from the running face.
func skinDisplayFont(def *skinDef) string { return skinFace(def.Look.Display) }

// skinGlow is the halo of the active pack on the current frame's paper.
func skinGlow(t *ui.Theme) ui.Color { return activeSkin().pal(t.Dark).glow }

// skinDisplay dresses big type in the active pack's manners: its display
// face where it differs from the running face, and a soft glyph halo in the
// packs that glow. Paper and most editorial skins leave it untouched.
func skinDisplay(e ui.Element, t *ui.Theme) ui.Element {
	def := activeSkin()
	if f := skinFace(def.Look.Display); f != "" && f != skinFace(def.Look.Font) {
		e = e.Font(f)
	}
	if g := skinGlow(t); g.A > 0 {
		e = e.TextShadow(0, 0, 12, g)
	}
	return e
}
