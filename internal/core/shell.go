package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	golinux "github.com/goccy/go-linux"
)

// MaxShellOutputBytes is the amount of output one session command may write
// before the session is reset. The text is intentionally the same limit as
// one-shot Exec so switching to a session does not silently change limits.
const MaxShellOutputBytes = 1 << 20

var (
	ErrSessionEnded     = errors.New("shell 会话已结束")
	ErrShellOutputLimit = errors.New("shell 输出超过 1 MiB 上限")
)

// ShellSession is a long-lived /bin/sh on one live machine. Commands are
// evaluated by the same shell: cd, export and ordinary shell variables stay
// in effect for later commands. It is deliberately a line-oriented session
// over pipes, not a PTY emulator; a command that needs interactive terminal
// input should use its non-interactive form instead.
type ShellSession struct {
	id  string
	cmd *golinux.Cmd

	// stdin is the shell loop's input. Its output goes through one io.Pipe;
	// the loop starts with `exec 2>&1`, so stderr keeps its order with stdout
	// in that single guest output stream (separate guest streams can be
	// delivered in either order by their two host copy goroutines).
	stdin io.WriteCloser
	pr    *io.PipeReader
	pw    *io.PipeWriter
	read  *bufio.Reader

	markerPrefix string
	pwdPrefix    string
	markerSuffix string

	mu        sync.Mutex // serializes Run and protects cwd
	closeOnce sync.Once
	done      chan struct{}
	cwd       string
}

// OpenShell starts a persistent shell loop on a running machine. It returns
// after a zero command has succeeded, so a non-nil session is known to accept
// commands. The caller must call Close when it is done with the session.
func (m *Manager) OpenShell(ctx context.Context, id string) (*ShellSession, error) {
	m.mu.Lock()
	ins := m.live[id]
	m.mu.Unlock()
	if ins == nil {
		return nil, ErrNotRunning
	}

	token := strings.ReplaceAll(NewID("t"), "-", "_")
	commandVar := "__vessel_cmd_" + token
	statusVar := "__vessel_rc_" + token
	s := &ShellSession{
		id:           id,
		markerPrefix: "__VESSEL_DONE_" + token + "_",
		pwdPrefix:    "__VESSEL_PWD_" + token + "_",
		markerSuffix: "__",
		done:         make(chan struct{}),
	}

	// The loop's read and eval live in the same shell, which is what makes
	// cd/export persist. The sentinel lines are printed by the loop after
	// eval, never queued in stdin, so a command reading stdin cannot swallow
	// them. $PWD is reported so the UI can show the session's current folder.
	script := "exec 2>&1\n" +
		"while IFS= read -r " + commandVar + " || [ -n \"$" + commandVar + "\" ]; do\n" +
		"  eval \"$" + commandVar + "\"\n" +
		"  " + statusVar + "=$?\n" +
		"  printf '\\n" + s.pwdPrefix + "%s" + s.markerSuffix + "\\n' \"$PWD\"\n" +
		"  printf '\\n" + s.markerPrefix + "%s" + s.markerSuffix + "\\n' \"$" + statusVar + "\"\n" +
		"done\n"

	pr, pw := io.Pipe()
	cmd := ins.vm.Command("/bin/sh", "-c", script)
	cmd.Stdout = pw
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return nil, err
	}
	if err := cmd.Start(ctx); err != nil {
		_ = stdin.Close()
		_ = pr.Close()
		_ = pw.Close()
		return nil, fmt.Errorf("启动 shell 会话失败: %w", err)
	}
	s.cmd, s.stdin, s.pr, s.pw = cmd, stdin, pr, pw
	s.read = bufio.NewReader(pr)

	// cmd.Wait must be called to release the process. It waits for the
	// output copies as well, so close the pipe only after Wait returns.
	go func() {
		_ = cmd.Wait()
		_ = s.pw.Close()
		close(s.done)
	}()

	// A harmless zero command proves the loop is alive and reads the initial
	// $PWD. Its empty result never reaches the terminal UI.
	if _, err := s.Run(ctx, ":"); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("初始化 shell 会话失败: %w", err)
	}
	return s, nil
}

// Alive reports whether the shell loop is still running. A session that has
// ended cannot be reused; open a new one after checking a machine is running.
func (s *ShellSession) Alive() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// Cwd is the shell's current directory after its last command.
func (s *ShellSession) Cwd() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cwd
}

// Run evaluates one line in the persistent shell. Stdout contains both the
// command's stdout and stderr in arrival order; WorkingDir is the shell's PWD
// afterwards. A non-zero exit code is a normal ExecResult, not an error.
func (s *ShellSession) Run(ctx context.Context, command string) (ExecResult, error) {
	if strings.TrimSpace(command) == "" {
		return ExecResult{}, errors.New("命令不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return ExecResult{}, ErrSessionEnded
	default:
	}
	if err := ctx.Err(); err != nil {
		return ExecResult{}, err
	}

	started := time.Now()
	writeDone := make(chan error, 1)
	go func() {
		_, err := io.WriteString(s.stdin, command+"\n")
		writeDone <- err
	}()
	select {
	case err := <-writeDone:
		if err != nil {
			if errors.Is(err, io.ErrClosedPipe) || errors.Is(err, io.EOF) {
				return ExecResult{}, ErrSessionEnded
			}
			return ExecResult{}, err
		}
	case <-ctx.Done():
		s.abort()
		return ExecResult{Duration: time.Since(started)}, sessionTimeoutError(ctx.Err())
	case <-s.done:
		return ExecResult{Duration: time.Since(started)}, ErrSessionEnded
	}

	type readOutcome struct {
		out string
		rc  int
		cwd string
		err error
	}
	ch := make(chan readOutcome, 1)
	go func() {
		out, code, cwd, err := s.readUntilMarker()
		ch <- readOutcome{out: out, rc: code, cwd: cwd, err: err}
	}()

	select {
	case r := <-ch:
		if r.err != nil {
			return ExecResult{Duration: time.Since(started), WorkingDir: r.cwd}, r.err
		}
		s.cwd = r.cwd
		return ExecResult{
			Stdout:     r.out,
			ExitCode:   r.rc,
			Duration:   time.Since(started),
			WorkingDir: r.cwd,
		}, nil
	case <-ctx.Done():
		s.abort()
		select {
		case <-ch:
		case <-time.After(2 * time.Second):
		}
		return ExecResult{Duration: time.Since(started)}, sessionTimeoutError(ctx.Err())
	case <-s.done:
		select {
		case r := <-ch:
			if r.err != nil {
				return ExecResult{Duration: time.Since(started), WorkingDir: r.cwd}, r.err
			}
			return ExecResult{Stdout: r.out, ExitCode: r.rc, Duration: time.Since(started), WorkingDir: r.cwd}, nil
		case <-time.After(2 * time.Second):
			return ExecResult{Duration: time.Since(started)}, ErrSessionEnded
		}
	}
}

func sessionTimeoutError(err error) error {
	return fmt.Errorf("命令执行超时，会话已重置（%w）", err)
}

func (s *ShellSession) readUntilMarker() (string, int, string, error) {
	var out strings.Builder
	cwd := ""
	for {
		line, readErr := s.read.ReadString('\n')
		if len(line) > 0 {
			clean := strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(clean, s.pwdPrefix) && strings.HasSuffix(clean, s.markerSuffix) {
				cwd = strings.TrimSuffix(strings.TrimPrefix(clean, s.pwdPrefix), s.markerSuffix)
			} else if strings.HasPrefix(clean, s.markerPrefix) && strings.HasSuffix(clean, s.markerSuffix) {
				value := strings.TrimSuffix(strings.TrimPrefix(clean, s.markerPrefix), s.markerSuffix)
				code, err := strconv.Atoi(value)
				if err == nil {
					return strings.TrimRight(out.String(), "\n"), code, cwd, nil
				}
			} else {
				if out.Len()+len(line) > MaxShellOutputBytes {
					s.abort()
					return "", 0, cwd, ErrShellOutputLimit
				}
				out.WriteString(line)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.ErrClosedPipe) || errors.Is(readErr, io.EOF) {
				return strings.TrimRight(out.String(), "\n"), 0, cwd, ErrSessionEnded
			}
			return strings.TrimRight(out.String(), "\n"), 0, cwd, fmt.Errorf("%w: %v", ErrSessionEnded, readErr)
		}
	}
}

// Close ends the shell and closes its pipe. It is safe to call more than once
// and while Run is blocked; Run then returns ErrSessionEnded.
func (s *ShellSession) Close() error {
	s.abort()
	return nil
}

func (s *ShellSession) abort() {
	s.closeOnce.Do(func() {
		_ = s.stdin.Close()
		_ = s.pr.CloseWithError(ErrSessionEnded)
	})
}
