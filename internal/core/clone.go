package core

import (
	"fmt"
	"strings"
	"time"
)

// CloneMachineSpec derives a new machine spec from src for the same
// workspace state: a fresh ID and name, a newly assigned network
// address, no aliases (they would collide with the source), and port
// mappings reset to auto-assigned host ports. Image, memory, JIT,
// environment, egress rules and folder mounts are copied; mounts point
// at the same host folders as the source. The clone is not added to
// the state; the caller appends it.
func CloneMachineSpec(state *State, src MachineSpec, name string) (MachineSpec, error) {
	name = strings.TrimSpace(name)
	if err := ValidateMachineName(name, state, ""); err != nil {
		return MachineSpec{}, err
	}
	clone := src
	clone.ID = NewID("m")
	clone.Name = name
	clone.IPAddress = ""
	clone.Aliases = nil
	clone.CreatedAt = time.Now()
	clone.Env = append([]string(nil), src.Env...)
	clone.Egress = cloneEgressRules(src.Egress)
	clone.Ports = append([]PortSpec(nil), src.Ports...)
	for i := range clone.Ports {
		clone.Ports[i].ID = NewID("p")
		clone.Ports[i].HostPort = 0
	}
	clone.ExtraNetworks = append([]NetworkAttachment(nil), src.ExtraNetworks...)
	for i := range clone.ExtraNetworks {
		clone.ExtraNetworks[i].IPAddress = ""
		clone.ExtraNetworks[i].Aliases = nil
	}
	clone.Mounts = append([]MountSpec(nil), src.Mounts...)
	for i := range clone.Mounts {
		clone.Mounts[i].ID = NewID("mnt")
	}
	if err := AssignMachineAddress(state, &clone); err != nil {
		return MachineSpec{}, fmt.Errorf("为克隆实例分配地址失败: %w", err)
	}
	return clone, nil
}
