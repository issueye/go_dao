package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNetworkAssignsStableAddressesReachableInsideGuests(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var st State
	st.Version = 2
	st.Networks = []NetworkSpec{{ID: DefaultNetworkID, Name: "default"}}
	alpha := testSpec("m-ip-alpha", "alpha")
	beta := testSpec("m-ip-beta", "beta")
	st.Machines = []MachineSpec{alpha, beta}
	NormalizeState(&st)
	alpha, beta = st.Machines[0], st.Machines[1]
	if alpha.IPAddress != "172.30.0.1" || beta.IPAddress != "172.30.0.2" {
		t.Fatalf("allocated addresses = %q, %q", alpha.IPAddress, beta.IPAddress)
	}

	m := testManager(t)
	for _, spec := range []MachineSpec{alpha, beta} {
		if _, err := m.Start(ctx, spec); err != nil {
			t.Fatalf("start %s: %v", spec.Name, err)
		}
	}

	for _, tc := range []struct {
		id   string
		want string
	}{
		{alpha.ID, "inet 172.30.0.1/32 scope global eth0"},
		{beta.ID, "inet 172.30.0.2/32 scope global eth0"},
	} {
		res, err := m.Exec(ctx, tc.id, "ip -4 addr show dev eth0")
		if err != nil {
			t.Fatalf("read addresses of %s: %v", tc.id, err)
		}
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, tc.want) {
			t.Fatalf("%s: ip addr = %q (%s), want %q", tc.id, res.Stdout, res.Stderr, tc.want)
		}
	}

	for _, command := range []string{
		"ping -c 1 -W 2 172.30.0.2",
		"ping -c 1 -W 2 beta",
	} {
		res, err := m.Exec(ctx, alpha.ID, command)
		if err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, "1 packets received") || !strings.Contains(res.Stdout, "0% packet loss") {
			t.Fatalf("%s failed in guest: exit=%d stdout=%q stderr=%q", command, res.ExitCode, res.Stdout, res.Stderr)
		}
	}

	// A TCP client on alpha sees beta's address as its peer. The reply has
	// to go back to the /32 alias the guest used as its source.
	type outcome struct {
		res ExecResult
		err error
	}
	served := make(chan outcome, 1)
	go func() {
		res, err := m.Exec(ctx, beta.ID, "nc -l -p 8080 > /tmp/got 2>/tmp/nc.err")
		served <- outcome{res, err}
	}()
	listening := false
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		res, err := m.Exec(ctx, beta.ID, "grep -q ':1F90 .* 0A ' /proc/net/tcp")
		if err == nil && res.ExitCode == 0 {
			listening = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !listening {
		t.Fatal("guest listener on port 8080 did not start")
	}
	client, err := m.Exec(ctx, alpha.ID, "echo ip-tcp-ok | nc -w 3 172.30.0.2 8080")
	if err != nil {
		t.Fatalf("guest TCP client: %v", err)
	}
	if client.ExitCode != 0 {
		t.Fatalf("guest TCP client exit=%d stdout=%q stderr=%q", client.ExitCode, client.Stdout, client.Stderr)
	}
	select {
	case out := <-served:
		if out.err != nil {
			t.Fatalf("guest TCP listener: %v", out.err)
		}
		if out.res.ExitCode != 0 {
			t.Fatalf("guest TCP listener exit=%d stdout=%q stderr=%q", out.res.ExitCode, out.res.Stdout, out.res.Stderr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("guest TCP listener did not receive the connection")
	}
	got, err := m.Exec(ctx, beta.ID, "cat /tmp/got")
	if err != nil {
		t.Fatal(err)
	}
	if got.Stdout != "ip-tcp-ok\n" {
		t.Fatalf("guest listener received %q, want %q", got.Stdout, "ip-tcp-ok\n")
	}
}

func TestStartRejectsDuplicateMemberAddress(t *testing.T) {
	m := testManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	alpha := testSpec("m-dup-a", "alpha")
	alpha.IPAddress = "172.30.0.1"
	if _, err := m.Start(ctx, alpha); err != nil {
		t.Fatal(err)
	}
	beta := testSpec("m-dup-b", "beta")
	beta.IPAddress = "172.30.0.1"
	if _, err := m.Start(ctx, beta); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("duplicate address was accepted or reported unexpectedly: %v", err)
	}
	if m.Running(beta.ID) {
		t.Fatal("instance with duplicate address is running")
	}
}
