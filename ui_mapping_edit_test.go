package main

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func TestEditFolderAndPortMappingsViaUI(t *testing.T) {
	hostA, hostB := t.TempDir(), t.TempDir()
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-edit-mapping", Name: "edit-mapping", MemoryMB: 256,
		NetworkID: core.DefaultNetworkID, CreatedAt: time.Now(),
		Mounts: []core.MountSpec{{
			ID: "mount-orig", HostPath: hostA, GuestPath: "/work", ReadOnly: true,
		}},
		Ports: []core.PortSpec{{
			ID: "port-orig", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 18080, GuestPort: 8080,
		}},
	}}
	a := newTestApp(t, st)
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-edit-mapping", machineTabFolders)
	settle(tt)

	if err := tt.Click("编辑文件夹映射"); err != nil {
		t.Fatalf("open edit mount dialog: %v", err)
	}
	settle(tt)
	if !a.mountOpen || a.mountEditID != "mount-orig" {
		t.Fatalf("editing mount dialog state: open=%v editID=%q", a.mountOpen, a.mountEditID)
	}
	if a.mountForm.HostPath != hostA || a.mountForm.GuestPath != "/work" ||
		!a.mountForm.ReadOnly || a.mountForm.Owner != "" {
		t.Fatalf("mount form was not prefilled: %+v", a.mountForm)
	}
	if !tt.HasText("编辑文件夹映射") || !tt.HasText("保存修改") {
		t.Fatal("edit mount dialog wording missing")
	}

	a.mountForm.HostPath = hostB
	a.mountForm.GuestPath = "/newpath"
	a.mountForm.Owner = "999"
	a.mountForm.ReadOnly = false
	tt.Frame()
	if err := tt.Click("保存修改"); err != nil {
		t.Fatalf("save edited mount: %v", err)
	}
	settle(tt)
	m := a.machine("m-edit-mapping")
	if a.mountOpen || a.mountEditID != "" || len(m.Mounts) != 1 {
		t.Fatalf("edited mount not saved in place: open=%v mounts=%+v err=%s", a.mountOpen, m.Mounts, a.mountForm.Err)
	}
	if got := m.Mounts[0]; got.ID != "mount-orig" || got.HostPath != hostB ||
		got.GuestPath != "/newpath" || got.ReadOnly || got.Owner != "999:999" {
		t.Fatalf("edited mount = %+v", got)
	}
	if a.dirty[m.ID] {
		t.Fatal("stopped instance should not be marked dirty after editing a mount")
	}

	tt.Advance(7 * time.Second)
	tt.Frame()
	a.openMachine(m.ID, machineTabNetwork)
	settle(tt)
	if err := tt.Click("编辑端口映射"); err != nil {
		t.Fatalf("open edit port dialog: %v", err)
	}
	settle(tt)
	if !a.portOpen || a.portEditID != "port-orig" ||
		a.portForm.HostPort != "18080" || a.portForm.GuestPort != "8080" {
		t.Fatalf("edit port form was not prefilled: %+v", a.portForm)
	}
	if !tt.HasText("编辑端口映射") || !tt.HasText("保存修改") {
		t.Fatal("edit port dialog wording missing")
	}
	a.portForm.Proto = "udp"
	a.portForm.HostPort = "18081"
	a.portForm.GuestPort = "8081"
	tt.Frame()
	if err := tt.Click("保存修改"); err != nil {
		t.Fatalf("save edited port: %v", err)
	}
	settle(tt)
	if a.portOpen || a.portEditID != "" || len(m.Ports) != 1 {
		t.Fatalf("edited port not saved in place: open=%v ports=%+v err=%s", a.portOpen, m.Ports, a.portForm.Err)
	}
	if got := m.Ports[0]; got.ID != "port-orig" || got.Proto != "udp" ||
		got.HostPort != 18081 || got.GuestPort != 8081 {
		t.Fatalf("edited port = %+v", got)
	}

	tt.Advance(7 * time.Second)
	tt.Frame()
	if err := tt.Click("编辑端口映射"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	a.portForm.GuestPort = "0"
	tt.Frame()
	if err := tt.Click("保存修改"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.portOpen || a.portForm.Err == "" || a.portEditID != "port-orig" {
		t.Fatalf("invalid edited port should keep dialog open: open=%v err=%q", a.portOpen, a.portForm.Err)
	}
	if m.Ports[0].GuestPort != 8081 {
		t.Fatalf("invalid edit changed saved port: %+v", m.Ports[0])
	}
}

func TestEditingLivePortRebindsAndRestoresOnFailure(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-port-edit-live", Name: "port-edit-live", MemoryMB: 256,
		NetworkID: core.DefaultNetworkID, CreatedAt: time.Now(),
		Ports: []core.PortSpec{{
			ID: "port-live", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 8080,
		}},
	}}
	a := newTestApp(t, st)
	startForTest(t, a, "m-port-edit-live")
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-port-edit-live", machineTabNetwork)
	settle(tt)
	if live := a.engine.Status("m-port-edit-live").Published; len(live) != 1 || live[0].GuestPort != 8080 {
		t.Fatalf("initial live port = %+v", live)
	}
	if err := tt.Click("编辑端口映射"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	a.portForm.GuestPort = "9090"
	tt.Frame()
	if err := tt.Click("保存修改"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	m := a.machine("m-port-edit-live")
	if len(m.Ports) != 1 || m.Ports[0].ID != "port-live" || m.Ports[0].GuestPort != 9090 {
		t.Fatalf("live edit changed wrong spec: %+v", m.Ports)
	}
	live := a.engine.Status(m.ID).Published
	if len(live) != 1 || live[0].PortID != "port-live" || live[0].GuestPort != 9090 {
		t.Fatalf("live edit did not republish with same port ID: %+v", live)
	}

	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	blockedPort := blocker.Addr().(*net.TCPAddr).Port
	tt.Advance(7 * time.Second)
	tt.Frame()
	if err := tt.Click("编辑端口映射"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	a.portForm.HostPort = strconv.Itoa(blockedPort)
	tt.Frame()
	if err := tt.Click("保存修改"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.portOpen || a.portEditID != "port-live" || a.portForm.Err == "" {
		t.Fatalf("occupied port should fail inside edit dialog: open=%v err=%q", a.portOpen, a.portForm.Err)
	}
	if m.Ports[0].HostPort != 0 || m.Ports[0].GuestPort != 9090 {
		t.Fatalf("failed edit changed saved port: %+v", m.Ports[0])
	}
	live = a.engine.Status(m.ID).Published
	if len(live) != 1 || live[0].PortID != "port-live" || live[0].GuestPort != 9090 {
		t.Fatalf("failed edit did not restore the old live binding: %+v", live)
	}
	if !strings.Contains(a.portForm.Err, "address already in use") {
		t.Logf("occupied port error: %q", a.portForm.Err)
	}
}
