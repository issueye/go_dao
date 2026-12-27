package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"
	"vessel/internal/mcp"
)

func (b *mcpBackend) registerConfigTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_create_network", Title: "创建内部网络",
		Description: "创建一个内部网络，由 Vessel 自动从 172.30.0.0/16 分配独立 /24 子网。网络内实例可按名称/别名互访；同一实例同一时间只加入一个内部网络。",
		InputSchema: mcp.SchemaObject([]string{"name"}, map[string]any{
			"name":        mcp.PropString("网络名称：小写字母、数字和连字符，以字母或数字开头，最长 32 字符，唯一"),
			"description": mcp.PropString("可选说明文字"),
		}),
		Handler: toolHandler(func(_ context.Context, args *createNetworkArgs) (any, error) {
			return b.createNetwork(args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_delete_network", Title: "删除内部网络", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "删除一个空的非默认内部网络。仍有实例成员（无论运行还是停止）或目标是内置 default 网络时拒绝删除。",
		InputSchema: mcp.SchemaObject([]string{"network"}, map[string]any{
			"network": mcp.PropString("网络名称或 ID，例如 lab-net"),
		}),
		Handler: toolHandler(func(_ context.Context, args *deleteNetworkArgs) (any, error) {
			return b.deleteNetwork(args.Network)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_add_egress_rule", Title: "添加出站防火墙规则",
		Description: "为实例（instance）或整个内部网络（network）添加一条出站 allow/deny 规则，二者必须且只能指定一个。生效策略为：任一 deny 优先，否则任一 allow 放行；未命中则默认拒绝。不会自动重启运行中的实例；对运行中实例或含运行成员的网络，改动的 restart_required 为 true，需要 vessel_restart_instance 后生效。",
		InputSchema: mcp.SchemaObject([]string{"effect", "host"}, map[string]any{
			"instance":      mcp.PropString("实例名称或 ID；与 network 互斥"),
			"network":       mcp.PropString("网络名称或 ID；与 instance 互斥"),
			"effect":        mcp.PropStringEnum("allow 允许或 deny 拒绝；deny 始终优先", "allow", "deny"),
			"host":          mcp.PropString("主机名、通配符/域名、IP 或 CIDR；* 匹配所有主机，例如 example.com、*.example.com、1.1.1.1、10.0.0.0/8"),
			"ports":         mcp.PropIntArray("可选端口列表（1–65535）；省略或空数组表示所有端口"),
			"allow_private": mcp.PropBool("仅 allow 有效：是否允许访问私网/loopback 地址；默认 false"),
		}),
		Handler: toolHandler(func(_ context.Context, args *addEgressRuleArgs) (any, error) {
			return b.addEgressRule(args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_remove_egress_rule", Title: "移除出站防火墙规则", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "按 rule_id 从实例或内部网络移除一条出站规则，二者必须且只能指定一个。规则 ID 来自 vessel_get_instance 的 egress 或 vessel_list_networks 的 egress。运行中的实例需重启才能应用移除后的策略。",
		InputSchema: mcp.SchemaObject([]string{"rule_id"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID；与 network 互斥"),
			"network":  mcp.PropString("网络名称或 ID；与 instance 互斥"),
			"rule_id":  mcp.PropString("要移除的规则 ID，例如 rule-xxxx"),
		}),
		Handler: toolHandler(func(_ context.Context, args *removeEgressRuleArgs) (any, error) {
			return b.removeEgressRule(args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_add_port_mapping", Title: "发布实例端口到宿主机",
		Description: "把一个 TCP 或 UDP 实例端口映射到宿主机监听端口。实例运行时立即发布并返回 live_endpoint（实际监听地址）；已停止时仅保存配置，下次启动生效。host_port 为 0 时由宿主自动选择可用端口，该实际端口只保证在本次运行期间有效。默认只监听 127.0.0.1。",
		InputSchema: mcp.SchemaObject([]string{"instance", "guest_port"}, map[string]any{
			"instance":   mcp.PropString("实例名称或 ID"),
			"guest_port": mcp.PropInt("实例内监听端口，1–65535，例如 8080", 1, 65535),
			"proto":      mcp.PropStringEnum("协议，默认 tcp", "tcp", "udp"),
			"host_ip":    mcp.PropString("宿主机监听 IP，默认 127.0.0.1；0.0.0.0 会暴露到局域网，请谨慎"),
			"host_port":  mcp.PropInt("宿主机监听端口，0–65535；省略或 0 表示自动选择", 0, 65535),
		}),
		Handler: toolHandler(func(_ context.Context, args *addPortMappingArgs) (any, error) {
			return b.addPortMapping(args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_remove_port_mapping", Title: "移除端口映射", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "按 port_id 移除实例的端口映射。实例运行时会立即关闭对应的宿主监听套接字，并同步更新配置。port_id 来自 vessel_get_instance 的 ports。",
		InputSchema: mcp.SchemaObject([]string{"instance", "port_id"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID"),
			"port_id":  mcp.PropString("要移除的端口映射 ID，例如 port-xxxx"),
		}),
		Handler: toolHandler(func(_ context.Context, args *removePortMappingArgs) (any, error) {
			return b.removePortMapping(args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_add_mount", Title: "映射宿主机文件夹",
		Description: "把一个已存在的宿主机绝对路径文件夹映射到 Linux 实例内的绝对路径。默认只读；设 read_only:false 允许客户机修改/删除该目录内文件，请仅在信任客户机代码时使用。不自动重启，运行中的实例需重启生效。不能映射到根目录 /，同一 guest_path 不可重复。",
		InputSchema: mcp.SchemaObject([]string{"instance", "host_path", "guest_path"}, map[string]any{
			"instance":   mcp.PropString("实例名称或 ID"),
			"host_path":  mcp.PropString("宿主机上已存在的文件夹绝对路径，例如 E:\\projects\\app 或 /home/me/app"),
			"guest_path": mcp.PropString("Linux 实例内的绝对路径，例如 /work；不能是 /"),
			"read_only":  mcp.PropBool("是否只读挂载，默认 true；显式传 false 才允许写入"),
			"owner":      mcp.PropString("可选 guest 文件属主 UID:GID，例如 MySQL 的 mysql 用户常为 999:999；留空使用默认 1000:1000"),
		}),
		Handler: toolHandler(func(_ context.Context, args *addMountArgs) (any, error) {
			return b.addMount(args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_remove_mount", Title: "移除文件夹映射", Annotations: &mcp.ToolAnnotations{DestructiveHint: true},
		Description: "按 mount_id 移除实例的宿主机文件夹映射；不会删除宿主或客户机里的文件。运行中的实例需重启后生效。mount_id 来自 vessel_get_instance 的 mounts。",
		InputSchema: mcp.SchemaObject([]string{"instance", "mount_id"}, map[string]any{
			"instance": mcp.PropString("实例名称或 ID"),
			"mount_id": mcp.PropString("要移除的文件夹映射 ID，例如 mount-xxxx"),
		}),
		Handler: toolHandler(func(_ context.Context, args *removeMountArgs) (any, error) {
			return b.removeMount(args)
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_set_registry", Title: "设置 OCI 拉取地址",
		Description: "设置或清除 Docker Hub 的 OCI 镜像拉取/加速地址并立即应用、持久化。address 为空字符串恢复官方 registry-1.docker.io；其他注册表的显式引用（如 ghcr.io/...）不受影响。",
		InputSchema: mcp.SchemaObject([]string{"address"}, map[string]any{
			"address": mcp.PropString("拉取地址，如 https://mirror.example.com/hub 或 http://127.0.0.1:5000；空字符串恢复官方地址"),
		}),
		Handler: toolHandler(func(_ context.Context, args *setRegistryArgs) (any, error) {
			return b.setRegistry(args.Address)
		}),
	})
}

type createNetworkArgs struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type deleteNetworkArgs struct {
	Network string `json:"network"`
}

type addEgressRuleArgs struct {
	Instance     string `json:"instance,omitempty"`
	Network      string `json:"network,omitempty"`
	Effect       string `json:"effect"`
	Host         string `json:"host"`
	Ports        []int  `json:"ports,omitempty"`
	AllowPrivate bool   `json:"allow_private,omitempty"`
}

type removeEgressRuleArgs struct {
	Instance string `json:"instance,omitempty"`
	Network  string `json:"network,omitempty"`
	RuleID   string `json:"rule_id"`
}

type addPortMappingArgs struct {
	Instance  string `json:"instance"`
	GuestPort int    `json:"guest_port"`
	Proto     string `json:"proto,omitempty"`
	HostIP    string `json:"host_ip,omitempty"`
	HostPort  int    `json:"host_port,omitempty"`
}

type removePortMappingArgs struct {
	Instance string `json:"instance"`
	PortID   string `json:"port_id"`
}

type addMountArgs struct {
	Instance  string `json:"instance"`
	HostPath  string `json:"host_path"`
	GuestPath string `json:"guest_path"`
	ReadOnly  *bool  `json:"read_only,omitempty"`
	Owner     string `json:"owner,omitempty"`
}

type removeMountArgs struct {
	Instance string `json:"instance"`
	MountID  string `json:"mount_id"`
}

type setRegistryArgs struct {
	Address string `json:"address"`
}

func (b *mcpBackend) createNetwork(args *createNetworkArgs) (any, error) {
	a := b.app
	name := strings.TrimSpace(args.Name)
	var view mcpNetworkView
	var err error
	if uiErr := b.onUI(func() {
		if e := core.ValidateNetworkName(name, &a.state, ""); e != nil {
			err = e
			return
		}
		n := core.NetworkSpec{
			ID: core.NewID("net"), Name: name, Description: strings.TrimSpace(args.Description), CreatedAt: time.Now(),
		}
		if e := core.AssignNetworkSubnet(&a.state, &n); e != nil {
			err = e
			return
		}
		a.state.Networks = append(a.state.Networks, n)
		a.networkID = n.ID
		a.record("network", "success", "已创建网络 "+name, n.Description)
		a.toast(components.ToastSuccess, "网络已创建", "可以在实例的「网络」页将其加入这个网络，或通过 MCP 创建时指定。")
		view = a.networkViewOnUI(&a.state.Networks[len(a.state.Networks)-1])
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"network": view}, nil
}

func (b *mcpBackend) deleteNetwork(identifier string) (any, error) {
	a := b.app
	var id, name string
	var err error
	if uiErr := b.onUI(func() {
		n, resolveErr := core.ResolveNetwork(&a.state, identifier)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		id, name = n.ID, n.Name
		if id == core.DefaultNetworkID {
			err = errors.New("不能删除内置的 default 网络")
			return
		}
		members := 0
		for i := range a.state.Machines {
			if a.state.Machines[i].NetworkID == id {
				members++
			}
		}
		if members > 0 {
			err = fmt.Errorf("无法删除仍有 %d 个成员实例的网络 %s；请先删除这些实例或改用其他网络", members, name)
			return
		}
		filtered := a.state.Networks[:0]
		for _, net := range a.state.Networks {
			if net.ID != id {
				filtered = append(filtered, net)
			}
		}
		a.state.Networks = filtered
		if a.networkID == id {
			a.networkID = core.DefaultNetworkID
		}
		_ = a.engine.ConfigureNetworkEgress(id, nil)
		a.record("network", "info", "已删除网络 "+name, "")
		a.toast(components.ToastSuccess, "网络已删除", name)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"deleted": true, "id": id, "name": name}, nil
}

func mcpEgressRule(effect, host string, ports []int, allowPrivate bool) (core.EgressRule, error) {
	rule := core.EgressRule{
		ID: core.NewID("rule"), Effect: strings.TrimSpace(effect), Host: strings.TrimSpace(host),
		AllowPrivate: allowPrivate && strings.TrimSpace(effect) == "allow",
	}
	seen := map[int]bool{}
	for _, p := range ports {
		if !seen[p] {
			seen[p] = true
			rule.Ports = append(rule.Ports, p)
		}
	}
	if err := core.ValidateEgressRule(rule); err != nil {
		return core.EgressRule{}, err
	}
	return rule, nil
}

func (b *mcpBackend) addEgressRule(args *addEgressRuleArgs) (any, error) {
	instance := strings.TrimSpace(args.Instance)
	network := strings.TrimSpace(args.Network)
	if (instance == "") == (network == "") {
		return nil, errors.New("instance 与 network 必须且只能指定一个")
	}
	rule, err := mcpEgressRule(args.Effect, args.Host, args.Ports, args.AllowPrivate)
	if err != nil {
		return nil, err
	}
	a := b.app
	effectLabel := "允许"
	if rule.Effect == "deny" {
		effectLabel = "拒绝"
	}
	if instance != "" {
		var view mcpInstanceView
		if uiErr := b.onUI(func() {
			m, resolveErr := core.ResolveMachine(&a.state, instance)
			if resolveErr != nil {
				err = resolveErr
				return
			}
			m.Egress = append(m.Egress, rule)
			running := a.engine.Running(m.ID)
			if running {
				a.dirty[m.ID] = true
			}
			a.record("network", "info", "为 "+m.Name+" 添加出站规则",
				effectLabel+" "+rule.Host+" · "+core.FormatPorts(rule.Ports))
			if running {
				a.toast(components.ToastInfo, "出站规则已添加", "重启实例后生效。")
			} else {
				a.toast(components.ToastSuccess, "出站规则已添加", "将在实例下次启动时生效。")
			}
			view = a.instanceViewOnUI(m)
			a.refresh()
		}); uiErr != nil {
			return nil, uiErr
		}
		if err != nil {
			return nil, err
		}
		ruleIndex := len(view.Egress) - 1
		return map[string]any{
			"instance": view, "rule": view.Egress[ruleIndex], "restart_required": view.RestartRequired,
		}, nil
	}

	var view mcpNetworkView
	affected := 0
	if uiErr := b.onUI(func() {
		n, resolveErr := core.ResolveNetwork(&a.state, network)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		n.Egress = append(n.Egress, rule)
		if e := a.engine.ConfigureNetworkEgress(n.ID, n.Egress); e != nil {
			n.Egress = n.Egress[:len(n.Egress)-1]
			err = e
			return
		}
		affected = a.markNetworkEgressDirty(n.ID)
		a.record("network", "info", "为内部网络 "+n.Name+" 添加总出站规则",
			effectLabel+" "+rule.Host+" · "+core.FormatPorts(rule.Ports))
		if affected > 0 {
			a.toast(components.ToastInfo, "网络总规则已添加", "请重启网络内运行的实例以应用新规则。")
		} else {
			a.toast(components.ToastSuccess, "网络总规则已添加", "将对该网络内的实例生效。")
		}
		view = a.networkViewOnUI(n)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	ruleIndex := len(view.Egress) - 1
	return map[string]any{
		"network": view, "rule": view.Egress[ruleIndex], "restart_required": affected > 0,
		"affected_running_instances": affected,
	}, nil
}

func (b *mcpBackend) removeEgressRule(args *removeEgressRuleArgs) (any, error) {
	instance := strings.TrimSpace(args.Instance)
	network := strings.TrimSpace(args.Network)
	ruleID := strings.TrimSpace(args.RuleID)
	if (instance == "") == (network == "") {
		return nil, errors.New("instance 与 network 必须且只能指定一个")
	}
	if ruleID == "" {
		return nil, errors.New("请提供要移除的规则 ID（rule_id）")
	}
	a := b.app
	var err error
	if instance != "" {
		var view mcpInstanceView
		if uiErr := b.onUI(func() {
			m, resolveErr := core.ResolveMachine(&a.state, instance)
			if resolveErr != nil {
				err = resolveErr
				return
			}
			idx := -1
			for i := range m.Egress {
				if m.Egress[i].ID == ruleID {
					idx = i
					break
				}
			}
			if idx < 0 {
				err = fmt.Errorf("实例 %s 中找不到出站规则 %s", m.Name, ruleID)
				return
			}
			m.Egress = append(m.Egress[:idx], m.Egress[idx+1:]...)
			running := a.engine.Running(m.ID)
			if running {
				a.dirty[m.ID] = true
			}
			a.record("network", "info", "从 "+m.Name+" 移除一条出站规则", ruleID)
			if running {
				a.toast(components.ToastInfo, "规则已移除", "重启实例后生效。")
			} else {
				a.toast(components.ToastSuccess, "规则已移除", "")
			}
			view = a.instanceViewOnUI(m)
			a.refresh()
		}); uiErr != nil {
			return nil, uiErr
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"instance": view, "removed_rule_id": ruleID, "restart_required": view.RestartRequired}, nil
	}

	var view mcpNetworkView
	affected := 0
	if uiErr := b.onUI(func() {
		n, resolveErr := core.ResolveNetwork(&a.state, network)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		idx := -1
		for i := range n.Egress {
			if n.Egress[i].ID == ruleID {
				idx = i
				break
			}
		}
		if idx < 0 {
			err = fmt.Errorf("内部网络 %s 中找不到总出站规则 %s", n.Name, ruleID)
			return
		}
		old := append([]core.EgressRule(nil), n.Egress...)
		n.Egress = append(n.Egress[:idx], n.Egress[idx+1:]...)
		if e := a.engine.ConfigureNetworkEgress(n.ID, n.Egress); e != nil {
			n.Egress = old
			err = e
			return
		}
		affected = a.markNetworkEgressDirty(n.ID)
		a.record("network", "info", "从内部网络 "+n.Name+" 移除一条总出站规则", ruleID)
		if affected > 0 {
			a.toast(components.ToastInfo, "网络总规则已移除", "请重启网络内运行的实例以应用新规则。")
		} else {
			a.toast(components.ToastSuccess, "网络总规则已移除", "")
		}
		view = a.networkViewOnUI(n)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"network": view, "removed_rule_id": ruleID, "restart_required": affected > 0,
		"affected_running_instances": affected,
	}, nil
}

func (b *mcpBackend) addPortMapping(args *addPortMappingArgs) (any, error) {
	proto := strings.ToLower(strings.TrimSpace(args.Proto))
	if proto == "" {
		proto = "tcp"
	}
	hostIP := strings.TrimSpace(args.HostIP)
	if hostIP == "" {
		hostIP = "127.0.0.1"
	}
	ps := core.PortSpec{
		ID: core.NewID("port"), Proto: proto, HostIP: hostIP,
		HostPort: args.HostPort, GuestPort: args.GuestPort,
	}
	if err := core.ValidatePortSpec(ps); err != nil {
		return nil, err
	}
	a := b.app
	var err error
	var view mcpInstanceView
	publishedNow := false
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, args.Instance)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		for _, old := range m.Ports {
			if ps.HostPort != 0 && old.Proto == ps.Proto && old.HostIP == ps.HostIP &&
				old.HostPort == ps.HostPort {
				err = fmt.Errorf("实例 %s 已有相同的端口映射 %s:%d/%s", m.Name, ps.HostIP, ps.HostPort, ps.Proto)
				return
			}
		}
		running := a.engine.Running(m.ID)
		detail := fmt.Sprintf("%s:%d → %d/%s", ps.HostIP, ps.HostPort, ps.GuestPort, ps.Proto)
		if running {
			info, publishErr := a.engine.PublishPort(m.ID, ps)
			if publishErr != nil {
				err = publishErr
				return
			}
			publishedNow = true
			detail = fmt.Sprintf("%s → %d/%s", info.HostAddr, ps.GuestPort, ps.Proto)
		}
		m.Ports = append(m.Ports, ps)
		a.record("network", "info", "为 "+m.Name+" 添加端口映射", detail)
		a.toast(components.ToastSuccess, "端口映射已添加", detail+" 已可用")
		view = a.instanceViewOnUI(m)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	var port mcpPortView
	for _, p := range view.Ports {
		if p.ID == ps.ID {
			port = p
			break
		}
	}
	return map[string]any{"instance": view, "port": port, "published_now": publishedNow}, nil
}

func (b *mcpBackend) removePortMapping(args *removePortMappingArgs) (any, error) {
	portID := strings.TrimSpace(args.PortID)
	if portID == "" {
		return nil, errors.New("请提供要移除的端口映射 ID（port_id）")
	}
	a := b.app
	var err error
	var view mcpInstanceView
	wasRunning := false
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, args.Instance)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		idx := -1
		for i := range m.Ports {
			if m.Ports[i].ID == portID {
				idx = i
				break
			}
		}
		if idx < 0 {
			err = fmt.Errorf("实例 %s 中找不到端口映射 %s", m.Name, portID)
			return
		}
		wasRunning = a.engine.Running(m.ID)
		if wasRunning {
			if e := a.engine.UnpublishPort(m.ID, portID); e != nil {
				a.record("network", "error", "移除 "+m.Name+" 的端口映射失败", e.Error())
				err = e
				return
			}
		}
		m.Ports = append(m.Ports[:idx], m.Ports[idx+1:]...)
		a.record("network", "info", "从 "+m.Name+" 移除端口映射", portID)
		a.toast(components.ToastSuccess, "端口映射已移除", "")
		view = a.instanceViewOnUI(m)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"instance": view, "removed_port_id": portID, "was_running": wasRunning}, nil
}

func (b *mcpBackend) addMount(args *addMountArgs) (any, error) {
	host := strings.Trim(strings.TrimSpace(args.HostPath), `"`)
	if host == "" {
		return nil, errors.New("请填写宿主机文件夹路径（host_path）")
	}
	if !filepath.IsAbs(host) {
		return nil, errors.New("宿主机文件夹路径必须是绝对路径，例如 C:\\Users\\you\\project 或 /home/you/project")
	}
	host = filepath.Clean(host)
	info, err := os.Stat(host)
	if err != nil {
		return nil, fmt.Errorf("找不到宿主机文件夹：%w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("选择的路径不是文件夹：%s", host)
	}
	readOnly := true
	if args.ReadOnly != nil {
		readOnly = *args.ReadOnly
	}
	guest := path.Clean(strings.TrimSpace(args.GuestPath))
	spec := core.MountSpec{
		ID: core.NewID("mount"), HostPath: host, GuestPath: guest, ReadOnly: readOnly, Owner: strings.TrimSpace(args.Owner),
	}
	if spec.Owner != "" {
		uid, gid, _, err := core.ParseMountOwner(spec.Owner)
		if err != nil {
			return nil, err
		}
		spec.Owner = core.FormatMountOwner(uid, gid)
	}
	if err := core.ValidateMountSpec(spec); err != nil {
		return nil, err
	}
	a := b.app
	var view mcpInstanceView
	var viewErr error
	var restartRequired bool
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, args.Instance)
		if resolveErr != nil {
			viewErr = resolveErr
			return
		}
		for _, old := range m.Mounts {
			if path.Clean(old.GuestPath) == guest {
				viewErr = fmt.Errorf("Linux 内路径 %s 已被另一个映射使用", guest)
				return
			}
		}
		m.Mounts = append(m.Mounts, spec)
		running := a.engine.Running(m.ID)
		restartRequired = running
		if running {
			a.dirty[m.ID] = true
		}
		mode := "读写"
		if spec.ReadOnly {
			mode = "只读"
		}
		a.record("machine", "info", "为 "+m.Name+" 添加文件夹映射", mode+" · "+spec.HostPath+" → "+spec.GuestPath)
		if running {
			a.toast(components.ToastInfo, "文件夹映射已添加", "重启实例后生效。")
		} else {
			a.toast(components.ToastSuccess, "文件夹映射已添加", "将在实例下次启动时生效。")
		}
		view = a.instanceViewOnUI(m)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if viewErr != nil {
		return nil, viewErr
	}
	var mount mcpMountView
	for _, mt := range view.Mounts {
		if mt.ID == spec.ID {
			mount = mt
			break
		}
	}
	return map[string]any{"instance": view, "mount": mount, "restart_required": restartRequired}, nil
}

func (b *mcpBackend) removeMount(args *removeMountArgs) (any, error) {
	mountID := strings.TrimSpace(args.MountID)
	if mountID == "" {
		return nil, errors.New("请提供要移除的文件夹映射 ID（mount_id）")
	}
	a := b.app
	var view mcpInstanceView
	var err error
	if uiErr := b.onUI(func() {
		m, resolveErr := core.ResolveMachine(&a.state, args.Instance)
		if resolveErr != nil {
			err = resolveErr
			return
		}
		idx := -1
		for i := range m.Mounts {
			if m.Mounts[i].ID == mountID {
				idx = i
				break
			}
		}
		if idx < 0 {
			err = fmt.Errorf("实例 %s 中找不到文件夹映射 %s", m.Name, mountID)
			return
		}
		removed := m.Mounts[idx]
		m.Mounts = append(m.Mounts[:idx], m.Mounts[idx+1:]...)
		running := a.engine.Running(m.ID)
		if running {
			a.dirty[m.ID] = true
		}
		a.record("machine", "info", "从 "+m.Name+" 移除文件夹映射", removed.HostPath+" → "+removed.GuestPath)
		if running {
			a.toast(components.ToastInfo, "文件夹映射已移除", "重启实例后生效。")
		} else {
			a.toast(components.ToastSuccess, "文件夹映射已移除", "")
		}
		view = a.instanceViewOnUI(m)
		a.refresh()
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"instance": view, "removed_mount_id": mountID, "restart_required": view.RestartRequired}, nil
}

func (b *mcpBackend) setRegistry(address string) (any, error) {
	a := b.app
	var err error
	var out map[string]any
	if uiErr := b.onUI(func() {
		if e := a.engine.SetRegistry(address); e != nil {
			err = e
			return
		}
		normalized := a.engine.Registry()
		a.registryDraft = normalized
		a.registryErr = ""
		a.state.Registry = normalized
		detail := "官方 registry-1.docker.io"
		if normalized != "" {
			detail = normalized
		}
		a.record("system", "info", "更新 OCI 拉取地址", detail)
		a.toast(components.ToastSuccess, "OCI 拉取地址已保存", detail)
		a.refresh()
		out = map[string]any{"registry": normalized, "official": normalized == "", "effective_label": detail}
	}); uiErr != nil {
		return nil, uiErr
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}
