package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

// Headless UI render benchmarks: one full overview frame with a populated
// workspace. Run with:
//
//	go test -run '^$' -bench . ./internal/app
func BenchmarkOverviewFrame20Machines(b *testing.B) {
	st := core.DefaultState()
	for i := 0; i < 20; i++ {
		st.Machines = append(st.Machines, core.MachineSpec{
			ID:        fmt.Sprintf("m-%02d", i),
			Name:      fmt.Sprintf("machine-%02d", i),
			MemoryMB:  256,
			NetworkID: core.DefaultNetworkID,
			CreatedAt: time.Now().Add(-time.Duration(i) * time.Minute),
		})
	}
	// newTestApp takes *testing.T; benchmarks share the same helpers via a
	// minimal adapter is not possible, so build the app directly.
	dir := b.TempDir()
	store := core.NewStore(dir + "/workspace/state.json")
	mgr, err := core.NewManager(core.Options{
		ImagesDir:    dir + "/workspace/images",
		ArtifactsDir: dir + "/workspace/artifacts",
	})
	if err != nil {
		b.Fatal(err)
	}
	defer mgr.Shutdown()
	a := newApp(st, store, mgr)
	a.makeSync()
	tt := ui.NewTester(fullTestView(a), 1380, 880)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
}
