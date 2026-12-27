package core

import (
	"context"
	"fmt"
	"io"
	"os"

	golinux "github.com/goccy/go-linux"
)

// Snapshot writes a complete memory snapshot of a running instance to dest.
// The snapshot keeps every guest process and is accepted by go-linux's
// linux.ReadSnapshot only for the same go-linux build and base image.
func (m *Manager) Snapshot(ctx context.Context, id, dest string) (int64, error) {
	m.mu.Lock()
	ins := m.live[id]
	m.mu.Unlock()
	if ins == nil {
		return 0, ErrNotRunning
	}
	snap, err := ins.vm.Snapshot(ctx)
	if err != nil {
		return 0, fmt.Errorf("创建快照失败: %w", err)
	}
	n, err := writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		return snap.WriteTo(w)
	})
	if err != nil {
		return 0, fmt.Errorf("写入快照失败: %w", err)
	}
	return n, nil
}

// RestoreSnapshot boots spec continuing the snapshot at path. The spec
// must describe the same image the snapshot was taken from; its memory
// size is overridden by the snapshot's. The instance must not be
// running. Network connections and Exec programs from snapshot time do
// not survive; background guest processes do.
func (m *Manager) RestoreSnapshot(ctx context.Context, spec MachineSpec, path string) (RuntimeStatus, error) {
	f, err := os.Open(path)
	if err != nil {
		return RuntimeStatus{}, fmt.Errorf("打开快照失败: %w", err)
	}
	defer f.Close()
	snap, err := golinux.ReadSnapshot(f)
	if err != nil {
		return RuntimeStatus{}, fmt.Errorf("读取快照失败（文件损坏或 go-linux 构建版本不匹配）: %w", err)
	}
	return m.start(ctx, spec, snap)
}
