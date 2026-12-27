package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"vessel/internal/core"
	"vessel/internal/mcp"
)

var errUIUnavailable = errors.New("Vessel 正在关闭，无法执行此操作")

// mcpBackend adapts the desktop app's workspace and runtime manager to MCP
// tools. Workspace state is only read or changed inside onUI, exactly like a
// click in the desktop UI. Long operations (boot, exec, pulls, builds) run on
// the HTTP handler goroutine and never occupy the UI thread.
type mcpBackend struct {
	app *app
}

func (b *mcpBackend) onUI(fn func()) error {
	if !b.app.runOnUI(fn) {
		return errUIUnavailable
	}
	return nil
}

// runOnUI is the synchronous counterpart of postUI. It reports whether fn ran
// before the native loop accepted and drained it.
func (a *app) runOnUI(fn func()) bool {
	ran := false
	run := func() {
		ran = true
		fn()
	}
	if a.runUI != nil {
		a.runUI(run)
	} else {
		run()
	}
	return ran
}

func mcpTimeout(ctx context.Context, fallback time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, fallback)
}

func decodeMCPArgs[T any](ctx context.Context, raw json.RawMessage, fn func(context.Context, *T) (any, error)) (any, error) {
	args, err := mcp.DecodeArgs[T](raw)
	if err != nil {
		return nil, err
	}
	return fn(ctx, &args)
}

type mcpEgressView struct {
	ID           string `json:"id"`
	Effect       string `json:"effect"`
	Host         string `json:"host"`
	Ports        []int  `json:"ports"`
	AllowPrivate bool   `json:"allow_private"`
	Hits         uint64 `json:"hits"`
}

func egressView(rules []core.EgressRule) []mcpEgressView {
	return egressViewHits(rules, nil)
}

func egressViewHits(rules []core.EgressRule, hits map[string]uint64) []mcpEgressView {
	out := make([]mcpEgressView, 0, len(rules))
	for _, r := range rules {
		ports := append([]int{}, r.Ports...)
		out = append(out, mcpEgressView{
			ID: r.ID, Effect: r.Effect, Host: r.Host, Ports: ports, AllowPrivate: r.AllowPrivate, Hits: hits[r.ID],
		})
	}
	return out
}

type mcpPortView struct {
	ID           string `json:"id"`
	Proto        string `json:"proto"`
	HostIP       string `json:"host_ip"`
	HostPort     int    `json:"host_port"`
	GuestPort    int    `json:"guest_port"`
	LiveEndpoint string `json:"live_endpoint,omitempty"`
}

type mcpMountView struct {
	ID        string `json:"id"`
	HostPath  string `json:"host_path"`
	GuestPath string `json:"guest_path"`
	ReadOnly  bool   `json:"read_only"`
	Owner     string `json:"owner,omitempty"`
}

type mcpPublishedView struct {
	PortID    string `json:"port_id"`
	Proto     string `json:"proto"`
	HostAddr  string `json:"host_addr"`
	GuestPort int    `json:"guest_port"`
}

type mcpStartupView struct {
	Command    []string   `json:"command"`
	Running    bool       `json:"running"`
	ExitCode   int        `json:"exit_code"`
	Output     string     `json:"output"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type mcpUsageView struct {
	SampledAt        time.Time `json:"sampled_at"`
	CPUPercent       float64   `json:"cpu_percent"`
	MemoryUsedBytes  uint64    `json:"memory_used_bytes"`
	MemoryTotalBytes uint64    `json:"memory_total_bytes"`
	MemoryPercent    float64   `json:"memory_percent"`
	DiskUsedBytes    uint64    `json:"disk_used_bytes"`
	DiskTotalBytes   uint64    `json:"disk_total_bytes"`
	DiskPercent      float64   `json:"disk_percent"`
}

type mcpRuntimeView struct {
	BootedAt       *time.Time         `json:"booted_at,omitempty"`
	BootDurationMS int64              `json:"boot_duration_ms,omitempty"`
	Published      []mcpPublishedView `json:"published"`
	Startup        *mcpStartupView    `json:"startup,omitempty"`
	Usage          *mcpUsageView      `json:"usage,omitempty"`
}

type mcpInstanceView struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Image           string                `json:"image"`
	ImageRef        string                `json:"image_ref"`
	ImageFile       string                `json:"image_file"`
	ImageLabel      string                `json:"image_label"`
	MemoryMB        int                   `json:"memory_mb"`
	JIT             string                `json:"jit"`
	NetworkID       string                `json:"network_id"`
	NetworkName     string                `json:"network_name"`
	IPAddress       string                `json:"ip_address"`
	Aliases         []string              `json:"aliases"`
	ExtraNetworks   []mcpExtraNetworkView `json:"extra_networks"`
	Env             []string              `json:"env"`
	Egress          []mcpEgressView       `json:"egress"`
	EffectiveEgress []mcpEgressView       `json:"effective_egress"`
	Ports           []mcpPortView         `json:"ports"`
	Mounts          []mcpMountView        `json:"mounts"`
	CreatedAt       time.Time             `json:"created_at"`
	Running         bool                  `json:"running"`
	Busy            bool                  `json:"busy"`
	RestartRequired bool                  `json:"restart_required"`
	Runtime         mcpRuntimeView        `json:"runtime"`
}

type mcpExtraNetworkView struct {
	NetworkID   string   `json:"network_id"`
	NetworkName string   `json:"network_name"`
	IPAddress   string   `json:"ip_address"`
	Aliases     []string `json:"aliases"`
}

type mcpNetworkMemberView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IPAddress string `json:"ip_address"`
	Running   bool   `json:"running"`
}

type mcpNetworkView struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Subnet      string                 `json:"subnet"`
	Description string                 `json:"description"`
	Egress      []mcpEgressView        `json:"egress"`
	Members     []mcpNetworkMemberView `json:"members"`
	CreatedAt   time.Time              `json:"created_at"`
}

type mcpImageView struct {
	ID         string    `json:"id"`
	References []string  `json:"references"`
	Display    string    `json:"display_name"`
	SizeBytes  int64     `json:"size_bytes"`
	Converted  time.Time `json:"converted_at"`
}

type mcpArtifactView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Path      string    `json:"path"`
	SizeBytes int64     `json:"size_bytes"`
	Source    string    `json:"source"`
	MachineID string    `json:"machine_id"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	Exists    bool      `json:"exists"`
}

func mcpJITLabel(jit string) string {
	if jit == "" {
		return "auto"
	}
	return jit
}

func (a *app) instanceViewOnUI(m *core.MachineSpec) mcpInstanceView {
	st := a.engine.Status(m.ID)
	runtime := mcpRuntimeView{Published: make([]mcpPublishedView, 0, len(st.Published))}
	liveEndpoint := map[string]string{}
	for _, p := range st.Published {
		runtime.Published = append(runtime.Published, mcpPublishedView{
			PortID: p.PortID, Proto: p.Proto, HostAddr: p.HostAddr, GuestPort: p.GuestPort,
		})
		liveEndpoint[p.PortID] = p.HostAddr
	}
	if !st.BootedAt.IsZero() {
		booted := st.BootedAt
		runtime.BootedAt = &booted
		runtime.BootDurationMS = st.BootDuration.Milliseconds()
	}
	if st.Startup != nil {
		sv := &mcpStartupView{
			Command: append([]string{}, st.Startup.Command...), Running: st.Startup.Running,
			ExitCode: st.Startup.ExitCode, Output: st.Startup.Output, StartedAt: st.Startup.StartedAt,
		}
		if !st.Startup.FinishedAt.IsZero() {
			finished := st.Startup.FinishedAt
			sv.FinishedAt = &finished
		}
		runtime.Startup = sv
	}
	if st.Usage != nil {
		runtime.Usage = &mcpUsageView{
			SampledAt: st.Usage.SampledAt, CPUPercent: st.Usage.CPUPercent,
			MemoryUsedBytes: st.Usage.MemoryUsedBytes, MemoryTotalBytes: st.Usage.MemoryTotalBytes,
			MemoryPercent: st.Usage.MemoryPercent, DiskUsedBytes: st.Usage.DiskUsedBytes,
			DiskTotalBytes: st.Usage.DiskTotalBytes, DiskPercent: st.Usage.DiskPercent,
		}
	}

	view := mcpInstanceView{
		ID: m.ID, Name: m.Name, Image: m.ImageText(), ImageRef: m.ImageRef, ImageFile: m.ImageFile,
		ImageLabel: m.ImageLabel, MemoryMB: m.MemoryMB, JIT: mcpJITLabel(m.JIT), NetworkID: m.NetworkID,
		IPAddress: m.IPAddress, Aliases: append([]string{}, m.Aliases...), Env: append([]string{}, m.Env...),
		Egress: egressViewHits(m.Egress, a.engine.EgressHits(m.ID)), EffectiveEgress: egressViewHits(a.effectiveEgress(m), a.engine.EgressHits(m.ID)),
		Ports: make([]mcpPortView, 0, len(m.Ports)), Mounts: make([]mcpMountView, 0, len(m.Mounts)),
		CreatedAt: m.CreatedAt, Running: st.Running, Busy: a.machineBusy(m.ID),
		RestartRequired: st.Running && a.dirty[m.ID], Runtime: runtime,
	}
	if n := a.state.FindNetwork(m.NetworkID); n != nil {
		view.NetworkName = n.Name
	}
	view.ExtraNetworks = []mcpExtraNetworkView{}
	for _, extra := range m.ExtraNetworks {
		ev := mcpExtraNetworkView{NetworkID: extra.NetworkID, IPAddress: extra.IPAddress,
			Aliases: append([]string{}, extra.Aliases...)}
		if n := a.state.FindNetwork(extra.NetworkID); n != nil {
			ev.NetworkName = n.Name
		}
		view.ExtraNetworks = append(view.ExtraNetworks, ev)
	}
	for _, p := range m.Ports {
		view.Ports = append(view.Ports, mcpPortView{
			ID: p.ID, Proto: p.Proto, HostIP: p.HostIP, HostPort: p.HostPort,
			GuestPort: p.GuestPort, LiveEndpoint: liveEndpoint[p.ID],
		})
	}
	for _, mt := range m.Mounts {
		view.Mounts = append(view.Mounts, mcpMountView{
			ID: mt.ID, HostPath: mt.HostPath, GuestPath: mt.GuestPath, ReadOnly: mt.ReadOnly, Owner: mt.Owner,
		})
	}
	return view
}

func (a *app) networkViewOnUI(n *core.NetworkSpec) mcpNetworkView {
	view := mcpNetworkView{
		ID: n.ID, Name: n.Name, Subnet: n.Subnet, Description: n.Description,
		Egress: egressView(n.Egress), Members: []mcpNetworkMemberView{}, CreatedAt: n.CreatedAt,
	}
	for i := range a.state.Machines {
		m := &a.state.Machines[i]
		if !m.InNetwork(n.ID) {
			continue
		}
		view.Members = append(view.Members, mcpNetworkMemberView{
			ID: m.ID, Name: m.Name, IPAddress: m.IPInNetwork(n.ID), Running: a.engine.Running(m.ID),
		})
	}
	return view
}

func mcpImageViewOf(info core.ImageInfo) mcpImageView {
	return mcpImageView{
		ID: info.ID, References: append([]string{}, info.References...), Display: info.DisplayName(),
		SizeBytes: info.Size, Converted: info.Converted,
	}
}

func mcpArtifactViewOf(art core.Artifact) mcpArtifactView {
	_, err := os.Stat(art.Path)
	return mcpArtifactView{
		ID: art.ID, Name: art.Name, Kind: art.Kind, Path: art.Path, SizeBytes: art.Size,
		Source: art.Source, MachineID: art.MachineID, Note: art.Note, CreatedAt: art.CreatedAt, Exists: err == nil,
	}
}
