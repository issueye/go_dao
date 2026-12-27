package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	golinux "github.com/goccy/go-linux"
)

// PtySession is a real terminal session on a live machine. Unlike the old
// line-oriented shell, it runs /bin/sh on a guest pseudo-terminal, so
// interactive programs, terminal escape sequences, line editing, job control
// and SIGWINCH all work. It implements io.ReadWriteCloser plus the Resize
// method MyGo's terminal plugin looks for on a Conn.
type PtySession struct {
	cmd    *golinux.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser

	done      chan struct{}
	closeOnce sync.Once
	// attached is true while this session is viewing the image's running
	// ENTRYPOINT/CMD instead of owning an interactive shell.
	attached bool
}

// OpenPty opens a terminal on a running machine. cols and rows are the
// initial visible terminal size (80x24 when not positive); a view showing the
// session will tell Resize the size it fits.
//
// If the image's ENTRYPOINT/CMD is still running, the session attaches to
// that process and streams its output from the beginning. Closing an attached
// session only detaches; the process keeps running. Once the startup program
// has finished, OpenPty opens the interactive /bin/sh and replays the
// captured startup output first, so its effect is visible before the prompt.
//
// The caller reads the guest's output with Read and writes encoded keyboard
// input with Write. Done reports the shell's end. Close hangs the shell up.
func (m *Manager) OpenPty(ctx context.Context, id string, cols, rows int) (*PtySession, error) {
	return m.openPty(ctx, id, cols, rows, false)
}

// OpenShellPty opens a fresh interactive /bin/sh even while the image's
// ENTRYPOINT/CMD is still running, for additional terminal tabs that
// must not mirror the attached startup session.
func (m *Manager) OpenShellPty(ctx context.Context, id string, cols, rows int) (*PtySession, error) {
	return m.openPty(ctx, id, cols, rows, true)
}

func (m *Manager) openPty(ctx context.Context, id string, cols, rows int, shellOnly bool) (*PtySession, error) {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	m.mu.Lock()
	ins := m.live[id]
	m.mu.Unlock()
	if ins == nil {
		return nil, ErrNotRunning
	}
	if wl := ins.workload; wl != nil && !shellOnly {
		if attached, ok := wl.attach(); ok {
			return &PtySession{
				cmd:      wl.cmd,
				stdin:    wl.stdin,
				stdout:   attached,
				done:     wl.done,
				attached: true,
			}, nil
		}
	}

	cmd := ins.vm.Command("/bin/sh", "-i")
	cmd.Env = []string{
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"LANG=C.UTF-8",
	}
	cmd.Terminal = &golinux.Terminal{Rows: rows, Cols: cols, Term: "xterm-256color"}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("创建 PTY 输出管道失败: %w", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = stdout.Close()
		return nil, fmt.Errorf("创建 PTY 输入管道失败: %w", err)
	}
	if err := cmd.Start(ctx); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("启动 PTY shell 失败: %w", err)
	}

	var stdoutReader io.ReadCloser = stdout
	if ins.workload != nil {
		if replay := ins.workload.replay(); len(replay) > 0 {
			stdoutReader = &replayReadCloser{
				Reader: io.MultiReader(bytes.NewReader(replay), stdout),
				Closer: stdout,
			}
		}
	}
	s := &PtySession{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdoutReader,
		done:   make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		close(s.done)
	}()
	return s, nil
}

// Read reads output written by the guest's terminal.
func (s *PtySession) Read(p []byte) (int, error) { return s.stdout.Read(p) }

// Write sends bytes to the guest's terminal input, exactly as the guest's
// terminal driver expects (the caller encodes keys for the active terminal
// modes).
func (s *PtySession) Write(p []byte) (int, error) { return s.stdin.Write(p) }

// Resize tells go-linux's terminal about a new window size. Its Cmd.Resize
// takes rows before columns; Terminal's Conn contract passes columns first.
func (s *PtySession) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return errors.New("PTY 尺寸必须为正")
	}
	return s.cmd.Resize(rows, cols)
}

// Done is closed when the shell has ended.
func (s *PtySession) Done() <-chan struct{} { return s.done }

// Attached reports whether the session is showing the image's ENTRYPOINT/CMD
// rather than an interactive shell. An attached session's Close detaches and
// leaves the program running.
func (s *PtySession) Attached() bool { return s.attached }

// Alive reports whether the PTY shell is still running.
func (s *PtySession) Alive() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// Close hangs up the guest shell. It closes the read side too so a terminal
// view blocked in Read wakes up, and escalates to SIGKILL if the interactive
// shell ignores SIGHUP. It is idempotent and safe from any goroutine.
func (s *PtySession) Close() error {
	s.closeOnce.Do(func() {
		if s.attached {
			_ = s.stdout.Close()
			return
		}
		_ = s.stdin.Close()
		_ = s.cmd.Signal(golinux.SIGHUP)
		_ = s.stdout.Close()
		go func() {
			select {
			case <-s.done:
			case <-time.After(time.Second):
				_ = s.cmd.Signal(golinux.SIGKILL)
			}
		}()
	})
	return nil
}
