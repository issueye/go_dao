package core

import (
	"context"
	"fmt"
	"io"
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
