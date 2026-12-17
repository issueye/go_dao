package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
)

func TestVesselfileBuildUIToInstance(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	tt := ui.NewTester(testView(a), 1140, 820)
	settle(tt)
	a.openPage(pagePackages)
	a.packageTab = 3
	settle(tt)
	if !tt.HasText("Vesselfile 构建") {
		t.Fatal("build tab did not render")
	}
	if err := tt.Click("新建 Vesselfile"); err != nil {
		t.Fatalf("open build dialog: %v", err)
	}
	settle(tt)
	if !a.buildOpen || !tt.HasText("新建 Vesselfile") || !tt.HasText("保存并构建") {
		t.Fatal("build dialog did not render")
	}
	a.buildForm.Name = "ui-build"
	a.buildForm.MemoryMB = 512
	a.buildForm.Vesselfile = "FROM vessel-base\nWORKDIR /app\nRUN printf 'ui-built\\n' > /app/result.txt\nCMD [\"cat\", \"/app/result.txt\"]\n"
	tt.Frame()
	if err := tt.Click("保存并构建"); err != nil {
		t.Fatalf("save and build: %v", err)
	}
	settle(tt)
	if len(a.state.BuildRecords) != 1 {
		t.Fatalf("build records = %d, err=%q log=%q", len(a.state.BuildRecords), a.buildForm.Err, firstBuildLog(a))
	}
	rec := a.state.BuildRecords[0]
	if rec.Status != "success" || rec.ImageFile == "" || rec.ImageSize == 0 {
		t.Fatalf("build record = %+v\nlog=%s", rec, rec.Log)
	}
	if !tt.HasText("用此构建创建实例") {
		t.Fatal("successful build did not offer create-instance action")
	}
	if err := tt.Click("用此构建创建实例"); err != nil {
		t.Fatalf("create instance from build: %v", err)
	}
	settle(tt)
	if a.createForm.BuildID != rec.ID {
		t.Fatalf("create form build id = %q, want %q", a.createForm.BuildID, rec.ID)
	}
	if !tt.HasText("构建结果：ui-build") {
		t.Fatal("create dialog does not show the build-loaded image source")
	}
	a.createForm.Name = "ui-build-instance"
	tt.Frame()
	if err := tt.Click("创建并启动"); err != nil {
		t.Fatalf("submit create: %v", err)
	}
	settle(tt)
	if a.page != pageMachine {
		t.Fatalf("page after create = %q, err=%q", a.page, a.createForm.Err)
	}
	if len(a.state.Machines) != 1 || a.state.Machines[0].ImageFile != rec.ImageFile {
		t.Fatalf("created machine = %+v", a.state.Machines)
	}
	m := a.state.Machines[0]
	if !a.engine.Running(m.ID) {
		t.Fatal("instance created from Vesselfile build is not running")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := a.engine.Exec(ctx, m.ID, "cat /app/result.txt; printf 'wd=%s\\n' \"$PWD\"")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Stdout, "ui-built") || !strings.Contains(out.Stdout, "wd=/app") {
		t.Fatalf("instance created from build output = %q", out.Stdout)
	}
}

func firstBuildLog(a *app) string {
	if len(a.state.BuildRecords) == 0 {
		return a.buildForm.Err
	}
	return a.state.BuildRecords[0].Log
}
