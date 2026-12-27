package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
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

func schemaObject(required []string, properties map[string]any) map[string]any {
	s := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func propString(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func propStringEnum(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}

func propInt(description string, minimum, maximum int) map[string]any {
	return map[string]any{"type": "integer", "description": description, "minimum": minimum, "maximum": maximum}
}

func propBool(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func propStringArray(description string) map[string]any {
	return map[string]any{"type": "array", "description": description, "items": map[string]any{"type": "string"}}
}

func propIntArray(description string) map[string]any {
	return map[string]any{"type": "array", "description": description, "items": map[string]any{"type": "integer"}}
}

func readOnlyAnnotations() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true}
}

func resolveMachine(st *core.State, identifier string) (*core.MachineSpec, error) {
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

func resolveNetwork(st *core.State, identifier string) (*core.NetworkSpec, error) {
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

type mcpEgressView struct {
	ID           string `json:"id"`
	Effect       string `json:"effect"`
	Host         string `json:"host"`
	Ports        []int  `json:"ports"`
	AllowPrivate bool   `json:"allow_private"`
}

func egressView(rules []core.EgressRule) []mcpEgressView {
	out := make([]mcpEgressView, 0, len(rules))
	for _, r := range rules {
		ports := append([]int{}, r.Ports...)
		out = append(out, mcpEgressView{
			ID: r.ID, Effect: r.Effect, Host: r.Host, Ports: ports, AllowPrivate: r.AllowPrivate,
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
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Image           string          `json:"image"`
	ImageRef        string          `json:"image_ref"`
	ImageFile       string          `json:"image_file"`
	ImageLabel      string          `json:"image_label"`
	MemoryMB        int             `json:"memory_mb"`
	JIT             string          `json:"jit"`
	NetworkID       string          `json:"network_id"`
	NetworkName     string          `json:"network_name"`
	IPAddress       string          `json:"ip_address"`
	Aliases         []string        `json:"aliases"`
	Env             []string        `json:"env"`
	Egress          []mcpEgressView `json:"egress"`
	EffectiveEgress []mcpEgressView `json:"effective_egress"`
	Ports           []mcpPortView   `json:"ports"`
	Mounts          []mcpMountView  `json:"mounts"`
	CreatedAt       time.Time       `json:"created_at"`
	Running         bool            `json:"running"`
	Busy            bool            `json:"busy"`
	RestartRequired bool            `json:"restart_required"`
	Runtime         mcpRuntimeView  `json:"runtime"`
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
		Egress: egressView(m.Egress), EffectiveEgress: egressView(a.effectiveEgress(m)),
		Ports: make([]mcpPortView, 0, len(m.Ports)), Mounts: make([]mcpMountView, 0, len(m.Mounts)),
		CreatedAt: m.CreatedAt, Running: st.Running, Busy: a.machineBusy(m.ID),
		RestartRequired: st.Running && a.dirty[m.ID], Runtime: runtime,
	}
	if n := a.state.FindNetwork(m.NetworkID); n != nil {
		view.NetworkName = n.Name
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
		if m.NetworkID != n.ID {
			continue
		}
		view.Members = append(view.Members, mcpNetworkMemberView{
			ID: m.ID, Name: m.Name, IPAddress: m.IPAddress, Running: a.engine.Running(m.ID),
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
