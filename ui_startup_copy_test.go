package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func TestStartupOutputCanBeCopied(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	a := newTestApp(t, core.DefaultState())
	image := filepath.Join(t.TempDir(), "startup-copy.img")
	res, err := a.engine.BuildVesselfile(ctx,
		"FROM vessel-base\nCMD [\"sh\", \"-c\", \"printf 'COPY-ME\\\\033[31m-RED\\\\033[0m\\\\n'; exit 3\"]\n",
		core.VesselfileBuildOptions{ContextDir: t.TempDir(), ImageFile: image})
	if err != nil {
		t.Fatalf("build: %v\n%s", err, res.Log)
	}
	spec := core.MachineSpec{
		ID: "m-copy-output", Name: "copy-output", ImageFile: image,
		MemoryMB: 256, NetworkID: core.DefaultNetworkID, CreatedAt: time.Now(),
	}
	a.state.Machines = append(a.state.Machines, spec)
	if _, err := a.engine.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		st := a.engine.Status(spec.ID)
		if st.Startup != nil && !st.Startup.Running {
			if !strings.Contains(st.Startup.Output, "\x1b[31m") {
				t.Fatalf("startup output lost its ANSI sequence: %q", st.Startup.Output)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("startup did not finish: %+v", st.Startup)
		}
		time.Sleep(20 * time.Millisecond)
	}
	tt := ui.NewTester(testView(a), 1140, 820)
	a.openMachine(spec.ID, machineTabOverview)
	settle(tt)
	if !tt.HasText("启动命令 · ENTRYPOINT / CMD") {
		t.Fatal("startup output panel missing")
	}
	if err := tt.Click("复制输出"); err != nil {
		t.Fatalf("copy startup output: %v", err)
	}
	got := tt.Clipboard()
	if !strings.HasPrefix(got, "COPY-ME-RED") || strings.Contains(got, "\x1b") || !strings.Contains(got, "退出码 3") {
		t.Fatalf("copied startup output = %q, want ANSI-stripped output with exit message", got)
	}
}
