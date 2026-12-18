package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultState is the workspace a fresh Vessel installation starts with.
func DefaultState() State {
	return State{
		Version:    StateVersion,
		Appearance: "system",
		MCP:        MCPSettings{Enabled: true, Port: DefaultMCPPort},
		Networks: []NetworkSpec{{
			ID:          DefaultNetworkID,
			Name:        "default",
			Subnet:      "172.30.0.0/24",
			Description: "默认内部网络。加入它的实例可以按名称和别名互访。",
			CreatedAt:   time.Now(),
		}},
	}
}

// NormalizeState fills defaults and repairs identifiers in a loaded state.
// It keeps user data untouched but makes every slice safe for the views.
func NormalizeState(s *State) {
	previousVersion := s.Version
	if previousVersion < StateVersion {
		if previousVersion < 5 && s.MCP.Port == 0 && !s.MCP.Enabled {
			// Workspaces written before MCP existed have a zero MCPSettings.
			// Enable the local service for them just as for a fresh workspace.
			s.MCP.Enabled = true
		}
		s.Version = StateVersion
	}
	if s.MCP.Port < 1 || s.MCP.Port > 65535 {
		s.MCP.Port = DefaultMCPPort
	}
	switch s.Appearance {
	case "system", "light", "dark":
	default:
		s.Appearance = "system"
	}
	s.Registry = strings.TrimSpace(s.Registry)
	hasDefault := false
	for i := range s.Networks {
		n := &s.Networks[i]
		if n.ID == "" {
			n.ID = NewID("net")
		}
		if n.ID == DefaultNetworkID {
			hasDefault = true
			n.Name = "default"
			if n.Description == "" {
				n.Description = "默认内部网络。加入它的实例可以按名称和别名互访。"
			}
		}
		if n.Name == "" {
			n.Name = n.ID
		}
		if n.CreatedAt.IsZero() {
			n.CreatedAt = time.Now()
		}
		for j := range n.Egress {
			r := &n.Egress[j]
			if r.ID == "" {
				r.ID = NewID("rule")
			}
			if r.Effect == "" {
				r.Effect = "allow"
			}
			r.Host = strings.TrimSpace(r.Host)
		}
	}
	if !hasDefault {
		def := DefaultState().Networks[0]
		s.Networks = append([]NetworkSpec{def}, s.Networks...)
	}
	for i := range s.Machines {
		m := &s.Machines[i]
		if m.ID == "" {
			m.ID = NewID("m")
		}
		if m.Name == "" {
			m.Name = fmt.Sprintf("linux-%02d", i+1)
		}
		if m.MemoryMB <= 0 {
			m.MemoryMB = 256
		}
		switch m.JIT {
		case "region", "basic":
		default:
			m.JIT = ""
		}
		for j := range m.Egress {
			r := &m.Egress[j]
			if r.ID == "" {
				r.ID = NewID("rule")
			}
			if r.Effect == "" {
				r.Effect = "allow"
			}
			r.Host = strings.TrimSpace(r.Host)
		}
		for j := range m.Ports {
			p := &m.Ports[j]
			if p.ID == "" {
				p.ID = NewID("port")
			}
			if p.Proto == "" {
				p.Proto = "tcp"
			}
			if p.HostIP == "" {
				p.HostIP = "127.0.0.1"
			}
		}
		for j := range m.Mounts {
			mt := &m.Mounts[j]
			if mt.ID == "" {
				mt.ID = NewID("mount")
			}
			mt.HostPath = strings.Trim(strings.TrimSpace(mt.HostPath), `"`)
			mt.GuestPath = strings.TrimSpace(mt.GuestPath)
			mt.Owner = strings.TrimSpace(mt.Owner)
		}
		if m.CreatedAt.IsZero() {
			m.CreatedAt = time.Now()
		}
	}
	normalizeAddressing(s)
	for i := range s.Artifacts {
		if s.Artifacts[i].ID == "" {
			s.Artifacts[i].ID = NewID("art")
		}
	}
	for i := range s.Activity {
		if s.Activity[i].ID == "" {
			s.Activity[i].ID = NewID("act")
		}
	}
	for i := range s.BuildRecipes {
		r := &s.BuildRecipes[i]
		if r.ID == "" {
			r.ID = NewID("build")
		}
		if r.MemoryMB <= 0 {
			r.MemoryMB = 512
		}
		if r.CreatedAt.IsZero() {
			r.CreatedAt = time.Now()
		}
		if r.UpdatedAt.IsZero() {
			r.UpdatedAt = r.CreatedAt
		}
	}
	for i := range s.BuildRecords {
		b := &s.BuildRecords[i]
		if b.ID == "" {
			b.ID = NewID("buildres")
		}
		if b.CreatedAt.IsZero() {
			b.CreatedAt = time.Now()
		}
		if b.FinishedAt.IsZero() {
			b.FinishedAt = b.CreatedAt
		}
	}
	if len(s.Activity) > 300 {
		s.Activity = s.Activity[:300]
	}
}

// Store persists a State as one atomically replaced JSON file.
type Store struct {
	Path string
}

func NewStore(path string) *Store { return &Store{Path: path} }

// Load reads the workspace. A missing file is a fresh workspace, not an
// error. A malformed file is copied aside before the error is returned so a
// later save cannot silently destroy the only copy.
func (s *Store) Load() (State, error) {
	raw, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		st := DefaultState()
		return st, nil
	}
	if err != nil {
		return DefaultState(), fmt.Errorf("读取工作区失败: %w", err)
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		backup := fmt.Sprintf("%s.corrupt-%d", s.Path, time.Now().Unix())
		_ = os.WriteFile(backup, raw, 0o600)
		return DefaultState(), fmt.Errorf("工作区文件损坏，已备份到 %s: %w", filepath.Base(backup), err)
	}
	NormalizeState(&st)
	return st, nil
}

// Save writes st to Path using a temporary file in the same directory.
func (s *Store) Save(st State) error {
	if s.Path == "" {
		return errors.New("store path is empty")
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建工作区目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("编码工作区失败: %w", err)
	}
	raw = append(raw, '\n')
	f, err := os.CreateTemp(dir, ".vessel-state-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时工作区文件失败: %w", err)
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return fmt.Errorf("写入工作区失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("关闭工作区文件失败: %w", err)
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		// Windows occasionally refuses replacing an existing file,
		// depending on AV/indexer handles. Fall back to remove+rename.
		if removeErr := os.Remove(s.Path); removeErr == nil {
			err = os.Rename(tmp, s.Path)
		}
		if err != nil {
			return fmt.Errorf("替换工作区文件失败: %w", err)
		}
	}
	cleanup = false
	return nil
}

// NewID returns a short opaque identifier such as m-3f9c1a0b2d.
func NewID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand is available on all supported systems; keep the
		// fallback deterministic enough to remain unique in one process.
		return fmt.Sprintf("%s-%x", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

// FindMachine returns the first spec with id.
func (s *State) FindMachine(id string) *MachineSpec {
	for i := range s.Machines {
		if s.Machines[i].ID == id {
			return &s.Machines[i]
		}
	}
	return nil
}

// FindNetwork returns the first network with id.
func (s *State) FindNetwork(id string) *NetworkSpec {
	for i := range s.Networks {
		if s.Networks[i].ID == id {
			return &s.Networks[i]
		}
	}
	return nil
}

// NetworkName returns the display name for an id, or "未接入网络".
func (s *State) NetworkName(id string) string {
	if id == "" {
		return "未接入网络"
	}
	if n := s.FindNetwork(id); n != nil {
		return n.Name
	}
	return id
}

// NetworkIDByName resolves a network name case-insensitively.
func (s *State) NetworkIDByName(name string) string {
	for i := range s.Networks {
		if strings.EqualFold(s.Networks[i].Name, strings.TrimSpace(name)) {
			return s.Networks[i].ID
		}
	}
	return ""
}

// MachineNameExists reports a case-insensitive duplicate, ignoring exceptID.
func (s *State) MachineNameExists(name, exceptID string) bool {
	for i := range s.Machines {
		if s.Machines[i].ID != exceptID && strings.EqualFold(s.Machines[i].Name, name) {
			return true
		}
	}
	return false
}

// NetworkNameExists reports a case-insensitive duplicate, ignoring exceptID.
func (s *State) NetworkNameExists(name, exceptID string) bool {
	for i := range s.Networks {
		if s.Networks[i].ID != exceptID && strings.EqualFold(s.Networks[i].Name, name) {
			return true
		}
	}
	return false
}
