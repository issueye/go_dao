package app

import (
	"fmt"
	"log"
	"runtime/debug"
	"sync"
	"time"

	"github.com/egoist/mygo"
	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"

	"vessel/internal/core"
)

const (
	pageOverview   = "overview"
	pageMachines   = "machines"
	pageMachine    = "machine"
	pageNetworks   = "networks"
	pagePackages   = "packages"
	pageActivity   = "activity"
	pageAppearance = "appearance"
	pageSettings   = "settings"
)

const (
	machineTabOverview = iota
	machineTabTerminal
	machineTabDesktop
	machineTabNetwork
	machineTabFolders
	machineTabEnv
	machineTabPackages
	machineTabFiles
)

// app owns all view state. It is touched only on the UI thread, except for
// work closures handed to go-linux which receive copies of their inputs.
type app struct {
	state  core.State
	store  *core.Store
	engine *core.Manager

	workspaceDir string
	logPath      string

	win        *mygo.Window
	goAsync    func(func())
	postUI     func(func())
	invalidate func()
	// runUI runs fn on the UI thread and waits for it to finish. Unlike
	// Window.Update it lets background callers (the MCP service) read and
	// mutate workspace state safely. Headless tests make it synchronous.
	runUI func(func())

	page           string
	machineID      string
	machineTab     int
	networkID      string
	networkSplit   float32
	packageTab     int
	activityFilter int
	machineFilter  int
	machineQuery   string
	envMachine     string
	envDraft       string
	envErr         string

	jobs            map[string]bool
	dirty           map[string]bool
	probes          map[string]probeInfo
	probeErrs       map[string]string
	terms           map[string]*machineTerminals
	desktops        map[string]*desktopState
	files           fileBrowserState
	paletteOpen     bool
	updateLatest    string
	updateURL       string
	updateErr       string
	updateChecking  bool
	paletteQuery    string
	paletteIndex    int
	tagFor          string
	specDraft       string
	skinImportPath  string
	skinImportErr   string
	skinEdit        skinEditForm
	packDescription string
	packStripEnv    bool
	pendingPackPath string
	pendingPack     *core.RuntimePackManifest
	health          map[string]*healthState
	intentionalStop map[string]bool
	specErr         string
	tagDraft        string
	sessionEpoch    map[string]int

	createOpen   bool
	createForm   machineForm
	ruleOpen     bool
	ruleMachine  string
	ruleNetwork  string
	ruleForm     egressForm
	portOpen     bool
	portMachine  string
	portEditID   string
	portForm     portForm
	mountOpen    bool
	mountMachine string
	mountEditID  string
	mountForm    mountForm
	networkOpen  bool
	networkForm  networkForm

	deleteMachineOpen bool
	deleteMachineID   string
	deleteNetworkOpen bool
	deleteNetworkID   string

	images       []core.ImageInfo
	imagesLoaded bool
	imagesErr    string
	pullRef      string
	importPath   string
	importRef    string
	snapMachine  string
	packMachine  string

	buildOpen     bool
	buildEditing  string
	buildForm     buildForm
	buildProgress map[string]*buildProgressState
	buildLogFor   string
	registryDraft string
	registryErr   string

	pendingToasts []ui.Toast
	toastSeq      int
	loadErr       string
	setTheme      func(string)

	tray     *trayController
	quitting bool

	mcpMu            sync.Mutex
	mcpRuntime       *mcpServerRuntime
	mcpErr           string
	mcpEnabledDraft  bool
	mcpAuthDraft     bool
	mcpReadOnlyDraft bool
	mcpPortDraft     string
	mcpSaveErr       string
}

func newApp(st core.State, store *core.Store, mgr *core.Manager) *app {
	core.NormalizeState(&st)
	a := &app{
		state:         st,
		store:         store,
		engine:        mgr,
		page:          pageOverview,
		networkSplit:  260,
		jobs:          map[string]bool{},
		dirty:         map[string]bool{},
		probes:        map[string]probeInfo{},
		probeErrs:     map[string]string{},
		terms:         map[string]*machineTerminals{},
		desktops:      map[string]*desktopState{},
		sessionEpoch:  map[string]int{},
		buildProgress: map[string]*buildProgressState{},
	}
	for i := range st.Networks {
		n := &st.Networks[i]
		if err := mgr.ConfigureNetworkEgress(n.ID, n.Egress); err != nil && a.loadErr == "" {
			a.loadErr = "网络 " + n.Name + " 的出站规则无效：" + err.Error()
		}
	}
	if err := mgr.SetRegistry(st.Registry); err != nil && a.loadErr == "" {
		a.loadErr = err.Error()
	}
	a.registryDraft = mgr.Registry()
	a.mcpEnabledDraft = st.MCP.Enabled
	a.mcpAuthDraft = st.MCP.RequireAuth
	a.mcpReadOnlyDraft = st.MCP.ReadOnly
	a.mcpPortDraft = itoa(st.MCP.Port)
	if st.FindNetwork(a.networkID) == nil {
		if st.FindNetwork(core.DefaultNetworkID) != nil {
			a.networkID = core.DefaultNetworkID
		} else if len(st.Networks) > 0 {
			a.networkID = st.Networks[0].ID
		}
	}
	return a
}

// attachWindow connects the view to its native window. Until this is called
// (for example in a headless ui.NewTester test) invalidation is a no-op and
// jobs run synchronously.
func (a *app) attachWindow(win *mygo.Window) {
	a.win = win
	a.goAsync = func(fn func()) { go fn() }
	a.postUI = func(fn func()) { win.Update(fn) }
	a.invalidate = win.Invalidate
	a.runUI = mygo.RunOnMain
	// The engine samples every running instance once a second. Repaint the
	// open window on the same cadence while anything is running so the
	// CPU/memory/disk meters stay live. Headless tests never attach a window.
	// The desktop tab pulls frames at 10 Hz into a kept bitmap
	// (Bitmap.Update repaints without rebuilding the view tree);
	// the gate keeps it idle unless that tab is on screen.
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			a.postUI(func() {
				if id, ok := a.desktopActive(); ok {
					a.refreshDesktopFrame(id)
				}
			})
		}
	}()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			a.postUI(func() {
				if a.engine != nil && a.runningCount() > 0 {
					a.refresh()
				}
			})
		}
	}()
}

func (a *app) makeSync() {
	a.goAsync = func(fn func()) { fn() }
	a.postUI = func(fn func()) { fn() }
	a.invalidate = func() {}
	a.runUI = func(fn func()) { fn() }
}

func (a *app) refresh() {
	a.syncTray()
	if a.invalidate != nil {
		a.invalidate()
	}
}

func (a *app) content(c *ui.Context) {
	a.flushToasts(c)
	def := activeSkin()
	t := c.Theme()
	if skinAtmospheric(def.ID) {
		// The workspace sits on the active skin's painted ground; widgets,
		// cards and dialogs are drawn over it as usual.
		pal := def.pal(t.Dark)
		ui.Box(c).Fill().Draw(func(pt *ui.Painter, r ui.Rect) {
			paintSkinAtmosphere(pt, r, def, pal, false)
		}).Children(func() { a.buildPage(c) })
	} else {
		a.buildPage(c)
	}
	a.buildDialogs(c)
	a.flushToasts(c)
}

// job starts blocking work away from the view thread. All mutations of app
// fields, including delete(a.jobs, key), happen through postUI. When goAsync
// is synchronous (tests), the job completes before job returns.
func (a *app) job(key string, work func() (any, error), done func(any, error)) bool {
	if a.jobs[key] {
		return false
	}
	a.jobs[key] = true
	a.refresh()
	run := a.goAsync
	if run == nil {
		run = func(fn func()) { go fn() }
	}
	post := a.postUI
	if post == nil {
		post = func(fn func()) { fn() }
	}
	run(func() {
		v, err := func() (v any, err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("后台任务 %s 异常: %v", key, r)
					log.Printf("Vessel: %v", err)
					a.writeCrashReport(r)
				}
			}()
			return work()
		}()
		post(func() {
			delete(a.jobs, key)
			done(v, err)
			a.refresh()
		})
	})
	return true
}

func (a *app) busy(key string) bool { return a.jobs[key] }

func (a *app) anyBusy(prefix string) bool {
	for k := range a.jobs {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

func (a *app) machineBusy(id string) bool {
	return a.jobs["start:"+id] || a.jobs["stop:"+id] || a.jobs["restart:"+id] || a.jobs["delete:"+id]
}

func (a *app) machine(id string) *core.MachineSpec {
	return a.state.FindMachine(id)
}

func (a *app) isRunning(id string) bool { return a.engine.Running(id) }

func (a *app) runningCount() int {
	n := 0
	for i := range a.state.Machines {
		if a.engine.Running(a.state.Machines[i].ID) {
			n++
		}
	}
	return n
}

func (a *app) flushToasts(c *ui.Context) {
	if len(a.pendingToasts) == 0 {
		return
	}
	for _, t := range a.pendingToasts {
		c.AddToast(t)
	}
	a.pendingToasts = a.pendingToasts[:0]
}

// toast queues a Onevra-styled toast for the next build pass.
func (a *app) toast(kind, title, description string) {
	a.toastSeq++
	a.pendingToasts = append(a.pendingToasts, ui.Toast{
		ID:          "vessel-toast-" + itoa(a.toastSeq),
		Title:       title,
		Description: description,
		Type:        kind,
		Timeout:     6 * time.Second,
	})
}

func (a *app) saveState() {
	if a.store == nil {
		return
	}
	if err := a.store.Save(a.state); err != nil {
		a.toast(components.ToastError, "无法保存工作区", err.Error())
	}
}

// record appends one entry to the activity log and saves the workspace.
func (a *app) record(kind, level, message, detail string) {
	a.state.Activity = append([]core.Activity{{
		ID:      core.NewID("act"),
		Time:    time.Now(),
		Kind:    kind,
		Level:   level,
		Message: message,
		Detail:  detail,
	}}, a.state.Activity...)
	if len(a.state.Activity) > 300 {
		a.state.Activity = a.state.Activity[:300]
	}
	a.saveState()
}

// termTabs returns the machine's terminal tab set, creating the first
// tab on demand.
func (a *app) termTabs(id string) *machineTerminals {
	mt := a.terms[id]
	if mt == nil {
		mt = &machineTerminals{nextID: 1}
		a.terms[id] = mt
	}
	if len(mt.tabs) == 0 {
		ts := newTerminalState()
		ts.id = mt.nextID
		mt.nextID++
		mt.tabs = append(mt.tabs, ts)
		mt.active = 0
	}
	if mt.active >= len(mt.tabs) {
		mt.active = len(mt.tabs) - 1
	}
	return mt
}

// term returns the machine's active terminal tab.
func (a *app) term(id string) *terminalState {
	mt := a.termTabs(id)
	return mt.tabs[mt.active]
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [24]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// writeCrashReport records a recovered panic in the workspace logs. It is
// best-effort: diagnostics must never take the app down with them.
func (a *app) writeCrashReport(recovered any) {
	if a == nil || a.workspaceDir == "" {
		return
	}
	if path, err := core.WriteCrashReport(a.workspaceDir, recovered, debug.Stack()); err == nil {
		log.Printf("Vessel: 崩溃报告已写入 %s", path)
	}
}
