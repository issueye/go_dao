package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseVesselfileBasics(t *testing.T) {
	text := `# a comment
from vessel-base
ARG WHO=world
ENV GREETING="hello ${WHO}" OTHER=two
RUN echo "a b" > /tmp/x
WORKDIR /app
COPY ./a.txt ./b.txt /app/sub/
USER 1000:1000
EXPOSE 8080 80/udp
CMD ["cat", "/app/sub/b.txt"]
`
	plan, err := ParseVesselfile(text)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Base != VesselfileBase || len(plan.Instructions) != 8 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Instructions[0].Op != "ARG" || plan.Instructions[0].Args != "WHO=world" {
		t.Fatalf("ARG parsed as %+v", plan.Instructions[0])
	}
	if plan.Instructions[1].Op != "ENV" || !strings.Contains(plan.Instructions[1].Args, "GREETING") {
		t.Fatalf("ENV parsed as %+v", plan.Instructions[1])
	}
	if plan.Instructions[7].Op != "CMD" || len(plan.Instructions[7].Argv) != 2 {
		t.Fatalf("CMD parsed as %+v", plan.Instructions[7])
	}
}

func TestParseVesselfileContinuationAndErrors(t *testing.T) {
	plan, err := ParseVesselfile("FROM vessel-base\nRUN echo one \\\n  two\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Instructions) != 1 || plan.Instructions[0].Args != "echo one two" {
		t.Fatalf("continued RUN = %q", plan.Instructions[0].Args)
	}
	for _, bad := range []string{
		"RUN echo no-from\n",
		"FROM vessel-base\nRUNN echo x\n",
		"FROM vessel-base\nRUN\n",
		"FROM vessel-base\nENV BAD\n",
		"FROM vessel-base\nARG 1BAD=x\n",
		"FROM vessel-base\nCOPY --chown=1 a b\n",
		"FROM vessel-base\nEXPOSE 99999\n",
		"FROM vessel-base\nFROM alpine:3.22\n",
		"FROM vessel-base\nWORKDIR \"unclosed\n",
	} {
		if _, err := ParseVesselfile(bad); err == nil || !strings.Contains(err.Error(), "Vesselfile 第") {
			t.Errorf("ParseVesselfile(%q) = %v, want line-numbered error", bad, err)
		}
	}
}

func TestBuildVesselfileAndBootResult(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	m := testManager(t)
	ctxDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ctxDir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ctxDir, "app", "hello.txt"), []byte("from-context\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := `FROM vessel-base
ARG WHO=world
ENV GREETING="${WHO}-there"
WORKDIR /app
COPY ./app/hello.txt ./hello.txt
RUN printf '%s:%s\n' "$GREETING" "$PWD" > /app/out.txt
CMD ["cat", "/app/out.txt"]
`
	out := filepath.Join(t.TempDir(), "built.img")
	res, err := m.BuildVesselfile(ctx, text, VesselfileBuildOptions{
		ContextDir: ctxDir,
		Args:       map[string]string{"WHO": "vessel"},
		ImageFile:  out,
	})
	if err != nil {
		t.Fatalf("BuildVesselfile: %v\n%s", err, res.Log)
	}
	if res.ImageFile != out || res.ImageSize == 0 || !strings.HasPrefix(res.ImageDigest, "sha256:") {
		t.Fatalf("result = %+v", res)
	}
	if !containsString(res.Config.Env, "GREETING=vessel-there") {
		t.Fatalf("result env = %v", res.Config.Env)
	}
	if res.Config.WorkingDir != "/app" || len(res.Config.Cmd) != 2 {
		t.Fatalf("result config = %+v", res.Config)
	}
	if !strings.Contains(res.Log, "RUN printf") {
		t.Logf("build log: %s", res.Log)
	}

	m2 := testManager(t)
	spec := testSpec("m-vesselfile-built", "vf-built")
	spec.ImageFile = out
	if _, err := m2.Start(ctx, spec); err != nil {
		t.Fatalf("start built image: %v", err)
	}
	execRes, err := m2.Exec(ctx, spec.ID, "cat /app/out.txt /app/hello.txt; printf 'cwd=%s\\n' \"$PWD\"; printf 'env=%s\\n' \"$GREETING\"")
	if err != nil {
		t.Fatal(err)
	}
	got := execRes.Stdout
	for _, want := range []string{
		"vessel-there:/app",
		"from-context",
		"cwd=/app",
		"env=vessel-there",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("built instance output %q does not contain %q", got, want)
		}
	}
}

func TestBuildVesselfileFailureAndContextEscape(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	m := testManager(t)
	out := filepath.Join(t.TempDir(), "failed.img")
	res, err := m.BuildVesselfile(ctx, "FROM vessel-base\nRUN echo before; false\nRUN echo never\n", VesselfileBuildOptions{
		ContextDir: t.TempDir(), ImageFile: out,
	})
	if err == nil || !strings.Contains(err.Error(), "RUN") {
		t.Fatalf("BuildVesselfile error = %v", err)
	}
	if !strings.Contains(res.Log, "before") || res.ImageFile != "" {
		t.Fatalf("failure result = %+v\n%s", res, res.Log)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("failed build left an image: %v", statErr)
	}
	if _, err := m.BuildVesselfile(ctx, "FROM vessel-base\nCOPY ../outside /x\n", VesselfileBuildOptions{
		ContextDir: t.TempDir(), ImageFile: out,
	}); err == nil || !strings.Contains(err.Error(), "上下文") {
		t.Fatalf("context escape error = %v", err)
	}
}

func TestBuildVesselfileCopyDirectoryAndRelativeDest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	m := testManager(t)
	ctxDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ctxDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ctxDir, "sub", "x.txt"), []byte("dir-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ctxDir, "a.txt"), []byte("top-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := "FROM vessel-base\nWORKDIR /app\nCOPY ./sub /app/outdir/\nCOPY ./a.txt /app/renamed.txt\n"
	out := filepath.Join(t.TempDir(), "copy.img")
	res, err := m.BuildVesselfile(ctx, text, VesselfileBuildOptions{ContextDir: ctxDir, ImageFile: out})
	if err != nil {
		t.Fatalf("BuildVesselfile: %v\n%s", err, res.Log)
	}
	m2 := testManager(t)
	spec := testSpec("m-vesselfile-copy", "vf-copy")
	spec.ImageFile = out
	if _, err := m2.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	got, err := m2.Exec(ctx, spec.ID, "cat /app/outdir/x.txt /app/renamed.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Stdout, "dir-file") || !strings.Contains(got.Stdout, "top-file") {
		t.Fatalf("COPY destination contents = %q", got.Stdout)
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
