package uikit

import (
	"image"
	"time"

	"github.com/egoist/mygo/ui"
)

// Tester 兼容旧 ui.Tester：以即时模式视图函数驱动 1.0 无头测试器。
type Tester struct {
	inner *ui.Tester
	ctx   *Context
}

func NewTester(build func(c *Context), width, height float32) *Tester {
	ctx := NewContext(LightTheme())
	ctx.headless = true
	return &Tester{
		inner: ui.NewTester(ctx.View(build), width, height),
		ctx:   ctx,
	}
}

func (t *Tester) Close() { t.inner.Close() }
func (t *Tester) Frame() {
	// 旧 Tester 每帧重跑视图；兼容层以版本信号重建
	t.ctx.Invalidate()
	t.inner.Frame()
}
func (t *Tester) Advance(d time.Duration) {
	t.ctx.Invalidate()
	t.inner.Advance(d)
}
func (t *Tester) Click(s string) error {
	if err := t.inner.Click(s); err == nil {
		return nil
	} else {
		// 目标在滚动视口外时模拟用户滚动后重试
		for i := 0; i < 6; i++ {
			t.inner.Scroll(ui.Point{X: 800, Y: 500}, 0, 240)
			t.Frame()
			if err := t.inner.Click(s); err == nil {
				return nil
			}
		}
		return err
	}
}
func (t *Tester) HasText(s string) bool { return t.inner.HasText(s) }
func (t *Tester) Texts() []string       { return t.inner.Texts() }
func (t *Tester) Type(s string)         { t.inner.Type(s) }
func (t *Tester) Key(mods Modifiers, key Key) {
	t.inner.Key(mods, key)
}
func (t *Tester) SetSize(w, h float32) { t.inner.Resize(w, h) }
func (t *Tester) SetDark(dark bool) {
	th := LightTheme()
	if dark {
		th = DarkTheme()
	}
	t.ctx.SetTheme(&th)
	t.inner.Frame()
}
func (t *Tester) FramePending() bool { return false }
func (t *Tester) Clipboard() string  { return t.ctx.ReadClipboard() }
func (t *Tester) Image() image.Image {
	// 1.0 Tester 无截图 API，返回占位图（视觉测试降级，见差异清单）
	return image.NewRGBA(image.Rect(0, 0, 2, 2))
}
func (t *Tester) Context() *Context { return t.ctx }

func (t *Tester) Find(s string) (Rect, bool) { return t.inner.Find(s) }
