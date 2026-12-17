package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func TestInstanceListShowsLiveResourceMetersAndStopButton(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-list-monitor", Name: "monitor-node", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
		CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	startForTest(t, a, "m-list-monitor")
	tt := ui.NewTester(testView(a), 1366, 873)
	a.openPage(pageMachines)
	settle(tt)
	sawUsage := false
	for i := 0; i < 20; i++ {
		tt.Frame()
		if tt.HasText("CPU") && tt.HasText("内存") && tt.HasText("硬盘") && tt.HasText("采样中…") == false {
			sawUsage = true
			break
		}
		tt.Advance(100 * time.Millisecond)
	}
	if !sawUsage {
		t.Fatalf("instance list did not render live resource usage: %v", a.engine.Status("m-list-monitor").Usage)
	}
	if !tt.HasText("monitor-node") || !tt.HasText("停用") || !tt.HasText("实时资源") {
		t.Fatal("instance list is missing its row, resource header, or stop button")
	}
	if err := tt.Click("停用"); err != nil {
		t.Fatalf("click stop in instance list: %v", err)
	}
	settle(tt)
	if a.engine.Running("m-list-monitor") {
		t.Fatal("停用 did not stop the instance")
	}
	if a.machine("m-list-monitor") == nil {
		t.Fatal("stopping from the list removed the instance")
	}
}

func TestRegistryAddressSettings(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	tt := ui.NewTester(testView(a), 1140, 900)
	a.openPage(pageSettings)
	settle(tt)
	if !tt.HasText("OCI 镜像拉取地址") || !tt.HasText("官方 registry-1.docker.io") {
		t.Fatal("settings did not show the OCI pull address")
	}
	a.registryDraft = "mirror.example.com/hub/"
	tt.Frame()
	if err := tt.Click("保存拉取地址"); err != nil {
		t.Fatalf("save pull address: %v", err)
	}
	settle(tt)
	if a.state.Registry != "https://mirror.example.com/hub" || a.engine.Registry() != a.state.Registry {
		t.Fatalf("saved registry state=%q engine=%q err=%q", a.state.Registry, a.engine.Registry(), a.registryErr)
	}
	if a.registryDraft != a.state.Registry || a.registryErr != "" {
		t.Fatalf("draft=%q err=%q after save", a.registryDraft, a.registryErr)
	}
	a.registryDraft = "ftp://invalid.example"
	tt.Frame()
	if err := tt.Click("保存拉取地址"); err != nil {
		t.Fatalf("submit invalid pull address: %v", err)
	}
	settle(tt)
	if a.registryErr == "" || !strings.Contains(a.registryErr, "OCI 拉取地址无效") || a.engine.Registry() != "https://mirror.example.com/hub" {
		t.Fatalf("invalid address handling err=%q engine=%q", a.registryErr, a.engine.Registry())
	}
	if err := tt.Click("恢复官方地址"); err != nil {
		t.Fatalf("reset pull address: %v", err)
	}
	settle(tt)
	if a.state.Registry != "" || a.engine.Registry() != "" || a.registryDraft != "" {
		t.Fatalf("reset left state=%q engine=%q draft=%q", a.state.Registry, a.engine.Registry(), a.registryDraft)
	}
}
