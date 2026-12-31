package core

import (
	"context"
	"errors"
	"fmt"
	stdnet "net"
	"net/netip"
	"os"
	"path"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	golinux "github.com/goccy/go-linux"
	golinuxnet "github.com/goccy/go-linux/net"
	"github.com/goccy/go-linux/oci"
)

var (
	ErrNotRunning     = errors.New("实例未运行")
	ErrAlreadyRunning = errors.New("实例已在运行")
	ErrBusy           = errors.New("实例正在执行另一个操作")
)

// Options controls where the Manager keeps converted images and artifacts.
type Options struct {
	ImagesDir    string
	ArtifactsDir string
}

// Manager owns live go-linux machines. All methods are safe for concurrent
// use; long-running operations must not be called on the UI thread.
type Manager struct {
	opts Options

	mu       sync.Mutex
	live     map[string]*instance
	networks map[string]*golinux.Network
	// networkEgress is the runtime copy of each network's firewall. The
	// app updates it with ConfigureNetworkEgress; starting an instance
	// combines it with that instance's own rules.
	networkEgress map[string][]EgressRule
	busy          map[string]bool
	registry      string
}

type instance struct {
	vm           *golinux.Machine
	releaseImage func() error
	bootedAt     time.Time
	bootDuration time.Duration
	networkID    string
	networkIDs   []string
	name         string
	published    []livePort
	hostDirs     []*golinux.HostDir
	workload     *startupWorkload
	usage        *usageTracker
	egressHits   map[string]func() uint64
}

type livePort struct {
	info   PublishedPortInfo
	closer interface{ Close() error }
}

// NewManager creates a Manager and its working directories.
func NewManager(opts Options) (*Manager, error) {
	if opts.ImagesDir == "" || opts.ArtifactsDir == "" {
		return nil, errors.New("core: ImagesDir and ArtifactsDir are required")
	}
	if err := os.MkdirAll(opts.ImagesDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建镜像目录失败: %w", err)
	}
	if err := os.MkdirAll(opts.ArtifactsDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建产物目录失败: %w", err)
	}
	return &Manager{
		opts:          opts,
		live:          make(map[string]*instance),
		networks:      make(map[string]*golinux.Network),
		networkEgress: make(map[string][]EgressRule),
		busy:          make(map[string]bool),
	}, nil
}

// Options returns the directories this Manager writes to.
func (m *Manager) Options() Options { return m.opts }

// Start boots spec and returns its live status. If the instance is already
// running, ErrAlreadyRunning is returned without changing it.
func (m *Manager) Start(ctx context.Context, spec MachineSpec) (RuntimeStatus, error) {
	return m.start(ctx, spec, nil)
}

// start boots spec, fresh when snap is nil or continuing the snapshot
// otherwise. A restored machine keeps the snapshot's RAM size and does
// not re-run the image entrypoint or curl provisioning: its guest state
// already contains both.
func (m *Manager) start(ctx context.Context, spec MachineSpec, snap *golinux.Snapshot) (RuntimeStatus, error) {
	if spec.ID == "" {
		return RuntimeStatus{}, errors.New("实例缺少 ID")
	}
	if err := ValidateMachineName(spec.Name, nil, ""); err != nil {
		return RuntimeStatus{}, err
	}
	if spec.MemoryMB <= 0 {
		spec.MemoryMB = 256
	}
	var requestedIP netip.Addr
	if raw := strings.TrimSpace(spec.IPAddress); raw != "" {
		if spec.NetworkID == "" {
			return RuntimeStatus{}, fmt.Errorf("实例配置了 IP 地址 %s，但没有加入内部网络", raw)
		}
		addr, err := netip.ParseAddr(raw)
		if err != nil || !addr.Is4() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
			return RuntimeStatus{}, fmt.Errorf("实例 IP 地址 %q 无效", raw)
		}
		requestedIP = addr.Unmap()
	}
	if spec.NetworkID != "" {
		if err := ValidateNetworkName(spec.NetworkID, nil, ""); err != nil {
			return RuntimeStatus{}, fmt.Errorf("内部网络标识无效: %w", err)
		}
	}
	seenNetworks := map[string]bool{spec.NetworkID: true}
	for _, extra := range spec.ExtraNetworks {
		if err := ValidateNetworkName(extra.NetworkID, nil, ""); err != nil {
			return RuntimeStatus{}, fmt.Errorf("附加网络标识无效: %w", err)
		}
		if seenNetworks[extra.NetworkID] {
			return RuntimeStatus{}, fmt.Errorf("实例重复加入网络 %s", extra.NetworkID)
		}
		seenNetworks[extra.NetworkID] = true
		if raw := strings.TrimSpace(extra.IPAddress); raw != "" {
			if addr, err := netip.ParseAddr(raw); err != nil || !addr.Is4() {
				return RuntimeStatus{}, fmt.Errorf("附加网络 %s 的 IP 地址 %q 无效", extra.NetworkID, raw)
			}
		}
	}

	m.mu.Lock()
	if _, ok := m.live[spec.ID]; ok {
		m.mu.Unlock()
		return RuntimeStatus{}, ErrAlreadyRunning
	}
	if m.busy[spec.ID] {
		m.mu.Unlock()
		return RuntimeStatus{}, ErrBusy
	}
	m.busy[spec.ID] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.busy, spec.ID)
		m.mu.Unlock()
	}()

	if err := m.checkMemberConflict(spec); err != nil {
		return RuntimeStatus{}, err
	}
	if err := validateEgressList(spec.Egress); err != nil {
		return RuntimeStatus{}, err
	}
	if err := validatePortList(spec.Ports); err != nil {
		return RuntimeStatus{}, err
	}
	if err := validateMountList(spec.Mounts); err != nil {
		return RuntimeStatus{}, err
	}
	if err := ValidateEnv(spec.Env); err != nil {
		return RuntimeStatus{}, fmt.Errorf("环境变量设置无效: %w", err)
	}
	if err := validateDisplay(spec); err != nil {
		return RuntimeStatus{}, err
	}

	jit, err := parseJIT(spec.JIT)
	if err != nil {
		return RuntimeStatus{}, err
	}
	effective := m.effectiveEgressAll(spec)
	if err := validateEgressList(effective); err != nil {
		return RuntimeStatus{}, fmt.Errorf("网络总出站规则无效: %w", err)
	}
	allow, deny, egressHits := buildEgress(effective)

	var image golinux.Image
	var release func() error
	if spec.ImageRef != "" || spec.ImageFile != "" {
		image, release, err = m.openImage(ctx, spec)
		if err != nil {
			return RuntimeStatus{}, err
		}
	}
	releaseOnError := func() {
		if release != nil {
			_ = release()
		}
	}

	memoryBytes := uint64(spec.MemoryMB) << 20
	if snap != nil {
		memoryBytes = snap.MemoryBytes()
	}
	cfg := golinux.Config{
		Image: image,
		Limits: golinux.Limits{
			MemoryBytes:        memoryBytes,
			MaxExecOutputBytes: 1 << 20,
		},
		CPU:    golinux.CPUConfig{JIT: jit},
		System: golinux.SystemConfig{RandomizeAddresses: true},
		Process: golinux.ProcessConfig{
			Env: append([]string(nil), spec.Env...),
		},
		Network: golinux.NetworkConfig{
			Allow:   allow,
			Deny:    deny,
			Address: requestedIP,
		},
	}
	if spec.DisplayEnabled() {
		w, h := spec.DisplaySize()
		cfg.Display = golinux.DisplayConfig{Enabled: true, Width: w, Height: h}
	}
	if spec.NetworkID != "" {
		cfg.Network.Join = m.networkFor(spec.NetworkID)
		cfg.Network.Name = spec.Name
		cfg.Network.Aliases = append([]string(nil), spec.Aliases...)
	}
	for _, extra := range spec.ExtraNetworks {
		join := golinux.NetworkJoin{
			Network: m.networkFor(extra.NetworkID),
			Name:    spec.Name,
			Aliases: append([]string(nil), extra.Aliases...),
		}
		if raw := strings.TrimSpace(extra.IPAddress); raw != "" {
			join.Address, _ = netip.ParseAddr(raw)
		}
		cfg.Network.Joins = append(cfg.Network.Joins, join)
	}
	mounts, hostDirs, err := openMountDirs(spec.Mounts)
	if err != nil {
		releaseOnError()
		return RuntimeStatus{}, err
	}
	closeHostDirs := func() {
		for i := len(hostDirs) - 1; i >= 0; i-- {
			_ = hostDirs[i].Close()
		}
	}
	cfg.Mounts = mounts

	started := time.Now()
	var vm *golinux.Machine
	if snap != nil {
		vm, err = golinux.Restore(snap, cfg)
	} else {
		vm, err = golinux.New(cfg)
	}
	if err != nil {
		closeHostDirs()
		releaseOnError()
		return RuntimeStatus{}, fmt.Errorf("启动 Linux 失败: %w", err)
	}
	if snap == nil {
		if err := provideCurl(ctx, vm); err != nil {
			_ = vm.Close()
			closeHostDirs()
			releaseOnError()
			return RuntimeStatus{}, err
		}
	}
	ins := &instance{
		vm:           vm,
		releaseImage: release,
		bootedAt:     time.Now(),
		bootDuration: time.Since(started),
		networkID:    spec.NetworkID,
		networkIDs:   specNetworkIDs(spec),
		name:         spec.Name,
		hostDirs:     hostDirs,
		egressHits:   egressHits,
	}

	for _, ps := range spec.Ports {
		closer, info, err := publishOn(vm, ps)
		if err != nil {
			_ = vm.Close()
			closeHostDirs()
			releaseOnError()
			return RuntimeStatus{}, err
		}
		ins.published = append(ins.published, livePort{info: info, closer: closer})
	}
	// An OCI image's ENTRYPOINT/CMD is its program. Start it once now, with
	// the image's user, environment and working directory; the guest stays
	// alive afterwards so the terminal can attach to it or open a shell.
	if snap == nil {
		ins.workload = startStartupWorkload(ctx, vm)
	}
	ins.usage = startUsageTracker(vm)

	m.mu.Lock()
	// Stop and Start of the same ID are serialized by busy; another caller
	// cannot have installed an instance in between.
	m.live[spec.ID] = ins
	m.mu.Unlock()
	return statusOf(spec.ID, ins), nil
}

func specNetworkIDs(spec MachineSpec) []string {
	var out []string
	if spec.NetworkID != "" {
		out = append(out, spec.NetworkID)
	}
	for _, extra := range spec.ExtraNetworks {
		out = append(out, extra.NetworkID)
	}
	return out
}

func (m *Manager) checkMemberConflict(spec MachineSpec) error {
	mine := specNetworkIDs(spec)
	if len(mine) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, ins := range m.live {
		if id == spec.ID || !strings.EqualFold(ins.name, spec.Name) {
			continue
		}
		for _, nid := range mine {
			for _, other := range ins.networkIDs {
				if nid == other {
					return fmt.Errorf("网络 %s 中已有名为 %s 的实例；请更换名称或网络", nid, spec.Name)
				}
			}
		}
	}
	return nil
}

func validateEgressList(rules []EgressRule) error {
	for i, r := range rules {
		if err := ValidateEgressRule(r); err != nil {
			return fmt.Errorf("出站规则 #%d：%w", i+1, err)
		}
	}
	return nil
}

func validatePortList(ports []PortSpec) error {
	for i, p := range ports {
		if err := ValidatePortSpec(p); err != nil {
			return fmt.Errorf("端口映射 #%d：%w", i+1, err)
		}
	}
	return nil
}

func validateMountList(mounts []MountSpec) error {
	seen := map[string]bool{}
	for i, mt := range mounts {
		if err := ValidateMountSpec(mt); err != nil {
			return fmt.Errorf("文件夹映射 #%d：%w", i+1, err)
		}
		clean := path.Clean(strings.TrimSpace(mt.GuestPath))
		if seen[clean] {
			return fmt.Errorf("文件夹映射 #%d：Linux 内路径 %s 已被另一个映射使用", i+1, clean)
		}
		seen[clean] = true
	}
	return nil
}

// openMountDirs opens host directories for a booting machine. On failure it
// closes every directory opened so far, so a failed start leaks no handles.
func openMountDirs(specs []MountSpec) (mounts []golinux.Mount, dirs []*golinux.HostDir, err error) {
	closeAll := func() {
		for i := len(dirs) - 1; i >= 0; i-- {
			_ = dirs[i].Close()
		}
	}
	for _, ms := range specs {
		hostPath := strings.Trim(strings.TrimSpace(ms.HostPath), `"`)
		dir, err := golinux.OpenHostDir(hostPath)
		if err != nil {
			closeAll()
			return nil, nil, fmt.Errorf("打开宿主文件夹 %s 失败: %w", hostPath, err)
		}
		dirs = append(dirs, dir)
		uid, gid, setOwner, err := ParseMountOwner(ms.Owner)
		if err != nil {
			closeAll()
			return nil, nil, fmt.Errorf("文件夹映射 %s 的 guest 属主无效: %w", ms.GuestPath, err)
		}
		var owner *golinux.MountOwner
		if setOwner {
			owner = &golinux.MountOwner{UID: uid, GID: gid}
		}
		mounts = append(mounts, golinux.Mount{
			Path:     strings.TrimSpace(ms.GuestPath),
			FS:       dir,
			ReadOnly: ms.ReadOnly,
			Owner:    owner,
		})
	}
	return mounts, dirs, nil
}

func parseJIT(s string) (golinux.JIT, error) {
	return parseJITFor(s, runtime.GOOS, runtime.GOARCH)
}

// parseJITFor resolves a machine's JIT setting. The empty setting is
// "auto": BasicBlock JIT where go-linux supports it (arm64 Linux/macOS,
// where CPU-bound guest code runs several times faster than the
// interpreter) and the interpreter everywhere else. An explicit "no"
// always interprets, for hosts that must not map executable memory.
func parseJITFor(s, goos, goarch string) (golinux.JIT, error) {
	switch s {
	case "", "auto":
		if goarch == "arm64" && (goos == "linux" || goos == "darwin") {
			return golinux.BasicBlockJIT, nil
		}
		return golinux.NoJIT, nil
	case "no":
		return golinux.NoJIT, nil
	case "region":
		return golinux.RegionJIT, nil
	case "basic":
		return golinux.BasicBlockJIT, nil
	default:
		return golinux.NoJIT, fmt.Errorf("未知的 JIT 模式 %q", s)
	}
}

func cloneEgressRules(rules []EgressRule) []EgressRule {
	if len(rules) == 0 {
		return nil
	}
	out := make([]EgressRule, len(rules))
	for i, r := range rules {
		r.Ports = append([]int(nil), r.Ports...)
		out[i] = r
	}
	return out
}

// EffectiveEgress returns the complete outbound policy for an instance in a
// network: its network's overall rules followed by its own instance rules.
// Both scopes use the same semantics—deny always wins, otherwise any allow
// permits the destination—so a network rule applies to every member and can
// also veto an instance-level allow. The inputs are never modified.
func EffectiveEgress(networkRules, instanceRules []EgressRule) []EgressRule {
	out := make([]EgressRule, 0, len(networkRules)+len(instanceRules))
	out = append(out, cloneEgressRules(networkRules)...)
	out = append(out, cloneEgressRules(instanceRules)...)
	if len(out) == 0 {
		return nil
	}
	return out
}

// ConfigureNetworkEgress installs (or replaces) the network-wide outbound
// firewall used by subsequent instance starts on networkID. Passing no rules
// clears it. Running instances keep their current policy until restarted.
func (m *Manager) ConfigureNetworkEgress(networkID string, rules []EgressRule) error {
	networkID = strings.TrimSpace(networkID)
	if networkID == "" {
		return errors.New("网络 ID 不能为空")
	}
	if err := validateEgressList(rules); err != nil {
		return err
	}
	cloned := cloneEgressRules(rules)
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(cloned) == 0 {
		delete(m.networkEgress, networkID)
	} else {
		m.networkEgress[networkID] = cloned
	}
	return nil
}

func (m *Manager) effectiveEgress(networkID string, instanceRules []EgressRule) []EgressRule {
	m.mu.Lock()
	networkRules := cloneEgressRules(m.networkEgress[networkID])
	m.mu.Unlock()
	return EffectiveEgress(networkRules, instanceRules)
}

// effectiveEgressAll merges the egress rules of every network the
// instance belongs to (primary first), then its own rules.
func (m *Manager) effectiveEgressAll(spec MachineSpec) []EgressRule {
	var networkRules []EgressRule
	m.mu.Lock()
	networkRules = append(networkRules, cloneEgressRules(m.networkEgress[spec.NetworkID])...)
	for _, extra := range spec.ExtraNetworks {
		networkRules = append(networkRules, cloneEgressRules(m.networkEgress[extra.NetworkID])...)
	}
	m.mu.Unlock()
	return EffectiveEgress(networkRules, spec.Egress)
}

// EgressHits returns per-rule hit counts for a running instance,
// keyed by rule ID. Nil when the instance is not running.
func (m *Manager) EgressHits(id string) map[string]uint64 {
	m.mu.Lock()
	ins := m.live[id]
	m.mu.Unlock()
	if ins == nil || len(ins.egressHits) == 0 {
		return nil
	}
	out := make(map[string]uint64, len(ins.egressHits))
	for ruleID, hits := range ins.egressHits {
		out[ruleID] = hits()
	}
	return out
}

// buildEgress turns Vessel's serialisable rules into go-linux policies.
func buildEgress(rules []EgressRule) ([]*golinuxnet.AllowPolicy, []*golinuxnet.DenyPolicy, map[string]func() uint64) {
	hits := map[string]func() uint64{}
	var allow []*golinuxnet.AllowPolicy
	var deny []*golinuxnet.DenyPolicy
	for _, r := range rules {
		host := strings.TrimSpace(r.Host)
		if host == "" {
			continue
		}
		if r.Effect == "deny" {
			d := golinuxnet.Deny(host)
			if len(r.Ports) > 0 {
				d = d.Port(r.Ports...)
			}
			deny = append(deny, d)
			if r.ID != "" {
				hits[r.ID] = d.Hits
			}
			continue
		}
		var a *golinuxnet.AllowPolicy
		if host == "*" {
			a = golinuxnet.AllowAll()
		} else {
			a = golinuxnet.Allow(host)
		}
		if len(r.Ports) > 0 {
			a = a.Port(r.Ports...)
		}
		if r.AllowPrivate {
			a = a.AllowPrivateIP()
		}
		allow = append(allow, a)
		if r.ID != "" {
			hits[r.ID] = a.Hits
		}
	}
	return allow, deny, hits
}

func (m *Manager) networkFor(id string) *golinux.Network {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.networks[id]
	if n == nil {
		n = &golinux.Network{}
		m.networks[id] = n
	}
	return n
}

func (m *Manager) openImage(ctx context.Context, spec MachineSpec) (golinux.Image, func() error, error) {
	if strings.TrimSpace(spec.ImageFile) != "" {
		f, err := os.Open(spec.ImageFile)
		if err != nil {
			return nil, nil, fmt.Errorf("打开本地镜像失败: %w", err)
		}
		img, err := oci.Read(f)
		if err != nil {
			_ = f.Close()
			return nil, nil, fmt.Errorf("读取本地镜像失败: %w", err)
		}
		return img, func() error {
			_ = img.Close()
			return f.Close()
		}, nil
	}
	ref := strings.TrimSpace(spec.ImageRef)
	if ref == "" {
		return nil, nil, nil
	}
	img, err := m.openCachedOrPullImage(ctx, ref)
	if err != nil {
		return nil, nil, fmt.Errorf("拉取镜像 %s 失败: %w", ref, err)
	}
	return img, img.Close, nil
}

func publishOn(vm *golinux.Machine, ps PortSpec) (interface{ Close() error }, PublishedPortInfo, error) {
	if ps.HostIP == "" {
		ps.HostIP = "127.0.0.1"
	}
	if ps.Proto == "" {
		ps.Proto = "tcp"
	}
	hostAddr := stdnet.JoinHostPort(ps.HostIP, strconv.Itoa(ps.HostPort))
	guestAddr := stdnet.JoinHostPort("127.0.0.1", strconv.Itoa(ps.GuestPort))
	p, err := vm.Publish(ps.Proto, hostAddr, guestAddr)
	if err != nil {
		return nil, PublishedPortInfo{}, fmt.Errorf("发布端口 %s → %d/%s 失败: %w", hostAddr, ps.GuestPort, ps.Proto, err)
	}
	info := PublishedPortInfo{
		PortID:    ps.ID,
		Proto:     ps.Proto,
		HostAddr:  p.Addr().String(),
		GuestPort: ps.GuestPort,
	}
	return p, info, nil
}

func statusOf(id string, ins *instance) RuntimeStatus {
	st := RuntimeStatus{
		MachineID:    id,
		Running:      true,
		BootedAt:     ins.bootedAt,
		BootDuration: ins.bootDuration,
	}
	for _, p := range ins.published {
		st.Published = append(st.Published, p.info)
	}
	if ins.workload != nil {
		st.Startup = ins.workload.status()
	}
	if ins.usage != nil {
		st.Usage = ins.usage.status()
	}
	return st
}

// Stop closes an instance's kernel, files and published sockets. Stopping
// an already stopped instance is a no-op.
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	ins := m.live[id]
	if ins != nil {
		delete(m.live, id)
	}
	m.mu.Unlock()
	if ins == nil {
		return nil
	}
	var errs []error
	// Stop sampling first so no guest command runs while the kernel closes.
	if ins.usage != nil {
		ins.usage.stop()
	}
	if err := ins.vm.Close(); err != nil {
		errs = append(errs, err)
	}
	for i := len(ins.hostDirs) - 1; i >= 0; i-- {
		if err := ins.hostDirs[i].Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if ins.releaseImage != nil {
		if err := ins.releaseImage(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Shutdown stops every running instance.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.live))
	for id := range m.live {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Stop(id)
	}
}

// Running reports whether id currently has a live kernel.
func (m *Manager) Running(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.live[id]
	return ok
}

// Status returns a snapshot of an instance's live state.
func (m *Manager) Status(id string) RuntimeStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	ins := m.live[id]
	if ins == nil {
		return RuntimeStatus{MachineID: id}
	}
	return statusOf(id, ins)
}

// Exec runs command with /bin/sh -c inside a live instance. A zero exit code
// is not an error; non-zero exit codes are reported in ExecResult.
func (m *Manager) Exec(ctx context.Context, id, command string) (ExecResult, error) {
	if strings.TrimSpace(command) == "" {
		return ExecResult{}, errors.New("命令不能为空")
	}
	m.mu.Lock()
	ins := m.live[id]
	m.mu.Unlock()
	if ins == nil {
		return ExecResult{}, ErrNotRunning
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
	}
	started := time.Now()
	res, err := ins.vm.Exec(ctx, "/bin/sh", "-c", command)
	out := ExecResult{
		Stdout:    res.Stdout,
		Stderr:    res.Stderr,
		ExitCode:  res.ExitCode,
		Duration:  time.Since(started),
		Truncated: errors.Is(err, golinux.ErrOutputLimit),
	}
	if err != nil {
		return out, err
	}
	return out, nil
}

// PublishPort opens one more host socket in a running instance.
func (m *Manager) PublishPort(id string, ps PortSpec) (PublishedPortInfo, error) {
	if err := ValidatePortSpec(ps); err != nil {
		return PublishedPortInfo{}, err
	}
	m.mu.Lock()
	ins := m.live[id]
	m.mu.Unlock()
	if ins == nil {
		return PublishedPortInfo{}, ErrNotRunning
	}
	closer, info, err := publishOn(ins.vm, ps)
	if err != nil {
		return PublishedPortInfo{}, err
	}
	m.mu.Lock()
	if m.live[id] != ins {
		m.mu.Unlock()
		_ = closer.Close()
		return PublishedPortInfo{}, ErrNotRunning
	}
	for _, p := range ins.published {
		if p.info.PortID == ps.ID {
			m.mu.Unlock()
			_ = closer.Close()
			return PublishedPortInfo{}, errors.New("端口映射 ID 已存在")
		}
	}
	ins.published = append(ins.published, livePort{info: info, closer: closer})
	m.mu.Unlock()
	return info, nil
}

// UnpublishPort closes one live port mapping. Unknown ids are ignored.
func (m *Manager) UnpublishPort(id, portID string) error {
	m.mu.Lock()
	ins := m.live[id]
	if ins == nil {
		m.mu.Unlock()
		return nil
	}
	var closer interface{ Close() error }
	for i, p := range ins.published {
		if p.info.PortID == portID {
			closer = p.closer
			ins.published = append(ins.published[:i], ins.published[i+1:]...)
			break
		}
	}
	m.mu.Unlock()
	if closer != nil {
		return closer.Close()
	}
	return nil
}

// BootedAt returns the zero time for a stopped instance. It is a small
// convenience wrapper around Status for the overview.
func (m *Manager) BootedAt(id string) time.Time { return m.Status(id).BootedAt }
