package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func TestOverviewInstanceRowOffersIPCopy(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-copy-ui", Name: "copy-node", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
		CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	tt := ui.NewTester(testView(a), 1366, 873)
	settle(tt)
	if !tt.HasText("copy-node") || !tt.HasText("172.30.0.1") {
		t.Fatal("overview instance row did not show the assigned IP")
	}
	if !tt.HasText("512 MB 内存") && !tt.HasText("256 MB 内存") {
		t.Fatal("overview instance row did not show the memory summary")
	}
	if err := tt.Click("复制 IP 地址 172.30.0.1"); err != nil {
		t.Fatalf("click IP copy button: %v", err)
	}
	settle(tt)
	if !tt.HasText("已复制 IP 地址") {
		t.Fatal("copying the IP did not show confirmation")
	}
}

func TestNetworkWideEgressRulesViaUI(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-global-ui", Name: "global-node", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
		CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	tt := ui.NewTester(testView(a), 1366, 873)
	a.openPage(pageNetworks)
	a.networkID = core.DefaultNetworkID
	settle(tt)
	if !tt.HasText("总出站防火墙") {
		t.Fatal("network page did not show the overall outbound firewall")
	}
	if err := tt.Click("添加总规则"); err != nil {
		t.Fatalf("open network egress dialog: %v", err)
	}
	settle(tt)
	if !a.ruleOpen || a.ruleNetwork != core.DefaultNetworkID || !tt.HasText("添加网络总出站规则") {
		t.Fatalf("network egress dialog did not open: open=%v network=%q", a.ruleOpen, a.ruleNetwork)
	}
	tt.Type("api.example.com")
	a.ruleForm.Ports = "443"
	if err := tt.Click("保存规则"); err != nil {
		t.Fatalf("save network egress rule: %v", err)
	}
	settle(tt)
	network := a.state.FindNetwork(core.DefaultNetworkID)
	if a.ruleOpen || network == nil || len(network.Egress) != 1 {
		t.Fatalf("network rule not saved: open=%v rules=%+v err=%s", a.ruleOpen, network.Egress, a.ruleForm.Err)
	}
	rule := network.Egress[0]
	if rule.Host != "api.example.com" || rule.Effect != "allow" || len(rule.Ports) != 1 || rule.Ports[0] != 443 {
		t.Fatalf("saved network rule = %+v", rule)
	}
	// An instance with no rules of its own inherits the network's allow rule.
	m := a.machine("m-global-ui")
	effective := a.effectiveEgress(m)
	if len(effective) != 1 || effective[0].Host != "api.example.com" {
		t.Fatalf("effective rules for member = %+v", effective)
	}
	if !a.engine.Running(m.ID) {
		// Verify the runtime took the same combined policy, without needing
		// external connectivity: a network-wide deny blocks resolution even
		// when the instance has its own allow.
		startForTest(t, a, m.ID)
		if err := a.engine.ConfigureNetworkEgress(core.DefaultNetworkID, []core.EgressRule{{ID: "deny", Effect: "deny", Host: "www.baidu.com"}}); err != nil {
			t.Fatal(err)
		}
		// The running instance keeps its current policy until restart; the
		// next start receives the changed network policy.
		_ = a.engine.Stop(m.ID)
		m.Egress = []core.EgressRule{{ID: "own-allow", Effect: "allow", Host: "www.baidu.com"}}
		restarted := cloneMachineSpec(*m)
		if _, err := a.engine.Start(t.Context(), restarted); err != nil {
			t.Fatal(err)
		}
		res, err := a.engine.Exec(t.Context(), m.ID, "curl -fsS --max-time 5 http://www.baidu.com/")
		if err != nil {
			t.Fatal(err)
		}
		if res.ExitCode == 0 || !strings.Contains(strings.ToLower(res.Stdout+res.Stderr), "resolve") {
			t.Fatalf("network-wide deny did not win over instance allow: exit=%d stdout=%q stderr=%q", res.ExitCode, res.Stdout, res.Stderr)
		}
		_ = a.engine.Stop(m.ID)
	}

	// Deleting the overall rule updates both state and runtime policy.
	if err := tt.Click("删除此规则"); err != nil {
		t.Fatalf("delete network rule: %v", err)
	}
	settle(tt)
	if len(a.state.FindNetwork(core.DefaultNetworkID).Egress) != 0 {
		t.Fatal("network rule was not removed")
	}
}
