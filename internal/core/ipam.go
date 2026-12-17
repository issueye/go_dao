package core

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"strings"
)

// Internal networks are virtual and never exposed on a host interface.
// Vessel gives each one a /24 from this private pool. It deliberately does
// not reuse go-linux's upstream 198.18.0.0/15 default range, which common
// fake-IP proxies also hand out for public names.
const (
	networkSubnetBits = 24
	networkPoolStart  = uint32(0xac1e0000) // 172.30.0.0
)

var internalNetworkPool = netip.MustParsePrefix("172.30.0.0/16")

func parseInternalSubnet(raw string) (netip.Prefix, bool) {
	p, err := netip.ParsePrefix(strings.TrimSpace(raw))
	if err != nil || !p.Addr().Is4() || p.Bits() != networkSubnetBits {
		return netip.Prefix{}, false
	}
	p = p.Masked()
	if !internalNetworkPool.Contains(p.Addr()) {
		return netip.Prefix{}, false
	}
	return p, true
}

func subnetPrefix(n *NetworkSpec) (netip.Prefix, bool) {
	if n == nil {
		return netip.Prefix{}, false
	}
	return parseInternalSubnet(n.Subnet)
}

func hostRange(p netip.Prefix) (first uint32, hosts uint32) {
	first = binary.BigEndian.Uint32(p.Masked().Addr().AsSlice())
	return first, uint32(1) << (32 - p.Bits())
}

// usableHost reports whether addr is a host address of p, not its network
// or broadcast address.
func usableHost(p netip.Prefix, addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.Is4() || !p.Contains(addr) {
		return false
	}
	first, hosts := hostRange(p)
	offset := binary.BigEndian.Uint32(addr.AsSlice()) - first
	return offset > 0 && offset < hosts-1
}

func hostAt(p netip.Prefix, offset uint32) netip.Addr {
	first, _ := hostRange(p)
	n := first + offset
	return netip.AddrFrom4([4]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)})
}

// AssignNetworkSubnet gives n a free /24 from Vessel's private pool. An
// already valid, unused subnet is kept, so calling it repeatedly is safe.
func AssignNetworkSubnet(s *State, n *NetworkSpec) error {
	if s == nil || n == nil {
		return fmt.Errorf("分配网络子网失败：缺少网络")
	}
	used := make(map[string]bool)
	for i := range s.Networks {
		other := &s.Networks[i]
		if other.ID == n.ID {
			continue
		}
		if p, ok := parseInternalSubnet(other.Subnet); ok {
			used[p.String()] = true
		}
	}
	if p, ok := parseInternalSubnet(n.Subnet); ok && !used[p.String()] {
		n.Subnet = p.String()
		return nil
	}
	for i := uint32(0); i < 256; i++ {
		p := netip.PrefixFrom(hostAt(internalNetworkPool, i<<(32-networkSubnetBits)), networkSubnetBits)
		if p.Addr().Is4() && internalNetworkPool.Contains(p.Addr()) && !used[p.String()] {
			n.Subnet = p.String()
			return nil
		}
	}
	return fmt.Errorf("内部网络地址池 %s 已用尽（最多 256 个网络）", internalNetworkPool)
}

// AssignMachineAddress gives m a stable host address in its network. A
// valid address that is still free is kept; a new member gets the lowest
// free address. A machine outside any internal network has no address.
func AssignMachineAddress(s *State, m *MachineSpec) error {
	if s == nil || m == nil {
		return fmt.Errorf("分配实例 IP 失败：缺少实例")
	}
	if m.NetworkID == "" {
		m.IPAddress = ""
		return nil
	}
	var network *NetworkSpec
	for i := range s.Networks {
		if s.Networks[i].ID == m.NetworkID {
			network = &s.Networks[i]
			break
		}
	}
	p, ok := subnetPrefix(network)
	if !ok {
		return fmt.Errorf("内部网络 %s 不存在或没有可用子网", m.NetworkID)
	}
	used := make(map[netip.Addr]bool)
	for i := range s.Machines {
		other := &s.Machines[i]
		if other.ID == m.ID || other.NetworkID != m.NetworkID {
			continue
		}
		if addr, err := netip.ParseAddr(strings.TrimSpace(other.IPAddress)); err == nil {
			used[addr.Unmap()] = true
		}
	}
	if addr, err := netip.ParseAddr(strings.TrimSpace(m.IPAddress)); err == nil {
		addr = addr.Unmap()
		if usableHost(p, addr) && !used[addr] {
			m.IPAddress = addr.String()
			return nil
		}
	}
	_, hosts := hostRange(p)
	for offset := uint32(1); offset < hosts-1; offset++ {
		candidate := hostAt(p, offset)
		if !used[candidate] {
			m.IPAddress = candidate.String()
			return nil
		}
	}
	return fmt.Errorf("网络 %s 的地址 %s 已全部分配", network.Name, p)
}

// normalizeAddressing repairs or migrates persisted networks and machines
// that predate Vessel's own IPAM. It is deterministic: networks keep valid
// subnets, and existing machines keep valid addresses; missing or invalid
// ones get the lowest free value.
func normalizeAddressing(s *State) {
	usedSubnets := make(map[string]bool)
	for i := range s.Networks {
		n := &s.Networks[i]
		p, ok := parseInternalSubnet(n.Subnet)
		if ok && !usedSubnets[p.String()] {
			n.Subnet = p.String()
			usedSubnets[n.Subnet] = true
			continue
		}
		n.Subnet = ""
		for slot := uint32(0); slot < 256; slot++ {
			candidate := hostAt(internalNetworkPool, slot<<(32-networkSubnetBits))
			prefix := netip.PrefixFrom(candidate, networkSubnetBits)
			if internalNetworkPool.Contains(candidate) && !usedSubnets[prefix.String()] {
				n.Subnet = prefix.String()
				usedSubnets[n.Subnet] = true
				break
			}
		}
	}

	type leaseKey struct {
		network string
		address netip.Addr
	}
	networks := make(map[string]*NetworkSpec, len(s.Networks))
	for i := range s.Networks {
		networks[s.Networks[i].ID] = &s.Networks[i]
	}
	used := make(map[leaseKey]bool)
	for i := range s.Machines {
		m := &s.Machines[i]
		p, ok := subnetPrefix(networks[m.NetworkID])
		if !ok {
			m.IPAddress = ""
			continue
		}
		if addr, err := netip.ParseAddr(strings.TrimSpace(m.IPAddress)); err == nil {
			addr = addr.Unmap()
			key := leaseKey{m.NetworkID, addr}
			if usableHost(p, addr) && !used[key] {
				m.IPAddress = addr.String()
				used[key] = true
				continue
			}
		}
		m.IPAddress = ""
		_, hosts := hostRange(p)
		for offset := uint32(1); offset < hosts-1; offset++ {
			candidate := hostAt(p, offset)
			if !used[leaseKey{m.NetworkID, candidate}] {
				m.IPAddress = candidate.String()
				used[leaseKey{m.NetworkID, candidate}] = true
				break
			}
		}
	}
}
