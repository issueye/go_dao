// Package core contains Vessel's Linux runtime orchestration, persisted
// workspace model and portable packaging helpers. It does not depend on the
// desktop UI.
package core

import (
	"strings"
	"time"
)

const AppName = "Vessel"

// AppVersion is the release version. Development builds report the default;
// release builds override it with
// -ldflags "-X vessel/internal/core.AppVersion=<version>"
// (mygo build takes it through MYGO_LDFLAGS). Keep the default in sync with
// mygo.json and CHANGELOG.md when cutting a release.
var AppVersion = "0.2.0"

const (
	// DefaultNetworkID is the built-in private network every new instance
	// joins unless another choice is made.
	DefaultNetworkID = "default"

	// DefaultMCPPort is the loopback port of Vessel's built-in MCP endpoint.
	// It is deliberately uncommon so a fresh workspace rarely collides with
	// another local service.
	DefaultMCPPort = 47821

	// DefaultSkin is Bowel's default "paper" (纸墨) skin, the workspace's
	// appearance until another built-in skin is chosen.
	DefaultSkin = "paper"

	StateVersion = 5

	KindImage    = "image"
	KindSnapshot = "snapshot"
	KindRuntime  = "runtime"
	KindFile     = "file"
)

// State is everything Vessel remembers between launches. Live machine
// state (memory, processes and published sockets) deliberately lives only in
// the Manager; a stopped instance is described by its MachineSpec.
type State struct {
	Version    int    `json:"version"`
	Appearance string `json:"appearance"`
	// Skin is the built-in appearance pack the interface is drawn in
	// (Bowel's paper, broadsheet, phosphor, ...). Empty or unknown ids
	// normalize to paper. A single-palette skin decides its own light/dark
	// appearance; Appearance remains the preference for two-palette skins.
	Skin string `json:"skin"`
	// Registry is the optional Docker Hub pull/mirror address passed to
	// oci.Pull. Empty uses the official registry-1.docker.io endpoint.
	Registry  string `json:"registry,omitempty"`
	AutoStart bool   `json:"autoStart,omitempty"`
	// DisableUpdateCheck turns off the startup check for a newer
	// GitHub release. The check only notifies; it never downloads.
	DisableUpdateCheck bool          `json:"disableUpdateCheck,omitempty"`
	MCP                MCPSettings   `json:"mcp"`
	Machines           []MachineSpec `json:"machines"`
	Networks           []NetworkSpec `json:"networks"`
	Artifacts          []Artifact    `json:"artifacts"`
	Activity           []Activity    `json:"activity"`
	BuildRecipes       []BuildRecipe `json:"buildRecipes,omitempty"`
	BuildRecords       []BuildRecord `json:"buildRecords,omitempty"`
}

// MCPSettings controls the built-in, loopback-only Model Context Protocol
// server. Existing workspaces are migrated with it enabled on DefaultMCPPort;
// Vessel only serves the port while the desktop application is running.
type MCPSettings struct {
	Enabled     bool   `json:"enabled"`
	Port        int    `json:"port"`
	RequireAuth bool   `json:"requireAuth,omitempty"`
	Token       string `json:"token,omitempty"`
	ReadOnly    bool   `json:"readOnly,omitempty"`
}

// MachineSpec is the durable description of a Linux instance.
type MachineSpec struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	ImageRef   string   `json:"imageRef,omitempty"`
	ImageFile  string   `json:"imageFile,omitempty"`
	ImageLabel string   `json:"imageLabel,omitempty"`
	MemoryMB   int      `json:"memoryMB"`
	JIT        string   `json:"jit,omitempty"`
	NetworkID  string   `json:"networkId,omitempty"`
	IPAddress  string   `json:"ipAddress,omitempty"`
	Aliases    []string `json:"aliases,omitempty"`
	// ExtraNetworks are additional internal networks beyond the
	// primary NetworkID. The guest keeps one interface; each
	// attachment adds name resolution, peer reachability and an
	// eth0 alias address.
	ExtraNetworks []NetworkAttachment `json:"extraNetworks,omitempty"`
	Env           []string            `json:"env,omitempty"`
	Egress        []EgressRule        `json:"egress,omitempty"`
	Ports         []PortSpec          `json:"ports,omitempty"`
	Mounts        []MountSpec         `json:"mounts,omitempty"`
	// RestartPolicy: "" or "never" (default), "on-failure" (restart
	// after unexpected stop or failed health checks), "always".
	RestartPolicy string       `json:"restartPolicy,omitempty"`
	AutoStart     bool         `json:"autoStart,omitempty"`
	HealthCheck   *HealthCheck `json:"healthCheck,omitempty"`
	// Display offers the guest a framebuffer (/dev/fb0) and evdev
	// keyboard/mouse/tablet for the desktop tab. Nil or disabled
	// offers neither, as before. Takes effect at instance start.
	Display   *DisplaySpec `json:"display,omitempty"`
	CreatedAt time.Time    `json:"createdAt"`
}

// NetworkAttachment is one additional network membership.
type NetworkAttachment struct {
	NetworkID string   `json:"networkId"`
	IPAddress string   `json:"ipAddress,omitempty"`
	Aliases   []string `json:"aliases,omitempty"`
}

// HealthCheck is a guest command run periodically while the instance
// runs; Retries consecutive non-zero exits mark it unhealthy.
type HealthCheck struct {
	Command     string `json:"command"`
	IntervalSec int    `json:"intervalSec,omitempty"`
	Retries     int    `json:"retries,omitempty"`
}

// DisplaySpec is the instance's framebuffer/input offer. Width and
// Height are the size wanted when a guest program first opens
// /dev/fb0; zero selects the default 1024x768. The kernel fits the
// size to at most 1M pixels.
type DisplaySpec struct {
	Enabled bool `json:"enabled"`
	Width   int  `json:"width,omitempty"`
	Height  int  `json:"height,omitempty"`
}

// DisplayEnabled reports whether the instance offers a display.
func (m *MachineSpec) DisplayEnabled() bool {
	return m != nil && m.Display != nil && m.Display.Enabled
}

// DisplaySize returns the wanted framebuffer size with defaults.
func (m *MachineSpec) DisplaySize() (int, int) {
	if m == nil || m.Display == nil || m.Display.Width <= 0 || m.Display.Height <= 0 {
		return 1024, 768
	}
	return m.Display.Width, m.Display.Height
}

// HealthInterval returns the probe interval with defaults applied.
func (h *HealthCheck) HealthInterval() time.Duration {
	if h == nil || h.IntervalSec < 5 {
		return 30 * time.Second
	}
	return time.Duration(h.IntervalSec) * time.Second
}

// HealthRetries returns the failure threshold with defaults applied.
func (h *HealthCheck) HealthRetries() int {
	if h == nil || h.Retries < 1 {
		return 3
	}
	return h.Retries
}

// ImageText is the human-facing name of the machine's root file system.
func (m MachineSpec) ImageText() string {
	switch {
	case m.ImageRef != "":
		return m.ImageRef
	case m.ImageLabel != "":
		return m.ImageLabel
	case m.ImageFile != "":
		return "导入的镜像"
	default:
		return "go-linux 基础系统"
	}
}

// BuildRecipe is an editable Vesselfile and its build settings.
type BuildRecipe struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Vesselfile   string            `json:"vesselfile"`
	ContextDir   string            `json:"contextDir,omitempty"`
	Args         map[string]string `json:"args,omitempty"`
	AllowNetwork bool              `json:"allowNetwork,omitempty"`
	NoCache      bool              `json:"noCache,omitempty"`
	MemoryMB     int               `json:"memoryMB,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
	LastBuildID  string            `json:"lastBuildId,omitempty"`
}

// BuildRecord is one immutable build attempt. ImageFile is set only when
// Status is "success"; failed records keep their log for diagnostics.
type BuildRecord struct {
	ID          string                `json:"id"`
	RecipeID    string                `json:"recipeId"`
	Status      string                `json:"status"` // success | failed
	Step        int                   `json:"step,omitempty"`
	Error       string                `json:"error,omitempty"`
	CreatedAt   time.Time             `json:"createdAt"`
	FinishedAt  time.Time             `json:"finishedAt"`
	ImageFile   string                `json:"imageFile,omitempty"`
	ImageDigest string                `json:"imageDigest,omitempty"`
	ImageSize   int64                 `json:"imageSize,omitempty"`
	Log         string                `json:"log,omitempty"`
	Config      VesselfileImageConfig `json:"config"`
}

// EgressRule is one host/port policy. Effect is "allow" or "deny".
type EgressRule struct {
	ID           string `json:"id"`
	Effect       string `json:"effect"`
	Host         string `json:"host"`
	Ports        []int  `json:"ports,omitempty"`
	AllowPrivate bool   `json:"allowPrivate,omitempty"`
}

// PortSpec maps a host address to a TCP or UDP port of the instance.
type PortSpec struct {
	ID        string `json:"id"`
	Proto     string `json:"proto"`
	HostIP    string `json:"hostIP"`
	HostPort  int    `json:"hostPort"`
	GuestPort int    `json:"guestPort"`
}

// MountSpec maps one directory of the host into the guest at GuestPath.
// HostPath is an absolute path on the machine running Vessel and is local to
// that machine; runtime packs do not carry host mounts.
type MountSpec struct {
	ID        string `json:"id"`
	HostPath  string `json:"hostPath"`
	GuestPath string `json:"guestPath"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
	// Owner is the guest-side UID:GID every file of the mount reports.
	// Empty keeps go-linux's default 1000:1000.
	Owner string `json:"owner,omitempty"`
}

// NetworkSpec names a group of instances that can reach each other by name.
type NetworkSpec struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Subnet      string `json:"subnet,omitempty"`
	Description string `json:"description,omitempty"`
	// Egress is the network-wide outbound firewall. It is combined with
	// each member's own Egress rules when that instance starts: any deny
	// wins, otherwise an allow from either scope permits the destination.
	Egress    []EgressRule `json:"egress,omitempty"`
	CreatedAt time.Time    `json:"createdAt"`
}

// Artifact is a file Vessel wrote into its artifacts directory.
type Artifact struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	Source    string    `json:"source"`
	MachineID string    `json:"machineId,omitempty"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Activity is a short human-readable record of something that happened.
type Activity struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
	Detail  string    `json:"detail,omitempty"`
}

// ImageInfo is a converted image in Vessel's local cache.
type ImageInfo struct {
	ID         string
	References []string
	Size       int64
	Converted  time.Time
}

// DisplayName picks the friendliest reference for a cached image.
func (i ImageInfo) DisplayName() string {
	if len(i.References) > 0 {
		return i.References[0]
	}
	return "sha256:" + shortID(i.ID, 12)
}

// RuntimeStatus reports the live state of one instance.
type RuntimeStatus struct {
	MachineID    string
	Running      bool
	BootedAt     time.Time
	BootDuration time.Duration
	Published    []PublishedPortInfo
	// Startup is the image ENTRYPOINT/CMD Vessel started for this instance.
	// It is nil for an image that defines neither.
	Startup *StartupStatus
	// Usage is the latest live resource sample of a running instance. Nil
	// briefly while the first sample is collected and for stopped instances.
	Usage *InstanceUsage
}

// StartupStatus reports the program Vessel ran automatically from an OCI
// image's ENTRYPOINT and CMD when the instance started. Vessel keeps the
// instance usable as an interactive shell after it exits; Output holds the
// captured terminal output, trimmed to the most recent bytes when large.
type StartupStatus struct {
	Command    []string
	Running    bool
	ExitCode   int
	Output     string
	StartedAt  time.Time
	FinishedAt time.Time
}

// PublishedPortInfo is a live host socket carrying a guest port.
type PublishedPortInfo struct {
	PortID    string
	Proto     string
	HostAddr  string
	GuestPort int
}

// Endpoint returns a compact host-facing endpoint such as 127.0.0.1:8080.
func (p PublishedPortInfo) Endpoint() string {
	if p.HostAddr != "" {
		return p.HostAddr
	}
	return "—"
}

// ExecResult is the outcome of one command run inside an instance.
type ExecResult struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	Duration  time.Duration
	Truncated bool
}

// EgressSummary is used in instance and network views.
func EgressSummary(rules []EgressRule) string {
	if len(rules) == 0 {
		return "仅内部网络 · 无外网出口"
	}
	allows, denies := 0, 0
	for _, r := range rules {
		if r.Effect == "deny" {
			denies++
		} else {
			allows++
		}
	}
	var parts []string
	if allows > 0 {
		parts = append(parts, plural(allows, "条允许规则", "条允许规则"))
	}
	if denies > 0 {
		parts = append(parts, plural(denies, "条拒绝规则", "条拒绝规则"))
	}
	return strings.Join(parts, " · ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func shortID(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// NetworkIDs returns every network the instance belongs to, primary first.
func (m *MachineSpec) NetworkIDs() []string {
	var out []string
	if m.NetworkID != "" {
		out = append(out, m.NetworkID)
	}
	for _, extra := range m.ExtraNetworks {
		out = append(out, extra.NetworkID)
	}
	return out
}

// IPInNetwork returns the instance's address in networkID, or "".
func (m *MachineSpec) IPInNetwork(networkID string) string {
	if m.NetworkID == networkID {
		return m.IPAddress
	}
	for _, extra := range m.ExtraNetworks {
		if extra.NetworkID == networkID {
			return extra.IPAddress
		}
	}
	return ""
}

// InNetwork reports membership in networkID (primary or extra).
func (m *MachineSpec) InNetwork(networkID string) bool {
	for _, id := range m.NetworkIDs() {
		if id == networkID {
			return true
		}
	}
	return false
}
