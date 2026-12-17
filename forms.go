package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

type machineForm struct {
	Name      string
	ImageRef  string
	MemoryMB  int
	NetworkID string
	Aliases   string
	JIT       string
	Err       string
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
	Err       string
}

type networkForm struct {
	Name        string
	Description string
	Err         string
}

type probeInfo struct {
	OS       string
	Kernel   string
	Arch     string
	Hostname string
}

type termEntry struct {
	ID     string
	Kind   string // banner, command, stdout, stderr, meta, info
	Text   string
	Detail string
}

type terminalState struct {
	entries     []termEntry
	input       string
	list        components.ListState
	seq         int
	history     []string
	histPos     int
	draft       string
	cwd         string
	connectErr  string
	autoConnect bool
	inputHandle ui.Handle
}

func newTerminalState() *terminalState {
	return &terminalState{list: components.ListState{FollowEnd: true}, autoConnect: true}
}

func (t *terminalState) bindKeys() {
	t.list.Key = func(i int) any {
		if i >= 0 && i < len(t.entries) {
			return t.entries[i].ID
		}
		return i
	}
}

func (t *terminalState) add(kind, text, detail string) {
	t.seq++
	t.entries = append(t.entries, termEntry{
		ID:     fmt.Sprintf("term-%d", t.seq),
		Kind:   kind,
		Text:   text,
		Detail: detail,
	})
	if len(t.entries) > 400 {
		t.entries = t.entries[len(t.entries)-300:]
	}
}

func (t *terminalState) reset() {
	t.entries = nil
	t.seq = 0
	t.list = components.ListState{FollowEnd: true}
	t.bindKeys()
}

var memoryChoices = []int{256, 512, 1024, 2048}
var jitChoices = []string{"", "region", "basic"}
var jitLabels = []string{"解释执行（默认）", "Region JIT", "BasicBlock JIT"}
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

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func nowRFC() string { return time.Now().Format(time.RFC3339) }
