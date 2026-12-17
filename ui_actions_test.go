package main

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func startForTest(t *testing.T, a *app, id string) {
	t.Helper()
	m := a.machine(id)
	if m == nil {
		t.Fatalf("machine %s missing", id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := a.engine.Start(ctx, cloneMachineSpec(*m)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.engine.Stop(id) })
}

func waitTerminalContains(t *testing.T, tt *ui.Tester, term *terminal.Terminal, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(term.Text(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	got := term.Text()
	if len(got) > 4000 {
		got = got[len(got)-4000:]
	}
	t.Fatalf("terminal never contained %q within %s; screen tail: %q", want, timeout, got)
}

func waitTerminalReady(t *testing.T, tt *ui.Tester, term *terminal.Terminal) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.TrimSpace(term.Text()) != "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	t.Fatal("PTY shell did not draw its prompt")
}

// typeTerminalText sends one text event per rune, as typing does. The
// terminal plugin's own tests do this: one InputText event for a whole
// command can race the terminal view's keyboard state.
func typeTerminalText(tt *ui.Tester, text string) {
	for _, r := range text {
		tt.Type(string(r))
	}
}

func TestCreateAndDeleteNetworkViaUI(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	tt := ui.NewTester(testView(a), 1140, 820)
	settle(tt)
	a.openPage(pageNetworks)
	settle(tt)
	if err := tt.Click("新建网络"); err != nil {
		t.Fatalf("open network dialog: %v", err)
	}
	settle(tt)
	if !a.networkOpen || !tt.HasText("新建内部网络") {
		t.Fatal("network dialog did not open")
	}
	tt.Type("dev-net")
	a.networkForm.Description = "开发网络"
	if err := tt.Click("创建网络"); err != nil {
		t.Fatalf("submit network: %v", err)
	}
	settle(tt)
	if a.networkOpen {
		t.Fatalf("network dialog stayed open: %s", a.networkForm.Err)
	}
	n := a.state.FindNetwork(a.networkID)
	if n == nil || n.Name != "dev-net" || n.Description != "开发网络" {
		t.Fatalf("created network not selected: %+v networkID=%q", n, a.networkID)
	}
	createdID := n.ID

	if err := tt.Click("删除网络"); err != nil {
		t.Fatalf("request network delete: %v", err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if !a.deleteNetworkOpen {
		t.Fatal("delete-network alert did not open")
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("confirm network delete: %v", err)
	}
	settle(tt)
	if a.state.FindNetwork(createdID) != nil {
		t.Fatal("network was not removed from state")
	}
	if a.networkID != core.DefaultNetworkID {
		t.Fatalf("selection = %q, want default", a.networkID)
	}
}

func TestEgressPortsRestartFlowViaUI(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-ui-net", Name: "net-node", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
		CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	startForTest(t, a, "m-ui-net")
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-ui-net", machineTabNetwork)
	settle(tt)

	if err := tt.Click("添加规则"); err != nil {
		t.Fatalf("open egress dialog: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !a.ruleOpen || !tt.HasText("添加出站规则") {
		t.Fatal("egress dialog did not open")
	}
	tt.Type("api.example.com")
	a.ruleForm.Ports = "443"
	a.ruleForm.AllowPrivate = true
	if err := tt.Click("保存规则"); err != nil {
		t.Fatalf("submit egress rule: %v", err)
	}
	settle(tt)
	m := a.machine("m-ui-net")
	if a.ruleOpen || len(m.Egress) != 1 {
		t.Fatalf("rule not added: open=%v rules=%+v err=%s", a.ruleOpen, m.Egress, a.ruleForm.Err)
	}
	if !a.dirty[m.ID] {
		t.Fatal("running machine should be marked dirty after egress change")
	}
	if !tt.HasText("有尚未应用的网络更改") {
		t.Fatal("pending-change notice missing")
	}
	if err := tt.Click("立即重启"); err != nil {
		t.Fatalf("restart for new policy: %v", err)
	}
	settle(tt)
	if a.dirty[m.ID] || !a.engine.Running(m.ID) {
		t.Fatalf("restart did not apply policy: dirty=%v running=%v", a.dirty[m.ID], a.engine.Running(m.ID))
	}

	if err := tt.Click("添加端口"); err != nil {
		t.Fatalf("open port dialog: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !a.portOpen || !tt.HasText("添加端口映射") {
		t.Fatal("port dialog did not open")
	}
	if err := tt.Click("发布端口"); err != nil {
		t.Fatalf("publish port: %v", err)
	}
	settle(tt)
	m = a.machine("m-ui-net")
	if a.portOpen || len(m.Ports) != 1 {
		t.Fatalf("port not saved: open=%v ports=%+v err=%s", a.portOpen, m.Ports, a.portForm.Err)
	}
	if st := a.engine.Status(m.ID); len(st.Published) != 1 || st.Published[0].HostAddr == "" {
		t.Fatalf("published socket missing: %+v", st.Published)
	}
	tt.Advance(7 * time.Second)
	tt.Frame()

	if err := tt.Click("删除此规则"); err != nil {
		t.Fatalf("delete egress rule: %v", err)
	}
	settle(tt)
	if len(a.machine("m-ui-net").Egress) != 0 {
		t.Fatal("egress rule was not removed")
	}
	tt.Advance(7 * time.Second)
	tt.Frame()
	if err := tt.Click("删除端口映射"); err != nil {
		t.Fatalf("delete port mapping: %v", err)
	}
	settle(tt)
	if len(a.machine("m-ui-net").Ports) != 0 || len(a.engine.Status("m-ui-net").Published) != 0 {
		t.Fatal("port mapping was not removed from spec and live state")
	}
}

func TestSnapshotAndRuntimePackButtons(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-pack-ui", Name: "pack-node", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
		Egress:    []core.EgressRule{{ID: "r-pack", Effect: "allow", Host: "example.com", Ports: []int{80}}},
		CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	startForTest(t, a, "m-pack-ui")
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-pack-ui", machineTabPackages)
	settle(tt)

	if err := tt.Click("创建 .snap 快照"); err != nil {
		t.Fatalf("snapshot button: %v", err)
	}
	settle(tt)
	var snap core.Artifact
	for i := range a.state.Artifacts {
		if a.state.Artifacts[i].Kind == core.KindSnapshot {
			snap = a.state.Artifacts[i]
			break
		}
	}
	if snap.Path == "" {
		t.Fatal("snapshot artifact was not recorded")
	}
	if data, err := os.ReadFile(snap.Path); err != nil || !strings.HasPrefix(string(data), "go-linux snapshot\n") {
		t.Fatalf("snapshot file invalid: %v", err)
	}

	if err := tt.Click("生成 .vesselpack"); err != nil {
		t.Fatalf("runtime pack button: %v", err)
	}
	settle(tt)
	var pack core.Artifact
	for i := range a.state.Artifacts {
		if a.state.Artifacts[i].Kind == core.KindRuntime {
			pack = a.state.Artifacts[i]
			break
		}
	}
	if pack.Path == "" {
		t.Fatal("runtime pack artifact was not recorded")
	}
	zr, err := zip.OpenReader(pack.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	found := false
	for _, f := range zr.File {
		if f.Name == "manifest.json" {
			found = true
		}
	}
	if !found {
		t.Fatal("runtime pack has no manifest.json")
	}
	if !tt.HasText(pack.Name) {
		t.Fatal("new artifact not shown in the instance's product list")
	}
}

func TestDeleteMachineViaAlert(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{ID: "m-del-ui", Name: "delete-me", MemoryMB: 256, NetworkID: core.DefaultNetworkID, CreatedAt: time.Now()}}
	a := newTestApp(t, st)
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-del-ui", machineTabOverview)
	settle(tt)
	if err := tt.Click("删除实例"); err != nil {
		t.Fatalf("request delete: %v", err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if !a.deleteMachineOpen || !tt.HasText("删除 delete-me？") {
		t.Fatal("delete-machine alert did not open")
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	settle(tt)
	if len(a.state.Machines) != 0 || a.page != pageMachines {
		t.Fatalf("machine not removed: machines=%d page=%s", len(a.state.Machines), a.page)
	}
	if !tt.HasText("还没有 Linux 实例") {
		t.Fatal("empty machine page not shown after delete")
	}
}

func TestAppearanceAndSidebarNavigation(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	var applied string
	a.setTheme = func(v string) { applied = v }
	tt := ui.NewTester(fullTestView(a), 1380, 860)
	settle(tt)
	a.openPage(pageSettings)
	settle(tt)
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("choose dark appearance: %v", err)
	}
	tt.Frame()
	if a.state.Appearance != "dark" || applied != "dark" {
		t.Fatalf("appearance not applied: state=%q applied=%q", a.state.Appearance, applied)
	}
	if err := tt.Click("概览"); err != nil {
		t.Fatalf("navigate from sidebar: %v", err)
	}
	settle(tt)
	if a.page != pageOverview {
		t.Fatalf("page = %q after sidebar click, want overview", a.page)
	}
	if !tt.HasText("在一台桌面应用里，") && !tt.HasText("在一台桌面应用里，\n运行真正的 Linux。") {
		t.Fatal("overview heading missing after navigation")
	}
}

func TestFolderMappingDialogAndRestartFlow(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-ui-mount", Name: "mount-node", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
		CreatedAt: time.Now(),
	}}
	hostDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostDir, "hello.txt"), []byte("from-ui-host"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, st)
	startForTest(t, a, "m-ui-mount")
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-ui-mount", machineTabFolders)
	settle(tt)
	if !tt.HasText("还没有文件夹映射") {
		t.Fatal("empty folder-mapping state is missing")
	}
	if err := tt.Click("添加文件夹映射"); err != nil {
		t.Fatalf("open folder mount dialog: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !a.mountOpen || !tt.HasText("Linux 内路径") {
		t.Fatal("folder mapping dialog did not open")
	}
	tt.Type(hostDir)
	if a.mountForm.HostPath != hostDir {
		t.Fatalf("host folder input = %q, want %q", a.mountForm.HostPath, hostDir)
	}
	if a.mountForm.GuestPath != "/work" || !a.mountForm.ReadOnly {
		t.Fatalf("unexpected mount defaults: %+v", a.mountForm)
	}
	if err := tt.Click("添加映射"); err != nil {
		t.Fatalf("submit folder mount: %v", err)
	}
	settle(tt)
	m := a.machine("m-ui-mount")
	if a.mountOpen || len(m.Mounts) != 1 {
		t.Fatalf("mount not added: open=%v mounts=%+v err=%s", a.mountOpen, m.Mounts, a.mountForm.Err)
	}
	if m.Mounts[0].GuestPath != "/work" || !m.Mounts[0].ReadOnly {
		t.Fatalf("unexpected mount: %+v", m.Mounts[0])
	}
	if !a.dirty[m.ID] {
		t.Fatal("running instance should be marked dirty after adding a mount")
	}
	if !tt.HasText("有尚未应用的文件夹映射更改") {
		t.Fatal("pending folder-mapping notice missing")
	}
	if err := tt.Click("立即重启"); err != nil {
		t.Fatalf("restart to apply folder mount: %v", err)
	}
	settle(tt)
	if a.dirty[m.ID] || !a.engine.Running(m.ID) {
		t.Fatalf("restart did not apply mount: dirty=%v running=%v", a.dirty[m.ID], a.engine.Running(m.ID))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := a.engine.Exec(ctx, m.ID, "cat /work/hello.txt")
	if err != nil || strings.TrimSpace(res.Stdout) != "from-ui-host" {
		t.Fatalf("mounted host file not visible in guest: %+v, %v", res, err)
	}
	res, err = a.engine.Exec(ctx, m.ID, "echo nope > /work/nope.txt")
	if err != nil || res.ExitCode == 0 {
		t.Fatalf("read-only mount allowed a guest write: %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(hostDir, "nope.txt")); !os.IsNotExist(err) {
		t.Fatalf("read-only mount changed the host folder: %v", err)
	}

	if err := tt.Click("删除文件夹映射"); err != nil {
		t.Fatalf("delete folder mapping: %v", err)
	}
	tt.Advance(7 * time.Second)
	tt.Frame()
	if len(a.machine("m-ui-mount").Mounts) != 0 || !a.dirty[m.ID] {
		t.Fatalf("mount not removed/pending after delete: %+v dirty=%v", a.machine("m-ui-mount").Mounts, a.dirty[m.ID])
	}
}

func TestPtyTerminalSessionViaUI(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{{
		ID: "m-ui-session", Name: "session-node", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
		CreatedAt: time.Now(),
	}}
	a := newTestApp(t, st)
	startForTest(t, a, "m-ui-session")
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine("m-ui-session", machineTabTerminal)
	settle(tt)
	ts := a.term("m-ui-session")
	if ts.term == nil || !terminalAlive(ts.term) {
		t.Fatalf("PTY terminal did not connect automatically; err=%q texts=%v", ts.connectErr, tt.Texts())
	}
	first := ts.term
	if !tt.HasText("PTY 会话已连接") {
		t.Fatalf("connected terminal header missing; texts=%v", tt.Texts())
	}
	waitTerminalReady(t, tt, first)
	// The terminal's first view resizes it from 80x24, which makes the shell
	// redraw its prompt. Let that WINCH redraw settle before typing.
	time.Sleep(500 * time.Millisecond)
	tt.Frame()

	// No click or field: the terminal view has focus on appearance, so keys
	// typed straight into the console go to the PTY shell.
	typeLine := func(command string) {
		t.Helper()
		typeTerminalText(tt, command)
		tt.Key(0, ui.KeyEnter)
	}
	typeLine("cd /tmp")
	waitTerminalContains(t, tt, first, "/tmp #", 6*time.Second)
	typeLine("export VESSEL_UI_SESSION=kept")
	typeLine("echo ENVREADY")
	waitTerminalContains(t, tt, first, "\nENVREADY", 6*time.Second)
	typeLine("printf 'PERSIST:%s:%s\\n' \"$PWD\" \"$VESSEL_UI_SESSION\"")
	waitTerminalContains(t, tt, first, "PERSIST:/tmp:kept", 6*time.Second)
	if a.term("m-ui-session").term != first {
		t.Fatal("typing replaced the terminal session between commands")
	}
	if !tt.HasText("快捷命令") {
		t.Fatal("terminal quick-command bar missing")
	}

	if err := tt.Click("断开会话"); err != nil {
		t.Fatalf("disconnect terminal: %v", err)
	}
	settle(tt)
	if a.term("m-ui-session").term != nil {
		t.Fatal("terminal was not removed after disconnect")
	}
	if !tt.HasText("连接 Linux PTY 终端") {
		t.Fatal("disconnected PTY panel missing")
	}
	if err := tt.Click("连接 PTY 终端"); err != nil {
		t.Fatalf("reconnect terminal: %v", err)
	}
	settle(tt)
	second := a.term("m-ui-session").term
	if second == nil || second == first || !terminalAlive(second) {
		t.Fatalf("reconnect did not create a new live PTY terminal; err=%q", a.term("m-ui-session").connectErr)
	}
	waitTerminalReady(t, tt, second)
	time.Sleep(500 * time.Millisecond)
	tt.Frame()
	typeLine("printf 'NEWSHELL:%s:%s\\n' \"$PWD\" \"$VESSEL_UI_SESSION\"")
	waitTerminalContains(t, tt, second, "NEWSHELL:/", 6*time.Second)
	if strings.Contains(second.Text(), "NEWSHELL:/tmp") {
		t.Fatal("new PTY session unexpectedly kept the old shell's cwd")
	}

	// The quick-command button sends into the PTY and gives the terminal its
	// keyboard focus back, so typing continues without another click.
	if err := tt.Click("uname -a"); err != nil {
		t.Fatalf("quick command: %v", err)
	}
	waitTerminalContains(t, tt, second, "aarch64 Linux", 6*time.Second)
	time.Sleep(100 * time.Millisecond)
	tt.Frame()
	typeLine("printf 'FOCUS:%s\\n' ok")
	waitTerminalContains(t, tt, second, "FOCUS:ok", 6*time.Second)

	// Typing exit ends the PTY shell; the page offers a fresh session rather
	// than silently reconnecting in an automatic loop.
	typeLine("exit")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.term("m-ui-session").term != nil {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if a.term("m-ui-session").term != nil {
		t.Fatal("typing exit did not end the PTY terminal")
	}
	if a.term("m-ui-session").autoConnect {
		t.Fatal("an exited terminal would automatically reconnect")
	}
	tt.Frame()
	if !tt.HasText("重新连接 PTY 终端") {
		t.Fatal("reconnect-after-exit button missing")
	}
	if err := tt.Click("重新连接 PTY 终端"); err != nil {
		t.Fatalf("reconnect after exit: %v", err)
	}
	settle(tt)
	if a.term("m-ui-session").term == nil || !terminalAlive(a.term("m-ui-session").term) {
		t.Fatalf("reconnect after exit did not open a terminal: %q", a.term("m-ui-session").connectErr)
	}
}
