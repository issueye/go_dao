package core

import (
	"path/filepath"
	"testing"
)

func TestTagAndPruneImages(t *testing.T) {
	m := testManager(t)
	dir := t.TempDir()
	archive := filepath.Join(dir, "hello.tar")
	writeDockerArchive(t, archive)
	if _, err := m.ImportImage(archive, "hello:imported"); err != nil {
		t.Fatal(err)
	}
	info, err := m.TagImage("hello:imported", "hello:latest")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.References) != 2 {
		t.Fatalf("references = %v, want 2", info.References)
	}
	// Prune keeping one reference keeps the image.
	removed, freed, err := m.PruneImages([]string{"hello:latest"})
	if err != nil || len(removed) != 0 || freed != 0 {
		t.Fatalf("prune keep = %v %d %v", removed, freed, err)
	}
	// Prune with nothing in use removes it and frees bytes.
	removed, freed, err = m.PruneImages(nil)
	if err != nil || len(removed) != 1 || freed <= 0 {
		t.Fatalf("prune all = %v %d %v", removed, freed, err)
	}
	images, err := m.Images()
	if err != nil || len(images) != 0 {
		t.Fatalf("images after prune = %+v %v", images, err)
	}
	if _, err := m.TagImage("hello:latest", "x:y"); err == nil {
		t.Fatal("tagging a pruned image should fail")
	}
}
