package core

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/goccy/go-linux/oci"
)

// RuntimePackFormat identifies a Vessel portable runtime pack.
const RuntimePackFormat = "vessel.runtime/v1"

// RuntimePackManifest is manifest.json inside a .vesselpack archive.
type RuntimePackManifest struct {
	Format        string      `json:"format"`
	App           string      `json:"app"`
	AppVersion    string      `json:"appVersion"`
	CreatedAt     time.Time   `json:"createdAt"`
	Machine       MachineSpec `json:"machine"`
	NetworkName   string      `json:"networkName,omitempty"`
	ImageIncluded bool        `json:"imageIncluded"`
	ImageBytes    int64       `json:"imageBytes,omitempty"`
	ImageSHA256   string      `json:"imageSha256,omitempty"`
	OmittedMounts int         `json:"omittedMounts,omitempty"`
	Description   string      `json:"description,omitempty"`
	EnvStripped   bool        `json:"envStripped,omitempty"`
}

// PackOptions controls sharing-oriented pack contents.
type PackOptions struct {
	Description string
	// StripEnv removes environment variable values (keys kept with
	// empty values) so secrets are not shared inside the pack.
	StripEnv bool
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// PackRuntime writes a self-contained .vesselpack archive: manifest.json, an
// optional converted image.img and a short README. The spec's own ImageFile
// path is not copied into the manifest; the image bytes travel in the zip.
func (m *Manager) PackRuntime(ctx context.Context, spec MachineSpec, networkName, dest string) (RuntimePackManifest, error) {
	return m.PackRuntimeWithOptions(ctx, spec, networkName, dest, PackOptions{})
}

func (m *Manager) PackRuntimeWithOptions(ctx context.Context, spec MachineSpec, networkName, dest string, opts PackOptions) (RuntimePackManifest, error) {
	manifest := RuntimePackManifest{
		Format:      RuntimePackFormat,
		App:         AppName,
		AppVersion:  AppVersion,
		CreatedAt:   time.Now(),
		Machine:     spec,
		NetworkName: networkName,
	}
	manifest.Machine.ImageFile = ""
	// A network address belongs to the source workspace's IPAM. Import
	// assigns a fresh one when the instance joins its destination network.
	manifest.Machine.IPAddress = ""
	if n := len(manifest.Machine.Mounts); n > 0 {
		manifest.OmittedMounts = n
		manifest.Machine.Mounts = nil
	}
	manifest.ImageIncluded = spec.ImageFile != "" || spec.ImageRef != ""
	manifest.Description = strings.TrimSpace(opts.Description)
	if opts.StripEnv && len(manifest.Machine.Env) > 0 {
		stripped := make([]string, 0, len(manifest.Machine.Env))
		for _, kv := range manifest.Machine.Env {
			key, _, _ := strings.Cut(kv, "=")
			stripped = append(stripped, key+"=")
		}
		manifest.Machine.Env = stripped
		manifest.EnvStripped = true
	}

	_, err := writeAtomicFile(dest, func(raw io.Writer) (int64, error) {
		cw := &countWriter{w: raw}
		zw := zip.NewWriter(cw)
		closed := false
		defer func() {
			if !closed {
				_ = zw.Close()
			}
		}()

		if manifest.ImageIncluded {
			rawImageWriter, err := zw.Create("image.img")
			if err != nil {
				return cw.n, err
			}
			hasher := sha256.New()
			imageWriter := io.MultiWriter(rawImageWriter, hasher)
			var imageSize int64
			if strings.TrimSpace(spec.ImageFile) != "" {
				f, err := os.Open(spec.ImageFile)
				if err != nil {
					return cw.n, fmt.Errorf("打开本地镜像失败: %w", err)
				}
				imageSize, err = copyWithContext(ctx, imageWriter, f)
				_ = f.Close()
				if err != nil {
					return cw.n, fmt.Errorf("写入本地镜像失败: %w", err)
				}
			} else {
				img, err := oci.Open(spec.ImageRef, m.ociOptions())
				if errors.Is(err, oci.ErrNotCached) {
					img, err = oci.Pull(ctx, spec.ImageRef, m.ociOptions())
				}
				if err != nil {
					return cw.n, fmt.Errorf("读取镜像 %s 失败: %w", spec.ImageRef, err)
				}
				imageSize, err = img.WriteTo(imageWriter)
				_ = img.Close()
				if err != nil {
					return cw.n, fmt.Errorf("写入镜像 %s 失败: %w", spec.ImageRef, err)
				}
			}
			manifest.ImageBytes = imageSize
			manifest.ImageSHA256 = hex.EncodeToString(hasher.Sum(nil))
		}

		manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return cw.n, err
		}
		mf, err := zw.Create("manifest.json")
		if err != nil {
			return cw.n, err
		}
		if _, err := mf.Write(append(manifestJSON, '\n')); err != nil {
			return cw.n, err
		}
		readme, err := zw.Create("README.txt")
		if err != nil {
			return cw.n, err
		}
		_, err = io.WriteString(readme, packReadme(manifest))
		if err != nil {
			return cw.n, err
		}
		if err := zw.Close(); err != nil {
			return cw.n, err
		}
		closed = true
		return cw.n, nil
	})
	if err != nil {
		return RuntimePackManifest{}, fmt.Errorf("写入运行时包失败: %w", err)
	}
	return manifest, nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 256<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, er := src.Read(buf)
		if n > 0 {
			w, ew := dst.Write(buf[:n])
			total += int64(w)
			if ew != nil {
				return total, ew
			}
			if w != n {
				return total, io.ErrShortWrite
			}
		}
		if er == io.EOF {
			return total, nil
		}
		if er != nil {
			return total, er
		}
	}
}

func packDescLine(m RuntimePackManifest) string {
	if m.Description == "" {
		return ""
	}
	return "Description: " + m.Description + "\n"
}

func packReadme(m RuntimePackManifest) string {
	return "Vessel runtime pack\n" +
		"===================\n\n" +
		"Format: " + RuntimePackFormat + "\n" +
		"Machine: " + m.Machine.Name + "\n" +
		"Image: " + m.Machine.ImageText() + "\n" +
		packDescLine(m) + "\n" +
		"Open this file with Vessel (打包 → 运行时包 → 导入运行时包).\n" +
		"The archive contains manifest.json and, when present, the converted\n" +
		"OCI image file image.img. Keep this archive unchanged for reproducible\n" +
		"imports. Host folder mounts are local paths on the source machine and\n" +
		"are not included; add them again after importing if needed.\n\n" +
		"Notice: builds of Vessel contain go-linux, including the Linux kernel and\n" +
		"BusyBox initramfs from linuxwasm2go under GPL-2.0-only. Distributing a\n" +
		"build or a pack that includes that kernel requires compliance with the\n" +
		"GPL-2.0. See THIRD-PARTY.md and the upstream go-linux repository.\n"
}

// readPackManifest is the single parse path shared by preview and import,
// so what the user confirms is exactly what gets imported. Duplicate
// manifest.json / image.img entries are rejected outright: with duplicates,
// preview and import could otherwise read different entries and a crafted
// pack could show a benign manifest while importing another.
func readPackManifest(zr *zip.Reader) (RuntimePackManifest, *zip.File, error) {
	var manifestFile, imageFile *zip.File
	for _, f := range zr.File {
		switch f.Name {
		case "manifest.json":
			if manifestFile != nil {
				return RuntimePackManifest{}, nil, errors.New("运行时包包含多个 manifest.json，已拒绝导入")
			}
			manifestFile = f
		case "image.img":
			if imageFile != nil {
				return RuntimePackManifest{}, nil, errors.New("运行时包包含多个 image.img，已拒绝导入")
			}
			imageFile = f
		}
	}
	if manifestFile == nil {
		return RuntimePackManifest{}, nil, errors.New("运行时包缺少 manifest.json")
	}
	rc, err := manifestFile.Open()
	if err != nil {
		return RuntimePackManifest{}, nil, fmt.Errorf("读取 manifest.json 失败: %w", err)
	}
	raw, err := io.ReadAll(io.LimitReader(rc, 8<<20))
	_ = rc.Close()
	if err != nil {
		return RuntimePackManifest{}, nil, fmt.Errorf("读取 manifest.json 失败: %w", err)
	}
	var man RuntimePackManifest
	if err := json.Unmarshal(raw, &man); err != nil {
		return RuntimePackManifest{}, nil, fmt.Errorf("manifest.json 无效: %w", err)
	}
	if man.Format != RuntimePackFormat {
		return RuntimePackManifest{}, nil, fmt.Errorf("不支持的运行时包版本 %q（需要 %s）", man.Format, RuntimePackFormat)
	}
	normalizeImportedManifest(&man)
	return man, imageFile, nil
}

// normalizeImportedManifest strips source-workspace identity and host-local
// state that must never be restored from an archive, even if a hand-edited
// manifest puts them there. Applied identically to preview and import.
func normalizeImportedManifest(man *RuntimePackManifest) {
	if strings.TrimSpace(man.Machine.Name) == "" {
		man.Machine.Name = "imported-linux"
	}
	if man.Machine.MemoryMB <= 0 {
		man.Machine.MemoryMB = 256
	}
	man.Machine.ID = ""
	man.Machine.ImageFile = ""
	// Host folder mounts are local paths on the exporting machine.
	man.Machine.Mounts = nil
	// Network membership and addresses belong to the source workspace's
	// IPAM; the destination assigns fresh ones (NetworkName is only a
	// hint for re-joining a same-named network).
	man.Machine.NetworkID = ""
	man.Machine.IPAddress = ""
	man.Machine.ExtraNetworks = nil
}

// ImportRuntimePack validates a .vesselpack, extracts its image.img into the
// Manager's images directory and returns the manifest with Machine.ImageFile
// pointing at that extracted file. The returned Machine.ID is empty: the
// caller creates a new workspace record.
func (m *Manager) ImportRuntimePack(ctx context.Context, path string) (RuntimePackManifest, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return RuntimePackManifest{}, fmt.Errorf("打开运行时包失败: %w", err)
	}
	defer zr.Close()
	man, imageFile, err := readPackManifest(&zr.Reader)
	if err != nil {
		return RuntimePackManifest{}, err
	}

	if imageFile == nil {
		if man.ImageIncluded {
			return RuntimePackManifest{}, errors.New("运行时包声明包含镜像，但缺少 image.img")
		}
		return man, nil
	}
	if err := os.MkdirAll(m.opts.ImagesDir, 0o755); err != nil {
		return RuntimePackManifest{}, fmt.Errorf("创建镜像目录失败: %w", err)
	}
	dest := filepath.Join(m.opts.ImagesDir, "import-"+NewID("img")+".img")
	f, err := os.Create(dest)
	if err != nil {
		return RuntimePackManifest{}, fmt.Errorf("创建导入镜像文件失败: %w", err)
	}
	ir, err := imageFile.Open()
	if err != nil {
		_ = f.Close()
		_ = os.Remove(dest)
		return RuntimePackManifest{}, fmt.Errorf("读取 image.img 失败: %w", err)
	}
	n, err := copyWithContext(ctx, f, io.LimitReader(ir, 16<<30))
	_ = ir.Close()
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(dest)
		return RuntimePackManifest{}, fmt.Errorf("解出 image.img 失败: %w", err)
	}
	if man.ImageSHA256 != "" {
		hf, err := os.Open(dest)
		if err != nil {
			_ = os.Remove(dest)
			return RuntimePackManifest{}, err
		}
		hasher := sha256.New()
		_, copyErr := io.Copy(hasher, hf)
		_ = hf.Close()
		if copyErr != nil || hex.EncodeToString(hasher.Sum(nil)) != man.ImageSHA256 {
			_ = os.Remove(dest)
			return RuntimePackManifest{}, errors.New("运行时包镜像校验和不匹配，文件可能已损坏或被篡改")
		}
	}
	verify, err := os.Open(dest)
	if err != nil {
		_ = os.Remove(dest)
		return RuntimePackManifest{}, err
	}
	_, err = oci.Read(verify)
	_ = verify.Close()
	if err != nil {
		_ = os.Remove(dest)
		return RuntimePackManifest{}, fmt.Errorf("运行时包里的镜像无效: %w", err)
	}
	man.Machine.ImageFile = dest
	man.ImageIncluded = true
	man.ImageBytes = n
	return man, nil
}

// InspectRuntimePack reads only the manifest, for preview before import.
// It shares readPackManifest with ImportRuntimePack, so the preview shows
// exactly the configuration that confirming the import will create.
func InspectRuntimePack(path string) (RuntimePackManifest, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return RuntimePackManifest{}, fmt.Errorf("打开运行时包失败: %w", err)
	}
	defer zr.Close()
	man, _, err := readPackManifest(&zr.Reader)
	return man, err
}
