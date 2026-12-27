package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Performance benchmarks. Micro benchmarks run anywhere:
//
//	go test -run '^$' -bench . ./internal/core
//
// Runtime benchmarks boot real go-linux instances and are gated behind
// VESSEL_BENCH_RUNTIME=1 so ordinary benchmark runs stay fast:
//
//	VESSEL_BENCH_RUNTIME=1 go test -run '^$' -bench Runtime -benchtime 3x ./internal/core
//
// Baselines and interpretation live in docs/benchmarks.md.

func benchState(machines int) State {
	st := DefaultState()
	for i := 0; i < machines; i++ {
		st.Machines = append(st.Machines, MachineSpec{
			ID:        fmt.Sprintf("m-%03d", i),
			Name:      fmt.Sprintf("machine-%03d", i),
			MemoryMB:  256,
			NetworkID: DefaultNetworkID,
			Aliases:   []string{fmt.Sprintf("alias-%03d", i)},
			Egress: []EgressRule{
				{ID: "r1", Effect: "allow", Host: "example.com", Ports: []int{80, 443}},
				{ID: "r2", Effect: "deny", Host: "*.internal.example.com"},
			},
			Ports:     []PortSpec{{ID: "p1", Proto: "tcp", HostIP: "127.0.0.1", GuestPort: 8080}},
			CreatedAt: time.Now(),
		})
	}
	return st
}

func BenchmarkStoreSave50Machines(b *testing.B) {
	store := NewStore(filepath.Join(b.TempDir(), "state.json"))
	st := benchState(50)
	b.ReportAllocs()
	for b.Loop() {
		if err := store.Save(st); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStoreLoad50Machines(b *testing.B) {
	store := NewStore(filepath.Join(b.TempDir(), "state.json"))
	if err := store.Save(benchState(50)); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := store.Load(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNormalizeState50Machines(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		st := benchState(50)
		NormalizeState(&st)
	}
}

func BenchmarkParseVesselfile(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("FROM alpine:3.22\n")
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&sb, "RUN echo step-%d && mkdir -p /opt/app/%d\n", i, i)
		fmt.Fprintf(&sb, "ENV KEY_%d=value-%d\n", i, i)
	}
	sb.WriteString("COPY . /app\nWORKDIR /app\nCMD [\"/bin/sh\", \"-c\", \"echo ready\"]\n")
	text := sb.String()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := ParseVesselfile(text); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEffectiveEgress(b *testing.B) {
	network := make([]EgressRule, 20)
	instance := make([]EgressRule, 20)
	for i := range network {
		network[i] = EgressRule{ID: fmt.Sprint(i), Effect: "allow", Host: fmt.Sprintf("host-%d.example.com", i), Ports: []int{443}}
		instance[i] = EgressRule{ID: fmt.Sprint(i), Effect: "deny", Host: fmt.Sprintf("*.bad-%d.example.com", i)}
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EffectiveEgress(network, instance)
	}
}

func BenchmarkParseEnvLines(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&sb, "KEY_%d=value-%d\n", i, i)
	}
	raw := sb.String()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := ParseEnvLines(raw); err != nil {
			b.Fatal(err)
		}
	}
}

// --- Runtime benchmarks (real go-linux instances) ---

func benchManager(b *testing.B) *Manager {
	b.Helper()
	if os.Getenv("VESSEL_BENCH_RUNTIME") == "" {
		b.Skip("set VESSEL_BENCH_RUNTIME=1 to run runtime benchmarks")
	}
	dir := b.TempDir()
	m, err := NewManager(Options{
		ImagesDir:    filepath.Join(dir, "images"),
		ArtifactsDir: filepath.Join(dir, "artifacts"),
	})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(m.Shutdown)
	return m
}

func BenchmarkRuntimeStartStop(b *testing.B) {
	m := benchManager(b)
	ctx := context.Background()
	spec := testSpec("m-bench", "bench-node")
	for b.Loop() {
		if _, err := m.Start(ctx, spec); err != nil {
			b.Fatal(err)
		}
		if err := m.Stop(spec.ID); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRuntimeExecEcho(b *testing.B) {
	m := benchManager(b)
	ctx := context.Background()
	spec := testSpec("m-bench-exec", "bench-exec")
	if _, err := m.Start(ctx, spec); err != nil {
		b.Fatal(err)
	}
	defer m.Stop(spec.ID)
	b.ResetTimer()
	for b.Loop() {
		res, err := m.Exec(ctx, spec.ID, "echo hello")
		if err != nil || res.ExitCode != 0 {
			b.Fatalf("exec: %v %+v", err, res)
		}
	}
}

func BenchmarkRuntimeExecThroughput(b *testing.B) {
	m := benchManager(b)
	ctx := context.Background()
	spec := testSpec("m-bench-io", "bench-io")
	if _, err := m.Start(ctx, spec); err != nil {
		b.Fatal(err)
	}
	defer m.Stop(spec.ID)
	const bytes = 1 << 20
	b.SetBytes(bytes)
	b.ResetTimer()
	for b.Loop() {
		res, err := m.Exec(ctx, spec.ID, "head -c 1048576 /dev/zero | tr '\\0' 'x'")
		if err != nil || len(res.Stdout) != bytes {
			b.Fatalf("exec: %v stdout=%d", err, len(res.Stdout))
		}
	}
}

// BenchmarkRuntimeExecGuestGenerate isolates guest-side generation cost:
// the same 1 MiB is produced but discarded inside the guest, so nothing
// crosses the session channel. Compare with ExecThroughput to split
// guest CPU from transport/capture cost.
func BenchmarkRuntimeExecGuestGenerate(b *testing.B) {
	m := benchManager(b)
	ctx := context.Background()
	spec := testSpec("m-bench-gen", "bench-gen")
	if _, err := m.Start(ctx, spec); err != nil {
		b.Fatal(err)
	}
	defer m.Stop(spec.ID)
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for b.Loop() {
		res, err := m.Exec(ctx, spec.ID, "head -c 1048576 /dev/zero > /dev/null")
		if err != nil || res.ExitCode != 0 {
			b.Fatalf("exec: %v %+v", err, res)
		}
	}
}

// BenchmarkRuntimeExecThroughputRaw captures 1 MiB of zeros without the
// guest-side tr transform.
func BenchmarkRuntimeExecThroughputRaw(b *testing.B) {
	m := benchManager(b)
	ctx := context.Background()
	spec := testSpec("m-bench-raw", "bench-raw")
	if _, err := m.Start(ctx, spec); err != nil {
		b.Fatal(err)
	}
	defer m.Stop(spec.ID)
	const bytes = 1 << 20
	b.SetBytes(bytes)
	b.ResetTimer()
	for b.Loop() {
		res, err := m.Exec(ctx, spec.ID, "head -c 1048576 /dev/zero")
		if err != nil || len(res.Stdout) != bytes {
			b.Fatalf("exec: %v stdout=%d", err, len(res.Stdout))
		}
	}
}
