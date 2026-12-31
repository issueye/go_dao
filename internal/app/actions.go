package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	components "vessel/internal/uikit"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func cloneMachineSpec(m core.MachineSpec) core.MachineSpec {
	m.Aliases = append([]string(nil), m.Aliases...)
	m.Env = append([]string(nil), m.Env...)
	m.Egress = append([]core.EgressRule(nil), m.Egress...)
	for i := range m.Egress {
		m.Egress[i].Ports = append([]int(nil), m.Egress[i].Ports...)
	}
	m.Ports = append([]core.PortSpec(nil), m.Ports...)
	m.Mounts = append([]core.MountSpec(nil), m.Mounts...)
	return m
}

func (a *app) openPage(page string) {
	switch page {
	case pageNetworks:
		a.ensureNetworkSelection()
	case pagePackages:
		a.ensureImages()
	}
	a.page = page
	a.refresh()
}

func (a *app) ensureNetworkSelection() {
	if a.state.FindNetwork(a.networkID) == nil {
		if a.state.FindNetwork(core.DefaultNetworkID) != nil {
			a.networkID = core.DefaultNetworkID
		} else if len(a.state.Networks) > 0 {
			a.networkID = a.state.Networks[0].ID
		} else {
			a.networkID = ""
		}
	}
}

func (a *app) openMachine(id string, tab int) {
	if a.machine(id) == nil {
		return
	}
	a.machineID = id
	a.machineTab = tab
	a.page = pageMachine
	if tab == machineTabTerminal {
		a.tryAutoConnectTerminal(id)
	}
	a.ensureProbe(id)
	a.refresh()
}

func (a *app) openCreateDialog() {
	netID := core.DefaultNetworkID
	if a.state.FindNetwork(netID) == nil {
		netID = a.networkID
	}
	a.createForm = machineForm{
		Name:      core.SuggestedMachineName(&a.state),
		MemoryMB:  256,
		NetworkID: netID,
		JIT:       "",
	}
	a.createOpen = true
	a.refresh()
}

func (a *app) closeCreateDialog() {
	if a.busy("create") {
		return
	}
	a.createOpen = false
	a.createForm.Err = ""
	a.refresh()
}

func (a *app) submitCreate() {
	if a.busy("create") {
		return
	}
	f := &a.createForm
	f.Err = ""
	name := strings.TrimSpace(f.Name)
	if err := core.ValidateMachineName(name, &a.state, ""); err != nil {
		f.Err = err.Error()
		return
	}
	imageRef := strings.TrimSpace(f.ImageRef)
	buildRecordID := strings.TrimSpace(f.BuildID)
	var buildRecord *core.BuildRecord
	if buildRecordID != "" {
		buildRecord = a.buildRecordByID(buildRecordID)
		if buildRecord == nil || buildRecord.Status != "success" || buildRecord.ImageFile == "" {
			f.Err = "选择的构建结果不存在或没有成功镜像"
			return
		}
		imageRef = ""
	} else if len(imageRef) > 512 || strings.ContainsAny(imageRef, " \t\r\n") {
		f.Err = "镜像引用无效：请输入不含空白的 OCI 引用，例如 alpine:3.22"
		return
	}
	if f.NetworkID != "" && a.state.FindNetwork(f.NetworkID) == nil {
		f.Err = "选择的内部网络已不存在"
		return
	}
	aliases, err := core.ParseAliases(f.Aliases)
	if err != nil {
		f.Err = err.Error()
		return
	}
	if f.MemoryMB <= 0 {
		f.Err = "请选择内存大小"
		return
	}
	spec := core.MachineSpec{
		ID:            core.NewID("m"),
		Name:          name,
		ImageRef:      imageRef,
		MemoryMB:      f.MemoryMB,
		JIT:           f.JIT,
		NetworkID:     f.NetworkID,
		Aliases:       aliases,
		RestartPolicy: f.Restart,
		AutoStart:     f.AutoStart,
		CreatedAt:     time.Now(),
	}
	if f.Display {
		spec.Display = &core.DisplaySpec{Enabled: true, Width: 1024, Height: 768}
	}
	if f.DesktopEgress {
		spec.Egress = append(spec.Egress,
			core.EgressRule{ID: core.NewID("rule"), Effect: "allow", Host: core.AlpineRepoHost, Ports: []int{443}},
			core.EgressRule{ID: core.NewID("rule"), Effect: "allow", Host: "*", Ports: append([]int(nil), core.WebEgressPorts...)},
		)
	}
	if cmd := strings.TrimSpace(f.HealthCmd); cmd != "" {
		spec.HealthCheck = &core.HealthCheck{Command: cmd, IntervalSec: 30, Retries: 3}
	}
	if buildRecord != nil {
		spec.ImageFile = buildRecord.ImageFile
		spec.ImageLabel = "构建：" + buildRecordID
		if r := a.buildRecipeByID(buildRecord.RecipeID); r != nil {
			spec.ImageLabel = "构建：" + r.Name
		}
	}
	if err := core.AssignMachineAddress(&a.state, &spec); err != nil {
		f.Err = err.Error()
		return
	}
	a.state.Machines = append(a.state.Machines, spec)
	a.saveState()
	workSpec := cloneMachineSpec(spec)
	a.job("create", func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.engine.Start(ctx, workSpec)
	}, func(v any, err error) {
		if err != nil {
			a.createForm.Err = formatx.ShortErr(err, 600)
			a.record("machine", "error", "启动 "+spec.Name+" 失败", err.Error())
			a.toast(components.ToastError, "启动失败", formatx.ShortErr(err, 180))
			return
		}
		a.createOpen = false
		a.createForm.Err = ""
		a.machineID = spec.ID
		a.machineTab = machineTabOverview
		a.page = pageMachine
		a.dirty[spec.ID] = false
		delete(a.probeErrs, spec.ID)
		a.record("machine", "success", "创建并启动实例 "+spec.Name,
			fmt.Sprintf("%s · %d MB · 网络 %s", spec.ImageText(), spec.MemoryMB, a.networkDisplay(spec.NetworkID)))
		a.toast(components.ToastSuccess, spec.Name+" 已启动", "已创建一台新的 Linux 实例，可以连接终端了。")
		a.ensureProbe(spec.ID)
	})
}

func (a *app) networkDisplay(id string) string {
	if id == "" {
		return "未接入"
	}
	if n := a.state.FindNetwork(id); n != nil {
		return n.Name
	}
	return id
}

// effectiveEgress is the policy an instance receives on its next start:
// its network's overall rules plus its own instance-level rules.
func (a *app) effectiveEgress(m *core.MachineSpec) []core.EgressRule {
	if m == nil {
		return nil
	}
	var networkRules []core.EgressRule
	for _, nid := range m.NetworkIDs() {
		if n := a.state.FindNetwork(nid); n != nil {
			networkRules = append(networkRules, n.Egress...)
		}
	}
	return core.EffectiveEgress(networkRules, m.Egress)
}

func (a *app) startMachine(id string) {
	if a.intentionalStop != nil {
		delete(a.intentionalStop, id)
	}
	if a.machineBusy(id) {
		return
	}
	m := a.machine(id)
	if m == nil {
		return
	}
	a.dropTerminalSession(id)
	spec := cloneMachineSpec(*m)
	a.job("start:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.engine.Start(ctx, spec)
	}, func(v any, err error) {
		if err != nil {
			a.record("machine", "error", "启动 "+spec.Name+" 失败", err.Error())
			a.toast(components.ToastError, "启动失败", formatx.ShortErr(err, 180))
			return
		}
		delete(a.dirty, id)
		delete(a.probes, id)
		delete(a.probeErrs, id)
		a.record("machine", "success", "已启动实例 "+spec.Name, spec.ImageText())
		a.toast(components.ToastSuccess, spec.Name+" 已启动", "Linux 实例正在运行。")
		a.ensureProbe(id)
	})
}

func (a *app) stopMachine(id string) {
	if a.intentionalStop == nil {
		a.intentionalStop = map[string]bool{}
	}
	a.intentionalStop[id] = true
	if a.machineBusy(id) || !a.engine.Running(id) {
		return
	}
	m := a.machine(id)
	name := id
	if m != nil {
		name = m.Name
	}
	a.dropTerminalSession(id)
	a.job("stop:"+id, func() (any, error) {
		return nil, a.engine.Stop(id)
	}, func(v any, err error) {
		if err != nil {
			a.record("machine", "error", "停止 "+name+" 失败", err.Error())
			a.toast(components.ToastError, "停止失败", formatx.ShortErr(err, 180))
			return
		}
		delete(a.probes, id)
		delete(a.probeErrs, id)
		delete(a.dirty, id)
		a.record("machine", "info", "已停止实例 "+name, "内存与进程已释放；配置仍保留在工作区。")
		a.toast(components.ToastInfo, name+" 已停止", "配置已保留，可随时再次启动。")
	})
}

func (a *app) restartMachine(id string) {
	if a.machineBusy(id) {
		return
	}
	m := a.machine(id)
	if m == nil {
		return
	}
	a.dropTerminalSession(id)
	spec := cloneMachineSpec(*m)
	a.job("restart:"+id, func() (any, error) {
		if err := a.engine.Stop(id); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.engine.Start(ctx, spec)
	}, func(v any, err error) {
		if err != nil {
			a.record("machine", "error", "重启 "+spec.Name+" 失败", err.Error())
			a.toast(components.ToastError, "重启失败", formatx.ShortErr(err, 180))
			return
		}
		delete(a.dirty, id)
		delete(a.probes, id)
		delete(a.probeErrs, id)
		a.record("machine", "success", "已重启实例 "+spec.Name, "网络策略与端口映射已重新应用。")
		a.toast(components.ToastSuccess, spec.Name+" 已重启", "新配置已生效。")
		a.ensureProbe(id)
	})
}

func (a *app) requestDeleteMachine(id string) {
	m := a.machine(id)
	if m == nil {
		return
	}
	a.deleteMachineID = id
	a.deleteMachineOpen = true
	a.refresh()
}

func (a *app) deleteMachine(id string) {
	if id == "" || a.jobs["delete:"+id] {
		return
	}
	m := a.machine(id)
	if m == nil {
		return
	}
	name := m.Name
	a.dropTerminalSession(id)
	a.job("delete:"+id, func() (any, error) {
		return nil, a.engine.Stop(id)
	}, func(v any, err error) {
		if err != nil {
			a.record("machine", "error", "删除 "+name+" 失败", err.Error())
			a.toast(components.ToastError, "删除失败", formatx.ShortErr(err, 180))
			return
		}
		a.removeMachineRecord(id)
		a.record("machine", "warning", "已删除实例 "+name, "实例内存与配置已从工作区移除。")
		a.toast(components.ToastInfo, name+" 已删除", "已保存的打包产物不受影响。")
	})
}

func (a *app) removeMachineRecord(id string) {
	a.dropTerminalSession(id)
	filtered := a.state.Machines[:0]
	for _, m := range a.state.Machines {
		if m.ID != id {
			filtered = append(filtered, m)
		}
	}
	a.state.Machines = filtered
	delete(a.terms, id)
	delete(a.probes, id)
	delete(a.probeErrs, id)
	delete(a.dirty, id)
	if a.snapMachine == id {
		a.snapMachine = ""
	}
	if a.packMachine == id {
		a.packMachine = ""
	}
	if a.machineID == id {
		a.machineID = ""
		a.page = pageMachines
	}
}

func (a *app) openRuleDialog(machineID string) {
	if a.machine(machineID) == nil {
		return
	}
	a.ruleMachine = machineID
	a.ruleNetwork = ""
	a.ruleForm = egressForm{Effect: "allow"}
	a.ruleOpen = true
	a.refresh()
}

func (a *app) openNetworkRuleDialog(networkID string) {
	if a.state.FindNetwork(networkID) == nil {
		return
	}
	a.ruleNetwork = networkID
	a.ruleMachine = ""
	a.ruleForm = egressForm{Effect: "allow"}
	a.ruleOpen = true
	a.refresh()
}

// markNetworkEgressDirty flags every running member whose live firewall still
// uses the network policy from before a global-rule edit.
func (a *app) markNetworkEgressDirty(networkID string) int {
	count := 0
	for i := range a.state.Machines {
		m := &a.state.Machines[i]
		if m.NetworkID == networkID && a.engine.Running(m.ID) {
			a.dirty[m.ID] = true
			count++
		}
	}
	return count
}

func (a *app) submitRule() {
	f := &a.ruleForm
	f.Err = ""
	if networkID := a.ruleNetwork; networkID != "" {
		n := a.state.FindNetwork(networkID)
		if n == nil {
			a.ruleOpen = false
			f.Err = "内部网络已不存在"
			return
		}
		ports, err := core.ParseEgressPorts(f.Ports)
		if err != nil {
			f.Err = err.Error()
			return
		}
		rule := core.EgressRule{
			ID:           core.NewID("rule"),
			Effect:       f.Effect,
			Host:         strings.TrimSpace(f.Host),
			Ports:        ports,
			AllowPrivate: f.AllowPrivate && f.Effect == "allow",
		}
		if err := core.ValidateEgressRule(rule); err != nil {
			f.Err = err.Error()
			return
		}
		n.Egress = append(n.Egress, rule)
		if err := a.engine.ConfigureNetworkEgress(n.ID, n.Egress); err != nil {
			n.Egress = n.Egress[:len(n.Egress)-1]
			f.Err = err.Error()
			return
		}
		running := a.markNetworkEgressDirty(n.ID)
		effect := "允许"
		if rule.Effect == "deny" {
			effect = "拒绝"
		}
		a.ruleOpen = false
		a.record("network", "info", "为内部网络 "+n.Name+" 添加总出站规则",
			effect+" "+rule.Host+" · "+core.FormatPorts(rule.Ports))
		if running > 0 {
			a.toast(components.ToastInfo, "网络总规则已添加", "请重启网络内运行的实例以应用新规则。")
		} else {
			a.toast(components.ToastSuccess, "网络总规则已添加", "将对该网络内的实例生效。")
		}
		return
	}
	m := a.machine(a.ruleMachine)
	if m == nil {
		a.ruleOpen = false
		f.Err = "实例已不存在"
		return
	}
	ports, err := core.ParseEgressPorts(f.Ports)
	if err != nil {
		f.Err = err.Error()
		return
	}
	rule := core.EgressRule{
		ID:           core.NewID("rule"),
		Effect:       f.Effect,
		Host:         strings.TrimSpace(f.Host),
		Ports:        ports,
		AllowPrivate: f.AllowPrivate && f.Effect == "allow",
	}
	if err := core.ValidateEgressRule(rule); err != nil {
		f.Err = err.Error()
		return
	}
	m.Egress = append(m.Egress, rule)
	running := a.engine.Running(m.ID)
	if running {
		a.dirty[m.ID] = true
	}
	effect := "允许"
	if rule.Effect == "deny" {
		effect = "拒绝"
	}
	a.ruleOpen = false
	a.record("network", "info", "为 "+m.Name+" 添加出站规则",
		effect+" "+rule.Host+" · "+core.FormatPorts(rule.Ports))
	if running {
		a.toast(components.ToastInfo, "出站规则已添加", "重启实例后生效。")
	} else {
		a.toast(components.ToastSuccess, "出站规则已添加", "将在实例下次启动时生效。")
	}
}

func (a *app) removeRule(machineID, ruleID string) {
	m := a.machine(machineID)
	if m == nil {
		return
	}
	idx := -1
	for i, r := range m.Egress {
		if r.ID == ruleID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	m.Egress = append(m.Egress[:idx], m.Egress[idx+1:]...)
	running := a.engine.Running(m.ID)
	if running {
		a.dirty[m.ID] = true
	}
	a.record("network", "info", "从 "+m.Name+" 移除一条出站规则", "")
	if running {
		a.toast(components.ToastInfo, "规则已移除", "重启实例后生效。")
	} else {
		a.toast(components.ToastSuccess, "规则已移除", "")
	}
}

func (a *app) removeNetworkRule(networkID, ruleID string) {
	n := a.state.FindNetwork(networkID)
	if n == nil {
		return
	}
	idx := -1
	for i, r := range n.Egress {
		if r.ID == ruleID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	old := append([]core.EgressRule(nil), n.Egress...)
	n.Egress = append(n.Egress[:idx], n.Egress[idx+1:]...)
	if err := a.engine.ConfigureNetworkEgress(n.ID, n.Egress); err != nil {
		n.Egress = old
		a.toast(components.ToastError, "移除网络总规则失败", formatx.ShortErr(err, 180))
		return
	}
	running := a.markNetworkEgressDirty(n.ID)
	a.record("network", "info", "从内部网络 "+n.Name+" 移除一条总出站规则", "")
	if running > 0 {
		a.toast(components.ToastInfo, "网络总规则已移除", "请重启网络内运行的实例以应用新规则。")
	} else {
		a.toast(components.ToastSuccess, "网络总规则已移除", "")
	}
}

func (a *app) openPortDialog(machineID string) {
	if a.machine(machineID) == nil {
		return
	}
	a.portMachine = machineID
	a.portEditID = ""
	a.portForm = portForm{Proto: "tcp", HostIP: "127.0.0.1", HostPort: "0", GuestPort: "8080"}
	a.portOpen = true
	a.refresh()
}

func (a *app) openEditPortDialog(machineID, portID string) {
	m := a.machine(machineID)
	if m == nil {
		return
	}
	for _, ps := range m.Ports {
		if ps.ID != portID {
			continue
		}
		a.portMachine = machineID
		a.portEditID = ps.ID
		a.portForm = portForm{
			Proto: ps.Proto, HostIP: ps.HostIP,
			HostPort: strconv.Itoa(ps.HostPort), GuestPort: strconv.Itoa(ps.GuestPort),
		}
		a.portOpen = true
		a.refresh()
		return
	}
}

func (a *app) submitPort() {
	f := &a.portForm
	f.Err = ""
	m := a.machine(a.portMachine)
	if m == nil {
		a.portOpen = false
		f.Err = "实例已不存在"
		return
	}
	hostPort, err := strconv.Atoi(strings.TrimSpace(f.HostPort))
	if err != nil {
		f.Err = "宿主机端口必须是数字（0 表示自动选择）"
		return
	}
	guestPort, err := strconv.Atoi(strings.TrimSpace(f.GuestPort))
	if err != nil {
		f.Err = "实例端口必须是数字"
		return
	}
	hostIP := strings.TrimSpace(f.HostIP)
	if hostIP == "" {
		hostIP = "127.0.0.1"
	}
	editIdx := -1
	if a.portEditID != "" {
		for i := range m.Ports {
			if m.Ports[i].ID == a.portEditID {
				editIdx = i
				break
			}
		}
		if editIdx < 0 {
			f.Err = "要修改的端口映射已不存在"
			return
		}
	}
	ps := core.PortSpec{
		ID:        core.NewID("port"),
		Proto:     f.Proto,
		HostIP:    hostIP,
		HostPort:  hostPort,
		GuestPort: guestPort,
	}
	if err := core.ValidatePortSpec(ps); err != nil {
		f.Err = err.Error()
		return
	}
	if editIdx >= 0 {
		old := m.Ports[editIdx]
		ps.ID = old.ID
		if old == ps {
			a.portOpen = false
			a.portEditID = ""
			a.toast(components.ToastInfo, "端口映射未修改", "")
			return
		}
		if a.engine.Running(m.ID) {
			if err := a.engine.UnpublishPort(m.ID, old.ID); err != nil {
				if _, reErr := a.engine.PublishPort(m.ID, old); reErr != nil {
					f.Err = fmt.Sprintf("关闭旧端口监听失败: %s；恢复原端口也失败: %s", formatx.ShortErr(err, 200), formatx.ShortErr(reErr, 200))
					a.dirty[m.ID] = true
				} else {
					f.Err = "关闭旧端口监听失败: " + formatx.ShortErr(err, 300)
				}
				return
			}
			if _, err := a.engine.PublishPort(m.ID, ps); err != nil {
				f.Err = formatx.ShortErr(err, 400)
				if _, reErr := a.engine.PublishPort(m.ID, old); reErr != nil {
					f.Err += "；恢复原端口也失败: " + formatx.ShortErr(reErr, 200)
					a.dirty[m.ID] = true
				}
				return
			}
		}
		m.Ports[editIdx] = ps
		a.portOpen = false
		a.portEditID = ""
		a.record("network", "info", "修改 "+m.Name+" 的端口映射",
			fmt.Sprintf("%s:%d → %d/%s", ps.HostIP, ps.HostPort, ps.GuestPort, ps.Proto))
		if a.engine.Running(m.ID) {
			a.toast(components.ToastSuccess, "端口映射已修改", "新映射已立即生效。")
		} else {
			a.toast(components.ToastSuccess, "端口映射已修改", "将在实例下次启动时生效。")
		}
		return
	}
	if a.engine.Running(m.ID) {
		if _, err := a.engine.PublishPort(m.ID, ps); err != nil {
			f.Err = formatx.ShortErr(err, 400)
			return
		}
	}
	m.Ports = append(m.Ports, ps)
	a.portOpen = false
	a.record("network", "info", "为 "+m.Name+" 添加端口映射",
		fmt.Sprintf("%s:%d → %d/%s", ps.HostIP, ps.HostPort, ps.GuestPort, ps.Proto))
	a.toast(components.ToastSuccess, "端口映射已添加", fmt.Sprintf("%s 端口 %d/%s 已可用", ps.HostIP, ps.GuestPort, ps.Proto))
}

func (a *app) removePort(machineID, portID string) {
	m := a.machine(machineID)
	if m == nil {
		return
	}
	idx := -1
	for i, p := range m.Ports {
		if p.ID == portID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	if a.engine.Running(m.ID) {
		if err := a.engine.UnpublishPort(m.ID, portID); err != nil {
			a.toast(components.ToastError, "移除端口失败", formatx.ShortErr(err, 180))
			return
		}
	}
	m.Ports = append(m.Ports[:idx], m.Ports[idx+1:]...)
	a.record("network", "info", "从 "+m.Name+" 移除端口映射", "")
	a.toast(components.ToastSuccess, "端口映射已移除", "")
}

func (a *app) setMachineNetwork(machineID, oldID string) {
	m := a.machine(machineID)
	if m == nil || m.NetworkID == oldID {
		return
	}
	// The new primary may have been an extra network; drop the duplicate.
	kept := m.ExtraNetworks[:0]
	for _, extra := range m.ExtraNetworks {
		if extra.NetworkID != m.NetworkID {
			kept = append(kept, extra)
		}
	}
	m.ExtraNetworks = kept
	if err := core.AssignMachineAddress(&a.state, m); err != nil {
		m.NetworkID = oldID
		a.toast(components.ToastError, "无法切换内部网络", formatx.ShortErr(err, 180))
		a.refresh()
		return
	}
	running := a.engine.Running(m.ID)
	if running {
		a.dirty[m.ID] = true
	}
	a.record("network", "info", "更新 "+m.Name+" 的内部网络",
		a.networkDisplay(oldID)+" → "+a.networkDisplay(m.NetworkID))
	if running {
		a.toast(components.ToastInfo, "网络成员关系已更新", "重启实例后生效。")
	} else {
		a.toast(components.ToastSuccess, "网络成员关系已更新", "将在实例下次启动时生效。")
	}
}

// toggleExtraNetwork attaches or detaches an additional network.
func (a *app) toggleExtraNetwork(machineID, networkID string, attach bool) {
	m := a.machine(machineID)
	if m == nil || networkID == m.NetworkID {
		return
	}
	if attach {
		if !m.InNetwork(networkID) {
			m.ExtraNetworks = append(m.ExtraNetworks, core.NetworkAttachment{NetworkID: networkID})
		}
	} else {
		kept := m.ExtraNetworks[:0]
		for _, extra := range m.ExtraNetworks {
			if extra.NetworkID != networkID {
				kept = append(kept, extra)
			}
		}
		m.ExtraNetworks = kept
	}
	if err := core.AssignMachineAddress(&a.state, m); err != nil {
		a.toast(components.ToastError, "无法更新附加网络", formatx.ShortErr(err, 180))
		a.refresh()
		return
	}
	if a.engine.Running(m.ID) {
		a.dirty[m.ID] = true
	}
	a.saveState()
	a.record("network", "info", "更新 "+m.Name+" 的附加网络", a.networkDisplay(networkID))
	a.toast(components.ToastInfo, "附加网络已更新", "重启实例后生效。")
	a.refresh()
}

func (a *app) openNetworkDialog() {
	a.networkForm = networkForm{}
	a.networkOpen = true
	a.refresh()
}

func (a *app) submitNetwork() {
	f := &a.networkForm
	f.Err = ""
	name := strings.TrimSpace(f.Name)
	if err := core.ValidateNetworkName(name, &a.state, ""); err != nil {
		f.Err = err.Error()
		return
	}
	n := core.NetworkSpec{
		ID:          core.NewID("net"),
		Name:        name,
		Description: strings.TrimSpace(f.Description),
		CreatedAt:   time.Now(),
	}
	if err := core.AssignNetworkSubnet(&a.state, &n); err != nil {
		f.Err = err.Error()
		return
	}
	a.state.Networks = append(a.state.Networks, n)
	a.networkID = n.ID
	a.networkOpen = false
	a.record("network", "success", "已创建网络 "+name, n.Description)
	a.toast(components.ToastSuccess, "网络已创建", "可以在实例的「网络」页将其加入这个网络。")
}

func (a *app) requestDeleteNetwork(id string) {
	n := a.state.FindNetwork(id)
	if n == nil || id == core.DefaultNetworkID {
		return
	}
	if a.networkMemberCount(id) > 0 {
		a.toast(components.ToastWarning, "无法删除仍有成员的网络", "请先把这些实例移到其他网络或删除。")
		return
	}
	a.deleteNetworkID = id
	a.deleteNetworkOpen = true
	a.refresh()
}

func (a *app) networkMemberCount(id string) int {
	n := 0
	for i := range a.state.Machines {
		if a.state.Machines[i].InNetwork(id) {
			n++
		}
	}
	return n
}

func (a *app) deleteNetwork(id string) {
	if id == "" || id == core.DefaultNetworkID {
		return
	}
	n := a.state.FindNetwork(id)
	if n == nil {
		return
	}
	if a.networkMemberCount(id) > 0 {
		a.toast(components.ToastWarning, "无法删除仍有成员的网络", "请先把这些实例移到其他网络或删除。")
		return
	}
	name := n.Name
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
}

func (a *app) ensureProbe(id string) {
	if id == "" || a.jobs["probe:"+id] {
		return
	}
	if _, ok := a.probes[id]; ok {
		return
	}
	if !a.engine.Running(id) {
		return
	}
	m := a.machine(id)
	if m == nil {
		return
	}
	script := `if [ -r /etc/os-release ]; then . /etc/os-release; printf 'OS=%s\n' "${PRETTY_NAME:-Linux}"; else printf 'OS=go-linux 基础系统\n'; fi; printf 'KERNEL=%s\n' "$(uname -r)"; printf 'ARCH=%s\n' "$(uname -m)"`
	hostname := m.Name
	a.job("probe:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := a.engine.Exec(ctx, id, script)
		if err != nil {
			return probeInfo{}, err
		}
		return parseProbe(res.Stdout, hostname), nil
	}, func(v any, err error) {
		if err != nil {
			if a.engine.Running(id) {
				a.probeErrs[id] = formatx.ShortErr(err, 240)
			}
			return
		}
		p, ok := v.(probeInfo)
		if !ok || p.OS == "" {
			return
		}
		a.probes[id] = p
		delete(a.probeErrs, id)
	})
}

func parseProbe(out, hostname string) probeInfo {
	p := probeInfo{Hostname: hostname}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "OS":
			p.OS = v
		case "KERNEL":
			p.Kernel = v
		case "ARCH":
			p.Arch = v
		}
	}
	if p.OS == "" {
		p.OS = "Linux"
	}
	return p
}

func (a *app) ensureImages() {
	if a.imagesLoaded || a.jobs["images-load"] {
		return
	}
	a.reloadImages()
}

func (a *app) reloadImages() {
	if a.jobs["images-load"] {
		return
	}
	a.imagesErr = ""
	a.job("images-load", func() (any, error) {
		return a.engine.Images()
	}, func(v any, err error) {
		if err != nil {
			a.imagesErr = formatx.ShortErr(err, 500)
			return
		}
		if imgs, ok := v.([]core.ImageInfo); ok {
			a.images = imgs
			a.imagesLoaded = true
		}
	})
}

func (a *app) pullImage() {
	ref := strings.TrimSpace(a.pullRef)
	if ref == "" {
		a.toast(components.ToastWarning, "请填写镜像引用", "例如 alpine:3.22")
		return
	}
	if a.busy("images-pull") {
		return
	}
	a.imagesErr = ""
	a.job("images-pull", func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return nil, a.engine.PullImage(ctx, ref)
	}, func(v any, err error) {
		if err != nil {
			a.imagesErr = formatx.ShortErr(err, 600)
			a.toast(components.ToastError, "拉取镜像失败", formatx.ShortErr(err, 180))
			return
		}
		a.pullRef = ""
		a.record("image", "success", "已拉取 OCI 镜像 "+ref, "已转换为本地可启动的 linux/arm64 镜像。")
		a.toast(components.ToastSuccess, "镜像已就绪", ref)
		a.reloadImages()
	})
}

func (a *app) removeImage(info core.ImageInfo) {
	if a.busy("images-pull") {
		return
	}
	if err := a.engine.RemoveImage(info.ID); err != nil {
		a.toast(components.ToastError, "移除镜像失败", formatx.ShortErr(err, 200))
		return
	}
	a.record("image", "info", "已从缓存移除镜像 "+info.DisplayName(), "")
	a.toast(components.ToastInfo, "已从缓存移除", info.DisplayName())
	a.imagesLoaded = false
	a.reloadImages()
}

func (a *app) setAppearance(value string) {
	if value != "system" && value != "light" && value != "dark" {
		value = "system"
	}
	a.state.Appearance = value
	a.saveState()
	a.syncNativeAppearance()
	a.refresh()
}

// setTheme is installed by the native entry point; tests leave it nil.
func (a *app) installThemeSetter(fn func(string)) {
	a.setTheme = fn
}

func (a *app) importImage() {
	path := strings.Trim(strings.TrimSpace(a.importPath), "\"")
	if path == "" {
		a.toast(components.ToastWarning, "请填写本地镜像路径", "支持 docker save 的 tar、OCI 布局目录与 .img 文件")
		return
	}
	if a.busy("images-import") {
		return
	}
	ref := strings.TrimSpace(a.importRef)
	a.imagesErr = ""
	a.job("images-import", func() (any, error) {
		return a.engine.ImportImage(path, ref)
	}, func(v any, err error) {
		if err != nil {
			a.imagesErr = formatx.ShortErr(err, 600)
			a.toast(components.ToastError, "导入镜像失败", formatx.ShortErr(err, 180))
			return
		}
		info, _ := v.(core.ImageInfo)
		a.importPath = ""
		a.importRef = ""
		a.record("image", "success", "已导入本地镜像 "+info.DisplayName(), path)
		a.toast(components.ToastSuccess, "镜像已导入", info.DisplayName())
		a.reloadImages()
	})
}

func (a *app) setAutostart(enabled bool) {
	exe, err := os.Executable()
	if err == nil {
		err = core.SetAutostart(enabled, exe)
	}
	if err != nil {
		a.toast(components.ToastError, "设置开机自启失败", formatx.ShortErr(err, 180))
		a.refresh()
		return
	}
	a.state.AutoStart = enabled
	a.saveState()
	a.record("system", "info", "开机自启已"+map[bool]string{true: "开启", false: "关闭"}[enabled], exe)
	a.toast(components.ToastSuccess, "开机自启已"+map[bool]string{true: "开启", false: "关闭"}[enabled], "")
	a.refresh()
}
