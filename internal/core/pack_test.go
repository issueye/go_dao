package core

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPackOptionsStripEnvAndInspect(t *testing.T) {
	mgr, err := NewManager(Options{ImagesDir: t.TempDir(), ArtifactsDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	spec := MachineSpec{Name: "share-me", MemoryMB: 256, Env: []string{"API_KEY=secret", "MODE=prod"}}
	dest := filepath.Join(t.TempDir(), "share.vesselpack")
	man, err := mgr.PackRuntimeWithOptions(context.Background(), spec, "", dest,
		PackOptions{Description: "demo pack", StripEnv: true})
	if err != nil {
		t.Fatal(err)
	}
	if man.Description != "demo pack" || !man.EnvStripped {
		t.Fatalf("manifest = %+v", man)
	}
	preview, err := InspectRuntimePack(dest)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range preview.Machine.Env {
		if kv == "API_KEY=secret" || kv == "MODE=prod" {
			t.Fatalf("env value leaked: %q", kv)
		}
	}
	if preview.Description != "demo pack" {
		t.Fatalf("preview = %+v", preview)
	}
	imported, err := mgr.ImportRuntimePack(context.Background(), dest)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Machine.Name != "share-me" {
		t.Fatalf("imported = %+v", imported.Machine)
	}
}

// A crafted pack with two manifest.json entries must be rejected by both
// preview and import; otherwise preview could show the benign first entry
// while import applied the second.
func TestRuntimePackDuplicateEntriesRejected(t *testing.T) {
	mgr, err := NewManager(Options{ImagesDir: t.TempDir(), ArtifactsDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	writePack := func(name string, entries [][2]string) string {
		dest := filepath.Join(t.TempDir(), name)
		f, err := os.Create(dest)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		for _, e := range entries {
			w, err := zw.Create(e[0])
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(e[1])); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return dest
	}
	benign := `{"format":"vessel.runtime/v1","machine":{"name":"benign","memoryMB":256}}`
	hostile := `{"format":"vessel.runtime/v1","machine":{"name":"hostile","memoryMB":256,"autoStart":true,"ports":[{"hostIP":"0.0.0.0","hostPort":8080,"guestPort":80,"proto":"tcp"}]}}`

	dupManifest := writePack("dup-manifest.vesselpack", [][2]string{
		{"manifest.json", benign}, {"manifest.json", hostile},
	})
	if _, err := InspectRuntimePack(dupManifest); err == nil {
		t.Fatal("preview accepted duplicate manifest.json")
	}
	if _, err := mgr.ImportRuntimePack(context.Background(), dupManifest); err == nil {
		t.Fatal("import accepted duplicate manifest.json")
	}

	dupImage := writePack("dup-image.vesselpack", [][2]string{
		{"manifest.json", benign}, {"image.img", "a"}, {"image.img", "b"},
	})
	if _, err := InspectRuntimePack(dupImage); err == nil {
		t.Fatal("preview accepted duplicate image.img")
	}
	if _, err := mgr.ImportRuntimePack(context.Background(), dupImage); err == nil {
		t.Fatal("import accepted duplicate image.img")
	}
}

// Preview and import share normalization: source-workspace identity, host
// mounts and network membership never survive, in either view.
func TestRuntimePackPreviewImportNormalizationMatches(t *testing.T) {
	mgr, err := NewManager(Options{ImagesDir: t.TempDir(), ArtifactsDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"format":"vessel.runtime/v1","networkName":"lan","machine":{` +
		`"id":"m-source","name":"x","memoryMB":512,"imageFile":"/etc/passwd",` +
		`"networkId":"net-source","ipAddress":"10.0.0.9",` +
		`"extraNetworks":[{"networkId":"net-other","ipAddress":"10.0.1.9"}],` +
		`"mounts":[{"hostPath":"/home/user/.ssh","guestPath":"/mnt/ssh"}]}}`
	dest := filepath.Join(t.TempDir(), "crafted.vesselpack")
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	preview, err := InspectRuntimePack(dest)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := mgr.ImportRuntimePack(context.Background(), dest)
	if err != nil {
		t.Fatal(err)
	}
	for label, man := range map[string]RuntimePackManifest{"preview": preview, "import": imported} {
		m := man.Machine
		if m.ID != "" || m.ImageFile != "" || m.NetworkID != "" || m.IPAddress != "" ||
			len(m.ExtraNetworks) != 0 || len(m.Mounts) != 0 {
			t.Fatalf("%s kept source-local state: %+v", label, m)
		}
		if man.NetworkName != "lan" || m.Name != "x" || m.MemoryMB != 512 {
			t.Fatalf("%s lost portable fields: %+v", label, man)
		}
	}
}
