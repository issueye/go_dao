package main

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"vessel/internal/core"
)

func TestEmbeddedTrayIconIsA32PixelRGBAImage(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(trayIconPNG))
	if err != nil {
		t.Fatalf("tray icon is not a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Fatalf("tray icon size = %dx%d, want 32x32", b.Dx(), b.Dy())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("tray icon corner should be transparent, alpha=%d", a)
	}
	if _, _, _, a := img.At(16, 16).RGBA(); a == 0 {
		t.Fatal("tray icon center is transparent")
	}
}

func trayLabels(items []*mygo.MenuItem) []string {
	var labels []string
	for _, it := range items {
		if it.Label != "" {
			labels = append(labels, it.Label)
		}
	}
	return labels
}

func findTrayItem(items []*mygo.MenuItem, substring string) *mygo.MenuItem {
	for _, it := range items {
		if strings.Contains(it.Label, substring) {
			return it
		}
	}
	return nil
}

func TestTrayMenuReflectsInstancesAndControlsThem(t *testing.T) {
	st := core.DefaultState()
	st.Machines = []core.MachineSpec{
		{ID: "m-tray-a", Name: "tray-alpha", MemoryMB: 256, NetworkID: core.DefaultNetworkID, CreatedAt: time.Now()},
		{ID: "m-tray-b", Name: "tray-beta", MemoryMB: 256, NetworkID: core.DefaultNetworkID, CreatedAt: time.Now()},
	}
	a := newTestApp(t, st)
	c := &trayController{app: a}

	items := c.buildItems()
	for _, want := range []string{"显示主窗口", "新建 Linux…", "没有运行中的实例 · 共 2 个", "退出 Vessel"} {
		if findTrayItem(items, want) == nil {
			t.Fatalf("tray menu has no %q: %v", want, trayLabels(items))
		}
	}
	alpha := findTrayItem(items, "tray-alpha")
	beta := findTrayItem(items, "tray-beta")
	if alpha == nil || beta == nil {
		t.Fatalf("instances missing from tray menu: %v", trayLabels(items))
	}
	if alpha.Label != "tray-alpha  ·  已停止  ·  172.30.0.1" || beta.Label != "tray-beta  ·  已停止  ·  172.30.0.2" {
		t.Fatalf("instance menu labels = %q, %q", alpha.Label, beta.Label)
	}
	start := findTrayItem(alpha.Submenu, "启动实例")
	if start == nil || start.Disabled {
		t.Fatalf("stopped instance has no enabled start action: %v", trayLabels(alpha.Submenu))
	}
	if findTrayItem(alpha.Submenu, "停止实例") != nil {
		t.Fatal("stopped instance offered a stop action")
	}

	// Menus are native templates until installed; invoke the same Click
	// callback the tray would run. The test app runs jobs synchronously.
	before := a.traySignature()
	start.Click(start, nil)
	if !a.engine.Running("m-tray-a") {
		t.Fatalf("tray start action did not start the instance: %s", a.createForm.Err)
	}
	if after := a.traySignature(); after == before || !strings.Contains(after, "m-tray-a:tray-alpha:172.30.0.1:true:false") {
		t.Fatalf("tray signature did not reflect running state:\nbefore=%s\nafter=%s", before, after)
	}
	items = c.buildItems()
	if findTrayItem(items, "1 个实例运行中 · 共 2 个") == nil {
		t.Fatalf("running count missing from tray: %v", trayLabels(items))
	}
	alpha = findTrayItem(items, "tray-alpha")
	beta = findTrayItem(items, "tray-beta")
	if alpha.Label != "tray-alpha  ·  运行中  ·  172.30.0.1" || beta.Label != "tray-beta  ·  已停止  ·  172.30.0.2" {
		t.Fatalf("running labels = %q, %q", alpha.Label, beta.Label)
	}
	for _, want := range []string{"打开详情", "连接终端", "重启实例", "停止实例"} {
		if it := findTrayItem(alpha.Submenu, want); it == nil || it.Disabled {
			t.Fatalf("running instance submenu missing enabled %q: %v", want, trayLabels(alpha.Submenu))
		}
	}
	stop := findTrayItem(alpha.Submenu, "停止实例")
	stop.Click(stop, nil)
	if a.engine.Running("m-tray-a") {
		t.Fatal("tray stop action did not stop the instance")
	}
}
