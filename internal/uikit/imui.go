package uikit

import (
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 即时模式兼容层：旧视图代码以 func(c *Context) 逐帧构建、
// 用 Clicked()/Changed() 轮询事件。本层把整棵视图放进
// ui.Dynamic，状态变化（Invalidate）时重建；点击先记录、
// 触发重建，Clicked() 在重建中返回 true 一次，
// 使旧的「构建即处理事件」写法保持成立。

type Context struct {
	version *ui.Signal[int]
	theme   Theme

	mu         sync.Mutex
	clicked    map[string]bool
	changed    map[string]bool
	seq        int
	bools      map[*bool]*ui.Signal[bool]
	boolLast   map[*bool]bool
	strings    map[*string]*ui.Signal[string]
	stringLast map[*string]string
	ints       map[*int]*ui.Signal[int]
	intLast    map[*int]int
	intByKey   map[string]*ui.Signal[int]
	selByKey   map[string]*ui.Signal[string]
	selKeyVal  map[string]string
	intKeyVal  map[string]int
	toasts     []toastItem
	scrolls    map[string]*ui.ScrollState
	headless   bool
	clipboard  string
	shortcuts  map[string]bool
	handlers   map[string]bool
	building   bool
	dirty      bool
	consumed   int          // 本帧构建中被消费的点击/变更数
	dispatch   func(func()) // UI 线程投递（Shell 注入），串行化重建
	buildMu    sync.Mutex   // 串行化构建，防后台触发与帧构建并发
	suppress   bool
	captured   []string
	builds     int
}

func NewContext(t Theme) *Context {
	return &Context{
		version:    ui.NewSignal(0),
		theme:      t,
		clicked:    map[string]bool{},
		changed:    map[string]bool{},
		bools:      map[*bool]*ui.Signal[bool]{},
		boolLast:   map[*bool]bool{},
		strings:    map[*string]*ui.Signal[string]{},
		stringLast: map[*string]string{},
		ints:       map[*int]*ui.Signal[int]{},
		intLast:    map[*int]int{},
		intByKey:   map[string]*ui.Signal[int]{},
		selByKey:   map[string]*ui.Signal[string]{},
		selKeyVal:  map[string]string{},
		intKeyVal:  map[string]int{},
		shortcuts:  map[string]bool{},
		handlers:   map[string]bool{},
		scrolls:    map[string]*ui.ScrollState{},
	}
}

// View 返回保留式根视图：每次 Invalidate 后重跑 build。
func (c *Context) View(build func(c *Context)) func() {
	return func() {
		ui.Dynamic(func() {
			_ = c.version.Get()
			c.buildMu.Lock()
			c.mu.Lock()
			c.seq = 0
			c.building = true
			c.dirty = false
			c.consumed = 0
			c.mu.Unlock()
			build(c)
			c.mu.Lock()
			c.building = false
			// 点击处理在构建中途改状态：处理点之前构建的元素仍是旧状态，
			// 且旧代码的 refresh 只重绘不重建，界面看起来没生效、要再点一次。
			// 消费过事件就自动再重建一帧（下一帧 clicked 已清空，不会循环）。
			dirty := c.dirty || c.consumed > 0
			c.clicked = map[string]bool{}
			c.changed = map[string]bool{}
			c.mu.Unlock()
			c.buildMu.Unlock()
			if dirty {
				c.version.Update(func(v int) int { return v + 1 })
			}
		})
	}
}

// SetDispatch 注入 UI 线程投递函数。后台 goroutine（Toast 到期、异步动作）
// 直接改 version 会与正在进行的构建竞态，破坏 Dynamic 栈
// （偶发 panic / 点击丢失），故重建统一投递到 UI 线程串行执行。
func (c *Context) SetDispatch(fn func(func())) { c.dispatch = fn }

func (c *Context) Invalidate() {
	c.mu.Lock()
	if c.building {
		c.dirty = true
		c.mu.Unlock()
		return
	}
	dispatch := c.dispatch
	c.mu.Unlock()
	bump := func() { c.version.Update(func(v int) int { return v + 1 }) }
	if dispatch != nil {
		dispatch(bump)
		return
	}
	bump()
}

func (c *Context) Theme() *Theme { return &c.theme }

func (c *Context) SetTheme(t *Theme) {
	// 构建中调用（applyTheme 每帧）不触发重建，主题即时生效
	c.theme = *t
}

// nextKey 为无显式 Key 的可点击元素分配构建序键。
// 视图结构稳定时键稳定；结构变化时可能错位，重要按钮应显式 Key。
func (c *Context) nextKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	return "seq:" + itoa(c.seq)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (c *Context) fireClicked(key string) {
	c.mu.Lock()
	c.clicked[key] = true
	c.mu.Unlock()
	c.Invalidate()
}

func (c *Context) wasClicked(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.clicked[key] && c.building {
		c.consumed++
	}
	return c.clicked[key]
}

func (c *Context) fireChanged(key string) {
	c.mu.Lock()
	c.changed[key] = true
	c.mu.Unlock()
	c.Invalidate()
}

func (c *Context) wasChanged(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.changed[key] && c.building {
		c.consumed++
	}
	return c.changed[key]
}

// Element 包装保留式 ui.Element，提供旧链式 API。
type Element struct {
	ctx     *Context
	el      ui.Element
	key     string
	capture bool // 抑制渲染时仅执行 Children 回调以捕获文本
}

func (c *Context) wrap(el ui.Element) Element {
	if c.suppress {
		return Element{ctx: c, capture: true}
	}
	return Element{ctx: c, el: el}
}

func (e Element) Valid() bool { return e.el.Valid() }

// Real 暴露底层元素，供骨架代码使用。
func (e Element) Real() ui.Element { return e.el }

func (e Element) Children(fn func()) Element {
	if e.capture {
		fn()
		return e
	}
	e.el.Children(fn)
	return e
}

func (e Element) Key(key any) Element {
	if s, ok := key.(string); ok {
		// Clickable 可能已用构建序键登记处理器；显式 Key 后重绑，
		// 否则 Clicked() 查新键永远为假（如快捷命令按钮）。
		if e.key != "" && e.key != s {
			ctx := e.ctx
			e.el.OnClick(func() { ctx.fireClicked(s) })
		}
		e.key = s
	}
	return e
}

func (e Element) clickKey() string {
	if e.key != "" {
		return e.key
	}
	return e.ctx.nextKey()
}

// Clickable 把元素变为可点击并登记 Clicked 轮询。
// 旧 ButtonBase/按钮组件在构建时调用，视图随后查 Clicked()。
func (e *Element) Clickable() {
	k := e.clickKey()
	e.key = k
	ctx := e.ctx
	e.el.OnClick(func() { ctx.fireClicked(k) })
}

func (e Element) Clicked() bool {
	if e.key == "" {
		return false
	}
	return e.ctx.wasClicked(e.key)
}

func (e Element) Changed() bool {
	if e.key == "" {
		return false
	}
	return e.ctx.wasChanged(e.key)
}

func (e Element) Submitted() bool { return e.Changed() }
func (e Element) Hovered() bool   { return false }
func (e Element) Pressed() bool   { return false }
func (e Element) IsDisabled() bool {
	return false
}

func (e Element) Disabled(d bool) Element {
	e.el.Disabled(d)
	return e
}

func (e Element) Label(s string) Element {
	e.el.Label(s)
	return e
}

func (e Element) Tooltip(s string) Element {
	e.el.Tooltip(s)
	return e
}

func (e Element) style(attrs ...style.Attr) Element {
	e.el.Style(attrs...)
	return e
}

// 布局与样式链式方法（映射 style 包）
func (e Element) Gap(v float32) Element        { return e.style(style.Gap(v)) }
func (e Element) Padding(v ...float32) Element { return e.style(style.Padding(v[0], v[1:]...)) }
func (e Element) Margin(v ...float32) Element  { return e.style(style.Margin(v[0], v[1:]...)) }
func (e Element) Width(v float32) Element      { return e.style(style.Width(v)) }
func (e Element) Height(v float32) Element     { return e.style(style.Height(v)) }
func (e Element) MinWidth(v float32) Element   { return e.style(style.MinWidth(v)) }
func (e Element) MinHeight(v float32) Element  { return e.style(style.MinHeight(v)) }
func (e Element) MaxWidth(v float32) Element   { return e.style(style.MaxWidth(v)) }
func (e Element) Grow(f float32) Element       { return e.style(style.Grow(f)) }
func (e Element) Shrink(f float32) Element     { return e.style(style.Shrink(f)) }
func (e Element) FillWidth() Element           { return e.style(style.Width(style.Fill)) }
func (e Element) FillHeight() Element          { return e.style(style.Height(style.Fill)) }
func (e Element) Fill() Element {
	return e.style(style.Width(style.Fill), style.Height(style.Fill))
}
func (e Element) Size(w, h float32) Element {
	return e.style(style.Width(w), style.Height(h))
}
func (e Element) Radius(r ...float32) Element {
	return e.style(style.Radius(r[0], r[1:]...))
}
func (e Element) Background(c Color) Element {
	return e.style(style.Background(c))
}
func (e Element) TextColor(c Color) Element {
	return e.style(style.TextColor(c))
}
func (e Element) Border(width float32, c Color) Element {
	return e.style(style.BorderWidth(width), style.BorderColor(c))
}
func (e Element) FontSize(v float32) Element { return e.style(style.FontSize(v)) }
func (e Element) FontWeight(w int) Element   { return e.style(style.FontWeight(w)) }
func (e Element) Font(family string) Element { return e.style(style.Font(family)) }
func (e Element) LetterSpacing(v float32) Element {
	return e.style(style.LetterSpacing(v))
}
func (e Element) LineHeight(m float32) Element { return e.style(style.LineHeight(m)) }
func (e Element) AlignItems(a Align) Element   { return e.style(style.Align(a.styleAlign())) }
func (e Element) Justify(a Align) Element      { return e.style(style.Justify(a.styleAlign())) }
func (e Element) TextAlign(a Align) Element    { return e.style(style.TextAlign(a.styleAlign())) }
func (e Element) Center() Element {
	return e.style(style.Align(style.Center), style.Justify(style.Center))
}
func (e Element) Wrap() Element       { return e.style(style.Wrap(true)) }
func (e Element) SingleLine() Element { return e.style(style.SingleLine(true)) }
func (e Element) Ellipsis(s string) Element {
	return e.style(style.Ellipsis(s))
}
func (e Element) Clip() Element { return e.style(style.Overflow(style.Clip)) }
func (e Element) Selectable() Element {
	return e
}
func (e Element) Placeholder(s string) Element {
	e.el.Placeholder(s)
	return e
}
func (e Element) Error(msg string) Element {
	if msg != "" {
		e.el.Error(msg)
	}
	return e
}
func (e Element) AutoFocus() Element {
	e.el.AutoFocus()
	return e
}
func (e Element) Focus() Element {
	e.el.Focus()
	return e
}
func (e Element) Shadow(x, y, blur, spread float32, c Color) Element {
	return e.style(style.Shadow(style.BoxShadow{
		X: x, Y: y, Blur: blur, Spread: spread, Color: c,
	}))
}

// 容器构造（旧 ui.Column(c) 形式）
func Column(c *Context) Element { return c.wrap(ui.Column()) }
func Row(c *Context) Element    { return c.wrap(ui.Row()) }
func Box(c *Context) Element    { return c.wrap(ui.Box()) }
func Spacer(c *Context) Element { return c.wrap(ui.Spacer()) }
func Divider(c *Context) Element {
	return c.wrap(ui.Divider())
}
func ButtonBase(c *Context) Element {
	e := c.wrap(ui.ButtonBase())
	e.Clickable()
	return e
}

// 指针状态与信号双向同步：旧代码传 *bool/*string/*int，
// 本层为每个指针持有持久信号，重建时互相同步。
func (c *Context) BoolSignal(p *bool) *ui.Signal[bool] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.bools[p]; ok {
		// 同 IntSignal：仅指针被外部改动时覆盖信号，否则保留
		// 用户在控件上的切换并回写指针（否则点击被重建还原）。
		ui.Untrack(func() bool {
			if *p != c.boolLast[p] {
				s.Set(*p)
			} else {
				*p = s.Get()
			}
			c.boolLast[p] = *p
			return true
		})
		return s
	}
	s := ui.NewSignal(*p)
	c.bools[p] = s
	c.boolLast[p] = *p
	return s
}

func (c *Context) StringSignal(p *string) *ui.Signal[string] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.strings[p]; ok {
		ui.Untrack(func() bool {
			if *p != c.stringLast[p] {
				s.Set(*p)
			} else {
				*p = s.Get()
			}
			c.stringLast[p] = *p
			return true
		})
		return s
	}
	s := ui.NewSignal(*p)
	c.strings[p] = s
	c.stringLast[p] = *p
	return s
}

func (c *Context) IntSignal(p *int) *ui.Signal[int] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.ints[p]; ok {
		// 仅当指针值被外部改动（与上次同步值不同）时才覆盖信号，
		// 否则保留用户在控件上的选择并回写指针。
		ui.Untrack(func() bool {
			if *p != c.intLast[p] {
				s.Set(*p)
			} else {
				*p = s.Get()
			}
			c.intLast[p] = *p
			return true
		})
		return s
	}
	s := ui.NewSignal(*p)
	c.ints[p] = s
	c.intLast[p] = *p
	return s
}

// Wrap 把 1.0 原生元素（如终端插件视图）纳入兼容层。
func Wrap(c *Context, el ui.Element) Element { return c.wrap(el) }

// onceHandler 保证同一键的 OnChange 只注册一次（重建不累积）。
func (c *Context) onceHandler(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.handlers[key] {
		return false
	}
	c.handlers[key] = true
	return true
}

// IntSignalKey 按构建序键持有信号（局部变量指针每帧可能变化时用）。
func (c *Context) IntSignalKey(key string, p *int) *ui.Signal[int] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.intByKey[key]; ok {
		ui.Untrack(func() bool {
			if *p != c.intKeyVal[key] {
				s.Set(*p)
			} else {
				*p = s.Get()
			}
			c.intKeyVal[key] = *p
			return true
		})
		return s
	}
	s := ui.NewSignal(*p)
	c.intByKey[key] = s
	c.intKeyVal[key] = *p
	return s
}

// stringSignalKey 按构建序键持有字符串信号（Select 用：局部变量
// 指针每帧可能变化，值以编码字符串同步，last 值防覆盖用户选择）。
func (c *Context) stringSignalKey(key, encoded string) (*ui.Signal[string], bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.selByKey[key]; ok {
		userChanged := false
		ui.Untrack(func() bool {
			if encoded != c.selKeyVal[key] {
				s.Set(encoded)
				c.selKeyVal[key] = encoded
			} else if s.Get() != encoded {
				userChanged = true
			}
			return true
		})
		return s, userChanged
	}
	s := ui.NewSignal(encoded)
	c.selByKey[key] = s
	c.selKeyVal[key] = encoded
	return s, false
}

// stringSignalKeySync 记录 Select 已把信号值回写指针。
func (c *Context) stringSignalKeySync(key, encoded string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.selKeyVal[key] = encoded
}
