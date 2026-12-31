package core

import "testing"

func TestDisplaySpecDefaultsAndValidation(t *testing.T) {
	var m MachineSpec
	if m.DisplayEnabled() {
		t.Fatal("zero spec should not enable display")
	}
	if w, h := m.DisplaySize(); w != 1024 || h != 768 {
		t.Fatalf("default size %dx%d", w, h)
	}
	if err := validateDisplay(m); err != nil {
		t.Fatal(err)
	}
	m.Display = &DisplaySpec{Enabled: true, Width: 800, Height: 600}
	if !m.DisplayEnabled() {
		t.Fatal("enabled spec")
	}
	if err := validateDisplay(m); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][2]int{{10, 600}, {800, 5000}, {2048, 2048}} {
		m.Display = &DisplaySpec{Enabled: true, Width: bad[0], Height: bad[1]}
		if err := validateDisplay(m); err == nil {
			t.Errorf("size %v should be rejected", bad)
		}
	}
}

func TestDisplayPassthroughStoppedInstance(t *testing.T) {
	mgr, err := NewManager(Options{ImagesDir: t.TempDir(), ArtifactsDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Shutdown()
	if _, ok := mgr.DisplayFrame("nope"); ok {
		t.Fatal("frame for stopped instance")
	}
	if mgr.DisplaySendKey("nope", 30, true) || mgr.DisplayMovePointer("nope", .5, .5) ||
		mgr.DisplaySendTabletButton("nope", DisplayButtonLeft, true) || mgr.DisplayWheel("nope", 1) {
		t.Fatal("input delivered to stopped instance")
	}
	if mgr.DisplayInputOpen("nope") != 0 {
		t.Fatal("input mask for stopped instance")
	}
	mgr.DisplayReleaseAllInput("nope") // must not panic
}
