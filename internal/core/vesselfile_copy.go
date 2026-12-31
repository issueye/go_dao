package core

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	golinux "github.com/goccy/go-linux"
)

type copyEntry struct {
	source string
	target string
	info   fs.FileInfo
}

// copyFromBuildContext implements COPY. Source paths must resolve inside the
// host context directory. The files are sent to the guest as a tar stream and
// written by root; the host context is never mounted into the guest.
func copyFromBuildContext(ctx context.Context, vm *golinux.Machine, ins VesselfileInstruction,
	contextDir, workdir string, lookup func(string) (string, bool)) error {
	words, err := splitVesselfileWords(ins.Args)
	if err != nil {
		return err
	}
	if len(words) < 2 {
		return fmt.Errorf("COPY 需要至少一个源路径和一个目标路径")
	}
	for i := range words {
		v, e := expandVesselfileVars(words[i], lookup)
		if e != nil {
			return e
		}
		words[i] = v
	}
	sources, dstRaw := words[:len(words)-1], words[len(words)-1]
	if strings.TrimSpace(dstRaw) == "" {
		return fmt.Errorf("COPY 目标路径为空")
	}
	dstAsDir := strings.HasSuffix(dstRaw, "/") || strings.HasSuffix(dstRaw, "\\")
	var dst string
	if strings.HasPrefix(dstRaw, "/") {
		dst = path.Clean(dstRaw)
	} else {
		dst = path.Clean(path.Join(workdir, dstRaw))
	}
	if len(sources) > 1 && !dstAsDir {
		return fmt.Errorf("多个源路径时，目标必须是以 / 结尾的目录")
	}

	root, err := filepath.Abs(contextDir)
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("构建上下文目录不可用: %w", err)
	}

	var entries []copyEntry
	for _, src := range sources {
		src = strings.TrimSpace(src)
		if src == "" {
			return fmt.Errorf("COPY 源路径为空")
		}
		src = strings.ReplaceAll(src, "\\", "/")
		if strings.HasPrefix(src, "/") {
			return fmt.Errorf("COPY 源路径必须是构建上下文内的相对路径: %q", src)
		}
		cleanSrc := path.Clean(src)
		if cleanSrc == ".." || strings.HasPrefix(cleanSrc, "../") {
			return fmt.Errorf("COPY 源路径不能离开构建上下文: %q", src)
		}
		local := filepath.Join(root, filepath.FromSlash(cleanSrc))
		real, err := filepath.EvalSymlinks(local)
		if err != nil {
			return fmt.Errorf("COPY 源 %s 不可用: %w", src, err)
		}
		if !withinContext(root, real) {
			return fmt.Errorf("COPY 源 %s 解析到构建上下文之外: %s", src, real)
		}
		info, err := os.Stat(real)
		if err != nil {
			return fmt.Errorf("COPY 源 %s: %w", src, err)
		}
		if info.IsDir() {
			// Docker copies the contents of a directory, not the directory
			// itself. A single directory source always treats dst as a dir.
			err := filepath.WalkDir(real, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				rel, err := filepath.Rel(real, p)
				if err != nil {
					return err
				}
				target := dst
				if rel != "." {
					target = path.Join(dst, filepath.ToSlash(rel))
				}
				ei, err := entryInfo(root, p, d)
				if err != nil {
					return err
				}
				entries = append(entries, copyEntry{source: p, target: target, info: ei})
				return nil
			})
			if err != nil {
				return fmt.Errorf("COPY 目录 %s: %w", src, err)
			}
			continue
		}
		target := dst
		if dstAsDir || len(sources) > 1 {
			target = path.Join(dst, filepath.Base(real))
		}
		entries = append(entries, copyEntry{source: real, target: target, info: info})
	}
	if len(entries) == 0 {
		return fmt.Errorf("COPY 没有复制任何文件")
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].target < entries[j].target })

	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	for _, e := range entries {
		name := strings.TrimPrefix(path.Clean(e.target), "/")
		if name == "." || name == "" {
			continue
		}
		hdr, err := tar.FileInfoHeader(e.info, "")
		if err != nil {
			return err
		}
		hdr.Name = name
		if e.info.IsDir() && !strings.HasSuffix(hdr.Name, "/") {
			hdr.Name += "/"
		}
		hdr.Uid, hdr.Gid = 0, 0
		hdr.Uname, hdr.Gname = "", ""
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if e.info.Mode().IsRegular() {
			f, err := os.Open(e.source)
			if err != nil {
				return err
			}
			_, cpErr := io.Copy(tw, f)
			closeErr := f.Close()
			if cpErr != nil {
				return cpErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := vm.CopyTo(ctx, "/", bytes.NewReader(tarBuf.Bytes())); err != nil {
		return fmt.Errorf("写入 guest 失败: %w", err)
	}
	return nil
}

func entryInfo(root, p string, d fs.DirEntry) (fs.FileInfo, error) {
	info, err := d.Info()
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return info, nil
	}
	// A nested symlink must resolve inside the build context, same as a
	// top-level COPY source; otherwise COPY . would pack host files the
	// context never contained (e.g. ~/.ssh) into the image.
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return nil, fmt.Errorf("符号链接 %s 的目标不可用: %w", p, err)
	}
	if !withinContext(root, real) {
		return nil, fmt.Errorf("COPY 符号链接 %s 解析到构建上下文之外: %s", p, real)
	}
	ti, err := os.Stat(real)
	if err != nil {
		return nil, fmt.Errorf("符号链接 %s 的目标不可用: %w", p, err)
	}
	if ti.IsDir() {
		return nil, fmt.Errorf("暂不支持 COPY 目录符号链接 %s", p)
	}
	return ti, nil
}

func withinContext(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
