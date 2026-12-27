package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestEffectiveEgressCombinesNetworkAndInstanceRules(t *testing.T) {
	networkRules := []EgressRule{
		{ID: "global-allow", Effect: "allow", Host: "example.com", Ports: []int{443}, AllowPrivate: true},
		{ID: "global-deny", Effect: "deny", Host: "*.ads.example"},
	}
	instanceRules := []EgressRule{
		{ID: "instance-allow", Effect: "allow", Host: "example.com", Ports: []int{80}},
		{ID: "instance-deny", Effect: "deny", Host: "blocked.example"},
	}
	got := EffectiveEgress(networkRules, instanceRules)
	wantIDs := []string{"global-allow", "global-deny", "instance-allow", "instance-deny"}
	if len(got) != len(wantIDs) {
		t.Fatalf("effective rules = %+v", got)
	}
	for i, id := range wantIDs {
		if got[i].ID != id {
			t.Errorf("effective rule %d = %q, want %q", i, got[i].ID, id)
		}
	}
	if len(got[0].Ports) != 1 || got[0].Ports[0] != 443 || !got[0].AllowPrivate {
		t.Fatalf("network allow was not preserved: %+v", got[0])
	}

	// The merged slice is an independent copy: UI edits cannot mutate the
	// persisted scopes behind the caller's back.
	got[0].Host = "changed.example"
	got[0].Ports[0] = 8443
	got[2].Ports[0] = 8080
	if networkRules[0].Host != "example.com" || networkRules[0].Ports[0] != 443 || instanceRules[0].Ports[0] != 80 {
		t.Fatalf("EffectiveEgress aliased its inputs: network=%+v instance=%+v", networkRules, instanceRules)
	}
	if EffectiveEgress(nil, nil) != nil {
		t.Fatal("no rules should produce no effective rules")
	}
}

func TestManagerAppliesNetworkWideRulesToItsMembers(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	networkRules := []EgressRule{{ID: "global-deny", Effect: "deny", Host: "www.baidu.com"}}
	if err := m.ConfigureNetworkEgress(DefaultNetworkID, networkRules); err != nil {
		t.Fatal(err)
	}
	// Configure validates and stores its own copy.
	if err := m.ConfigureNetworkEgress(DefaultNetworkID, []EgressRule{{Effect: "maybe", Host: "x"}}); err == nil {
		t.Fatal("invalid network rule was accepted")
	}
	networkRules[0].Host = "changed.example"

	spec := testSpec("m-global-egress", "global-egress")
	// The instance explicitly allows the same name. The network-wide deny
	// must win, so DNS refuses the name before any external traffic.
	spec.Egress = []EgressRule{{ID: "instance-allow", Effect: "allow", Host: "www.baidu.com"}}
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, spec.ID, "curl -fsS --max-time 5 http://www.baidu.com/")
	if err != nil {
		t.Fatalf("guest curl: %v", err)
	}
	if res.ExitCode == 0 {
		t.Fatalf("instance-level allow bypassed network-wide deny: %+q", res.Stdout)
	}
	if combined := strings.ToLower(res.Stdout + res.Stderr); !strings.Contains(combined, "resolve") && !strings.Contains(combined, "bad address") {
		t.Fatalf("deny did not block name resolution: exit=%d stdout=%q stderr=%q", res.ExitCode, res.Stdout, res.Stderr)
	}

	hits := m.EgressHits(spec.ID)
	if hits["global-deny"] == 0 {
		t.Fatalf("deny rule hits = %v, want > 0", hits)
	}
	if hits["instance-allow"] != 0 {
		t.Fatalf("allow rule hits = %v, want 0 (deny decided)", hits)
	}

	m.mu.Lock()
	stored := m.networkEgress[DefaultNetworkID]
	m.mu.Unlock()
	if len(stored) != 1 || stored[0].Host != "www.baidu.com" {
		t.Fatalf("manager did not keep its own copy: %+v", stored)
	}
	if err := m.ConfigureNetworkEgress(DefaultNetworkID, nil); err != nil {
		t.Fatal(err)
	}
	if effective := m.effectiveEgress(DefaultNetworkID, spec.Egress); len(effective) != 1 || effective[0].ID != "instance-allow" {
		t.Fatalf("clearing network rules left %+v", effective)
	}
}
