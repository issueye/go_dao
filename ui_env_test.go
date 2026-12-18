package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func TestMachineEnvironmentVariablesSettingsViaUI(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-ui-env", Name: "env-node", MemoryMB: 256,
		NetworkID: core.DefaultNetworkID, CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	startForTest(t, a, "m-ui-env")
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-ui-env", machineTabEnv)
	settle(tt)
	if !tt.HasText("环境变量") || !tt.HasText("保存环境变量") {
		t.Fatal("environment tab did not render")
	}
	if a.envDraft != "" {
		t.Fatalf("initial env draft = %q", a.envDraft)
	}

	a.envDraft = "# my settings\nVESSEL_UI_ENV=ui-value\nALSO=1\n"
	tt.Frame()
	if err := tt.Click("保存环境变量"); err != nil {
		t.Fatalf("save environment: %v", err)
	}
	settle(tt)
	m := a.machine("m-ui-env")
	if len(m.Env) != 2 || !strings.Contains(strings.Join(m.Env, "\n"), "VESSEL_UI_ENV=ui-value") {
		t.Fatalf("machine env = %#v", m.Env)
	}
	if !a.dirty[m.ID] || !tt.HasText("环境变量已修改，重启实例后生效。") {
		t.Fatalf("saved env should require a restart; dirty=%v texts=%v", a.dirty[m.ID], tt.Texts())
	}

	if err := tt.Click("立即重启"); err != nil {
		t.Fatalf("restart after env change: %v", err)
	}
	settle(tt)
	if a.dirty[m.ID] || !a.engine.Running(m.ID) {
		t.Fatalf("restart did not apply env: dirty=%v running=%v", a.dirty[m.ID], a.engine.Running(m.ID))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := a.engine.Exec(ctx, m.ID, "printf '%s|%s' \"$VESSEL_UI_ENV\" \"$ALSO\"")
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "ui-value|1" {
		t.Fatalf("restarted instance env = %q", res.Stdout)
	}

	a.envDraft = "NO_EQUALS\n"
	tt.Frame()
	if err := tt.Click("保存环境变量"); err != nil {
		t.Fatalf("save invalid env: %v", err)
	}
	settle(tt)
	if a.envErr == "" || !tt.HasText("无法保存环境变量") {
		t.Fatal("invalid environment was not rejected in the UI")
	}
	if strings.Contains(strings.Join(a.machine(m.ID).Env, "\n"), "NO_EQUALS") {
		t.Fatal("invalid environment leaked into machine state")
	}
}
