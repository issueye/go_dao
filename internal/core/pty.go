package core

import (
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
}

// OpenPty starts an interactive terminal session on a running machine. cols
// and rows are the initial visible terminal size (80x24 when not positive);
// a view showing the session will tell Resize the size it fits.
//
// The caller reads the guest's output with Read and writes encoded keyboard
// input with Write. Done reports the shell's end. Close hangs the shell up.
func (m *Manager) OpenPty(ctx context.Context, id string, cols, rows int) (*PtySession, error) {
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

	s := &PtySession{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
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
