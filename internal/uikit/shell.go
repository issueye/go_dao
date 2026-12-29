package uikit

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ShellOptions 对应旧 sidebar.ShellOptions 的使用面。
type ShellOptions struct {
	Title              string
	Width              float32
	Height             float32
	MinWidth           float32
	MinHeight          float32
	LeftWidth          float32
	LeftMinWidth       float32
	LeftMaxWidth       float32
	StateKey           string
	ContentTitle       func(c *Context)
	LeftToggleTrailing bool
	Theme              func(c *Context) *Theme
	Left               func(c *Context)
	Content            func(c *Context)
	Toasts             ToastOptions
}

type Shell struct {
	ctx    *Context
	window *mygo.Window
	opts   ShellOptions
}

func HeaderHeight(c *Context) float32 { return 52 }

// NewShell 创建主窗口：左侧栏 + 右内容 + Toast 层，
// 整树经 Context.View 在状态变化时重建。
func NewShell(opts ShellOptions) *Shell {
	ctx := NewContext(LightTheme())
	s := &Shell{ctx: ctx, opts: opts}
	view := ctx.View(func(c *Context) {
		if opts.Theme != nil {
			if t := opts.Theme(c); t != nil {
				c.theme = *t
			}
		}
		t := c.Theme()
		Row(c).Fill().Background(t.Background).Children(func() {
			Column(c).Width(opts.LeftWidth).FillHeight().
				Background(t.Surface).Children(func() {
				if opts.Left != nil {
					opts.Left(c)
				}
			})
			Divider(c)
			Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				if opts.Content != nil {
					opts.Content(c)
				}
			})
		})
		Toasts(c, opts.Toasts)
	})
	s.window = mygo.NewWindow(mygo.WindowOptions{
		Title:     opts.Title,
		Width:     int(opts.Width),
		Height:    int(opts.Height),
		MinWidth:  int(opts.MinWidth),
		MinHeight: int(opts.MinHeight),
		Content:   ui.View(view),
	})
	ctx.SetDispatch(func(fn func()) { s.window.Update(fn) })
	return s
}

func (s *Shell) Window() *mygo.Window { return s.window }
func (s *Shell) Context() *Context    { return s.ctx }
func (s *Shell) Invalidate()          { s.ctx.Invalidate() }
