package core

import (
	"errors"
	"strings"
)

// ResolveMachine finds an instance by ID or case-insensitive name.
func ResolveMachine(st *State, identifier string) (*MachineSpec, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, errors.New("请提供实例名称或 ID（instance）")
	}
	if m := st.FindMachine(identifier); m != nil {
		return m, nil
	}
	for i := range st.Machines {
		if strings.EqualFold(st.Machines[i].Name, identifier) {
			return &st.Machines[i], nil
		}
	}
	return nil, errors.New("找不到实例：" + identifier + "（请使用实例名称或 ID）")
}

// ResolveNetwork finds a network by ID or case-insensitive name.
func ResolveNetwork(st *State, identifier string) (*NetworkSpec, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, errors.New("请提供网络名称或 ID（network）")
	}
	if n := st.FindNetwork(identifier); n != nil {
		return n, nil
	}
	for i := range st.Networks {
		if strings.EqualFold(st.Networks[i].Name, identifier) {
			return &st.Networks[i], nil
		}
	}
	return nil, errors.New("找不到内部网络：" + identifier + "（请使用网络名称或 ID）")
}
