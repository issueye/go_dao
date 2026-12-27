package app

import (
	"context"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

// fileBrowserState is the per-app guest file browser state.
type fileBrowserState struct {
	machineID string
	dir       string
	entries   []core.GuestEntry
	loaded    bool
	err       string
	preview   string // guest path being previewed
	content   string
	truncated bool
	binary    bool
	upload    string
}

func (a *app) ensureFileBrowser(id string) {
	if a.files.machineID != id {
		a.files = fileBrowserState{machineID: id, dir: "/"}
	}
	if a.engine.Running(id) && !a.files.loaded && !a.busy("files:"+id) {
		a.loadGuestDir(id, a.files.dir)
	}
}

func (a *app) loadGuestDir(id, dir string) {
	if a.busy("files:" + id) {
		return
	}
	a.files.machineID = id
	a.files.dir = dir
	a.files.err = ""
	a.job("files:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return a.engine.ListGuestDir(ctx, id, dir)
	}, func(v any, err error) {
		if a.files.machineID != id {
			return
		}
		if err != nil {
			a.files.err = formatx.ShortErr(err, 400)
			a.files.loaded = true
			return
		}
		a.files.entries, _ = v.([]core.GuestEntry)
		a.files.loaded = true
		a.files.preview = ""
		a.files.content = ""
	})
}

func (a *app) openGuestEntry(id string, entry core.GuestEntry) {
	full := path.Join(a.files.dir, entry.Name)
	if entry.IsDir {
		a.loadGuestDir(id, full)
		return
	}
	if a.busy("files:" + id) {
		return
	}
	a.job("files:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		data, truncated, err := a.engine.ReadGuestFile(ctx, id, full, 128<<10)
		return filePreviewResult{data: data, truncated: truncated}, err
	}, func(v any, err error) {
		if err != nil {
			a.toast(components.ToastError, "读取文件失败", formatx.ShortErr(err, 180))
			return
		}
		res, _ := v.(filePreviewResult)
		a.files.preview = full
		a.files.truncated = res.truncated
		a.files.binary = !utf8.Valid(res.data) || strings.ContainsRune(string(res.data), 0)
		if a.files.binary {
			a.files.content = ""
		} else {
			a.files.content = string(res.data)
		}
	})
}

type filePreviewResult struct {
	data      []byte
	truncated bool
}

func (a *app) downloadGuestEntry(id string, entry core.GuestEntry) {
	full := path.Join(a.files.dir, entry.Name)
	dest, name := a.newArtifactPath(entry.Name, "")
	// newArtifactPath appends no extension when ext is empty; keep the
	// original file name as the artifact name.
	_ = name
	a.job("files-dl:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.engine.DownloadGuestFile(ctx, id, full, dest)
	}, func(v any, err error) {
		if err != nil {
			a.toast(components.ToastError, "下载文件失败", formatx.ShortErr(err, 180))
			return
		}
		size, _ := v.(int64)
		machineName := id
		if m := a.machine(id); m != nil {
			machineName = m.Name
		}
		a.addArtifact(core.KindFile, filepath.Base(dest), dest, machineName, id, full, size)
		a.record("package", "success", "已下载 guest 文件 "+full, filepath.Base(dest)+" · "+formatx.Bytes(size))
		a.toast(components.ToastSuccess, "文件已下载到产物目录", filepath.Base(dest))
	})
}

func (a *app) uploadGuestFile(id string) {
	src := strings.Trim(strings.TrimSpace(a.files.upload), "\"")
	if src == "" {
		a.toast(components.ToastWarning, "请填写本地文件路径", "文件将上传到当前目录 "+a.files.dir)
		return
	}
	dest := path.Join(a.files.dir, filepath.Base(src))
	a.job("files-ul:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.engine.UploadHostFile(ctx, id, src, dest)
	}, func(v any, err error) {
		if err != nil {
			a.toast(components.ToastError, "上传文件失败", formatx.ShortErr(err, 180))
			return
		}
		a.files.upload = ""
		a.toast(components.ToastSuccess, "文件已上传", dest)
		a.loadGuestDir(id, a.files.dir)
	})
}

func (a *app) deleteGuestEntry(id string, entry core.GuestEntry) {
	full := path.Join(a.files.dir, entry.Name)
	a.job("files-del:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return nil, a.engine.DeleteGuestPath(ctx, id, full)
	}, func(v any, err error) {
		if err != nil {
			a.toast(components.ToastError, "删除失败", formatx.ShortErr(err, 180))
			return
		}
		a.toast(components.ToastInfo, "已删除", full)
		a.loadGuestDir(id, a.files.dir)
	})
}
