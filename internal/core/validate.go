package core

import (
	"fmt"
	"net"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	machineNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	networkNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	aliasRE       = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// ValidateMachineName checks the name that is also the hostname on a
// go-linux network.
func ValidateMachineName(name string, st *State, exceptID string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("请填写实例名称")
	}
	if !machineNameRE.MatchString(name) {
		return fmt.Errorf("实例名称需以字母或数字开头，只能包含字母、数字、点、下划线和连字符，最长 63 个字符")
	}
	if st != nil && st.MachineNameExists(name, exceptID) {
		return fmt.Errorf("已有名为 %s 的实例", name)
	}
	return nil
}

// ValidateNetworkName checks a new network's short slug.
func ValidateNetworkName(name string, st *State, exceptID string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("请填写网络名称")
	}
	if !networkNameRE.MatchString(name) {
		return fmt.Errorf("网络名称只能使用小写字母、数字和连字符，以字母或数字开头，最长 32 个字符")
	}
	if st != nil && st.NetworkNameExists(name, exceptID) {
		return fmt.Errorf("已有名为 %s 的网络", name)
	}
	return nil
}

// ParseAliases turns a comma or whitespace separated list into network aliases.
func ParseAliases(raw string) ([]string, error) {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	var out []string
	seen := map[string]bool{}
	for _, a := range fields {
		if len(a) > 253 || strings.HasPrefix(a, ".") || strings.HasSuffix(a, ".") || !aliasRE.MatchString(a) {
			return nil, fmt.Errorf("别名 %q 无效：只能使用字母、数字、点、下划线和连字符，且不能以点开头或结尾", a)
		}
		key := strings.ToLower(a)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, a)
	}
	return out, nil
}

// ValidateMCPPort checks the loopback TCP port the built-in MCP service binds.
func ValidateMCPPort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("MCP 服务端口必须在 1–65535 之间")
	}
	return nil
}

// ValidateEgressRule validates one allow or deny rule before it is saved.
func ValidateEgressRule(r EgressRule) error {
	if r.Effect != "allow" && r.Effect != "deny" {
		return fmt.Errorf("规则行为必须是允许或拒绝")
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		return fmt.Errorf("请填写主机名、IP 地址或网段")
	}
	if len(host) > 253 || strings.ContainsAny(host, " \t\r\n") {
		return fmt.Errorf("主机规则不能为空、不能包含空白，且最长 253 个字符")
	}
	for _, p := range r.Ports {
		if p < 1 || p > 65535 {
			return fmt.Errorf("端口必须在 1–65535 之间")
		}
	}
	return nil
}

// ParseEgressPorts parses "80,443" into ports. Empty means all ports.
func ParseEgressPorts(raw string) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == '\t' })
	out := make([]int, 0, len(fields))
	seen := map[int]bool{}
	for _, f := range fields {
		p, err := strconv.Atoi(f)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("端口 %q 无效：请输入 1–65535 之间的数字，用逗号分隔", f)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}

// FormatPorts returns a friendly comma separated port list.
func FormatPorts(ports []int) string {
	if len(ports) == 0 {
		return "全部端口"
	}
	parts := make([]string, len(ports))
	for i, p := range ports {
		parts[i] = strconv.Itoa(p)
	}
	return strings.Join(parts, ", ")
}

// ValidatePortSpec validates a host-to-guest port mapping.
func ValidatePortSpec(p PortSpec) error {
	if p.Proto != "tcp" && p.Proto != "udp" {
		return fmt.Errorf("协议必须是 tcp 或 udp")
	}
	hostIP := strings.TrimSpace(p.HostIP)
	if hostIP == "" {
		hostIP = "127.0.0.1"
	}
	if ip := net.ParseIP(hostIP); ip == nil {
		return fmt.Errorf("宿主监听地址 %q 不是有效的 IP 地址", p.HostIP)
	}
	if p.HostPort < 0 || p.HostPort > 65535 {
		return fmt.Errorf("宿主机端口需在 0–65535 之间（0 表示自动选择）")
	}
	if p.GuestPort < 1 || p.GuestPort > 65535 {
		return fmt.Errorf("实例端口需在 1–65535 之间")
	}
	return nil
}

// ValidateMountSpec checks a host-folder mapping before the Manager opens
// the host directory or passes it to go-linux.
func ValidateMountSpec(m MountSpec) error {
	host := strings.Trim(strings.TrimSpace(m.HostPath), `"`)
	if host == "" {
		return fmt.Errorf("请填写宿主机文件夹路径")
	}
	if !filepath.IsAbs(host) {
		return fmt.Errorf("宿主机文件夹路径必须是绝对路径")
	}
	if strings.ContainsRune(host, '\x00') {
		return fmt.Errorf("宿主机文件夹路径包含无效字符")
	}
	guest := strings.TrimSpace(m.GuestPath)
	if guest == "" || !strings.HasPrefix(guest, "/") || strings.ContainsAny(guest, ",\x00") {
		return fmt.Errorf("Linux 内路径必须是以 / 开头的绝对路径，且不能包含逗号")
	}
	if path.Clean(guest) == "/" {
		return fmt.Errorf("不能把文件夹映射到 Linux 根目录 /")
	}
	if _, _, _, err := ParseMountOwner(m.Owner); err != nil {
		return fmt.Errorf("%w；留空使用默认 1000:1000，也可填写 999:999 这样的 UID:GID", err)
	}
	return nil
}

// SuggestedMachineName returns the smallest unused linux-NN name.
func SuggestedMachineName(st *State) string {
	for n := 1; n < 1000; n++ {
		name := fmt.Sprintf("linux-%02d", n)
		if !st.MachineNameExists(name, "") {
			return name
		}
	}
	return "linux-" + strconv.Itoa(len(st.Machines)+1)
}

// SuggestedCloneName picks a unique name based on base.
func SuggestedCloneName(st *State, base string) string {
	if !st.MachineNameExists(base, "") {
		return base
	}
	for n := 2; n < 1000; n++ {
		name := fmt.Sprintf("%s-%d", base, n)
		if !st.MachineNameExists(name, "") {
			return name
		}
	}
	return base + "-copy"
}
