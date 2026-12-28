// Package native 是去 Onevra 化第二步的 MyGo 1.0 原生组件层。
// 独立 module 先行验证（父 module 仍在 MyGo v0.11.1）；
// internal/app 视图层迁移完成后，本包内容并入 internal/uikit 并删除 go.mod。
package native

import (
	"github.com/egoist/mygo/ui"
)

// BadgeTone 与旧 uikit 常量同名，迁移时调用点零改动。
type BadgeTone int

const (
	BadgeNeutral BadgeTone = iota
	BadgeSuccess
	BadgeWarning
	BadgeDanger
)

func Text(s string) ui.Element { return ui.Text(s) }

func Badge(text string, tone BadgeTone) ui.Element {
	_ = tone // 1.0 原生 Badge 暂无 tone，皮肤令牌映射阶段补齐
	return ui.Badge(text)
}

func PrimaryButton(label string, onClick func()) ui.Element {
	return ui.PrimaryButton(label).OnClick(onClick)
}

func Button(label string, onClick func()) ui.Element {
	return ui.Button(label).OnClick(onClick)
}

func Checkbox(checked *ui.Signal[bool], label string) ui.Element {
	return ui.Checkbox(checked, label)
}

func Spinner() ui.Element { return ui.Spinner() }

func Tabs(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	return ui.Tabs(selected, labels...)
}

func Sidebar(selected *ui.Signal[string], fn func()) ui.Element {
	return ui.Sidebar(selected, fn)
}

func SidebarItem(id string, icon *ui.SVG, label string) ui.Element {
	return ui.SidebarItem(id, icon, label)
}

func Dialog(open *ui.Signal[bool], fn func(panel ui.Element)) {
	ui.Dialog(open, fn)
}

func TextInput(value *ui.Signal[string]) *ui.TextInputElement {
	return ui.TextInput(value)
}
