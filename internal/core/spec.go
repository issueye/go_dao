package core

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Declarative workspace spec (vessel.yaml). Applying a spec upserts
// networks and instances by name: existing entries keep their ID (and
// instance IP), new ones are created. Nothing is deleted — removing a
// name from the file does not remove it from the workspace.

type Spec struct {
	Networks  []SpecNetwork  `yaml:"networks,omitempty"`
	Instances []SpecInstance `yaml:"instances,omitempty"`
}

type SpecNetwork struct {
	Name        string       `yaml:"name"`
	Description string       `yaml:"description,omitempty"`
	Egress      []SpecEgress `yaml:"egress,omitempty"`
}

type SpecEgress struct {
	Effect       string `yaml:"effect"`
	Host         string `yaml:"host"`
	Ports        []int  `yaml:"ports,omitempty"`
	AllowPrivate bool   `yaml:"allowPrivate,omitempty"`
}

type SpecInstance struct {
	Name     string `yaml:"name"`
	Image    string `yaml:"image,omitempty"`
	MemoryMB int    `yaml:"memoryMB,omitempty"`
	JIT      string `yaml:"jit,omitempty"`
	Network  string `yaml:"network,omitempty"`
	// Networks are additional networks beyond the primary Network.
	Networks  []string          `yaml:"networks,omitempty"`
	Aliases   []string          `yaml:"aliases,omitempty"`
	Env       map[string]string `yaml:"env,omitempty"`
	Egress    []SpecEgress      `yaml:"egress,omitempty"`
	Ports     []SpecPort        `yaml:"ports,omitempty"`
	Mounts    []SpecMount       `yaml:"mounts,omitempty"`
	Start     bool              `yaml:"start,omitempty"`
	Restart   string            `yaml:"restart,omitempty"`
	AutoStart bool              `yaml:"autoStart,omitempty"`
	Health    *SpecHealth       `yaml:"healthcheck,omitempty"`
	Display   *SpecDisplay      `yaml:"display,omitempty"`
}

type SpecHealth struct {
	Command     string `yaml:"command"`
	IntervalSec int    `yaml:"intervalSec,omitempty"`
	Retries     int    `yaml:"retries,omitempty"`
}

type SpecDisplay struct {
	Enabled bool `yaml:"enabled"`
	Width   int  `yaml:"width,omitempty"`
	Height  int  `yaml:"height,omitempty"`
}

func specDisplay(in *SpecDisplay) *DisplaySpec {
	if in == nil || !in.Enabled {
		return nil
	}
	return &DisplaySpec{Enabled: true, Width: in.Width, Height: in.Height}
}

type SpecPort struct {
	Proto     string `yaml:"proto,omitempty"`
	HostIP    string `yaml:"hostIP,omitempty"`
	HostPort  int    `yaml:"hostPort,omitempty"`
	GuestPort int    `yaml:"guestPort"`
}

type SpecMount struct {
	Host     string `yaml:"host"`
	Guest    string `yaml:"guest"`
	ReadOnly bool   `yaml:"readOnly,omitempty"`
	Owner    string `yaml:"owner,omitempty"`
}

// ParseSpec decodes vessel.yaml strictly: unknown fields are errors.
func ParseSpec(text string) (*Spec, error) {
	dec := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	dec.KnownFields(true)
	var spec Spec
	if err := dec.Decode(&spec); err != nil {
		return nil, fmt.Errorf("解析 vessel.yaml 失败: %w", err)
	}
	seen := map[string]bool{}
	for _, n := range spec.Networks {
		if strings.TrimSpace(n.Name) == "" {
			return nil, fmt.Errorf("网络缺少 name")
		}
		if seen["net:"+strings.ToLower(n.Name)] {
			return nil, fmt.Errorf("网络 %q 重复定义", n.Name)
		}
		seen["net:"+strings.ToLower(n.Name)] = true
	}
	for _, inst := range spec.Instances {
		if strings.TrimSpace(inst.Name) == "" {
			return nil, fmt.Errorf("实例缺少 name")
		}
		if seen["inst:"+strings.ToLower(inst.Name)] {
			return nil, fmt.Errorf("实例 %q 重复定义", inst.Name)
		}
		seen["inst:"+strings.ToLower(inst.Name)] = true
	}
	return &spec, nil
}

// SpecApplyResult reports what ApplySpec changed.
type SpecApplyResult struct {
	CreatedNetworks  []string
	UpdatedNetworks  []string
	CreatedInstances []string
	UpdatedInstances []string
	StartInstances   []string // instance IDs with start: true
}

func specHealth(in *SpecHealth) *HealthCheck {
	if in == nil || in.Command == "" {
		return nil
	}
	return &HealthCheck{Command: in.Command, IntervalSec: in.IntervalSec, Retries: in.Retries}
}

func specEgress(in []SpecEgress) []EgressRule {
	out := make([]EgressRule, len(in))
	for i, r := range in {
		out[i] = EgressRule{
			ID: NewID("egress"), Effect: r.Effect, Host: r.Host,
			Ports: append([]int(nil), r.Ports...), AllowPrivate: r.AllowPrivate,
		}
	}
	return out
}

// ApplySpec upserts the spec into state (mutating it) and normalizes.
func ApplySpec(state *State, spec *Spec) (SpecApplyResult, error) {
	var result SpecApplyResult
	now := time.Now()
	networkID := func(name string) (string, error) {
		for _, n := range state.Networks {
			if strings.EqualFold(n.Name, name) {
				return n.ID, nil
			}
		}
		return "", fmt.Errorf("实例引用的网络 %q 不存在（请先在 networks 中定义）", name)
	}
	for _, sn := range spec.Networks {
		found := -1
		for i := range state.Networks {
			if strings.EqualFold(state.Networks[i].Name, sn.Name) {
				found = i
				break
			}
		}
		if found < 0 {
			state.Networks = append(state.Networks, NetworkSpec{
				ID: NewID("net"), Name: sn.Name, Description: sn.Description,
				Egress: specEgress(sn.Egress), CreatedAt: now,
			})
			result.CreatedNetworks = append(result.CreatedNetworks, sn.Name)
		} else {
			state.Networks[found].Description = sn.Description
			state.Networks[found].Egress = specEgress(sn.Egress)
			result.UpdatedNetworks = append(result.UpdatedNetworks, sn.Name)
		}
	}
	for _, si := range spec.Instances {
		netID := ""
		if strings.TrimSpace(si.Network) != "" {
			id, err := networkID(si.Network)
			if err != nil {
				return result, err
			}
			netID = id
		}
		var extras []NetworkAttachment
		for _, name := range si.Networks {
			id, err := networkID(name)
			if err != nil {
				return result, err
			}
			if id == netID {
				return result, fmt.Errorf("实例 %q 重复加入网络 %q", si.Name, name)
			}
			extras = append(extras, NetworkAttachment{NetworkID: id})
		}
		env := make([]string, 0, len(si.Env))
		keys := make([]string, 0, len(si.Env))
		for k := range si.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			env = append(env, k+"="+si.Env[k])
		}
		ports := make([]PortSpec, len(si.Ports))
		for i, p := range si.Ports {
			proto := p.Proto
			if proto == "" {
				proto = "tcp"
			}
			hostIP := p.HostIP
			if hostIP == "" {
				hostIP = "127.0.0.1"
			}
			ports[i] = PortSpec{ID: NewID("port"), Proto: proto, HostIP: hostIP, HostPort: p.HostPort, GuestPort: p.GuestPort}
		}
		mounts := make([]MountSpec, len(si.Mounts))
		for i, mnt := range si.Mounts {
			mounts[i] = MountSpec{ID: NewID("mount"), HostPath: mnt.Host, GuestPath: mnt.Guest, ReadOnly: mnt.ReadOnly, Owner: mnt.Owner}
		}
		found := -1
		for i := range state.Machines {
			if strings.EqualFold(state.Machines[i].Name, si.Name) {
				found = i
				break
			}
		}
		memory := si.MemoryMB
		if memory <= 0 {
			memory = 512
		}
		if found < 0 {
			spec2 := MachineSpec{
				ID: NewID("machine"), Name: si.Name, ImageRef: si.Image,
				MemoryMB: memory, JIT: si.JIT, NetworkID: netID, ExtraNetworks: extras,
				Aliases: append([]string(nil), si.Aliases...), Env: env,
				Egress: specEgress(si.Egress), Ports: ports, Mounts: mounts,
				RestartPolicy: si.Restart, HealthCheck: specHealth(si.Health), AutoStart: si.AutoStart, Display: specDisplay(si.Display),
				CreatedAt: now,
			}
			state.Machines = append(state.Machines, spec2)
			result.CreatedInstances = append(result.CreatedInstances, si.Name)
			if si.Start {
				result.StartInstances = append(result.StartInstances, spec2.ID)
			}
		} else {
			m := &state.Machines[found]
			if si.Image != "" {
				m.ImageRef = si.Image
				m.ImageFile = ""
				m.ImageLabel = ""
			}
			m.MemoryMB = memory
			m.JIT = si.JIT
			m.NetworkID = netID
			// Preserve extra-network addresses across re-apply.
			for i := range extras {
				for _, old := range m.ExtraNetworks {
					if old.NetworkID == extras[i].NetworkID {
						extras[i].IPAddress = old.IPAddress
						extras[i].Aliases = old.Aliases
					}
				}
			}
			m.ExtraNetworks = extras
			m.Aliases = append([]string(nil), si.Aliases...)
			m.Env = env
			m.Egress = specEgress(si.Egress)
			m.Ports = ports
			m.Mounts = mounts
			m.RestartPolicy = si.Restart
			m.AutoStart = si.AutoStart
			m.HealthCheck = specHealth(si.Health)
			m.Display = specDisplay(si.Display)
			result.UpdatedInstances = append(result.UpdatedInstances, si.Name)
			if si.Start {
				result.StartInstances = append(result.StartInstances, m.ID)
			}
		}
	}
	NormalizeState(state)
	return result, nil
}

// ExportSpec renders the current workspace as vessel.yaml. Host mount
// paths are included as-is (they are local to this machine).
func ExportSpec(state *State) (string, error) {
	spec := Spec{}
	netName := map[string]string{}
	for _, n := range state.Networks {
		netName[n.ID] = n.Name
		sn := SpecNetwork{Name: n.Name, Description: n.Description}
		for _, r := range n.Egress {
			sn.Egress = append(sn.Egress, SpecEgress{Effect: r.Effect, Host: r.Host, Ports: r.Ports, AllowPrivate: r.AllowPrivate})
		}
		spec.Networks = append(spec.Networks, sn)
	}
	for _, m := range state.Machines {
		si := SpecInstance{
			Name: m.Name, Image: m.ImageRef, MemoryMB: m.MemoryMB, JIT: m.JIT,
			Network: netName[m.NetworkID], Aliases: m.Aliases, Restart: m.RestartPolicy, AutoStart: m.AutoStart,
		}
		for _, extra := range m.ExtraNetworks {
			si.Networks = append(si.Networks, netName[extra.NetworkID])
		}
		if m.HealthCheck != nil {
			si.Health = &SpecHealth{Command: m.HealthCheck.Command, IntervalSec: m.HealthCheck.IntervalSec, Retries: m.HealthCheck.Retries}
		}
		if m.DisplayEnabled() {
			w, h := m.DisplaySize()
			si.Display = &SpecDisplay{Enabled: true, Width: w, Height: h}
		}
		if len(m.Env) > 0 {
			si.Env = map[string]string{}
			for _, e := range m.Env {
				k, v, _ := strings.Cut(e, "=")
				si.Env[k] = v
			}
		}
		for _, r := range m.Egress {
			si.Egress = append(si.Egress, SpecEgress{Effect: r.Effect, Host: r.Host, Ports: r.Ports, AllowPrivate: r.AllowPrivate})
		}
		for _, p := range m.Ports {
			si.Ports = append(si.Ports, SpecPort{Proto: p.Proto, HostIP: p.HostIP, HostPort: p.HostPort, GuestPort: p.GuestPort})
		}
		for _, mnt := range m.Mounts {
			si.Mounts = append(si.Mounts, SpecMount{Host: mnt.HostPath, Guest: mnt.GuestPath, ReadOnly: mnt.ReadOnly, Owner: mnt.Owner})
		}
		spec.Instances = append(spec.Instances, si)
	}
	var buf bytes.Buffer
	buf.WriteString("# vessel.yaml — Vessel 工作区声明式规格\n# 应用方式：打包页「声明式规格」或 MCP vessel_apply_spec\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(spec); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}
