package app

import (
	"github.com/egoist/mygo/plugins/terminal"
	ui "vessel/internal/uikit"
)

type machineForm struct {
	Name      string
	ImageRef  string
	BuildID   string
	MemoryMB  int
	NetworkID string
	Aliases   string
	JIT       string
	Restart   string
	HealthCmd string
	AutoStart bool
	Display   bool
	// DesktopEgress pre-adds the desktop egress allows (Alpine
	// repo + arbitrary web 80/443) to the new instance, set by
	// the desktop-template create path.
	DesktopEgress bool
	Err           string
}

type egressForm struct {
	Effect       string
	Host         string
	Ports        string
	AllowPrivate bool
	Err          string
}

type portForm struct {
	Proto     string
	HostIP    string
	HostPort  string
	GuestPort string
	Err       string
}

type mountForm struct {
	HostPath  string
	GuestPath string
	ReadOnly  bool
	Owner     string
	Err       string
}

type networkForm struct {
	Name        string
	Description string
	Err         string
}

type buildForm struct {
	Name         string
	Vesselfile   string
	ContextDir   string
	Args         string
	AllowNetwork bool
	NoCache      bool
	MemoryMB     int
	Err          string
}

type buildProgressState struct {
	Step    int
	Total   int
	Message string
	Lines   []string
}

type probeInfo struct {
	OS       string
	Kernel   string
	Arch     string
	Hostname string
}

// terminalState is one terminal tab of a machine.
type terminalState struct {
	id          int
	term        *terminal.Terminal
	viewHandle  ui.Handle
	connectErr  string
	autoConnect bool
	attached    bool // viewing a running image ENTRYPOINT/CMD
	shellOnly   bool // always a fresh shell, never the startup attach
	searchOpen  bool
	searchQuery string
}

// machineTerminals holds a machine's terminal tabs.
type machineTerminals struct {
	tabs   []*terminalState
	active int
	nextID int
}

func newTerminalState() *terminalState {
	return &terminalState{autoConnect: true}
}

var memoryChoices = []int{256, 512, 1024, 2048}
var jitChoices = []string{"", "no", "region", "basic"}
var jitLabels = []string{"自动（默认）", "解释执行", "Region JIT", "BasicBlock JIT"}
var imagePresets = []string{"", "alpine:3.22", "redis:7-alpine", "nginx:1.29-alpine"}

func memoryIndex(mb int) int {
	for i, v := range memoryChoices {
		if v == mb {
			return i
		}
	}
	return 0
}

func jitIndex(jit string) int {
	for i, v := range jitChoices {
		if v == jit {
			return i
		}
	}
	return 0
}
