package uikit

import (
	"time"

	"github.com/egoist/mygo/style"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
)

// 旧 ui 包其余类型面。

type Rect = ui.Rect
type Point = ui.Point

type GradientStop = ui.GradientStop
type LinearGradient = ui.LinearGradient
type RadialGradient = ui.RadialGradient

func Oklch(l, c, h float32) Color { return style.Oklch(l, c, h) }

type Handle struct{ ID string }

func (h *Handle) Focus(c *Context) {}

func (e Element) Bind(r *Handle) Element { return e }

type Toast struct {
	ID          string
	Title       string
	Description string
	Type        string
	Timeout     time.Duration
}

type Preferences struct {
	Dark         bool
	HighContrast bool
	TextScale    float32
}

func (c *Context) Preferences() Preferences {
	return Preferences{Dark: c.theme.Dark}
}

func (c *Context) Size() (float32, float32) { return 1380, 880 }

func (c *Context) AddToast(t Toast) string {
	tone := ToastInfo
	switch t.Type {
	case ToastSuccess:
		tone = ToastSuccess
	case ToastWarning:
		tone = ToastWarning
	case ToastError:
		tone = ToastError
	}
	c.AddToastTone(tone, t.Title, t.Description)
	return t.ID
}

func (c *Context) WriteClipboard(s string) {
	c.mu.Lock()
	c.clipboard = s
	headless := c.headless
	c.mu.Unlock()
	if headless {
		return // 无头测试无主循环，真实剪贴板会阻塞
	}
	mygo.Clipboard.WriteText(s)
}

func (c *Context) ReadClipboard() string {
	c.mu.Lock()
	if c.headless {
		defer c.mu.Unlock()
		return c.clipboard
	}
	c.mu.Unlock()
	text := mygo.Clipboard.ReadText()
	return text
}

type Key = ui.Key
type Modifiers = ui.Modifiers

var (
	Ctrl  = ui.Ctrl
	Cmd   = ui.Cmd
	Shift = ui.Shift
	Alt   = ui.Alt
)

const (
	KeyK      = ui.KeyK
	KeyF      = ui.KeyF
	KeyA      = ui.KeyA
	KeyEnter  = ui.KeyEnter
	KeyUp     = ui.KeyUp
	KeyDown   = ui.KeyDown
	KeyEscape = ui.KeyEscape
)

// Shortcut 注册快捷键并在触发后的重建中返回 true 一次。
func (c *Context) Shortcut(mods Modifiers, key Key) bool {
	k := "shortcut:" + itoa(int(mods)) + ":" + itoa(int(key))
	c.mu.Lock()
	registered := c.shortcuts[k]
	if !registered {
		c.shortcuts[k] = true
	}
	c.mu.Unlock()
	if !registered {
		ui.Shortcut(mods, key, func() {
			c.fireClicked(k)
		})
	}
	return c.wasClicked(k)
}

type FontFamily struct{ Name string }

var registeredFonts []FontFamily

func RegisterFont(data []byte, family string) error {
	registeredFonts = append(registeredFonts, FontFamily{Name: family})
	return nil
}

func FontFamilies() []FontFamily { return registeredFonts }

type Rotation struct{ Degrees float32 }

func (e Element) Transform(r Rotation) Element { return e }

func (e Element) TextShadow(x, y, blur float32, c Color) Element {
	return e
}

type Painter = ui.Painter

func (e Element) Draw(fn func(p *Painter, r Rect)) Element {
	e.el.Draw(fn)
	return e
}

func TextArea(c *Context, value *string) Element {
	return TextBox(c, value, TextBoxOptions{Multiline: true})
}

type Path = ui.Path
