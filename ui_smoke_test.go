package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"

	"vessel/internal/core"
)

func newTestApp(t *testing.T, st core.State) *app {
	t.Helper()
	dir := t.TempDir()
	store := core.NewStore(filepath.Join(dir, "workspace", "state.json"))
	mgr, err := core.NewManager(core.Options{
		ImagesDir:    filepath.Join(dir, "workspace", "images"),
		ArtifactsDir: filepath.Join(dir, "workspace", "artifacts"),
	})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(st, store, mgr)
	a.makeSync()
	t.Cleanup(mgr.Shutdown)
	return a
}

func testView(a *app) func(*ui.Context) {
	return func(c *ui.Context) {
		theme.Apply(c)
		a.content(c)
		components.Toasts(c, components.ToastOptions{Placement: components.ToastBottomEnd})
	}
}

// fullTestView includes the sidebar beside page content so navigation and
// narrow-width layout can be exercised without a native window. The real
// window adds its floating title bar around the same two builders.
func fullTestView(a *app) func(*ui.Context) {
	return func(c *ui.Context) {
		theme.Apply(c)
		t := c.Theme()
		ui.Row(c).Fill().Background(t.Background).Children(func() {
			ui.Column(c).Width(244).Shrink(0).FillHeight().Background(t.Surface).Children(func() {
				a.sidebarView(c)
			})
			ui.Box(c).Width(1).FillHeight().Background(t.Border)
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(t.Background).Children(func() {
				a.content(c)
			})
		})
		components.Toasts(c, components.ToastOptions{Placement: components.ToastBottomEnd})
	}
}

func savePreview(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if os.Getenv("VESSEL_WRITE_PREVIEWS") == "" {
		return
	}
	dir := filepath.Join("docs", "screenshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	img := tt.Image()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyOverviewSmoke(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	tt := ui.NewTester(testView(a), 1140, 820)
	tt.Frame()
	if !tt.HasText("概览") {
		t.Fatalf("overview heading missing; texts sample: %v", tt.Texts()[:min(20, len(tt.Texts()))])
	}
	if !tt.HasText("在一台桌面应用里，") && !tt.HasText("在一台桌面应用里，\n运行真正的 Linux。") {
		t.Fatalf("welcome headline missing: %v", tt.Texts()[:min(20, len(tt.Texts()))])
	}
	if tt.FramePending() {
		t.Log("frame pending after initial overview frame")
	}
	savePreview(t, tt, "01-overview-empty")
	t.Logf("texts=%d", len(tt.Texts()))
}

func TestOverviewWithMachineSmoke(t *testing.T) {
	st := core.DefaultState()
	st.Networks = append(st.Networks, core.NetworkSpec{
		ID: "net-lab", Name: "lab-net", Description: "实验网络", CreatedAt: time.Now(),
	})
	st.Machines = []core.MachineSpec{
		{
			ID: "m-edge", Name: "edge-gateway", ImageRef: "", MemoryMB: 256,
			NetworkID: core.DefaultNetworkID, Egress: []core.EgressRule{
				{ID: "r1", Effect: "allow", Host: "example.com", Ports: []int{80, 443}},
			},
			Ports:     []core.PortSpec{{ID: "p1", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 8080}},
			CreatedAt: time.Now().Add(-4 * time.Minute),
		},
		{ID: "m-lab", Name: "lab-worker", MemoryMB: 512, NetworkID: "net-lab", CreatedAt: time.Now().Add(-2 * time.Minute)},
		{ID: "m-db", Name: "postgres-lab", ImageRef: "postgres:17-alpine", MemoryMB: 1024, NetworkID: "net-lab", CreatedAt: time.Now().Add(-time.Hour)},
	}
	st.Activity = []core.Activity{
		{ID: "a1", Time: time.Now().Add(-time.Minute), Kind: "machine", Level: "success", Message: "创建并启动实例 edge-gateway", Detail: "go-linux 基础系统 · 256 MB"},
		{ID: "a2", Time: time.Now().Add(-2 * time.Minute), Kind: "network", Level: "info", Message: "已创建网络 lab-net", Detail: "实验网络"},
	}
	a := newTestApp(t, st)
	tt := ui.NewTester(testView(a), 1140, 820)
	tt.Frame()
	if !tt.HasText("edge-gateway") {
		t.Fatalf("seeded machine missing")
	}
	savePreview(t, tt, "02-overview-machines")
}

func TestDialogsOpenSmoke(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	tt := ui.NewTester(testView(a), 1140, 820)
	tt.Frame()
	if err := tt.Click("新建 Linux"); err != nil {
		t.Fatalf("click sidebar new: %v", err)
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	if !a.createOpen {
		t.Fatal("create dialog did not open")
	}
	if !tt.HasText("OCI 镜像引用（可选）") {
		t.Fatal("create dialog field missing")
	}
	savePreview(t, tt, "03-create-dialog")
	// Type a name through the focused input and submit.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("e2e-node")
	if err := tt.Click("创建并启动"); err != nil {
		t.Fatalf("click submit: %v", err)
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	if a.createOpen {
		t.Fatalf("create dialog stayed open: %s", a.createForm.Err)
	}
	if a.page != pageMachine {
		t.Fatalf("page = %q, want %q (%s)", a.page, pageMachine, a.createForm.Err)
	}
	m := a.machine(a.machineID)
	if m == nil || m.Name != "e2e-node" {
		t.Fatalf("created machine mismatch: %+v", m)
	}
	t.Cleanup(func() { _ = a.engine.Stop(m.ID) })
	savePreview(t, tt, "04-machine-overview")
	if !a.engine.Running(m.ID) {
		t.Fatal("created machine is not running")
	}
	t.Logf("job error=%v", fmt.Sprint(a.jobs["create"]))
}
