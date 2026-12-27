package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"vessel/internal/core"
)

// runMCPStdio serves MCP over stdin/stdout without opening the desktop
// window, for clients that launch Vessel as a subprocess
// (vessel --mcp-stdio). stdout carries only JSON-RPC; logs go to
// stderr and the workspace log file. The workspace is shared with the
// desktop app, so do not run both against it at once for writes.
// bootstrapHeadless loads the workspace without a window (CLI and
// MCP stdio). The returned cleanup shuts the engine down.
func bootstrapHeadless() (*app, func(), error) {
	dataDir := strings.TrimSpace(os.Getenv("VESSEL_DATA_DIR"))
	if dataDir == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return nil, nil, fmt.Errorf("无法取得工作区目录: %w", err)
		}
		dataDir = filepath.Join(configDir, "Vessel", "workspace")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("无法创建工作区目录: %w", err)
	}
	logPath, _, logErr := core.SetupFileLogging(dataDir)
	if logErr != nil {
		log.Printf("Vessel: 无法启用文件日志: %v", logErr)
	}
	store := core.NewStore(filepath.Join(dataDir, "state.json"))
	st, loadErr := store.Load()
	if loadErr != nil {
		return nil, nil, fmt.Errorf("读取工作区失败: %w", loadErr)
	}
	mgr, err := core.NewManager(core.Options{
		ImagesDir:    filepath.Join(dataDir, "images"),
		ArtifactsDir: filepath.Join(dataDir, "artifacts"),
	})
	if err != nil {
		return nil, nil, err
	}
	a := newApp(st, store, mgr)
	a.workspaceDir = dataDir
	a.logPath = logPath
	_ = loadCustomSkins(a.customSkinsDir())
	// No window: UI mutations run inline, serialized because stdio
	// requests may arrive concurrently.
	var uiMu sync.Mutex
	a.goAsync = func(fn func()) { go fn() }
	a.postUI = func(fn func()) { uiMu.Lock(); defer uiMu.Unlock(); fn() }
	a.runUI = func(fn func()) { uiMu.Lock(); defer uiMu.Unlock(); fn() }
	a.invalidate = func() {}
	a.startHealthMonitor()

	return a, mgr.Shutdown, nil
}

func runMCPStdio() error {
	a, cleanup, err := bootstrapHeadless()
	if err != nil {
		return err
	}
	defer cleanup()
	server := newVesselMCPServer(a)
	server.SetReadOnly(a.state.MCP.ReadOnly)
	log.Printf("Vessel %s MCP stdio 已启动（工作区 %s，只读=%v）", core.AppVersion, a.workspaceDir, a.state.MCP.ReadOnly)
	return server.ServeStdio(context.Background(), os.Stdin, os.Stdout)
}
