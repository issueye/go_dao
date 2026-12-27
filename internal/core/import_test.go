package core

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeDockerArchive builds a minimal docker-save tar: one arm64 image
// whose single layer holds /hello.txt.
func writeDockerArchive(t *testing.T, path string) {
	t.Helper()
	var layer bytes.Buffer
	tw := tar.NewWriter(&layer)
	body := []byte("hello from imported image\n")
	if err := tw.WriteHeader(&tar.Header{Name: "hello.txt", Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	config := []byte(`{"architecture":"arm64","os":"linux","config":{"Cmd":["/bin/sh"]},"rootfs":{"type":"layers","diff_ids":["sha256:0000000000000000000000000000000000000000000000000000000000000000"]}}`)
	manifest := []byte(`[{"Config":"config.json","RepoTags":["hello:imported"],"Layers":["layer.tar"]}]`)
	var archive bytes.Buffer
	aw := tar.NewWriter(&archive)
	for name, data := range map[string][]byte{
		"manifest.json": manifest,
		"config.json":   config,
		"layer.tar":     layer.Bytes(),
	} {
		if err := aw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := aw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := aw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, archive.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportLocalImage(t *testing.T) {
	m := testManager(t)
	dir := t.TempDir()
	archive := filepath.Join(dir, "hello.tar")
	writeDockerArchive(t, archive)

	info, err := m.ImportImage(archive, "hello:imported")
	if err != nil {
		t.Fatal(err)
	}
	if info.ID == "" || len(info.References) != 1 || info.References[0] != "hello:imported" {
		t.Fatalf("imported info = %+v", info)
	}
	images, err := m.Images()
	if err != nil || len(images) != 1 {
		t.Fatalf("images = %+v, %v", images, err)
	}

	// Export as .img, remove from cache, re-import the .img under a
	// derived reference.
	imgPath := filepath.Join(dir, "hello-export.img")
	if _, err := m.ExportImage("hello:imported", imgPath); err != nil {
		t.Fatal(err)
	}
	if err := m.RemoveImage("hello:imported"); err != nil {
		t.Fatal(err)
	}
	info, err = m.ImportImage(imgPath, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.References) != 1 || info.References[0] != "hello-export:imported" {
		t.Fatalf("re-imported info = %+v", info)
	}

	// The imported image boots and serves its files.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	spec := testSpec("m-import", "import-node")
	spec.ImageRef = "hello-export:imported"
	if _, err := m.Start(ctx, spec); err != nil {
		t.Fatal(err)
	}
	defer m.Stop(spec.ID)
	// The fixture image has no shell, so read the file through the
	// machine's file system session instead of Exec.
	m.mu.Lock()
	ins := m.live[spec.ID]
	m.mu.Unlock()
	if ins == nil {
		t.Fatal("imported instance not live")
	}
	guestFS, err := ins.vm.FS(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer guestFS.Close()
	data, err := guestFS.ReadFile("hello.txt")
	if err != nil || !strings.Contains(string(data), "hello from imported image") {
		t.Fatalf("read imported file = %q, %v", data, err)
	}
}

func TestImportRefFor(t *testing.T) {
	cases := map[string]string{
		"/tmp/alpine-3.22.tar":    "alpine-3.22:imported",
		`D:\images\Redis_7.IMG`:   "redis_7:imported",
		"/tmp/my image.tar.gz":    "my-image:imported",
		"/tmp/.tar":               "vessel:imported",
		"relative/path/app.oci":   "app:imported",
		"/tmp/UPPER_case-1.0.tgz": "upper_case-1.0:imported",
	}
	for path, want := range cases {
		if got := importRefFor(path); got != want {
			t.Fatalf("importRefFor(%q) = %q, want %q", path, got, want)
		}
	}
}
