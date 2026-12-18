package core

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseEnvLines(t *testing.T) {
	got, err := ParseEnvLines("# comment\r\n\r\nA=1\r\nB=with=equals\r\nA=2\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "A=2" || got[1] != "B=with=equals" {
		t.Fatalf("parsed = %#v", got)
	}
	for _, bad := range []string{"NO_EQ\n", "1BAD=x\n", "A=x\n1BAD=y\n"} {
		if _, err := ParseEnvLines(bad); err == nil {
			t.Errorf("ParseEnvLines(%q) accepted invalid input", bad)
		}
	}
	if err := ValidateEnv([]string{"GOOD=value"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateEnv([]string{"BAD"}); err == nil {
		t.Fatal("ValidateEnv accepted a value without =")
	}
}

func TestMachineEnvAppliesToExecAndPty(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	m := testManager(t)
	spec := testSpec("m-env-runtime", "env-runtime")
	spec.Env = []string{"VESSEL_GREETING=hello env", "VESSEL_EQ=a=b"}
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	res, err := m.Exec(ctx, spec.ID, "printf '%s|%s' \"$VESSEL_GREETING\" \"$VESSEL_EQ\"")
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "hello env|a=b" {
		t.Fatalf("Exec env output = %q", res.Stdout)
	}

	s, err := m.OpenPty(ctx, spec.ID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	out := startPtyCollector(s)
	if _, err := io.WriteString(s, "printf 'PTY:%s|%s\\n' \"$VESSEL_GREETING\" \"$VESSEL_EQ\"\r"); err != nil {
		t.Fatal(err)
	}
	waitPtyText(t, out, "PTY:hello env|a=b", 5*time.Second)
}

func TestMachineEnvOverridesImageEnvAndRejectsInvalid(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	m := testManager(t)
	out := filepath.Join(t.TempDir(), "env-image.img")
	res, err := m.BuildVesselfile(ctx, "FROM vessel-base\nENV VESSEL_IMAGE_ENV=from-image\n", VesselfileBuildOptions{
		ContextDir: t.TempDir(), ImageFile: out,
	})
	if err != nil {
		t.Fatalf("build: %v\n%s", err, res.Log)
	}
	m2 := testManager(t)
	spec := testSpec("m-env-image", "env-image")
	spec.ImageFile = out
	spec.Env = []string{"VESSEL_IMAGE_ENV=from-instance"}
	if _, err := m2.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	got, err := m2.Exec(ctx, spec.ID, "printf '%s' \"$VESSEL_IMAGE_ENV\"")
	if err != nil {
		t.Fatal(err)
	}
	if got.Stdout != "from-instance" {
		t.Fatalf("instance env did not override image ENV: %q", got.Stdout)
	}

	bad := testManager(t)
	badSpec := testSpec("m-env-bad", "env-bad")
	badSpec.Env = []string{"NO_EQUALS"}
	if _, err := bad.Start(ctx, badSpec); err == nil || !strings.Contains(err.Error(), "环境变量设置无效") {
		t.Fatalf("invalid environment error = %v", err)
	}
}
