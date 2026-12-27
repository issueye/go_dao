package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAutostartFileRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("registry path not exercised in tests")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if AutostartEnabled() {
		t.Fatal("should start disabled")
	}
	if err := SetAutostart(true, "/opt/vessel/vessel"); err != nil {
		t.Fatal(err)
	}
	if !AutostartEnabled() {
		t.Fatal("should be enabled")
	}
	path, err := autostartFilePath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "/opt/vessel/vessel") {
		t.Fatalf("content = %s", raw)
	}
	if err := SetAutostart(false, ""); err != nil {
		t.Fatal(err)
	}
	if AutostartEnabled() {
		t.Fatal("should be disabled again")
	}
}
