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
