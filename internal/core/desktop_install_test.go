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
		t.Error("must enable community repo before apk add (xterm/jwm live there)")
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
	for _, want := range []string{"CoreKeyboard", "CorePointer", "/dev/fb0", "/dev/input/event0", "/dev/input/event2", "vessel-xorg.conf", "vessel.jwmrc", "jwm", "xterm", "RootMenu", "TaskList"} {
		if !strings.Contains(cfg, want) {
			t.Errorf("config stage missing %q", want)
		}
	}
	if !strings.Contains(stages[4].command, "pidof Xorg") || !strings.Contains(stages[4].command, "pidof jwm") {
		t.Error("start stage must verify Xorg and jwm are running")
	}
	for _, gone := range []string{"openbox", "font-dejavu", "xsetroot"} {
		if strings.Contains(apk, gone) {
			t.Errorf("apk stage still installs %s (jwm stack replaced it)", gone)
		}
	}
}

func TestEgressVerdictAlpineRepo(t *testing.T) {
	host, port := AlpineRepoHost, 443
	cases := []struct {
		name          string
		rules         []EgressRule
		allowed, deny bool
	}{
		{"无规则默认拒绝", nil, false, false},
		{"精确放行", []EgressRule{{Effect: "allow", Host: host, Ports: []int{443}}}, true, false},
		{"端口为空全部", []EgressRule{{Effect: "allow", Host: host}}, true, false},
		{"端口不含443", []EgressRule{{Effect: "allow", Host: host, Ports: []int{80}}}, false, false},
		{"通配全放行", []EgressRule{{Effect: "allow", Host: "*"}}, true, false},
		{"子域通配", []EgressRule{{Effect: "allow", Host: "*.alpinelinux.org", Ports: []int{443}}}, true, false},
		{"末段通配", []EgressRule{{Effect: "allow", Host: "dl-cdn.alpinelinux.*", Ports: []int{443}}}, true, false},
		{"大小写与尾点", []EgressRule{{Effect: "allow", Host: "DL-CDN.AlpineLinux.org.", Ports: []int{443}}}, true, false},
		{"deny优先于allow", []EgressRule{
			{Effect: "allow", Host: host, Ports: []int{443}},
			{Effect: "deny", Host: "*.alpinelinux.org"},
		}, false, true},
		{"deny端口不含443不拦截", []EgressRule{
			{Effect: "allow", Host: host, Ports: []int{443}},
			{Effect: "deny", Host: host, Ports: []int{80}},
		}, true, false},
		{"IP段不匹配域名", []EgressRule{{Effect: "allow", Host: "0.0.0.0/0"}}, false, false},
		{"其他主机不放行", []EgressRule{{Effect: "allow", Host: "example.com", Ports: []int{443}}}, false, false},
	}
	for _, tc := range cases {
		allowed, denied := EgressVerdict(tc.rules, host, port)
		if allowed != tc.allowed || denied != tc.deny {
			t.Errorf("%s: got allowed=%v denied=%v, want %v/%v", tc.name, allowed, denied, tc.allowed, tc.deny)
		}
	}
}

func TestNeedsDesktopMemoryUpgrade(t *testing.T) {
	for mb, want := range map[int]bool{0: true, 256: true, 512: true, 1023: true, 1024: false, 2048: false} {
		if got := NeedsDesktopMemoryUpgrade(mb); got != want {
			t.Errorf("NeedsDesktopMemoryUpgrade(%d) = %v, want %v", mb, got, want)
		}
	}
}

func TestDesktopStageError137(t *testing.T) {
	err := desktopStageError("启用 community 仓库", 137, "Killed")
	if err == nil || !strings.Contains(err.Error(), "内存不足") || !strings.Contains(err.Error(), "1024") {
		t.Fatalf("137 must explain likely OOM, got %v", err)
	}
	err = desktopStageError("启用 community 仓库", 4, "DNS lookup error")
	if err == nil || !strings.Contains(err.Error(), "退出码 4") || strings.Contains(err.Error(), "内存不足") {
		t.Fatalf("non-137 keeps plain form, got %v", err)
	}
}
