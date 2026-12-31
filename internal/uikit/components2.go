package uikit

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"
)

type SVG = ui.SVG

func Icon[T *ui.SVG | func() *ui.SVG](c *Context, source T) Element {
	var svg *ui.SVG
	switch v := any(source).(type) {
	case *ui.SVG:
		svg = v
	case func() *ui.SVG:
		if v != nil {
			svg = v()
		}
	}
	if svg == nil {
		return Box(c)
	}
	return c.wrap(ui.Icon(svg))
}

type TextBoxOptions struct {
	Multiline   bool
	ReadOnly    bool
	LeadingIcon *ui.SVG
	LeadingText string
	Password    bool
}

func TextBox(c *Context, value *string, options TextBoxOptions) Element {
	sig := c.StringSignal(value)
	var el ui.Element
	if options.Multiline {
		el = ui.TextArea(sig).Element
	} else {
		ti := ui.TextInput(sig)
		if options.Password {
			ti.Password(true)
		}
		el = ti.Element
	}
	if options.ReadOnly {
		el.ReadOnly(true)
	}
	if !options.Multiline {
		el.Style(style.Height(34))
	}
	e := c.wrap(el)
	e.FillWidth().MinWidth(0)
	e.key = c.nextKey()
	// 输入变化回写指针并触发重建（旧 Changed 语义）
	key := e.key
	el.OnChange(func() {
		if v := sig.Get(); *value != v {
			*value = v
			c.fireChanged(key)
		}
	})
	return e
}

// SelectParts 是真下拉：底层 MyGo 原生 ui.SelectNamed，点击打开
// 选项、点选回写。保持旧调用形态：Select(c,&val) 后
// Trigger.Label/FillWidth/Children、Popup 里 Item 收集选项、
// Trigger.Changed() 查变更。泛型值以 fmt.Sprint 编码为字符串选项，
// 显示名取 Item 的 Children 文本（Popup 抑制渲染捕获）。
type SelectParts[T comparable] struct {
	ctx      *Context
	selected *T
	Trigger  SelectTrigger
	items    []T
	labels   []string
	key      string
	sig      *ui.Signal[string]
	pending  bool // 信号已被用户改动、待 Popup 收集选项后回写指针
}

// SelectTrigger 包装原生下拉触发器。Children 保留调用方的自定义
// 显示文本并补下拉箭头（原生文本被替换，不重复显示）。
type SelectTrigger struct {
	Element
}

func (t SelectTrigger) Children(fn func()) SelectTrigger {
	ctx := t.ctx
	t.Element.Children(func() {
		fn()
		Text(ctx, "\u25be").SingleLine()
	})
	return t
}

func Select[T comparable](c *Context, selected *T) *SelectParts[T] {
	key := c.nextKey()
	encoded := fmt.Sprint(*selected)
	sig, userChanged := c.stringSignalKey(key, encoded)
	p := &SelectParts[T]{ctx: c, selected: selected, key: key, sig: sig, pending: userChanged}
	el := ui.SelectNamed(sig, func() []string {
		opts := make([]string, len(p.items))
		for i, it := range p.items {
			opts[i] = fmt.Sprint(it)
		}
		return opts
	}, func(v string) string {
		for i, it := range p.items {
			if fmt.Sprint(it) == v && i < len(p.labels) {
				return p.labels[i]
			}
		}
		return v
	})
	trig := c.wrap(el)
	trig.key = key
	p.Trigger = SelectTrigger{Element: trig}
	if c.onceHandler(key + ":select") {
		ctx := c
		ui.Watch(sig.Get, func(v, prev string) {
			if v != prev {
				ctx.fireChanged(key)
			}
		})
	}
	return p
}

func (p *SelectParts[T]) Item(value T, label ...string) Element {
	p.items = append(p.items, value)
	lbl := fmt.Sprint(value)
	if len(label) > 0 {
		lbl = label[0]
	}
	p.labels = append(p.labels, lbl)
	return Box(p.ctx)
}

// Popup 收集选项（抑制渲染，仅捕获显示文本），并把用户点选的
// 信号值回写指针。选项的实际弹出由原生下拉负责。
func (p *SelectParts[T]) Popup(build func(panel Element)) {
	p.ctx.suppress = true
	p.ctx.captured = nil
	build(Box(p.ctx))
	p.ctx.suppress = false
	if len(p.ctx.captured) == len(p.items) {
		p.labels = p.ctx.captured
	}
	if p.pending {
		v := p.sig.Peek()
		for _, it := range p.items {
			if fmt.Sprint(it) == v {
				*p.selected = it
				break
			}
		}
		p.ctx.stringSignalKeySync(p.key, fmt.Sprint(*p.selected))
		p.pending = false
	}
}

type TabsVariant int

const (
	TabsUnderline TabsVariant = iota
	TabsSegmented
)

type TabsParts struct {
	List Element
}

func Tabs(c *Context, selected *int, variant TabsVariant, labels ...string) TabsParts {
	sig := c.IntSignalKey(c.nextKey(), selected)
	var ch *ui.ChoiceElement
	if variant == TabsSegmented {
		ch = ui.Segmented(sig, labels...)
	} else {
		ch = ui.Tabs(sig, labels...)
	}
	ch.Element.OnChange(func() {
		if v := sig.Get(); *selected != v {
			*selected = v
			c.Invalidate()
		}
	})
	return TabsParts{List: c.wrap(ch.Element)}
}

type DialogOptions struct {
	DisableBackdropClose bool
	DisableEscapeClose   bool
	Label                string
	Inset                float32
}

func Dialog(c *Context, open *bool, options DialogOptions, build func(panel Element)) Element {
	sig := c.BoolSignal(open)
	// 内容必须建在原生 panel 上：panel 自带 MaxWidth/Padding，
	// 调用方的 panel.Width/Padding 也加在它身上才生效。旧实现
	// 丢弃 panel、自建 Column 设宽，内层比面板宽导致控件溢出。
	ui.Dialog(sig, func(panel ui.Element) {
		panel.Children(func() { build(c.wrap(panel)) })
	})
	return Box(c)
}

type DialogResult int

const (
	DialogNone DialogResult = iota
	DialogConfirmed
	DialogCancelled
)

type AlertDialogOptions struct {
	DialogOptions
	Title, Message            string
	ConfirmLabel, CancelLabel string
	HideCancel                bool
	// Key identifies this dialog's confirm/cancel buttons across rebuilds
	// (e.g. "machine:delete-confirm:<instanceID>"). Confirming an alert is
	// typically a destructive action, so it must not be matched by build
	// order (seq:N): a shape change between click and rebuild could
	// otherwise deliver another button's click to Confirm. When empty, a
	// key is derived from Label+Title.
	Key string
}

func AlertDialog(c *Context, open *bool, options AlertDialogOptions) DialogResult {
	result := DialogNone
	if !*open {
		return result
	}
	Dialog(c, open, options.DialogOptions, func(panel Element) {
		Column(c).Gap(c.Theme().Space(3)).Padding(c.Theme().Space(5)).Children(func() {
			Text(c, options.Title).FontSize(17).FontWeight(600)
			Text(c, options.Message).Wrap()
			Row(c).Gap(c.Theme().Space(2)).Justify(End).Children(func() {
				key := options.Key
				if key == "" {
					key = "alert:" + options.Label + ":" + options.Title
				}
				if !options.HideCancel {
					cancel := button(c, options.CancelLabel, ButtonSecondary).Key(key + ":cancel")
					if cancel.Clicked() {
						*open = false
						result = DialogCancelled
					}
				}
				confirm := button(c, options.ConfirmLabel, ButtonPrimary).Key(key + ":confirm")
				if confirm.Clicked() {
					*open = false
					result = DialogConfirmed
				}
			})
		})
	})
	return result
}

type ScrollAxes int

const (
	ScrollVertical ScrollAxes = iota
	ScrollHorizontal
	ScrollBoth
)

type ScrollViewOptions struct{ Axes ScrollAxes }

func ScrollView(c *Context, options ScrollViewOptions) Element {
	// 整树重建会丢滚动位置：按构建序绑定持久 ScrollState
	key := c.nextKey()
	c.mu.Lock()
	st, ok := c.scrolls[key]
	if !ok {
		st = ui.NewScrollState()
		c.scrolls[key] = st
	}
	c.mu.Unlock()
	return c.wrap(ui.ScrollView().TrackScroll(st))
}

type Orientation int

const (
	Horizontal Orientation = iota
	Vertical
)

type SplitOptions struct {
	Orientation Orientation
	FirstMin    float32
	SecondMin   float32
	Default     float32
}

type SplitControl struct{ Element }

func Split(c *Context, size *float32, first, second func(), options ...SplitOptions) *SplitControl {
	sig := ui.NewSignal(*size)
	sp := ui.Split(sig, first, second)
	sp.Element.OnChange(func() { *size = sig.Get() })
	return &SplitControl{Element: c.wrap(sp.Element)}
}

func (s *SplitControl) Fill() *SplitControl {
	s.Element.Fill()
	return s
}

type ToastPlacement int

const ToastBottomEnd ToastPlacement = iota

type ToastOptions struct {
	Placement ToastPlacement
	Inset     float32
}

type ToastTone = string

const (
	ToastInfo    ToastTone = "info"
	ToastSuccess ToastTone = "success"
	ToastWarning ToastTone = "warning"
	ToastError   ToastTone = "error"
)

// Toast 队列由 Context 持有，Toasts 渲染。
type toastItem struct {
	tone  ToastTone
	title string
	body  string
	at    time.Time
}

func (c *Context) AddToastTone(tone ToastTone, title, body string) {
	c.mu.Lock()
	c.toasts = append(c.toasts, toastItem{tone, title, body, time.Now()})
	// 到期自动移除并刷新，避免永久遮挡
	time.AfterFunc(5*time.Second, func() {
		c.mu.Lock()
		kept := c.toasts[:0]
		for _, it := range c.toasts {
			if time.Since(it.at) < 5*time.Second {
				kept = append(kept, it)
			}
		}
		c.toasts = kept
		c.mu.Unlock()
		c.Invalidate()
	})
	if len(c.toasts) > 5 {
		c.toasts = c.toasts[len(c.toasts)-5:]
	}
	c.mu.Unlock()
	c.Invalidate()
}

func Toasts(c *Context, options ...ToastOptions) Element {
	c.mu.Lock()
	items := append([]toastItem{}, c.toasts...)
	c.mu.Unlock()
	if len(items) == 0 {
		return Box(c)
	}
	col := Column(c).Gap(c.Theme().Space(2))
	col.el.IgnoreInput(true)
	return col.Children(func() {
		for _, it := range items {
			b := Box(c).Background(c.Theme().Inverse).Radius(8)
			b.el.PassThrough(true)
			b.
				Padding(c.Theme().Space(3)).Children(func() {
				Column(c).Gap(2).Children(func() {
					Text(c, it.title).TextColor(c.Theme().InverseText).FontWeight(600)
					if it.body != "" {
						Text(c, it.body).TextColor(c.Theme().InverseText).Wrap()
					}
				})
			})
		}
	})
}

func Sidebar(c *Context) Element { return Column(c) }

func SidebarSection(c *Context, label string, fn func()) Element {
	return Column(c).Gap(2).Children(func() {
		Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
		if fn != nil {
			fn()
		}
	})
}

func SidebarItemWithSlots(c *Context, label string, selected bool,
	leading, trailing func(c *Context, size float32)) Element {
	e := ButtonBase(c)
	e.FillWidth()
	if selected {
		e.Background(c.Theme().SurfacePressed)
	}
	e.Children(func() {
		Row(c).AlignItems(Center).Gap(c.Theme().Space(2)).Padding(c.Theme().Space(2)).Children(func() {
			if leading != nil {
				leading(c, 18)
			}
			Text(c, label).SingleLine()
			Spacer(c)
			if trailing != nil {
				trailing(c, 18)
			}
		})
	})
	return e
}

func Tooltip(c *Context, anchor Element, text string) Element {
	anchor.Tooltip(text)
	return anchor
}
