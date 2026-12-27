package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

// GuestEntry is one entry of a guest directory listing.
type GuestEntry struct {
	Name    string
	Size    int64
	Mode    fs.FileMode
	ModTime time.Time
	IsDir   bool
	Symlink string // link target, empty for non-links
}

// guestFSPath converts an absolute guest path ("/etc/hosts") to the
// io/fs name the go-linux FS expects ("etc/hosts", "." for root).
func guestFSPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		p = "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	clean := path.Clean(p)
	name := strings.TrimPrefix(clean, "/")
	if name == "" {
		return ".", nil
	}
	if !fs.ValidPath(name) {
		return "", fmt.Errorf("路径无效: %s", p)
	}
	return name, nil
}

func (m *Manager) guestFS(ctx context.Context, id string) (interface {
	ReadDir(string) ([]fs.DirEntry, error)
	Stat(string) (fs.FileInfo, error)
	Lstat(string) (fs.FileInfo, error)
	ReadLink(string) (string, error)
	Open(string) (fs.File, error)
	WriteFile(string, []byte, fs.FileMode) error
	Mkdir(string, fs.FileMode) error
	Remove(string) error
	Close() error
}, error) {
	m.mu.Lock()
	ins := m.live[id]
	m.mu.Unlock()
	if ins == nil {
		return nil, ErrNotRunning
	}
	return ins.vm.FS(ctx)
}

// ListGuestDir lists one guest directory, directories first.
func (m *Manager) ListGuestDir(ctx context.Context, id, dir string) ([]GuestEntry, error) {
	name, err := guestFSPath(dir)
	if err != nil {
		return nil, err
	}
	gfs, err := m.guestFS(ctx, id)
	if err != nil {
		return nil, err
	}
	defer gfs.Close()
	entries, err := gfs.ReadDir(name)
	if err != nil {
		return nil, fmt.Errorf("读取目录 %s 失败: %w", dir, err)
	}
	out := make([]GuestEntry, 0, len(entries))
	for _, e := range entries {
		entry := GuestEntry{Name: e.Name(), IsDir: e.IsDir(), Mode: e.Type()}
		full := e.Name()
		if name != "." {
			full = name + "/" + e.Name()
		}
		if info, err := gfs.Lstat(full); err == nil {
			entry.Size = info.Size()
			entry.Mode = info.Mode()
			entry.ModTime = info.ModTime()
			entry.IsDir = info.IsDir()
			if info.Mode()&fs.ModeSymlink != 0 {
				if target, err := gfs.ReadLink(full); err == nil {
					entry.Symlink = target
				}
				if target, err := gfs.Stat(full); err == nil {
					entry.IsDir = target.IsDir()
				}
			}
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// ReadGuestFile reads up to limit bytes of a guest file (limit <= 0
// means 256 KiB) and reports whether the file was truncated.
func (m *Manager) ReadGuestFile(ctx context.Context, id, file string, limit int64) ([]byte, bool, error) {
	if limit <= 0 {
		limit = 256 << 10
	}
	name, err := guestFSPath(file)
	if err != nil {
		return nil, false, err
	}
	gfs, err := m.guestFS(ctx, id)
	if err != nil {
		return nil, false, err
	}
	defer gfs.Close()
	f, err := gfs.Open(name)
	if err != nil {
		return nil, false, fmt.Errorf("打开文件 %s 失败: %w", file, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err == nil && info.IsDir() {
		return nil, false, fmt.Errorf("%s 是目录", file)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, false, fmt.Errorf("读取文件 %s 失败: %w", file, err)
	}
	if int64(len(data)) > limit {
		return data[:limit], true, nil
	}
	return data, false, nil
}

// DownloadGuestFile copies a guest file to a host path atomically.
func (m *Manager) DownloadGuestFile(ctx context.Context, id, file, dest string) (int64, error) {
	name, err := guestFSPath(file)
	if err != nil {
		return 0, err
	}
	gfs, err := m.guestFS(ctx, id)
	if err != nil {
		return 0, err
	}
	defer gfs.Close()
	f, err := gfs.Open(name)
	if err != nil {
		return 0, fmt.Errorf("打开文件 %s 失败: %w", file, err)
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.IsDir() {
		return 0, fmt.Errorf("%s 是目录，不能下载", file)
	}
	return writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		return io.Copy(w, f)
	})
}

// UploadHostFile copies a host file into the guest at dest (a full
// guest path). The file is read fully; uploads are capped at 64 MiB.
func (m *Manager) UploadHostFile(ctx context.Context, id, src, dest string) (int64, error) {
	const maxUpload = 64 << 20
	info, err := os.Stat(src)
	if err != nil {
		return 0, fmt.Errorf("读取本地文件失败: %w", err)
	}
	if info.IsDir() {
		return 0, errors.New("本地路径是目录，不能上传")
	}
	if info.Size() > maxUpload {
		return 0, fmt.Errorf("文件超过上传上限 64 MiB（%d 字节）", info.Size())
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return 0, fmt.Errorf("读取本地文件失败: %w", err)
	}
	name, err := guestFSPath(dest)
	if err != nil {
		return 0, err
	}
	gfs, err := m.guestFS(ctx, id)
	if err != nil {
		return 0, err
	}
	defer gfs.Close()
	if err := gfs.WriteFile(name, data, 0o644); err != nil {
		return 0, fmt.Errorf("写入 guest 文件 %s 失败: %w", dest, err)
	}
	return int64(len(data)), nil
}

// DeleteGuestPath removes one guest file or empty directory.
func (m *Manager) DeleteGuestPath(ctx context.Context, id, target string) error {
	name, err := guestFSPath(target)
	if err != nil {
		return err
	}
	if name == "." {
		return errors.New("不能删除根目录")
	}
	gfs, err := m.guestFS(ctx, id)
	if err != nil {
		return err
	}
	defer gfs.Close()
	if err := gfs.Remove(name); err != nil {
		return fmt.Errorf("删除 %s 失败: %w", target, err)
	}
	return nil
}

// MkdirGuest creates one guest directory.
func (m *Manager) MkdirGuest(ctx context.Context, id, dir string) error {
	name, err := guestFSPath(dir)
	if err != nil {
		return err
	}
	gfs, err := m.guestFS(ctx, id)
	if err != nil {
		return err
	}
	defer gfs.Close()
	if err := gfs.Mkdir(name, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败: %w", dir, err)
	}
	return nil
}
