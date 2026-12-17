package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func visualSeededState() core.State {
	st := core.DefaultState()
	st.Networks = append(st.Networks, core.NetworkSpec{
		ID: "net-lab", Name: "lab-net", Description: "实验实例的私有网络", CreatedAt: time.Now().Add(-2 * time.Hour),
	})
	st.Machines = []core.MachineSpec{
		{
			ID: "m-edge", Name: "edge-gateway", MemoryMB: 256, NetworkID: core.DefaultNetworkID,
			Aliases: []string{"gateway", "api"},
			Egress: []core.EgressRule{
				{ID: "r-dns", Effect: "allow", Host: "example.com", Ports: []int{80, 443}},
				{ID: "r-deny", Effect: "deny", Host: "*.blocked.test", Ports: []int{25}},
			},
			Ports:     []core.PortSpec{{ID: "p-web", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 0, GuestPort: 8080}},
			CreatedAt: time.Now().Add(-35 * time.Minute),
		},
		{
			ID: "m-lab", Name: "lab-worker", MemoryMB: 512, NetworkID: "net-lab",
			Aliases: []string{"worker"}, Egress: []core.EgressRule{
				{ID: "r-npm", Effect: "allow", Host: "registry.npmjs.org", Ports: []int{443}},
			},
			CreatedAt: time.Now().Add(-20 * time.Minute),
		},
		{
			ID: "m-db", Name: "postgres-lab", ImageRef: "postgres:17-alpine", MemoryMB: 1024,
			NetworkID: "net-lab", Aliases: []string{"db"},
			Ports:     []core.PortSpec{{ID: "p-db", Proto: "tcp", HostIP: "127.0.0.1", HostPort: 55432, GuestPort: 5432}},
			CreatedAt: time.Now().Add(-15 * time.Minute),
		},
	}
	st.Activity = []core.Activity{
		{ID: "a1", Time: time.Now().Add(-2 * time.Minute), Kind: "machine", Level: "success",
			Message: "创建并启动实例 edge-gateway", Detail: "go-linux 基础系统 · 256 MB · 网络 default"},
		{ID: "a2", Time: time.Now().Add(-6 * time.Minute), Kind: "network", Level: "info",
			Message: "为 edge-gateway 添加出站规则", Detail: "允许 example.com · 80, 443"},
		{ID: "a3", Time: time.Now().Add(-12 * time.Minute), Kind: "network", Level: "info",
			Message: "更新 lab-worker 的内部网络", Detail: "default → lab-net"},
		{ID: "a4", Time: time.Now().Add(-20 * time.Minute), Kind: "machine", Level: "info",
			Message: "已停止实例 postgres-lab", Detail: "内存与进程已释放；配置仍保留在工作区。"},
		{ID: "a5", Time: time.Now().Add(-35 * time.Minute), Kind: "package", Level: "success",
			Message: "已创建 edge-gateway 的内存快照", Detail: "edge-gateway-20261217-1102.snap · 14.9 MB"},
	}
	return st
}

func seedArtifact(t *testing.T, a *app, name, kind, source, machineID, note string, size int) core.Artifact {
	t.Helper()
	path := filepath.Join(a.engine.Options().ArtifactsDir, name)
	if err := os.WriteFile(path, make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	return core.Artifact{
		ID: core.NewID("art"), Name: name, Kind: kind, Path: path, Size: int64(size),
		Source: source, MachineID: machineID, Note: note, CreatedAt: time.Now().Add(-11 * time.Minute),
	}
}

func TestVisualPageTour(t *testing.T) {
	a := newTestApp(t, visualSeededState())
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	hostDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostDir, "welcome.txt"), []byte("hello from the host\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.machine("m-edge").Mounts = []core.MountSpec{{
		ID: "mt-work", HostPath: hostDir, GuestPath: "/work", ReadOnly: false,
	}}
	if _, err := a.engine.Start(ctx, cloneMachineSpec(*a.machine("m-edge"))); err != nil {
		t.Fatal(err)
	}
	a.ensureProbe("m-edge")
	a.images = []core.ImageInfo{
		{ID: "e233f2058b0628266762f745a2c17e623b418e0090f47d223909d1f9a7d4367e", References: []string{"alpine:3.22"}, Size: 8630512, Converted: time.Now().Add(-30 * time.Minute)},
		{ID: "4f8bb7c25f0d07a4f0e7ab39c54d4a00b2b9b4e5a87bc2e3646f53d77f5e5ba1", References: []string{"redis:7-alpine"}, Size: 11259008, Converted: time.Now().Add(-18 * time.Minute)},
	}
	a.imagesLoaded = true
	a.state.Artifacts = []core.Artifact{
		seedArtifact(t, a, "edge-gateway-20261217-1102.snap", core.KindSnapshot, "edge-gateway", "m-edge", "完整内存快照", 14851200),
		seedArtifact(t, a, "alpine-3.22.img", core.KindImage, "alpine:3.22", "", "转换后的 OCI 镜像", 8630512),
		seedArtifact(t, a, "postgres-lab-runtime.vesselpack", core.KindRuntime, "postgres-lab", "m-db", "配置与镜像", 19873408),
	}

	tt := ui.NewTester(testView(a), 1140, 820)
	settle(tt)
	savePreview(t, tt, "05-overview-running")

	a.openPage(pageMachines)
	settle(tt)
	savePreview(t, tt, "06-machines")

	a.openMachine("m-edge", machineTabOverview)
	settle(tt)
	savePreview(t, tt, "07-machine-overview")

	a.openMachine("m-edge", machineTabTerminal)
	settle(tt)
	savePreview(t, tt, "08-terminal")
	if err := tt.Click("uname -a"); err != nil {
		t.Fatalf("click quick command: %v", err)
	}
	settle(tt)
	if !tt.HasText("aarch64 Linux") {
		ts := a.term("m-edge")
		t.Fatalf("quick command did not produce uname output; entries=%d jobs=%v texts=%v", len(ts.entries), a.jobs, tt.Texts())
	}
	savePreview(t, tt, "09-terminal-output")
	if err := tt.Click("输入 Linux 命令"); err != nil {
		t.Fatalf("click terminal input: %v", err)
	}
	tt.Type("echo hello-vessel")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if !tt.HasText("hello-vessel") {
		t.Fatalf("typed command output missing; texts count %d", len(tt.Texts()))
	}
	savePreview(t, tt, "10-terminal-typed")

	a.openMachine("m-edge", machineTabNetwork)
	settle(tt)
	savePreview(t, tt, "11-machine-network")

	a.openMachine("m-edge", machineTabFolders)
	settle(tt)
	savePreview(t, tt, "11b-machine-folders")
	if err := tt.Click("添加文件夹映射"); err != nil {
		t.Fatalf("open folder-mapping dialog in preview: %v", err)
	}
	settle(tt)
	savePreview(t, tt, "11c-mount-dialog")
	a.mountOpen = false
	settle(tt)

	a.openMachine("m-edge", machineTabPackages)
	settle(tt)
	savePreview(t, tt, "12-machine-packages")

	a.openPage(pageNetworks)
	a.networkID = core.DefaultNetworkID
	settle(tt)
	savePreview(t, tt, "13-networks-default")
	a.networkID = "net-lab"
	a.refresh()
	settle(tt)
	savePreview(t, tt, "14-networks-lab")

	a.openPage(pagePackages)
	settle(tt)
	savePreview(t, tt, "15-packages-images")
	a.packageTab = 1
	settle(tt)
	savePreview(t, tt, "16-packages-snapshots")
	a.packageTab = 2
	settle(tt)
	savePreview(t, tt, "17-packages-runtime")

	a.openPage(pageActivity)
	settle(tt)
	savePreview(t, tt, "18-activity")
	a.openPage(pageSettings)
	settle(tt)
	savePreview(t, tt, "19-settings")

	tt.SetDark(true)
	a.openPage(pageOverview)
	settle(tt)
	savePreview(t, tt, "20-overview-dark")
	tt.SetDark(false)

	tt.SetSize(884, 680)
	a.openPage(pageOverview)
	settle(tt)
	savePreview(t, tt, "21-overview-min")
	a.openPage(pageMachines)
	settle(tt)
	savePreview(t, tt, "22-machines-min")
	t.Logf("final tester frame pending=%v", tt.FramePending())

	a.openPage(pageOverview)
	ftt := ui.NewTester(fullTestView(a), 1380, 880)
	settle(ftt)
	savePreview(t, ftt, "23-full-window")
	ftt.SetDark(true)
	settle(ftt)
	savePreview(t, ftt, "24-full-window-dark")
}

func settle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
}
