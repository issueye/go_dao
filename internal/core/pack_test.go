package core

import (
	"context"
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
