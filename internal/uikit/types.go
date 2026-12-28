package uikit

import "github.com/egoist/mygo/style"

// Color 直接别名 1.0 style.Color（Alpha/Mix/Over 均为其方法）。
type Color = style.Color

func Hex(s string) Color { return style.Hex(s) }

func RGB(r, g, b uint8) Color { return style.RGB(r, g, b) }

var Transparent = style.Transparent

// Align 兼容旧 ui.Align。
type Align int

const (
	Start Align = iota
	Center
	End
	Stretch
)

func (a Align) styleAlign() style.Alignment {
	switch a {
	case Center:
		return style.Center
	case End:
		return style.End
	case Stretch:
		return style.Stretch
	default:
		return style.Start
	}
}

// Theme 兼容旧 ui.Theme 令牌面，皮肤数据原样承载。
type Theme struct {
	Dark           bool
	Background     Color
	Surface        Color
	SurfaceHover   Color
	SurfacePressed Color
	Border         Color
	Text           Color
	TextMuted      Color
	Accent         Color
	AccentHover    Color
	AccentPressed  Color
	AccentText     Color
	InactiveAccent Color
	Danger         Color
	Warning        Color
	Success        Color
	Selection      Color
	Focus          Color
	Inverse        Color
	InverseText    Color
	Scrollbar      Color

	Spacing  float32
	Radius   float32
	Font     string
	FontSize float32
}

// Space 旧主题间距刻度：Space(1)=4px 起。
func (t Theme) Space(n float32) float32 {
	base := t.Spacing
	if base == 0 {
		base = 4
	}
	return base * n
}

func (t Theme) Rem(v float32) float32 {
	base := t.FontSize
	if base == 0 {
		base = 14
	}
	return v * base
}

func LightTheme() Theme {
	return Theme{
		FontSize: 14, Radius: 8, Spacing: 4,
		Background: Hex("#f5f5f7"), Surface: Hex("#ffffff"),
		SurfaceHover: Hex("#ececf0"), SurfacePressed: Hex("#e0e0e6"),
		Border: Hex("#d4d4da"), Text: Hex("#1c1c1e"),
		TextMuted: Hex("#6e6e73"), Accent: Hex("#0a84ff"),
		AccentText: Hex("#ffffff"), Danger: Hex("#ff3b30"),
		Warning: Hex("#ff9500"), Success: Hex("#34c759"),
		Selection: Hex("#b3d7ff"), Focus: Hex("#0a84ff"),
		Inverse: Hex("#1c1c1e"), InverseText: Hex("#ffffff"),
	}
}

func DarkTheme() Theme {
	return Theme{
		FontSize: 14, Radius: 8, Spacing: 4,
		Dark:       true,
		Background: Hex("#1c1c1e"), Surface: Hex("#2c2c2e"),
		SurfaceHover: Hex("#3a3a3c"), SurfacePressed: Hex("#48484a"),
		Border: Hex("#48484a"), Text: Hex("#f5f5f7"),
		TextMuted: Hex("#98989d"), Accent: Hex("#0a84ff"),
		AccentText: Hex("#ffffff"), Danger: Hex("#ff453a"),
		Warning: Hex("#ff9f0a"), Success: Hex("#30d158"),
		Selection: Hex("#264f78"), Focus: Hex("#0a84ff"),
		Inverse: Hex("#f5f5f7"), InverseText: Hex("#1c1c1e"),
	}
}
