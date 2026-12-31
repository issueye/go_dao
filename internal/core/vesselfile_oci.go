package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	golinux "github.com/goccy/go-linux"
	"github.com/goccy/go-linux/oci"
)

type vfDescriptor struct {
	MediaType string      `json:"mediaType"`
	Digest    string      `json:"digest"`
	Size      int64       `json:"size"`
	Platform  *vfPlatform `json:"platform,omitempty"`
}

type vfPlatform struct {
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
}

type vfManifestDoc struct {
	SchemaVersion int            `json:"schemaVersion"`
	MediaType     string         `json:"mediaType"`
	Config        vfDescriptor   `json:"config"`
	Layers        []vfDescriptor `json:"layers"`
}

type vfIndexDoc struct {
	SchemaVersion int            `json:"schemaVersion"`
	MediaType     string         `json:"mediaType"`
	Manifests     []vfDescriptor `json:"manifests"`
}

type vfOCIConfig struct {
	User         string              `json:"User,omitempty"`
	Env          []string            `json:"Env,omitempty"`
	Entrypoint   []string            `json:"Entrypoint,omitempty"`
	Cmd          []string            `json:"Cmd,omitempty"`
	WorkingDir   string              `json:"WorkingDir,omitempty"`
	ExposedPorts map[string]struct{} `json:"ExposedPorts,omitempty"`
}

type vfOCIConfigDoc struct {
	Architecture string      `json:"architecture"`
	OS           string      `json:"os"`
	Config       vfOCIConfig `json:"config"`
	RootFS       vfRootFSDoc `json:"rootfs"`
}

type vfRootFSDoc struct {
	Type    string   `json:"type"`
	DiffIDs []string `json:"diff_ids"`
}

func vfDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func vfWriteBlob(blobsDir string, data []byte) (vfDescriptor, error) {
	digest := vfDigest(data)
	hexPart := digest[len("sha256:"):]
	if err := os.WriteFile(filepath.Join(blobsDir, hexPart), data, 0o644); err != nil {
		return vfDescriptor{}, err
	}
	return vfDescriptor{Digest: digest, Size: int64(len(data))}, nil
}

// exportVesselfileImage captures the guest root filesystem into one OCI layer
// and converts it through the same oci.Load path as imported images. It
// returns the converted .img size and sha256 digest.
func exportVesselfileImage(ctx context.Context, vm *golinux.Machine, cfg VesselfileImageConfig, dest string) (int64, string, error) {
	// Temporary layout/cache live beside the destination, not in
	// the system temp dir: a desktop-sized rootfs tar is hundreds
	// of MB and temp dirs are often small tmpfs mounts.
	baseDir := filepath.Dir(dest)
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return 0, "", err
	}
	layout, err := os.MkdirTemp(baseDir, ".vessel-vesselfile-layout-*")
	if err != nil {
		return 0, "", err
	}
	defer os.RemoveAll(layout) //nolint:errcheck // temporary layout
	cache, err := os.MkdirTemp(baseDir, ".vessel-vesselfile-cache-*")
	if err != nil {
		return 0, "", err
	}
	defer os.RemoveAll(cache) //nolint:errcheck // temporary conversion cache
	blobs := filepath.Join(layout, "blobs", "sha256")
	if err := os.MkdirAll(blobs, 0o755); err != nil {
		return 0, "", err
	}

	layer, err := os.CreateTemp(layout, "layer-*.tar")
	if err != nil {
		return 0, "", err
	}
	layerName := layer.Name()
	layerHash := sha256.New()
	copyErr := vm.CopyFrom(ctx, "/", io.MultiWriter(layer, layerHash))
	closeErr := layer.Close()
	if copyErr != nil {
		_ = os.Remove(layerName)
		return 0, "", fmt.Errorf("导出 rootfs 失败: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(layerName)
		return 0, "", closeErr
	}
	layerHex := hex.EncodeToString(layerHash.Sum(nil))
	layerDigest := "sha256:" + layerHex
	layerPath := filepath.Join(blobs, layerHex)
	if err := os.Rename(layerName, layerPath); err != nil {
		_ = os.Remove(layerName)
		return 0, "", err
	}
	layerInfo, err := os.Stat(layerPath)
	if err != nil {
		return 0, "", err
	}

	exposed := map[string]struct{}{}
	for _, p := range cfg.ExposedPorts {
		exposed[p] = struct{}{}
	}
	// Keep the JSON field order deterministic for tests and reproducible
	// diagnostics, while the image digest itself is content addressed.
	sort.Strings(cfg.Env)
	doc := vfOCIConfigDoc{
		Architecture: "arm64",
		OS:           "linux",
		Config: vfOCIConfig{
			User:         cfg.User,
			Env:          cfg.Env,
			Entrypoint:   cfg.Entrypoint,
			Cmd:          cfg.Cmd,
			WorkingDir:   cfg.WorkingDir,
			ExposedPorts: exposed,
		},
		RootFS: vfRootFSDoc{Type: "layers", DiffIDs: []string{layerDigest}},
	}
	cfgRaw, err := json.Marshal(doc)
	if err != nil {
		return 0, "", err
	}
	cfgDesc, err := vfWriteBlob(blobs, cfgRaw)
	if err != nil {
		return 0, "", err
	}
	cfgDesc.MediaType = "application/vnd.oci.image.config.v1+json"
	// User/Env/Cmd etc. are part of vfOCIConfig (not Config). The config
	// descriptor above was written before its media type; write it once with
	// the descriptor's media type set below.
	//
	// The digest is computed over the bytes only, so setting MediaType on the
	// descriptor does not change the blob.
	manifest := vfManifestDoc{
		SchemaVersion: 2,
		MediaType:     "application/vnd.oci.image.manifest.v1+json",
		Config:        cfgDesc,
		Layers: []vfDescriptor{{
			MediaType: "application/vnd.oci.image.layer.v1.tar",
			Digest:    layerDigest,
			Size:      layerInfo.Size(),
		}},
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		return 0, "", err
	}
	manifestDesc, err := vfWriteBlob(blobs, manifestRaw)
	if err != nil {
		return 0, "", err
	}
	manifestDesc.MediaType = "application/vnd.oci.image.manifest.v1+json"
	manifestDesc.Platform = &vfPlatform{Architecture: "arm64", OS: "linux"}
	index := vfIndexDoc{
		SchemaVersion: 2,
		MediaType:     "application/vnd.oci.image.index.v1+json",
		Manifests:     []vfDescriptor{manifestDesc},
	}
	indexRaw, err := json.Marshal(index)
	if err != nil {
		return 0, "", err
	}
	if err := os.WriteFile(filepath.Join(layout, "index.json"), indexRaw, 0o644); err != nil {
		return 0, "", err
	}
	if err := os.WriteFile(filepath.Join(layout, "oci-layout"), []byte(`{"imageLayoutVersion":"1.0.0"}`), 0o644); err != nil {
		return 0, "", err
	}

	img, err := oci.Load(layout, oci.Options{CacheDir: cache})
	if err != nil {
		return 0, "", fmt.Errorf("转换生成的 OCI 镜像失败: %w", err)
	}
	defer img.Close()
	n, err := writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		return img.WriteTo(w)
	})
	if err != nil {
		return 0, "", fmt.Errorf("写入构建镜像失败: %w", err)
	}
	f, err := os.Open(dest)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	_, copyErr = io.Copy(h, f)
	closeErr = f.Close()
	if copyErr != nil {
		return 0, "", copyErr
	}
	if closeErr != nil {
		return 0, "", closeErr
	}
	return n, "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
