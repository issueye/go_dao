package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Whole-build cache: an identical Vesselfile (same base image identity,
// instructions, build args and COPY source contents) reuses the
// previously exported image instead of booting a build machine. This
// mirrors Docker's layer-cache contract at whole-build granularity:
// RUN steps are assumed deterministic for identical inputs. Builds
// with network access and explicit NoCache bypass the cache.

type buildCacheEntry struct {
	Config VesselfileImageConfig `json:"config"`
	Digest string                `json:"digest"`
	Size   int64                 `json:"size"`
}

func (m *Manager) buildCacheDir() string {
	if m.opts.ImagesDir == "" {
		return ""
	}
	return filepath.Join(m.opts.ImagesDir, "build-cache")
}

// buildCacheKey hashes everything that determines the build output.
func (m *Manager) buildCacheKey(plan *VesselfilePlan, opts VesselfileBuildOptions, contextDir string) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "vessel-build-cache-v1\napp=%s\nbase=%s\n", AppVersion, plan.Base)
	if plan.Base != VesselfileBase {
		// Pin the base to the cached image identity when known, so a
		// re-pulled tag invalidates the cache.
		if images, err := m.Images(); err == nil {
			for _, img := range images {
				for _, ref := range img.References {
					if ref == plan.Base {
						fmt.Fprintf(h, "base-id=%s\n", img.ID)
					}
				}
			}
		}
	}
	keys := make([]string, 0, len(opts.Args))
	for k := range opts.Args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(h, "arg %s=%s\n", k, opts.Args[k])
	}
	for _, ins := range plan.Instructions {
		fmt.Fprintf(h, "%s %s %v\n", ins.Op, ins.Args, ins.Argv)
		if ins.Op == "COPY" {
			if err := hashCopySources(h, ins, contextDir); err != nil {
				return "", err
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashCopySources(h io.Writer, ins VesselfileInstruction, contextDir string) error {
	words, err := splitVesselfileWords(ins.Args)
	if err != nil {
		return err
	}
	if len(words) < 2 {
		return fmt.Errorf("COPY 需要至少一个源路径和一个目标路径")
	}
	root, err := filepath.Abs(contextDir)
	if err != nil {
		return err
	}
	for _, src := range words[:len(words)-1] {
		src = strings.ReplaceAll(strings.TrimSpace(src), "\\", "/")
		clean := path.Clean(src)
		if strings.HasPrefix(src, "/") || clean == ".." || strings.HasPrefix(clean, "../") {
			return fmt.Errorf("COPY 源路径必须是构建上下文内的相对路径: %q", src)
		}
		local := filepath.Join(root, filepath.FromSlash(clean))
		err := filepath.WalkDir(local, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			info, err := d.Info()
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "copy %s %o %d\n", filepath.ToSlash(rel), info.Mode().Perm(), info.Size())
			if d.IsDir() {
				return nil
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				target, err := os.Readlink(p)
				if err != nil {
					return err
				}
				fmt.Fprintf(h, "link %s\n", target)
				return nil
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(h, f)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		})
		if err != nil {
			return fmt.Errorf("COPY 源 %s 不可用: %w", src, err)
		}
	}
	return nil
}

// lookupBuildCache copies a cached image to dest on a hit.
func (m *Manager) lookupBuildCache(key, dest string) (buildCacheEntry, bool) {
	dir := m.buildCacheDir()
	if dir == "" || key == "" {
		return buildCacheEntry{}, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, key+".json"))
	if err != nil {
		return buildCacheEntry{}, false
	}
	var entry buildCacheEntry
	if json.Unmarshal(raw, &entry) != nil {
		return buildCacheEntry{}, false
	}
	src, err := os.Open(filepath.Join(dir, key+".img"))
	if err != nil {
		return buildCacheEntry{}, false
	}
	defer src.Close()
	n, err := writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		return io.Copy(w, src)
	})
	if err != nil || n != entry.Size {
		return buildCacheEntry{}, false
	}
	return entry, true
}

// storeBuildCache records a finished build image under key. Failures
// are non-fatal: the build result stands without caching.
func (m *Manager) storeBuildCache(key string, result VesselfileBuildResult) {
	dir := m.buildCacheDir()
	if dir == "" || key == "" || result.ImageFile == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	src, err := os.Open(result.ImageFile)
	if err != nil {
		return
	}
	defer src.Close()
	if _, err := writeAtomicFile(filepath.Join(dir, key+".img"), func(w io.Writer) (int64, error) {
		return io.Copy(w, src)
	}); err != nil {
		return
	}
	raw, err := json.Marshal(buildCacheEntry{
		Config: result.Config, Digest: result.ImageDigest, Size: result.ImageSize,
	})
	if err != nil {
		return
	}
	_ = writeFileAtomic(filepath.Join(dir, key+".json"), ".vessel-cache-*", func(w io.Writer) error {
		_, err := w.Write(raw)
		return err
	})
}
