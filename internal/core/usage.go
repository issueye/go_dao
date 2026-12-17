package core

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	golinux "github.com/goccy/go-linux"
)

const (
	usageSampleInterval = time.Second
	usageExecTimeout    = 2 * time.Second
)

// InstanceUsage is a live resource sample taken inside one running Linux
// instance. CPUPercent is the guest CPU utilization between the previous and
// current sample. Memory comes from /proc/meminfo; Disk describes the guest's
// root file system (for vessel-base and OCI images this is backed by the
// instance's memory, but it is what statfs reports as the guest's disk).
type InstanceUsage struct {
	SampledAt        time.Time
	CPUPercent       float64
	MemoryUsedBytes  uint64
	MemoryTotalBytes uint64
	MemoryPercent    float64
	DiskUsedBytes    uint64
	DiskTotalBytes   uint64
	DiskPercent      float64
}

type usageTracker struct {
	mu        sync.Mutex
	prevValid bool
	prevTotal uint64
	prevIdle  uint64
	last      *InstanceUsage

	cancel   context.CancelFunc
	done     chan struct{}
	stopOnce sync.Once
}

// startUsageTracker samples vm immediately and then once a second until stop
// is called (when the instance stops). Sampling uses one tiny guest command
// per tick; the Go state is guarded so Status can read it from any goroutine.
func startUsageTracker(vm *golinux.Machine) *usageTracker {
	ctx, cancel := context.WithCancel(context.Background())
	t := &usageTracker{cancel: cancel, done: make(chan struct{})}
	go t.loop(ctx, vm)
	return t
}

func (t *usageTracker) stop() {
	t.stopOnce.Do(t.cancel)
	<-t.done
}

func (t *usageTracker) loop(ctx context.Context, vm *golinux.Machine) {
	defer close(t.done)
	t.sample(ctx, vm)
	ticker := time.NewTicker(usageSampleInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.sample(ctx, vm)
		}
	}
}

func (t *usageTracker) sample(ctx context.Context, vm *golinux.Machine) {
	sampleCtx, cancel := context.WithTimeout(ctx, usageExecTimeout)
	defer cancel()
	res, err := vm.Exec(sampleCtx, "/bin/sh", "-c", usageSampleScript)
	if err != nil || res.ExitCode != 0 {
		return
	}
	parsed, err := parseUsageSample(res.Stdout)
	if err != nil {
		return
	}
	now := time.Now()
	t.mu.Lock()
	cpu := 0.0
	if t.prevValid && parsed.cpuTotal > t.prevTotal {
		dTotal := parsed.cpuTotal - t.prevTotal
		dIdle := uint64(0)
		if parsed.cpuIdle > t.prevIdle {
			dIdle = parsed.cpuIdle - t.prevIdle
		}
		if dIdle < dTotal {
			cpu = float64(dTotal-dIdle) * 100 / float64(dTotal)
		}
	}
	t.prevValid, t.prevTotal, t.prevIdle = true, parsed.cpuTotal, parsed.cpuIdle
	usage := &InstanceUsage{
		SampledAt:        now,
		CPUPercent:       clampPercent(cpu),
		MemoryUsedBytes:  parsed.memUsed,
		MemoryTotalBytes: parsed.memTotal,
		MemoryPercent:    percent(parsed.memUsed, parsed.memTotal),
		DiskUsedBytes:    parsed.diskUsed,
		DiskTotalBytes:   parsed.diskTotal,
		DiskPercent:      percent(parsed.diskUsed, parsed.diskTotal),
	}
	t.last = usage
	t.mu.Unlock()
}

func (t *usageTracker) status() *InstanceUsage {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.last == nil {
		return nil
	}
	copied := *t.last
	return &copied
}

const usageSampleScript = `head -n 5 /proc/meminfo
echo __VESSEL_STAT__
head -n 1 /proc/stat
echo __VESSEL_DISK__
stat -f /`

type usageSample struct {
	memTotal, memUsed uint64
	cpuTotal, cpuIdle uint64
	diskUsed          uint64
	diskTotal         uint64
}

// parseUsageSample parses only the fields Vessel displays. Malformed
// individual sections are ignored so later sections can still contribute.
func parseUsageSample(output string) (usageSample, error) {
	var out usageSample
	memPart, rest, ok := strings.Cut(output, "__VESSEL_STAT__")
	if !ok {
		return out, fmt.Errorf("usage output has no stat marker")
	}
	statPart, diskPart, _ := strings.Cut(rest, "__VESSEL_DISK__")
	mem := parseMemInfo(memPart)
	if total, ok := mem["MemTotal"]; ok && total > 0 {
		out.memTotal = total
		available, ok := mem["MemAvailable"]
		if !ok {
			free := mem["MemFree"]
			buffers := mem["Buffers"]
			cached := mem["Cached"]
			available = free + buffers + cached
		}
		if available > total {
			available = total
		}
		out.memUsed = total - available
	}
	if total, idle, ok := parseCPUStat(statPart); ok {
		out.cpuTotal, out.cpuIdle = total, idle
	}
	out.diskTotal, out.diskUsed = parseStatFS(diskPart)
	if out.memTotal == 0 && out.cpuTotal == 0 {
		return out, fmt.Errorf("usage output has neither memory nor CPU data")
	}
	return out, nil
}

// parseMemInfo returns values in bytes from lines such as "MemTotal: 247036 kB".
func parseMemInfo(text string) map[string]uint64 {
	values := make(map[string]uint64)
	for _, line := range strings.Split(text, "\n") {
		key, rest, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		if len(fields) > 1 && strings.EqualFold(fields[1], "kB") {
			v *= 1024
		}
		values[key] = v
	}
	return values
}

// parseCPUStat reads the aggregate "cpu" line from /proc/stat. The first eight
// counters are user..steal; guest/guest_nice are already included in user/nice.
func parseCPUStat(text string) (total, idle uint64, ok bool) {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		n := min(len(fields)-1, 8)
		var values [8]uint64
		for i := 0; i < n; i++ {
			v, err := strconv.ParseUint(fields[i+1], 10, 64)
			if err != nil {
				return 0, 0, false
			}
			values[i] = v
			total += v
		}
		return total, values[3] + values[4], true // idle + iowait
	}
	return 0, 0, false
}

// parseStatFS reads the portable human form of "stat -f /":
//
//	Block size: 4096
//	Blocks: Total: 30680 Free: 27110 Available: 27110
func parseStatFS(text string) (total, used uint64) {
	blockSize := uint64(0)
	var totalBlocks, freeBlocks uint64
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) >= 3 && fields[0] == "Block" && fields[1] == "size:" {
			blockSize, _ = strconv.ParseUint(fields[2], 10, 64)
		}
		if fields[0] == "Blocks:" {
			for i := 1; i+1 < len(fields); i += 2 {
				switch fields[i] {
				case "Total:":
					totalBlocks, _ = strconv.ParseUint(fields[i+1], 10, 64)
				case "Free:":
					freeBlocks, _ = strconv.ParseUint(fields[i+1], 10, 64)
				}
			}
		}
	}
	if blockSize == 0 || totalBlocks == 0 {
		return 0, 0
	}
	if freeBlocks > totalBlocks {
		freeBlocks = totalBlocks
	}
	total = totalBlocks * blockSize
	return total, (totalBlocks - freeBlocks) * blockSize
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return clampPercent(float64(used) * 100 / float64(total))
}

func clampPercent(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
