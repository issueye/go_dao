// Package sidebar 转发侧边栏骨架（去 Onevra 化边界层，见 internal/uikit）。
package sidebar

import onevra "github.com/oneo-me/onevra/source/shells/sidebar"

type ShellOptions = onevra.ShellOptions

var (
	HeaderHeight = onevra.HeaderHeight
	NewShell     = onevra.NewShell
)
