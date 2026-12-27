package app

// Bowel's default skin, "纸墨" (paper and ink), brought to Vessel.
//
// The analysis behind this file is Bowel's own design contract
// (docs/design/index.html and skins/paper/skin.json in that repository):
//
//   - Ground: warm white paper in the light, warm graphite paper in the dark,
//     never pure white or blue-black. Cards and controls sit one step lighter
//     on the light paper and one step brighter than the graphite in the dark.
//   - Ink: near-black warm ink for headings and body, softer ink2 for
//     secondary prose, mute for captions and faint only for marks. Dividers
//     are translucent ink (hair 11 %, hair2 6 %), so rules warm with the page
//     instead of introducing a cool gray.
//   - One accent: lime. On paper it uses a deeper olive-lime so that a filled
//     primary control carries dark text legibly; on graphite it is the bright
//     lime with dark olive text. Colour is reserved for state and the single
//     primary action; normal surfaces stay paper, ink and hairlines.
//   - Signal colours: vermilion for failures, destruction and disconnects;
//     leaf green for healthy/running; amber for warnings.
//   - Voice: Raise Sans (Latin) with the platform's Chinese sans as fallback,
//     paired with IBM Plex Mono for addresses, identifiers and logs. Corals
//     and weights lean editorial: 600 for titles and names, 500 for controls,
//     large type gets slightly negative tracking.
//
// MyGo's Theme is the hand-off point for both MyGo widgets and Onevra
// components, so mapping Bowel's palette onto it re-themes the whole window,
// shell and dialogs included. The tokens below are also read directly by
// Vessel's own editorial widgets where MyGo's theme has no field for them.

import "github.com/egoist/mygo/ui"

const (
	// Bowel's editorial faces (internal/skinpack Faces in that repository).
	// Raise Sans carries Latin and Chinese; Plex Mono carries technical data.
	paperSans = "Raise Sans, PingFang SC, system-ui"
	paperMono = "IBM Plex Mono, SF Mono, Menlo, monospace"

	// Desktop type scale from Bowel's design system, in pixels at the
	// default 14 px base. Headings stop at 600; controls use 500.
	paperTextDisplay = 34.0
	paperTextPage    = 24.0
	paperTextTitle   = 22.0
	paperTextSection = 18.0
	paperTextRow     = 14.0
	paperTextBody    = 12.5
	paperTextMeta    = 12.0
	paperTextLabel   = 11.0

	// Tracking: wide for kickers and small labels, tight for large titles.
	paperTrackKicker = 1.5
	paperTrackLabel  = 0.6
	paperTrackBig    = -0.6

	// Corner radii from the same scale. MyGo's Theme.Radius is the control
	// radius; larger Vessel surfaces derive from it in widgets.go.
	paperRadiusMark  = 2.0
	paperRadiusTag   = 4.0
	paperRadiusInner = 6.0
	paperRadiusCtl   = 7.0
	paperRadiusBox   = 8.0
	paperRadiusCard  = 10.0
	paperRadiusPanel = 12.0
	paperRadiusLarge = 14.0
)

// paperLight and paperDark are the reference tokens of Bowel's paper skin,
// with the lime preset already resolved for each paper. The runtime loads
// the same values from internal/app/resources/skins/paper/skin.json and resolves any
// pack's accent through skinInkOn; these named literals keep the original
// paper contract tests explicit.
var paperLight = paperPalette{
	paper:  ui.Hex("#f6f4ef"),
	paper2: ui.Hex("#efece5"),
	card:   ui.Hex("#fbfaf7"),
	sheet:  ui.Hex("#fdfcf9"),
	ink:    ui.Hex("#151413"),
	ink2:   ui.Hex("#3b3936"),
	mute:   ui.Hex("#8b877e"),
	faint:  ui.Hex("#c2bdb2"),
	hair:   ui.Hex("#1514131c"), // ink at 11 %
	hair2:  ui.Hex("#1514130f"), // ink at 6 %
	hover:  ui.Hex("#15141309"), // ink at 3.5 %
	// Lime on paper: the deeper olive-lime, with dark ink on it (Bowel's
	// design page documents #7a9e00 on #0e1900 for the light paper).
	accent:   ui.Hex("#7a9e00"),
	onAccent: ui.Hex("#0e1900"),
	signal:   ui.Hex("#e2462b"),
	good:     ui.Hex("#2c9a5a"),
	warn:     ui.Hex("#cf8a12"),
}

var paperDark = paperPalette{
	dark:   true,
	paper:  ui.Hex("#171615"),
	paper2: ui.Hex("#1c1b1a"),
	card:   ui.Hex("#201f1d"),
	sheet:  ui.Hex("#242321"),
	ink:    ui.Hex("#f3f1ec"),
	ink2:   ui.Hex("#cfccc5"),
	mute:   ui.Hex("#8e8a82"),
	faint:  ui.Hex("#4d4a45"),
	hair:   ui.Hex("#f4f3ee1c"), // paper ink at 11 %
	hair2:  ui.Hex("#f4f3ee0f"), // at 6 %
	hover:  ui.Hex("#f4f3ee0a"), // at 4 %
	// Lime on graphite: the bright lime with dark olive text (#434d14).
	accent:   ui.Hex("#ddfb4c"),
	onAccent: ui.Hex("#434d14"),
	signal:   ui.Hex("#ff5a3c"),
	good:     ui.Hex("#3fc07a"),
	warn:     ui.Hex("#f0a630"),
}

// The app mark keeps Bowel's bright lime in both appearances, like the icon
// of Bowel itself; the deeper olive-lime is for controls drawn on paper.
var paperBrandLime = ui.Hex("#ddfb4c")

// palette returns the paper palette for an appearance.
func paperFor(dark bool) *paperPalette {
	if dark {
		return &paperDark
	}
	return &paperLight
}

// PaperTheme is Vessel's MyGo theme in Bowel's paper skin. dark follows the
// window's appearance (mygo.Theme.SetSource); the desktop's text scale and
// high-contrast preference are honoured the same way MyGo's default theme
// and Onevra's did.
func PaperTheme(dark bool, prefs ui.Preferences) *ui.Theme {
	// The paper pack is one of the registered skins; the generic engine in
	// theme_skins.go maps its palette, face and rounding exactly as before.
	return skinTheme(skinByID("paper"), dark, prefs)
}

// paperPx converts a Bowel type-scale value (designed against a 14 px base)
// into the frame's scaled font size, so desktop text scaling still applies.
func paperPx(t *ui.Theme, px float32) float32 { return t.Rem(px / 14) }

// paperInk2 is the softer ink of the active pack, used for secondary prose
// and quiet controls.
func paperInk2(t *ui.Theme) ui.Color { return activeSkin().pal(t.Dark).ink2 }
