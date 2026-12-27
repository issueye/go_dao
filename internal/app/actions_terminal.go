package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func terminalAlive(t *terminal.Terminal) bool {
	if t == nil {
		return false
	}
	select {
	case <-t.Done():
		return false
	default:
		return true
	}
}

// dropTerminalSession ends every terminal tab of the machine and their
// go-linux PTYs. The epoch makes in-flight connect callbacks harmless.
func (a *app) dropTerminalSession(id string) {
	a.sessionEpoch[id]++
	mt := a.terms[id]
	if mt == nil {
		return
	}
	for _, ts := range mt.tabs {
		if ts.term != nil {
			t := ts.term
			ts.term = nil
			_ = t.Close()
		}
	}
}

// newTerminalTab opens another shell tab on the machine and connects it.
func (a *app) newTerminalTab(id string) {
	mt := a.termTabs(id)
	if len(mt.tabs) >= 8 {
		a.toast(components.ToastWarning, "终端标签已达上限", "每台实例最多同时打开 8 个终端标签。")
		return
	}
	ts := newTerminalState()
	ts.id = mt.nextID
	mt.nextID++
	ts.shellOnly = true
	mt.tabs = append(mt.tabs, ts)
	mt.active = len(mt.tabs) - 1
	a.ensureTerminalSession(id)
	a.refresh()
}

// closeTerminalTab closes one tab; the last tab is kept (disconnect
// instead) so the terminal page always has a session slot.
func (a *app) closeTerminalTab(id string, index int) {
	mt := a.termTabs(id)
	if len(mt.tabs) <= 1 || index < 0 || index >= len(mt.tabs) {
		return
	}
	ts := mt.tabs[index]
	if ts.term != nil {
		_ = ts.term.Close()
		ts.term = nil
	}
	mt.tabs = append(mt.tabs[:index], mt.tabs[index+1:]...)
	if mt.active >= len(mt.tabs) {
		mt.active = len(mt.tabs) - 1
	} else if index < mt.active {
		mt.active--
	}
	a.refresh()
}

func (a *app) selectTerminalTab(id string, index int) {
	mt := a.termTabs(id)
	if index < 0 || index >= len(mt.tabs) {
		return
	}
	mt.active = index
	a.tryAutoConnectTerminal(id)
	a.refresh()
}

func (a *app) tryAutoConnectTerminal(id string) {
	if id == "" || !a.engine.Running(id) || a.machineBusy(id) {
		return
	}
	ts := a.term(id)
	if !ts.autoConnect {
		return
	}
	if ts.term != nil {
		// Connected (or just ended and its OnExit is on the way): never
		// turn a user's `exit` into an automatic reconnect loop.
		return
	}
	a.ensureTerminalSession(id)
}

func (a *app) connectTerminalSession(id string) {
	ts := a.term(id)
	ts.autoConnect = true
	ts.connectErr = ""
	a.ensureTerminalSession(id)
	a.refresh()
}

func (a *app) disconnectTerminalSession(id string) {
	ts := a.term(id)
	if ts.term != nil {
		_ = ts.term.Close()
		ts.term = nil
	}
	a.sessionEpoch[id]++
	ts.autoConnect = false
	ts.connectErr = ""
	a.toast(components.ToastInfo, "已断开终端会话", "实例仍在运行，可随时重新连接。")
	a.refresh()
}

func (a *app) ensureTerminalSession(id string) {
	if id == "" || !a.engine.Running(id) || a.machineBusy(id) {
		return
	}
	ts := a.term(id)
	if ts.term != nil {
		if terminalAlive(ts.term) {
			return
		}
		old := ts.term
		ts.term = nil
		_ = old.Close()
	}
	key := fmt.Sprintf("shell-connect:%s:%d", id, ts.id)
	if a.jobs[key] {
		return
	}
	if a.machine(id) == nil {
		return
	}
	ts.connectErr = ""
	ts.attached = false
	epoch := a.sessionEpoch[id]
	shellOnly := ts.shellOnly
	a.job(key, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// Loading libghostty-vt may download it once for go run/go test;
		// do it away from the UI thread. Packaged apps load it locally.
		if err := terminal.Load(); err != nil {
			return nil, fmt.Errorf("加载终端模拟库失败: %w", err)
		}
		if shellOnly {
			return a.engine.OpenShellPty(ctx, id, 80, 24)
		}
		return a.engine.OpenPty(ctx, id, 80, 24)
	}, func(v any, err error) {
		if err != nil {
			ts.connectErr = formatx.ShortErr(err, 400)
			ts.autoConnect = false
			a.toast(components.ToastError, "连接终端失败", formatx.ShortErr(err, 180))
			return
		}
		pty, ok := v.(*core.PtySession)
		if !ok || pty == nil {
			ts.connectErr = "没有返回有效的 PTY 会话"
			ts.autoConnect = false
			return
		}
		if a.sessionEpoch[id] != epoch || !a.engine.Running(id) {
			_ = pty.Close()
			return
		}
		ts.attached = pty.Attached()
		var term *terminal.Terminal
		term, err = terminal.New(terminal.Options{
			Conn:          pty,
			Theme:         vesselTerminalTheme(),
			DarkTheme:     vesselTerminalTheme(),
			NoExitMessage: true,
			Padding:       terminal.Padding{X: 10, Y: 8},
			OnExit: func(code int) {
				a.postUI(func() { a.onTerminalExited(id, ts, term) })
			},
		})
		if err != nil {
			_ = pty.Close()
			ts.connectErr = formatx.ShortErr(err, 400)
			ts.autoConnect = false
			a.toast(components.ToastError, "创建终端失败", formatx.ShortErr(err, 180))
			return
		}
		ts.term = term
		ts.connectErr = ""
		ts.autoConnect = true
	})
}

// onTerminalExited runs on the UI thread after the PTY shell or its
// connection ends (for example when the user types exit).
func (a *app) onTerminalExited(id string, ts *terminalState, t *terminal.Terminal) {
	if ts == nil || ts.term != t {
		return
	}
	ts.term = nil
	ts.autoConnect = false
	if ts.attached {
		ts.connectErr = "启动命令已结束。点击「重新连接」可回放输出并进入交互式 shell。"
	} else {
		ts.connectErr = "PTY 会话已结束。点击「重新连接会话」可重新打开一个终端。"
	}
	_ = t.Close()
	a.refresh()
}

// sendTerminalInput writes text as if typed into the PTY. Quick-command
// buttons use it; keyboard input goes directly through terminal.View.
func (a *app) sendTerminalInput(id, text string) {
	ts := a.term(id)
	if ts.term == nil || !terminalAlive(ts.term) {
		return
	}
	ts.term.Send([]byte(text + "\r"))
}

func (a *app) clearTerminal(id string) {
	ts := a.term(id)
	if ts.term != nil && terminalAlive(ts.term) {
		ts.term.ClearScreen()
	}
	a.refresh()
}
