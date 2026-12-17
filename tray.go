package main

import (
	_ "embed"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo"
)

// trayIconPNG is the Vessel mark at 32x32 RGBA for the Windows notification
// area and macOS/Linux menu bars. Keeping it embedded means the tray does
// not depend on the executable's working directory.
//
//go:embed resources/tray.png
var trayIconPNG []byte

// trayController owns the notification-area icon and keeps its native menu
// in step with the workspace. Menus are built on the main thread from app
// state; a native menu item cannot be changed after it is snapshotted, so a
// changed signature installs a fresh Menu with fresh callbacks.
type trayController struct {
	app       *app
	tray      *mygo.Tray
	signature string
	tooltip   string
}

func (a *app) setupTray() {
	if a.win == nil {
		return
	}
	c := &trayController{app: a}
	if err := c.start(); err != nil {
		log.Printf("Vessel: 系统托盘不可用，关闭窗口将退出应用: %v", err)
		return
	}
	a.tray = c
}

func (c *trayController) start() error {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "vessel",
		Icon:    trayIconPNG,
		ToolTip: "Vessel",
	})
	if err != nil {
		return err
	}
	c.tray = tray
	c.app.win.OnClose(func(e *mygo.CloseEvent) {
		if c.app.quitting {
			return
		}
		// The tray keeps Vessel and its running instances alive; 「退出 Vessel」
		// in the tray menu performs the real quit.
		e.PreventDefault()
		c.app.win.Hide()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		tray.Destroy()
	})
	c.sync()
	return nil
}

func (a *app) syncTray() {
	if a.tray != nil {
		a.tray.sync()
	}
}

func (c *trayController) sync() {
	if c == nil || c.tray == nil || c.app == nil {
		return
	}
	signature := c.app.traySignature()
	if signature == c.signature {
		return
	}
	running := c.app.runningCount()
	tooltip := fmt.Sprintf("Vessel · %d 个实例运行中", running)
	if running == 0 {
		tooltip = "Vessel · 没有运行中的实例"
	}
	c.tray.SetMenu(mygo.NewMenu(c.buildItems()))
	if tooltip != c.tooltip {
		c.tray.SetToolTip(tooltip)
		c.tooltip = tooltip
	}
	c.signature = signature
}

// traySignature covers everything the tray menu or tooltip displays. It is
// cheap enough to call from refresh and prevents resetting the native menu
// on unrelated repaint-only refreshes.
func (a *app) traySignature() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d/%d", a.runningCount(), len(a.state.Machines))
	for i := range a.state.Machines {
		m := &a.state.Machines[i]
		fmt.Fprintf(&b, "|%s:%s:%s:%t:%t", m.ID, m.Name, m.IPAddress, a.engine.Running(m.ID), a.machineBusy(m.ID))
	}
	return b.String()
}

// buildItems is the complete tray menu. Every action runs on the main (UI)
// thread, so it uses the same app methods as clicks in the main window.
func (c *trayController) buildItems() []*mygo.MenuItem {
	a := c.app
	running := a.runningCount()
	items := []*mygo.MenuItem{
		{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showMainWindow()
		}},
		{Label: "新建 Linux…", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showMainWindow()
			a.openCreateDialog()
		}},
		mygo.Separator(),
	}
	status := fmt.Sprintf("%d 个实例运行中 · 共 %d 个", running, len(a.state.Machines))
	if running == 0 {
		status = fmt.Sprintf("没有运行中的实例 · 共 %d 个", len(a.state.Machines))
	}
	items = append(items, &mygo.MenuItem{Label: status, Disabled: true})
	if len(a.state.Machines) == 0 {
		items = append(items, &mygo.MenuItem{Label: "还没有 Linux 实例", Disabled: true})
	}
	for i := range a.state.Machines {
		m := a.state.Machines[i]
		isRunning := a.engine.Running(m.ID)
		busy := a.machineBusy(m.ID)
		state := "已停止"
		if isRunning {
			state = "运行中"
		}
		if busy {
			state = "处理中…"
		}
		label := m.Name + "  ·  " + state
		if m.IPAddress != "" {
			label += "  ·  " + m.IPAddress
		}
		id := m.ID
		submenu := []*mygo.MenuItem{
			{Label: "打开详情", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.openFromTray(id, machineTabOverview)
			}},
		}
		if isRunning {
			submenu = append(submenu,
				&mygo.MenuItem{Label: "连接终端", Click: func(*mygo.MenuItem, *mygo.Window) {
					a.openFromTray(id, machineTabTerminal)
				}},
				&mygo.MenuItem{Label: "重启实例", Disabled: busy, Click: func(*mygo.MenuItem, *mygo.Window) {
					a.restartMachine(id)
				}},
				&mygo.MenuItem{Label: "停止实例", Disabled: busy, Click: func(*mygo.MenuItem, *mygo.Window) {
					a.stopMachine(id)
				}},
			)
		} else {
			submenu = append(submenu, &mygo.MenuItem{Label: "启动实例", Disabled: busy, Click: func(*mygo.MenuItem, *mygo.Window) {
				a.startMachine(id)
			}})
		}
		submenu = append(submenu[:1], append([]*mygo.MenuItem{mygo.Separator()}, submenu[1:]...)...)
		items = append(items, &mygo.MenuItem{Label: label, Submenu: submenu})
	}
	items = append(items, mygo.Separator(),
		&mygo.MenuItem{Label: "退出 Vessel", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.quitFromTray()
		}},
	)
	return items
}

// showMainWindow restores, shows and focuses the one main window. It is used
// by tray actions and by a second launch forwarded through the single
// instance lock.
func (a *app) showMainWindow() {
	if a.win == nil {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
}

func (a *app) openFromTray(machineID string, tab int) {
	a.showMainWindow()
	a.openMachine(machineID, tab)
}

func (a *app) quitFromTray() {
	a.quitting = true
	mygo.App.Quit()
}
