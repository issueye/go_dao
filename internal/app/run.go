package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	components "vessel/internal/uikit"
	"vessel/internal/uikit/sidebar"

	"vessel/internal/core"
)

var runningApp *app

// Run starts the Vessel desktop application and blocks until it exits.
func Run() {
	if len(os.Args) > 1 && isCLICommand(os.Args[1]) {
		os.Exit(runCLI(os.Args[1:]))
	}
	for _, arg := range os.Args[1:] {
		if arg == "--mcp-stdio" || arg == "mcp-stdio" {
			if err := runMCPStdio(); err != nil {
				fmt.Fprintln(os.Stderr, "Vessel MCP stdio:", err)
				os.Exit(1)
			}
			return
		}
	}
	defer func() {
		if r := recover(); r != nil {
			if runningApp != nil {
				runningApp.writeCrashReport(r)
			}
			log.Printf("Vessel: 崩溃: %v", r)
			panic(r)
		}
	}()
	// Closing the window hides it to the tray. A second launch forwards to
	// this instance, which brings its window back, instead of starting a
	// second copy against the same workspace.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetName(core.AppName)
	mygo.App.SetVersion(core.AppVersion)
	mygo.App.OnSecondInstance(func([]string, string) {
		if runningApp != nil {
			runningApp.showMainWindow()
		}
	})
	mygo.App.WhenReady(startApp)
	if err := mygo.App.Run(); err != nil {
		log.Fatalf("Vessel: %v", err)
	}
	if runningApp != nil {
		runningApp.stopMCPService()
		runningApp.engine.Shutdown()
	}
}

func startApp() {
	a, err := bootstrap()
	if err != nil {
		log.Printf("Vessel: 启动失败: %v", err)
		mygo.App.Quit()
		return
	}
	runningApp = a
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if runningApp != nil {
			runningApp.quitting = true
			runningApp.stopMCPService()
			runningApp.engine.Shutdown()
		}
	})
	mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
		if runningApp != nil {
			runningApp.stopMCPService()
			runningApp.engine.Shutdown()
		}
	})
}

func bootstrap() (*app, error) {
	dataDir := strings.TrimSpace(os.Getenv("VESSEL_DATA_DIR"))
	if dataDir == "" {
		userDir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			return nil, fmt.Errorf("无法取得工作区目录: %w", err)
		}
		dataDir = filepath.Join(userDir, "workspace")
	}
	imagesDir := filepath.Join(dataDir, "images")
	artifactsDir := filepath.Join(dataDir, "artifacts")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("无法创建工作区目录: %w", err)
	}
	logPath, _, logErr := core.SetupFileLogging(dataDir)
	if logErr != nil {
		log.Printf("Vessel: 无法启用文件日志: %v", logErr)
	}
	log.Printf("Vessel %s 启动（工作区 %s）", core.AppVersion, dataDir)

	store := core.NewStore(filepath.Join(dataDir, "state.json"))
	st, loadErr := store.Load()
	mgr, err := core.NewManager(core.Options{ImagesDir: imagesDir, ArtifactsDir: artifactsDir})
	if err != nil {
		return nil, err
	}
	a := newApp(st, store, mgr)
	a.workspaceDir = dataDir
	for _, err := range loadCustomSkins(a.customSkinsDir()) {
		log.Printf("Vessel: 自定义皮肤加载失败: %v", err)
	}
	a.logPath = logPath
	a.setTheme = func(value string) { mygo.Theme.SetSource(mygo.ThemeSource(value)) }
	mygo.Theme.SetSource(mygo.ThemeSource(a.effectiveAppearance()))
	if loadErr != nil {
		a.loadErr = loadErr.Error()
		a.toast(components.ToastError, "工作区读取失败", loadErr.Error())
	} else {
		if err := store.Save(a.state); err != nil {
			log.Printf("Vessel: 初始化工作区失败: %v", err)
		}
	}

	shell := sidebar.NewShell(sidebar.ShellOptions{
		Title:              "Vessel — Linux 运行时工作台",
		Width:              1380,
		Height:             880,
		MinWidth:           1120,
		MinHeight:          720,
		LeftWidth:          244,
		LeftMinWidth:       212,
		LeftMaxWidth:       310,
		StateKey:           "vessel-main-window",
		Theme:              a.themeForFrame,
		Left:               a.sidebarView,
		Content:            a.content,
		ContentTitle:       a.contentTitle,
		Toasts:             components.ToastOptions{Placement: components.ToastBottomEnd},
		LeftToggleTrailing: false,
	})
	a.attachWindow(shell.Window())
	// refresh 必须整树重建：兼容层视图是静态保留树，仅重绘（win.Invalidate）
	// 不会更新文本/状态，异步动作完成与每秒指标都会看起来没生效。
	a.invalidate = shell.Invalidate
	a.setupTray()
	a.startConfiguredMCPService()
	a.startHealthMonitor()
	if !a.state.DisableUpdateCheck {
		a.checkForUpdate(false)
	}
	for _, m := range a.state.Machines {
		if m.AutoStart {
			a.startMachine(m.ID)
		}
	}
	return a, nil
}
