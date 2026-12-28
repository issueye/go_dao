// Package uikit 是 Vessel 的 UI 组件兼容边界层。
//
// 去 Onevra 化第一步：internal/app 只依赖本包，不再直接 import Onevra；
// 本包当前以类型/变量别名转发 Onevra 实现，行为不变。
// 第二步把本包内部换成 MyGo 1.0 原生实现，调用点零改动。
package uikit

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

// 类型别名
type (
	AlertDialogOptions = components.AlertDialogOptions
	BadgeOptions       = components.BadgeOptions
	BadgeTone          = components.BadgeTone
	ButtonVariant      = components.ButtonVariant
	DialogOptions      = components.DialogOptions
	ScrollViewOptions  = components.ScrollViewOptions
	SplitOptions       = components.SplitOptions
	TextBoxOptions     = components.TextBoxOptions
	ToastOptions       = components.ToastOptions
	DialogResult       = components.DialogResult
	SpinnerVariant     = components.SpinnerVariant
	TabsVariant        = components.TabsVariant
)

// 常量转发
const (
	BadgeDanger     = components.BadgeDanger
	BadgeNeutral    = components.BadgeNeutral
	BadgeSuccess    = components.BadgeSuccess
	BadgeWarning    = components.BadgeWarning
	ButtonGhost     = components.ButtonGhost
	ButtonOutline   = components.ButtonOutline
	ButtonPrimary   = components.ButtonPrimary
	ButtonSecondary = components.ButtonSecondary
	DialogCancelled = components.DialogCancelled
	DialogConfirmed = components.DialogConfirmed
	SpinnerRing     = components.SpinnerRing
	TabsSegmented   = components.TabsSegmented
	TabsUnderline   = components.TabsUnderline
	ToastBottomEnd  = components.ToastBottomEnd
	ToastError      = components.ToastError
	ToastInfo       = components.ToastInfo
	ToastSuccess    = components.ToastSuccess
	ToastWarning    = components.ToastWarning
)

// 函数转发
var (
	AlertDialog          = components.AlertDialog
	Badge                = components.Badge
	Checkbox             = components.Checkbox
	Dialog               = components.Dialog
	Progress             = components.Progress
	ScrollView           = components.ScrollView
	Sidebar              = components.Sidebar
	SidebarItemWithSlots = components.SidebarItemWithSlots
	SidebarSection       = components.SidebarSection
	Spinner              = components.Spinner
	Split                = components.Split
	Switch               = components.Switch
	Tabs                 = components.Tabs
	Text                 = components.Text
	TextBox              = components.TextBox
	Toasts               = components.Toasts
	Tooltip              = components.Tooltip
)

// SelectParts 是 Select 的链式构建器（泛型类型别名）。
type SelectParts[T comparable] = components.SelectParts[T]

// Icon 转发泛型图标组件。
func Icon[T *ui.SVG | func() *ui.SVG](c *ui.Context, source T) ui.Element {
	return components.Icon(c, source)
}

// Select 转发泛型下拉组件。
func Select[T comparable](c *ui.Context, selected *T) *SelectParts[T] {
	return components.Select(c, selected)
}
