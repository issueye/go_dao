package uikit

import "github.com/egoist/mygo/ui"

// 组件层：旧 components.* 签名（首参 *Context），原生 1.0 实现。

func Text(c *Context, s string) Element {
	if c.suppress {
		c.captured = append(c.captured, s)
		return Element{ctx: c}
	}
	return c.wrap(ui.Text(s))
}

type BadgeTone int

const (
	BadgeNeutral BadgeTone = iota
	BadgeSuccess
	BadgeWarning
	BadgeDanger
)

type BadgeOptions struct {
	Tone BadgeTone
	Icon *ui.SVG
}

func Badge(c *Context, text string, opts ...BadgeOptions) Element {
	return c.wrap(ui.Badge(text))
}

type ButtonVariant int

const (
	ButtonPrimary ButtonVariant = iota
	ButtonSecondary
	ButtonGhost
	ButtonOutline
)

func button(c *Context, label string, variant ButtonVariant) Element {
	var el ui.Element
	if variant == ButtonPrimary {
		el = ui.PrimaryButton(label)
	} else {
		el = ui.Button(label)
	}
	e := c.wrap(el)
	e.Clickable()
	return e
}

func Spinner(c *Context, variant ...SpinnerVariant) Element {
	return c.wrap(ui.Spinner())
}

type SpinnerVariant int

const SpinnerRing SpinnerVariant = iota

func Progress(c *Context, value float64) Element {
	return c.wrap(ui.ProgressBar(value))
}

func Checkbox(c *Context, checked *bool, label string) Element {
	sig := c.BoolSignal(checked)
	// 不挂 Clickable：OnClick 会覆盖控件内部的切换处理，
	// 导致勾选点不动；调用方也不查它的 Clicked()。
	e := c.wrap(ui.Checkbox(sig, label))
	// 重建时把信号回写指针；点击后重建使新值生效
	*checked = ui.Untrack(sig.Get)
	return e
}

func Switch(c *Context, on *bool, label string) Element {
	sig := c.BoolSignal(on)
	e := c.wrap(ui.Switch(sig, label))
	*on = ui.Untrack(sig.Get)
	return e
}
