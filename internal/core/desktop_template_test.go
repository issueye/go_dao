package core

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestDesktopImageVesselfile(t *testing.T) {
	text := DesktopImageVesselfile()
	plan, err := ParseVesselfile(text)
	if err != nil {
		t.Fatalf("generated Vesselfile does not parse: %v\n%s", err, text)
	}
	if plan.Base != DesktopTemplateBase {
		t.Fatalf("base = %q, want %q", plan.Base, DesktopTemplateBase)
	}
	// Every desktop package is installed by some RUN step, and
	// the community repo is enabled before apk runs.
	var runs []string
	for _, ins := range plan.Instructions {
		if ins.Op == "RUN" {
			runs = append(runs, ins.Args)
		}
	}
	joined := strings.Join(runs, "\n")
	for _, pkg := range DesktopPackages {
		if !strings.Contains(joined, pkg) {
			t.Errorf("template Vesselfile missing package %s", pkg)
		}
	}
	if !strings.Contains(runs[0], "/community") {
		t.Error("first RUN must enable the community repo")
	}
	// The config RUN is the exact one-click install script,
	// base64-wrapped: decode and compare, so the template and
	// the install path cannot drift.
	var decoded string
	for _, r := range runs {
		if strings.HasPrefix(r, "echo ") && strings.Contains(r, "base64 -d") {
			b64 := strings.Fields(r)[1]
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				t.Fatalf("config base64: %v", err)
			}
			decoded = string(raw)
		}
	}
	if decoded != desktopConfigCommand() {
		t.Fatal("template config script differs from one-click install script")
	}
	if !strings.Contains(decoded, desktopTemplateMarkerFile) ||
		!strings.Contains(decoded, DesktopTemplateHash()) {
		t.Error("config script must stamp the template marker hash")
	}
}

func TestDesktopTemplateHashAndMarker(t *testing.T) {
	h := DesktopTemplateHash()
	if len(h) != 16 || h != DesktopTemplateHash() {
		t.Fatalf("hash not stable: %q", h)
	}
	cfg := VesselfileImageConfig{Env: []string{"PATH=/usr/bin", DesktopTemplateEnvKey + "=" + h}}
	if got := DesktopTemplateMarker(cfg); got != h {
		t.Fatalf("marker = %q, want %q", got, h)
	}
	if got := DesktopTemplateMarker(VesselfileImageConfig{}); got != "" {
		t.Fatalf("non-template marker = %q, want empty", got)
	}
	// The generated Vesselfile carries the current hash, so a
	// record built from it reads back as fresh; an old hash
	// reads back stale.
	if !strings.Contains(DesktopImageVesselfile(), DesktopTemplateEnvKey+"="+h) {
		t.Error("Vesselfile must carry the template hash env")
	}
	old := VesselfileImageConfig{Env: []string{DesktopTemplateEnvKey + "=0000000000000000"}}
	if DesktopTemplateMarker(old) == h {
		t.Fatal("old hash must not match current")
	}
}
