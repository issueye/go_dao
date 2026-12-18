package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func TestMountOwnerSettingViaFolderDialog(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-ui-owner", Name: "owner-node", MemoryMB: 256,
		NetworkID: core.DefaultNetworkID, CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-ui-owner", machineTabFolders)
	settle(tt)
	if err := tt.Click("添加文件夹映射"); err != nil {
		t.Fatalf("open folder mapping dialog: %v", err)
	}
	settle(tt)
	if !tt.HasText("guest 属主 UID:GID（可选）") {
		t.Fatal("guest owner field missing from folder mapping dialog")
	}
	host := t.TempDir()
	a.mountForm.HostPath = host
	a.mountForm.GuestPath = "/data"
	a.mountForm.Owner = "999"
	a.submitMount()
	m := a.machine("m-ui-owner")
	if len(m.Mounts) != 1 || m.Mounts[0].Owner != "999:999" {
		t.Fatalf("mount after submit = %+v", m.Mounts)
	}
	a.refresh()
	settle(tt)
	if !tt.HasText("guest 属主 999:999") {
		t.Fatal("mount row does not show normalized guest owner")
	}

	if err := tt.Click("添加文件夹映射"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	a.mountForm.HostPath = host
	a.mountForm.GuestPath = "/second"
	a.mountForm.Owner = "not-a-uid"
	a.submitMount()
	if a.mountForm.Err == "" || !strings.Contains(a.mountForm.Err, "guest 属主") {
		t.Fatalf("invalid owner error = %q", a.mountForm.Err)
	}
	if len(m.Mounts) != 1 {
		t.Fatal("invalid owner created a mount")
	}
}
