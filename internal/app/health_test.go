package app

import (
	"testing"
	"time"

	"vessel/internal/core"
)

func TestHealthRestartCapAndCooldown(t *testing.T) {
	a := newTestApp(t, core.State{})
	spec := core.MachineSpec{ID: "m1", Name: "web", RestartPolicy: "on-failure"}
	st := &healthState{healthy: true, restarts: healthRestartCap, lastRestart: time.Now()}
	a.maybeAutoRestart(spec, st, "test")
	if !st.gaveUp {
		t.Fatal("restart cap should give up")
	}
	// Cooldown: a restart seconds ago blocks the next one.
	st2 := &healthState{healthy: true, restarts: 1, lastRestart: time.Now()}
	a.maybeAutoRestart(spec, st2, "test")
	if st2.restarts != 1 {
		t.Fatalf("cooldown violated: restarts=%d", st2.restarts)
	}
	if !restartWanted("on-failure") || !restartWanted("always") || restartWanted("") || restartWanted("never") {
		t.Fatal("restartWanted matrix wrong")
	}
}

// Regression: on the desktop postUI is win.Update, which only queues the
// closure for the UI thread and returns immediately. healthTick must
// launch the probes it collects inside that closure; launching after
// postUI returns reads an empty slice and probes never run.
func TestHealthTickLaunchesProbesWithAsyncPostUI(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-health-async", Name: "health-async", MemoryMB: 256,
		NetworkID:   core.DefaultNetworkID,
		HealthCheck: &core.HealthCheck{Command: "false", IntervalSec: 5, Retries: 1},
		CreatedAt:   time.Now(),
	}}
	a := newTestApp(t, st)
	a.startMachine("m-health-async")
	if !a.engine.Running("m-health-async") {
		t.Fatalf("instance did not start: %s", a.createForm.Err)
	}
	t.Cleanup(func() { _ = a.engine.Stop("m-health-async") })

	// Async postUI: queue closures like win.Update instead of running
	// them inline; the test pumps the queue as the UI thread would.
	queue := make(chan func(), 16)
	a.postUI = func(fn func()) { queue <- fn }

	a.healthTick()
	if len(queue) != 1 {
		t.Fatalf("healthTick queued %d closures, want 1", len(queue))
	}
	// Pump queued UI closures until the probe result lands. The probe
	// runs in its own goroutine and posts its result back via postUI,
	// so keep pumping until the state flips or we time out.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if hs := a.health["m-health-async"]; hs != nil && !hs.healthy {
			return // probe ran, failed once, marked unhealthy
		}
		if time.Now().After(deadline) {
			t.Fatal("health probe never ran with async postUI: instance still healthy after 30s")
		}
		select {
		case fn := <-queue:
			fn()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
