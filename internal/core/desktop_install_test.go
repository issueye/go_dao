package core

import (
	"strings"
	"testing"
)

func TestIsAlpineImage(t *testing.T) {
	for ref, want := range map[string]bool{
		"alpine:3.22":                   true,
		"alpine":                        true,
		"docker.io/library/alpine:3.22": true,
		"ALPINE:latest":                 true,
		"redis:7-alpine":                false,
		"nginx:1.27-alpine":             false,
		"":                              false,
		"debian:12":                     false,
	} {
		if got := IsAlpineImage(ref); got != want {
			t.Errorf("IsAlpineImage(%q) = %v, want %v", ref, got, want)
		}
	}
}

func TestDesktopInstallStages(t *testing.T) {
	stages := DesktopInstallStages()
	if len(stages) != 5 {
		t.Fatalf("stages = %d, want 5", len(stages))
	}
	if !strings.Contains(stages[1].command, "/community") {
		t.Error("must enable community repo before apk add (xterm/xsetroot live there)")
	}
	apk := stages[2].command
	for _, pkg := range DesktopPackages {
		if !strings.Contains(apk, pkg) {
			t.Errorf("apk stage missing %s", pkg)
		}
	}
	if !strings.Contains(apk, "vessel-desktop-install.log") {
		t.Error("apk output must go to guest log (exec output limit)")
	}
	cfg := stages[3].command
	for _, want := range []string{"CoreKeyboard", "CorePointer", "/dev/fb0", "/dev/input/event0", "/dev/input/event2", "vessel-xorg.conf", "openbox", "xterm"} {
		if !strings.Contains(cfg, want) {
			t.Errorf("config stage missing %q", want)
		}
	}
	if !strings.Contains(stages[4].command, "pidof Xorg") {
		t.Error("start stage must verify Xorg is running")
	}
}
