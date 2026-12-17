package core

import (
	"context"
	"testing"
	"time"
)

func TestParseUsageSample(t *testing.T) {
	const output = `MemTotal:         247036 kB
MemFree:          227848 kB
MemAvailable:     225072 kB
Buffers:               0 kB
Cached:            14284 kB
__VESSEL_STAT__
cpu  120 3 45 900 15 2 1 4 20 0
__VESSEL_DISK__
  File: "/"
    ID: 1d4c715d7b372cca Namelen: 255     Type: tmpfs
Block size: 4096
Blocks: Total: 30680 Free: 27110 Available: 27110
Inodes: Total: 30680 Free: 30272
`
	got, err := parseUsageSample(output)
	if err != nil {
		t.Fatal(err)
	}
	if got.memTotal != 247036*1024 || got.memUsed != (247036-225072)*1024 {
		t.Errorf("memory total=%d used=%d", got.memTotal, got.memUsed)
	}
	// user+nice+system+idle+iowait+irq+softirq+steal; guest fields are excluded.
	if got.cpuTotal != 1090 || got.cpuIdle != 915 {
		t.Errorf("cpu total=%d idle=%d", got.cpuTotal, got.cpuIdle)
	}
	if got.diskTotal != 30680*4096 || got.diskUsed != (30680-27110)*4096 {
		t.Errorf("disk total=%d used=%d", got.diskTotal, got.diskUsed)
	}
}

func TestParseUsageFallbackWithoutMemAvailable(t *testing.T) {
	const output = "MemTotal: 1000 kB\nMemFree: 400 kB\nBuffers: 50 kB\nCached: 100 kB\n__VESSEL_STAT__\ncpu 1 0 1 8\n"
	got, err := parseUsageSample(output)
	if err != nil {
		t.Fatal(err)
	}
	if got.memTotal != 1000*1024 || got.memUsed != 450*1024 {
		t.Errorf("memory total=%d used=%d", got.memTotal, got.memUsed)
	}
}

func TestRunningInstanceReportsLiveUsage(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-usage-live", "usage-live")
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if stopped := m.Status(spec.ID); !stopped.Running || stopped.Usage != nil && stopped.Usage.SampledAt.IsZero() {
		t.Fatalf("unexpected initial status: %+v", stopped)
	}
	var usage *InstanceUsage
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		st := m.Status(spec.ID)
		if st.Usage != nil && st.Usage.SampledAt.After(time.Now().Add(-1500*time.Millisecond)) {
			usage = st.Usage
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if usage == nil {
		st := m.Status(spec.ID)
		t.Fatalf("running instance produced no live usage sample: %+v", st)
	}
	if usage.MemoryTotalBytes < 128<<20 || usage.MemoryTotalBytes > 300<<20 {
		t.Errorf("memory total = %d, want roughly guest's 256MB RAM", usage.MemoryTotalBytes)
	}
	if usage.MemoryUsedBytes == 0 || usage.MemoryUsedBytes > usage.MemoryTotalBytes {
		t.Errorf("memory used = %d / %d", usage.MemoryUsedBytes, usage.MemoryTotalBytes)
	}
	if usage.MemoryPercent <= 0 || usage.MemoryPercent > 100 {
		t.Errorf("memory percent = %f", usage.MemoryPercent)
	}
	if usage.DiskTotalBytes == 0 || usage.DiskUsedBytes == 0 || usage.DiskUsedBytes > usage.DiskTotalBytes {
		t.Errorf("disk used/total = %d/%d", usage.DiskUsedBytes, usage.DiskTotalBytes)
	}
	if usage.CPUPercent < 0 || usage.CPUPercent > 100 {
		t.Errorf("CPU percent = %f", usage.CPUPercent)
	}
	if time.Since(usage.SampledAt) > 2*time.Second {
		t.Errorf("usage sample is stale: %s", usage.SampledAt)
	}

	if err := m.Stop(spec.ID); err != nil {
		t.Fatalf("Stop with usage tracker: %v", err)
	}
	if after := m.Status(spec.ID); after.Usage != nil || after.Running {
		t.Fatalf("stopped instance still reports usage: %+v", after)
	}
}
