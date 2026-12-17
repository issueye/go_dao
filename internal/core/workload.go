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

const startupOutputLimit = 256 << 10

// startupWorkload is the ENTRYPOINT/CMD of an OCI image (including one
// produced by Vesselfile), started once when its instance starts. Its output
// is kept in a bounded buffer and streamed to a terminal attached while it is
// still running. It uses a guest PTY so line-buffered programs flush output,
// Ctrl+C can interrupt it, and a terminal can resize it.
type startupWorkload struct {
	mu          sync.Mutex
	cmd         *golinux.Cmd
	stdin       io.WriteCloser
	command     []string
	output      []byte
	truncated   bool
	subscribers map[*startupSubscriber]struct{}
	done        chan struct{}
	finished    bool
	exitCode    int
	startedAt   time.Time
	finishedAt  time.Time
}

type startupSubscriber struct {
	ch   chan []byte
	stop chan struct{}
}

// startStartupWorkload runs the image program, if there is one. A failure to
// start it is recorded in the workload and shown in the terminal instead of
// making the whole Linux instance unusable.
func startStartupWorkload(ctx context.Context, vm *golinux.Machine) *startupWorkload {
	if vm == nil {
		return nil
	}
	cmd := vm.Entrypoint()
	if len(cmd.Args) == 0 {
		return nil
	}
	w := &startupWorkload{
		cmd:         cmd,
		command:     append([]string(nil), cmd.Args...),
		subscribers: make(map[*startupSubscriber]struct{}),
		done:        make(chan struct{}),
		startedAt:   time.Now(),
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		w.fail(fmt.Errorf("创建输入管道失败: %w", err))
		return w
	}
	w.stdin = stdin
	cmd.Terminal = &golinux.Terminal{Rows: 24, Cols: 80, Term: "xterm-256color"}
	cmd.Stdout = w
	if err := cmd.Start(ctx); err != nil {
		_ = stdin.Close()
		w.fail(err)
		return w
	}
	go func() { w.finish(cmd.Wait()) }()
	return w
}

// Write drains the PTY. It never blocks the guest program on a viewer: the
// bounded buffer always takes the bytes, and a slow subscriber only misses
// its own live copy.
func (w *startupWorkload) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	w.mu.Lock()
	w.appendLocked(p)
	var chunk []byte
	for sub := range w.subscribers {
		if chunk == nil {
			chunk = append([]byte(nil), p...)
		}
		select {
		case sub.ch <- chunk:
		default:
		}
	}
	w.mu.Unlock()
	return len(p), nil
}

func (w *startupWorkload) appendLocked(p []byte) {
	if len(p) >= startupOutputLimit {
		w.output = append(w.output[:0], p[len(p)-startupOutputLimit:]...)
		w.truncated = true
		return
	}
	if overflow := len(w.output) + len(p) - startupOutputLimit; overflow > 0 {
		copy(w.output, w.output[overflow:])
		w.output = w.output[:len(w.output)-overflow]
		w.truncated = true
	}
	w.output = append(w.output, p...)
}

func (w *startupWorkload) fail(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.finished {
		return
	}
	w.appendLocked([]byte(fmt.Sprintf("\r\n[启动命令启动失败：%v]\r\n", err)))
	w.exitCode = 127
	w.finishLocked()
}

func (w *startupWorkload) finish(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.finished {
		return
	}
	w.exitCode = 0
	if err != nil {
		var exit *golinux.ExitError
		if errors.As(err, &exit) {
			w.exitCode = exit.ExitCode()
			w.appendLocked([]byte(fmt.Sprintf("\r\n[启动命令已退出：退出码 %d]\r\n", w.exitCode)))
		} else {
			w.exitCode = -1
			w.appendLocked([]byte(fmt.Sprintf("\r\n[启动命令已结束：%v]\r\n", err)))
		}
	}
	w.finishLocked()
}

func (w *startupWorkload) finishLocked() {
	w.finished = true
	w.finishedAt = time.Now()
	for sub := range w.subscribers {
		close(sub.ch)
	}
	clear(w.subscribers)
	close(w.done)
}

func (w *startupWorkload) status() *StartupStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	return &StartupStatus{
		Command:    append([]string(nil), w.command...),
		Running:    !w.finished,
		ExitCode:   w.exitCode,
		Output:     string(w.output),
		StartedAt:  w.startedAt,
		FinishedAt: w.finishedAt,
	}
}

func (w *startupWorkload) replayLocked() []byte {
	prefix := []byte(nil)
	if w.truncated {
		prefix = []byte("… 较早的启动输出已截断 …\r\n")
	}
	out := make([]byte, 0, len(prefix)+len(w.output))
	out = append(out, prefix...)
	return append(out, w.output...)
}

func (w *startupWorkload) replay() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.finishedAt.IsZero() && !w.finished {
		return nil
	}
	return w.replayLocked()
}

func (w *startupWorkload) attach() (*workloadAttachment, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.finished {
		return nil, false
	}
	sub := &startupSubscriber{ch: make(chan []byte, 1024), stop: make(chan struct{})}
	w.subscribers[sub] = struct{}{}
	return &workloadAttachment{workload: w, sub: sub, pending: w.replayLocked()}, true
}

// workloadAttachment is one terminal viewing a running startup workload.
// Closing it detaches only; it never stops the workload.
type workloadAttachment struct {
	workload *startupWorkload
	sub      *startupSubscriber
	pending  []byte
	once     sync.Once
}

func (a *workloadAttachment) Read(p []byte) (int, error) {
	for len(a.pending) == 0 {
		select {
		case chunk, ok := <-a.sub.ch:
			if !ok {
				return 0, io.EOF
			}
			a.pending = chunk
		case <-a.sub.stop:
			return 0, io.EOF
		}
	}
	n := copy(p, a.pending)
	a.pending = a.pending[n:]
	return n, nil
}

func (a *workloadAttachment) Close() error {
	a.once.Do(func() {
		a.workload.mu.Lock()
		delete(a.workload.subscribers, a.sub)
		a.workload.mu.Unlock()
		close(a.sub.stop)
	})
	return nil
}

// replayReadCloser prepends already-finished startup output to a shell's
// terminal stream, so the first connection shows what CMD printed.
type replayReadCloser struct {
	io.Reader
	io.Closer
}
