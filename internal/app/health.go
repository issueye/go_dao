package app

import (
	"context"
	"time"

	components "vessel/internal/uikit"

	"vessel/internal/core"
)

// Health monitoring: while the app runs, a ticker probes instances
// that declare a health check and watches for unexpected stops.
// Restart policy on-failure/always restarts with a cooldown and a
// cap, so a crash-looping instance eventually stays down and says so.

type healthState struct {
	failures    int
	lastProbe   time.Time
	healthy     bool
	seenRun     bool
	restarts    int
	lastRestart time.Time
	gaveUp      bool
}

const (
	healthTick          = 5 * time.Second
	healthRestartCap    = 10
	healthRestartWindow = time.Hour
)

func (a *app) startHealthMonitor() {
	if a.health == nil {
		a.health = map[string]*healthState{}
	}
	go func() {
		ticker := time.NewTicker(healthTick)
		defer ticker.Stop()
		for range ticker.C {
			a.healthTick()
		}
	}()
}

func restartWanted(policy string) bool {
	return policy == "on-failure" || policy == "always"
}

// healthTick runs one monitor pass. State reads happen on the UI
// thread via postUI; probes run in goroutines. Collection and launch
// both happen inside the postUI closure: on the desktop postUI is
// win.Update, which queues the closure and returns immediately, so
// anything read after postUI returns would race the UI thread and
// usually still be empty.
func (a *app) healthTick() {
	type probe struct {
		spec core.MachineSpec
		st   *healthState
	}
	a.postUI(func() {
		var probes []probe
		if a.health == nil {
			a.health = map[string]*healthState{}
		}
		for _, m := range a.state.Machines {
			st := a.health[m.ID]
			if st == nil {
				st = &healthState{healthy: true}
				a.health[m.ID] = st
			}
			running := a.engine.Running(m.ID)
			if running {
				st.seenRun = true
			} else if st.seenRun && restartWanted(m.RestartPolicy) && !a.intentionalStop[m.ID] {
				// Unexpected stop.
				st.seenRun = false
				a.maybeAutoRestart(m, st, "实例意外停止")
				continue
			}
			if !running || m.HealthCheck == nil || m.HealthCheck.Command == "" {
				continue
			}
			if time.Since(st.lastProbe) < m.HealthCheck.HealthInterval() {
				continue
			}
			st.lastProbe = time.Now()
			probes = append(probes, probe{spec: m, st: st})
		}
		for _, p := range probes {
			go a.runHealthProbe(p.spec, p.st)
		}
	})
}

func (a *app) runHealthProbe(spec core.MachineSpec, st *healthState) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := a.engine.Exec(ctx, spec.ID, spec.HealthCheck.Command)
	ok := err == nil && result.ExitCode == 0
	a.postUI(func() {
		if ok {
			if !st.healthy {
				a.record("machine", "success", spec.Name+" 健康检查恢复", "")
			}
			st.failures = 0
			st.healthy = true
			a.refresh()
			return
		}
		st.failures++
		if st.failures >= spec.HealthCheck.HealthRetries() {
			wasHealthy := st.healthy
			st.healthy = false
			st.failures = 0
			if wasHealthy {
				a.record("machine", "error", spec.Name+" 健康检查失败", spec.HealthCheck.Command)
				a.toast(components.ToastWarning, spec.Name+" 不健康", "健康检查连续失败。")
			}
			if restartWanted(spec.RestartPolicy) {
				a.maybeAutoRestart(spec, st, "健康检查失败")
			}
		}
		a.refresh()
	})
}

// maybeAutoRestart restarts within cooldown/cap. UI thread only.
func (a *app) maybeAutoRestart(spec core.MachineSpec, st *healthState, reason string) {
	if st.gaveUp {
		return
	}
	if time.Since(st.lastRestart) > healthRestartWindow {
		st.restarts = 0
	}
	if st.restarts >= healthRestartCap {
		st.gaveUp = true
		a.record("machine", "error", spec.Name+" 自动重启已达上限", reason)
		a.toast(components.ToastError, spec.Name+" 自动重启已停止", "一小时内重启次数过多，请检查实例。")
		return
	}
	if time.Since(st.lastRestart) < 15*time.Second && st.restarts > 0 {
		return // cooldown; next tick retries
	}
	st.restarts++
	st.lastRestart = time.Now()
	a.record("machine", "info", "自动重启 "+spec.Name, reason)
	a.toast(components.ToastInfo, "自动重启 "+spec.Name, reason)
	if a.engine.Running(spec.ID) {
		a.restartMachine(spec.ID)
	} else {
		a.startMachine(spec.ID)
	}
}
