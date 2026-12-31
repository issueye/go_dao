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

// SelectParts 简化版下拉：触发器显示当前值，选项以按钮列呈现。
// 完整弹出层行为在视图迁移批次细化。
type SelectParts[T comparable] struct {
	ctx      *Context
	selected *T
	Trigger  Element
	items    []T
	labels   []string
}

func Select[T comparable](c *Context, selected *T) *SelectParts[T] {
	p := &SelectParts[T]{ctx: c, selected: selected}
	p.Trigger = button(c, "", ButtonOutline)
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

func (p *SelectParts[T]) Popup(build func(panel Element)) {
	// 抑制模式收集选项标签（不渲染）；触发器点击循环切换选项
	p.ctx.suppress = true
	p.ctx.captured = nil
	build(Box(p.ctx))
	p.ctx.suppress = false
	if len(p.ctx.captured) == len(p.items) {
		p.labels = p.ctx.captured
	}
	if p.Trigger.Clicked() && len(p.items) > 0 {
		idx := 0
		for i, it := range p.items {
			if it == *p.selected {
				idx = i
			}
		}
		*p.selected = p.items[(idx+1)%len(p.items)]
		p.ctx.fireChanged(p.Trigger.key)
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
	ui.Dialog(sig, func(panel ui.Element) {
		col := ui.Column()
		col.Children(func() { build(c.wrap(col)) })
		_ = panel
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
		panel.Children(func() {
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
