package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"vessel/internal/core"
	"vessel/internal/mcp"
)

type listFilesArgs struct {
	Instance string `json:"instance"`
	Path     string `json:"path,omitempty"`
}

type readFileArgs struct {
	Instance string `json:"instance"`
	Path     string `json:"path"`
}

func (b *mcpBackend) registerFileTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_list_files", Title: "列举 guest 目录", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "列举运行中实例 guest 文件系统的一个目录（默认 /），返回名称、大小、权限、修改时间与符号链接目标，目录在前。",
		InputSchema: mcp.SchemaObject([]string{"instance"}, map[string]any{
			"instance": mcp.PropString("运行中的实例名称或 ID"),
			"path":     mcp.PropString("guest 绝对路径，默认 /"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *listFilesArgs) (any, error) {
			return b.listFiles(ctx, args.Instance, args.Path)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_read_file", Title: "读取 guest 文件", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "读取运行中实例 guest 文件的文本内容，最多 128 KiB，超出时 truncated=true；二进制文件拒绝并提示改用终端或下载。",
		InputSchema: mcp.SchemaObject([]string{"instance", "path"}, map[string]any{
			"instance": mcp.PropString("运行中的实例名称或 ID"),
			"path":     mcp.PropString("guest 文件绝对路径"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *readFileArgs) (any, error) {
			return b.readFile(ctx, args.Instance, args.Path)
		}),
	})
}

func (b *mcpBackend) resolveRunning(identifier string) (string, string, error) {
	a := b.app
	var id, name string
	var err error
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		id, name = m.ID, m.Name
		if !a.engine.Running(id) {
			err = fmt.Errorf("实例 %s 未运行", name)
		}
	}); uiErr != nil {
		return "", "", uiErr
	}
	return id, name, err
}

func (b *mcpBackend) listFiles(ctx context.Context, identifier, dir string) (any, error) {
	id, _, err := b.resolveRunning(identifier)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(dir) == "" {
		dir = "/"
	}
	workCtx, cancel := mcpTimeout(ctx, 60*time.Second)
	defer cancel()
	entries, err := b.app.engine.ListGuestDir(workCtx, id, dir)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		item := map[string]any{
			"name": e.Name, "is_dir": e.IsDir, "size_bytes": e.Size,
			"mode": e.Mode.String(), "modified_at": e.ModTime,
		}
		if e.Symlink != "" {
			item["symlink"] = e.Symlink
		}
		out = append(out, item)
	}
	return map[string]any{"path": dir, "entries": out}, nil
}

func (b *mcpBackend) readFile(ctx context.Context, identifier, file string) (any, error) {
	id, _, err := b.resolveRunning(identifier)
	if err != nil {
		return nil, err
	}
	workCtx, cancel := mcpTimeout(ctx, 60*time.Second)
	defer cancel()
	data, truncated, err := b.app.engine.ReadGuestFile(workCtx, id, file, 128<<10)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return nil, fmt.Errorf("%s 是二进制文件，不通过 MCP 返回内容", file)
	}
	return map[string]any{
		"path": file, "content": string(data),
		"size_bytes": len(data), "truncated": truncated,
	}, nil
}
