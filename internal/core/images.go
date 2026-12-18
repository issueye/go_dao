package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/goccy/go-linux/oci"
)

func (m *Manager) ociOptions() oci.Options {
	m.mu.Lock()
	registry := m.registry
	m.mu.Unlock()
	return oci.Options{CacheDir: m.opts.ImagesDir, Registry: registry}
}

// openCachedOrPullImage opens a reference from the local image cache first.
// Pulling is only a fallback when the cache has no usable image: a stopped
// instance must still start without network after it was pulled once or its
// image was exported. PullImage remains the explicit refresh path and always
// asks the registry for the current manifest.
func (m *Manager) openCachedOrPullImage(ctx context.Context, ref string) (*oci.Image, error) {
	img, cacheErr := oci.Open(ref, m.ociOptions())
	if cacheErr == nil {
		return img, nil
	}
	img, pullErr := oci.Pull(ctx, ref, m.ociOptions())
	if pullErr == nil {
		return img, nil
	}
	if errors.Is(cacheErr, oci.ErrNotCached) {
		return nil, pullErr
	}
	return nil, fmt.Errorf("打开缓存镜像失败: %v；重新拉取失败: %w", cacheErr, pullErr)
}

// SetRegistry changes the address oci.Pull uses for Docker Hub references.
// Empty restores the official registry-1.docker.io endpoint. A bare mirror
// host uses https (http for loopback); full http(s) URLs and path prefixes
// are accepted. Pulls that name another registry explicitly are unchanged.
func (m *Manager) SetRegistry(address string) error {
	address = strings.TrimSpace(address)
	if address != "" {
		normalized, err := oci.NormalizeRegistry(address)
		if err != nil {
			return fmt.Errorf("OCI 拉取地址无效: %w", err)
		}
		address = normalized
	}
	m.mu.Lock()
	m.registry = address
	m.mu.Unlock()
	return nil
}

// Registry returns the configured Docker Hub pull/mirror address, or empty
// when oci.Pull uses its official default.
func (m *Manager) Registry() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.registry
}

// Images lists converted images in Vessel's private OCI cache.
func (m *Manager) Images() ([]ImageInfo, error) {
	cached, err := oci.List(m.ociOptions())
	if err != nil {
		return nil, fmt.Errorf("读取镜像缓存失败: %w", err)
	}
	out := make([]ImageInfo, 0, len(cached))
	for _, c := range cached {
		out = append(out, ImageInfo{
			ID:         c.ID,
			References: append([]string(nil), c.References...),
			Size:       c.Size,
			Converted:  c.Converted,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Converted.After(out[j].Converted)
	})
	return out, nil
}

// PullImage fetches ref from its registry, selects the linux/arm64 variant
// and converts it into one read-only cache file. The converted image is
// cached for later instances and exports.
func (m *Manager) PullImage(ctx context.Context, ref string) error {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return errors.New("请填写 OCI 镜像引用")
	}
	img, err := oci.Pull(ctx, ref, m.ociOptions())
	if err != nil {
		return err
	}
	return img.Close()
}

// RemoveImage removes an image from the cache by reference or ID. Running
// instances keep their open handle; a later start may need to pull it again.
func (m *Manager) RemoveImage(name string) error {
	return oci.Remove(name, m.ociOptions())
}

// ExportImage writes the cached, already-converted image to dest as the
// single .img file consumed by oci.Read.
func (m *Manager) ExportImage(refOrID, dest string) (int64, error) {
	img, err := oci.Open(refOrID, m.ociOptions())
	if err != nil {
		return 0, fmt.Errorf("打开镜像失败: %w", err)
	}
	defer img.Close()
	n, err := writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		return img.WriteTo(w)
	})
	if err != nil {
		return 0, fmt.Errorf("导出镜像失败: %w", err)
	}
	return n, nil
}

// writeAtomicFile writes a large artifact through a temporary file in its
// destination directory, then renames it into place.
func writeAtomicFile(dest string, write func(io.Writer) (int64, error)) (int64, error) {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	f, err := os.CreateTemp(dir, ".vessel-export-*")
	if err != nil {
		return 0, err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	n, err := write(f)
	if err != nil {
		_ = f.Close()
		return n, err
	}
	if err := f.Close(); err != nil {
		return n, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		if removeErr := os.Remove(dest); removeErr == nil {
			err = os.Rename(tmp, dest)
		}
		if err != nil {
			return n, err
		}
	}
	cleanup = false
	return n, nil
}

// safeStem turns an image reference or machine name into a filename stem.
func SafeStem(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-'
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		out = "vessel"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}
