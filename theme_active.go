package main

import "github.com/egoist/mygo/ui"

// The native shell and the headless harnesses both install a frame's theme
// through these methods, so the selected skin and the appearance preference
// take effect everywhere the same way.

func (a *app) currentSkinID() string {
	if skinValid(a.state.Skin) {
		return a.state.Skin
	}
	return "paper"
}

// currentTheme returns the MyGo theme for the active skin. dark is the
// frame's light/dark state from mygo.Theme.SetSource; single-palette skins
// override it with their fixed appearance inside skinTheme.
func (a *app) currentTheme(c *ui.Context) *ui.Theme {
	def := skinByID(a.currentSkinID())
	activeSkinPtr.Store(def)
	return skinTheme(def, c.Theme().Dark, c.Preferences())
}

// themeForFrame fits sidebar.ShellOptions.Theme: Shell installs the result
// before building its own surfaces and every Vessel widget.
func (a *app) themeForFrame(c *ui.Context) *ui.Theme { return a.currentTheme(c) }

// applyTheme installs the active skin for a frame built by the headless
// testers.
func (a *app) applyTheme(c *ui.Context) { c.SetTheme(a.currentTheme(c)) }

// effectiveAppearance is the light/dark setting the native window chrome
// should draw in: a single-palette skin dictates its own, otherwise the
// user's saved preference (system follows the desktop).
func (a *app) effectiveAppearance() string {
	if fixed := skinByID(a.currentSkinID()).fixed(); fixed != "" {
		return fixed
	}
	switch a.state.Appearance {
	case "light", "dark":
		return a.state.Appearance
	default:
		return "system"
	}
}

// syncNativeAppearance tells MyGo's theme source what the active skin needs.
// Tests leave the setter nil and their Tester drives the frame directly.
func (a *app) syncNativeAppearance() {
	if a.setTheme != nil {
		a.setTheme(a.effectiveAppearance())
	}
}

// setSkin chooses a built-in skin for the workspace. The choice is saved
// with the workspace, applied to the native window's light/dark state when
// the pack keeps one appearance, and the frame is redrawn immediately.
func (a *app) setSkin(id string) {
	if !skinValid(id) {
		return
	}
	a.state.Skin = id
	a.saveState()
	a.syncNativeAppearance()
	a.refresh()
}
