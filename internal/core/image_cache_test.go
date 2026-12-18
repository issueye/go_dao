package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCachedReferenceOpensWithoutPulling(t *testing.T) {
	m := testManager(t)
	imageFile := buildTestImage(t, m, "FROM vessel-base\n")
	opts := m.Options()
	if err := os.MkdirAll(filepath.Join(opts.ImagesDir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	imageID := strings.Repeat("ab", 32)
	raw, err := os.ReadFile(imageFile)
	if err != nil {
		t.Fatal(err)
	}
	// oci's cache names converted images with its current conversion suffix.
	if err := os.WriteFile(filepath.Join(opts.ImagesDir, imageID+".6.erofs"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ref := "vessel-cache-test:latest"
	full := "registry-1.docker.io/library/vessel-cache-test:latest"
	record, err := json.Marshal(struct {
		Reference string `json:"reference"`
		Full      string `json:"full"`
		Image     string `json:"image"`
	}{ref, full, imageID})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(full))
	if err := os.WriteFile(filepath.Join(opts.ImagesDir, "references", hex.EncodeToString(sum[:])+".json"), record, 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // any oci.Pull fallback now fails at once; a cached open ignores ctx.
	img, release, err := m.openImage(ctx, MachineSpec{ImageRef: ref})
	if err != nil {
		t.Fatalf("cached reference still tried to pull: %v", err)
	}
	defer release()
	if img == nil {
		t.Fatal("cached reference returned no image")
	}
}
