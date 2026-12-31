package kernel

import (
	"encoding/binary"
	"sync"

	"github.com/goccy/linuxwasm2go/base"
)

// DisplayConfig offers the guest a framebuffer (/dev/fb0) and evdev
// input devices (keyboard, relative mouse, absolute pointer), the
// kernel's kwfb and kwinput drivers. The zero value offers neither:
// the probes answer ENODEV and the guest registers no such device,
// as before.
type DisplayConfig struct {
	// Enabled offers the devices.
	Enabled bool
	// Width and Height are the size wanted when a program first opens
	// /dev/fb0; the kernel fits it to its limits. Zero selects
	// 640x480.
	Width, Height int
}

// Frame is a copy of the guest's framebuffer at a moment: Height rows
// of Stride bytes in Format (a DRM fourcc, XRGB8888 or ARGB8888:
// 32-bit pixels, little endian B, G, R, X/A). A frame read while a
// program is mid-draw may be torn; there is no flush or vsync.
type Frame struct {
	Width, Height int
	Stride        int
	Format        uint32
	Pixels        []byte
}

// DRM fourccs of the formats kwfb attaches.
const (
	FormatXRGB8888 = 0x34325258 // "XR24"
	FormatARGB8888 = 0x34325241 // "AR24"
)

// Input device numbers, the bits of the open mask.
const (
	InputKeyboard = 0
	InputMouse    = 1
	InputTablet   = 2
)

// Linux input event types and codes the injection API uses.
const (
	evSyn = 0
	evKey = 1
	evRel = 2
	evAbs = 3

	relX     = 0
	relY     = 1
	relWheel = 8
	absX     = 0
	absY     = 1
	absMax   = 32767
)

// irqInput is the host interrupt line kwinput listens on.
const irqInput = 5

const maxQueuedInput = 4096

type inputEvent struct {
	device, typ, code uint16
	value             int32
}

// displayHost is the host side of kwfb and kwinput, following the
// semantics of unkernel's display.ts and input.ts. The kernel calls
// the hooks on its own goroutine; the injection and frame APIs may be
// called from any goroutine.
type displayHost struct {
	k   *Kernel
	cfg DisplayConfig

	mu sync.Mutex
	// Framebuffer attachment: pixels address in guest memory and mode,
	// zero while nothing has /dev/fb0 open.
	fbAddr            uint64
	fbWidth, fbHeight int
	fbStride          int
	fbFormat          uint32
	// Input: open mask reported by the kernel, queued events, and the
	// keys/buttons the guest saw pressed (so releases pair up and a
	// device closing releases them).
	mask          uint32
	queue         []inputEvent
	keys          map[uint16]bool
	buttons       map[uint16]bool
	tabletButtons map[uint16]bool
	abs           [2]int32
}

func newDisplayHost(k *Kernel, cfg DisplayConfig) *displayHost {
	if cfg.Width <= 0 {
		cfg.Width = 640
	}
	if cfg.Height <= 0 {
		cfg.Height = 480
	}
	return &displayHost{
		k: k, cfg: cfg, abs: [2]int32{-1, -1},
		keys: map[uint16]bool{}, buttons: map[uint16]bool{}, tabletButtons: map[uint16]bool{},
	}
}

// --- kwfb hooks (called by the kernel) ---

func (d *devices) Wasm_driver_fb_init(*base.Module) int64 {
	if !d.k.display.cfg.Enabled {
		return enodev
	}
	return 0
}

// Wasm_driver_fb_mode answers the size wanted at first open,
// width<<16|height; the kernel fits it to its limits.
func (d *devices) Wasm_driver_fb_mode(*base.Module) int32 {
	cfg := d.k.display.cfg
	w := min(max(cfg.Width, 1), 0xffff)
	h := min(max(cfg.Height, 1), 0xffff)
	return int32(w<<16 | h)
}

// Wasm_driver_fb_attach hands over the pixels (address in guest
// memory, mode), or 0 when the last user closed /dev/fb0. It answers
// the picture's physical size in mm, width<<16|height, 0 unknown.
func (d *devices) Wasm_driver_fb_attach(m *base.Module, pixels int64, width, height, stride, format int32) int32 {
	h := d.k.display
	h.mu.Lock()
	defer h.mu.Unlock()
	if pixels == 0 {
		h.fbAddr = 0
		return 0
	}
	addr := uint64(pixels)
	if (uint32(format) != FormatXRGB8888 && uint32(format) != FormatARGB8888) ||
		width <= 0 || height <= 0 || int64(stride) < int64(width)*4 || addr%4 != 0 ||
		addr > uint64(len(m.Memory)) || uint64(stride)*uint64(height) > uint64(len(m.Memory))-addr {
		// An unusable framebuffer: keep none rather than read outside
		// the guest's memory later.
		h.fbAddr = 0
		return 0
	}
	h.fbAddr = addr
	h.fbWidth, h.fbHeight = int(width), int(height)
	h.fbStride = int(stride)
	h.fbFormat = uint32(format)
	return 0
}

// Frame copies the current framebuffer, or reports none while nothing
// has /dev/fb0 open (or no display was offered).
func (k *Kernel) Frame() (Frame, bool) {
	h := k.display
	h.mu.Lock()
	addr, w, ht, stride, format := h.fbAddr, h.fbWidth, h.fbHeight, h.fbStride, h.fbFormat
	h.mu.Unlock()
	if addr == 0 || k.mod == nil {
		return Frame{}, false
	}
	mem := k.mod.Memory
	end := addr + uint64(stride)*uint64(ht)
	if end > uint64(len(mem)) {
		return Frame{}, false
	}
	pixels := make([]byte, stride*ht)
	copy(pixels, mem[addr:end])
	return Frame{Width: w, Height: ht, Stride: stride, Format: format, Pixels: pixels}, true
}

// --- kwinput hooks (called by the kernel) ---

func (d *devices) Wasm_driver_input_init(*base.Module) int64 {
	if !d.k.display.cfg.Enabled {
		return enodev
	}
	return 0
}

// Wasm_driver_input_read fills buf with up to max queued events, 12
// bytes each (u16 device, type, code, reserved; s32 value), and
// answers how many it wrote.
func (d *devices) Wasm_driver_input_read(m *base.Module, buf, max int64) int64 {
	h := d.k.display
	h.mu.Lock()
	defer h.mu.Unlock()
	n := min(int(max), len(h.queue))
	if n <= 0 || buf < 0 || uint64(buf)+uint64(n)*12 > uint64(len(m.Memory)) {
		return 0
	}
	out := m.Memory[uint64(buf):]
	for i, ev := range h.queue[:n] {
		b := out[i*12:]
		binary.LittleEndian.PutUint16(b, ev.device)
		binary.LittleEndian.PutUint16(b[2:], ev.typ)
		binary.LittleEndian.PutUint16(b[4:], ev.code)
		binary.LittleEndian.PutUint16(b[6:], 0)
		binary.LittleEndian.PutUint32(b[8:], uint32(ev.value))
	}
	h.queue = append(h.queue[:0], h.queue[n:]...)
	return int64(n)
}

// Wasm_driver_input_state reports which devices some program has
// open. A device that closed with keys or buttons down releases
// them, so the kernel's key state never sticks.
func (d *devices) Wasm_driver_input_state(_ *base.Module, mask int32) {
	h := d.k.display
	h.mu.Lock()
	closed := h.mask &^ uint32(mask)
	h.mask = uint32(mask)
	h.mu.Unlock()
	if closed&(1<<InputKeyboard) != 0 {
		h.releaseSet(InputKeyboard, h.keys)
	}
	if closed&(1<<InputMouse) != 0 {
		h.releaseSet(InputMouse, h.buttons)
	}
	if closed&(1<<InputTablet) != 0 {
		h.releaseSet(InputTablet, h.tabletButtons)
		h.mu.Lock()
		h.abs = [2]int32{-1, -1}
		h.mu.Unlock()
	}
}

// --- injection API (any goroutine) ---

// InputOpen is the mask of input devices some guest program has
// open: bits InputKeyboard, InputMouse, InputTablet. A press is
// delivered only while its device is open.
func (k *Kernel) InputOpen() uint32 {
	h := k.display
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mask
}

func (h *displayHost) open(device int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mask&(1<<device) != 0
}

// send queues events for one device plus SYN_REPORT and raises the
// input IRQ.
func (h *displayHost) send(device uint16, events ...inputEvent) bool {
	h.mu.Lock()
	if len(h.queue) >= maxQueuedInput {
		h.mu.Unlock()
		return false
	}
	for _, ev := range events {
		ev.device = device
		h.queue = append(h.queue, ev)
	}
	h.queue = append(h.queue, inputEvent{device: device, typ: evSyn})
	h.mu.Unlock()
	h.k.raiseIRQ(irqInput)
	return true
}

func (h *displayHost) press(device int, set map[uint16]bool, code uint16, down bool) bool {
	h.mu.Lock()
	if down {
		if h.mask&(1<<device) == 0 {
			h.mu.Unlock()
			return false
		}
		if set[code] {
			h.mu.Unlock()
			return true
		}
		set[code] = true
	} else {
		if !set[code] {
			h.mu.Unlock()
			return false
		}
		delete(set, code)
	}
	h.mu.Unlock()
	value := int32(0)
	if down {
		value = 1
	}
	return h.send(uint16(device), inputEvent{typ: evKey, code: code, value: value})
}

func (h *displayHost) releaseSet(device int, set map[uint16]bool) {
	h.mu.Lock()
	codes := make([]uint16, 0, len(set))
	for c := range set {
		codes = append(codes, c)
	}
	h.mu.Unlock()
	for _, c := range codes {
		h.press(device, set, c, false)
	}
}

// SendKey presses or releases a key by Linux key code
// (input-event-codes.h). It reports whether the guest gets it: a
// press only while the keyboard is open, a release only of a key it
// saw pressed. Repeats of a held key are ignored.
func (k *Kernel) SendKey(code uint16, down bool) bool {
	return k.display.press(InputKeyboard, k.display.keys, code, down)
}

// SendMouseButton presses or releases a relative-mouse button
// (BTN_LEFT 0x110, BTN_RIGHT 0x111, BTN_MIDDLE 0x112); like SendKey.
func (k *Kernel) SendMouseButton(code uint16, down bool) bool {
	return k.display.press(InputMouse, k.display.buttons, code, down)
}

// SendTabletButton is SendMouseButton for the absolute pointer,
// which desktops read.
func (k *Kernel) SendTabletButton(code uint16, down bool) bool {
	return k.display.press(InputTablet, k.display.tabletButtons, code, down)
}

// MoveMouse queues relative pointer motion in pixels.
func (k *Kernel) MoveMouse(dx, dy int) bool {
	h := k.display
	if !h.open(InputMouse) || dx == 0 && dy == 0 {
		return false
	}
	var events []inputEvent
	if dx != 0 {
		events = append(events, inputEvent{typ: evRel, code: relX, value: int32(dx)})
	}
	if dy != 0 {
		events = append(events, inputEvent{typ: evRel, code: relY, value: int32(dy)})
	}
	return h.send(InputMouse, events...)
}

// MovePointer moves the absolute pointer to (x, y), normalised 0..1
// from the left and top edges of the picture (clamped).
func (k *Kernel) MovePointer(x, y float64) bool {
	h := k.display
	if !h.open(InputTablet) {
		return false
	}
	ax := int32(min(max(x, 0), 1) * (absMax + 1))
	ay := int32(min(max(y, 0), 1) * (absMax + 1))
	ax = min(ax, absMax)
	ay = min(ay, absMax)
	h.mu.Lock()
	var events []inputEvent
	if ax != h.abs[0] {
		events = append(events, inputEvent{typ: evAbs, code: absX, value: ax})
	}
	if ay != h.abs[1] {
		events = append(events, inputEvent{typ: evAbs, code: absY, value: ay})
	}
	h.abs = [2]int32{ax, ay}
	h.mu.Unlock()
	if len(events) == 0 {
		return true
	}
	return h.send(InputTablet, events...)
}

// Wheel queues wheel clicks on the absolute pointer: positive is
// away from the user (up).
func (k *Kernel) Wheel(clicks int) bool {
	h := k.display
	if clicks == 0 || !h.open(InputTablet) {
		return false
	}
	return h.send(InputTablet, inputEvent{typ: evRel, code: relWheel, value: int32(clicks)})
}

// ReleaseAllInput releases every key and button the guest saw
// pressed, e.g. when the host window loses focus.
func (k *Kernel) ReleaseAllInput() {
	h := k.display
	h.releaseSet(InputKeyboard, h.keys)
	h.releaseSet(InputMouse, h.buttons)
	h.releaseSet(InputTablet, h.tabletButtons)
}

// DisplayState is what a snapshot keeps of the display and input:
// the framebuffer attachment (the pixels are in the kernel's
// memory), the input open mask, pressed keys/buttons and unread
// events. A restored kernel does not probe or attach again.
type DisplayState struct {
	Enabled bool              `json:"enabled"`
	Addr    uint64            `json:"addr,omitempty"`
	Width   int               `json:"width,omitempty"`
	Height  int               `json:"height,omitempty"`
	Stride  int               `json:"stride,omitempty"`
	Format  uint32            `json:"format,omitempty"`
	Mask    uint32            `json:"mask,omitempty"`
	Keys    []uint16          `json:"keys,omitempty"`
	Buttons []uint16          `json:"buttons,omitempty"`
	Tablet  []uint16          `json:"tablet,omitempty"`
	Queue   []InputEventState `json:"queue,omitempty"`
}

// InputEventState is one queued input event in a snapshot.
type InputEventState struct {
	Device uint16 `json:"device"`
	Type   uint16 `json:"type"`
	Code   uint16 `json:"code"`
	Value  int32  `json:"value"`
}

func (h *displayHost) saveState() *DisplayState {
	if !h.cfg.Enabled {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := &DisplayState{
		Enabled: true, Addr: h.fbAddr, Width: h.fbWidth, Height: h.fbHeight,
		Stride: h.fbStride, Format: h.fbFormat, Mask: h.mask,
	}
	for c := range h.keys {
		s.Keys = append(s.Keys, c)
	}
	for c := range h.buttons {
		s.Buttons = append(s.Buttons, c)
	}
	for c := range h.tabletButtons {
		s.Tablet = append(s.Tablet, c)
	}
	for _, ev := range h.queue {
		s.Queue = append(s.Queue, InputEventState{ev.device, ev.typ, ev.code, ev.value})
	}
	return s
}

// restoreState takes a snapshot's display state. The guest still
// gets unread events, then a release of everything it saw pressed:
// the host's keys are not held in the new session.
func (h *displayHost) restoreState(s *DisplayState) {
	h.mu.Lock()
	h.fbAddr, h.fbWidth, h.fbHeight = s.Addr, s.Width, s.Height
	h.fbStride, h.fbFormat = s.Stride, s.Format
	h.mask = s.Mask
	for _, c := range s.Keys {
		h.keys[c] = true
	}
	for _, c := range s.Buttons {
		h.buttons[c] = true
	}
	for _, c := range s.Tablet {
		h.tabletButtons[c] = true
	}
	for _, ev := range s.Queue {
		if len(h.queue) >= maxQueuedInput {
			break
		}
		h.queue = append(h.queue, inputEvent{ev.Device, ev.Type, ev.Code, ev.Value})
	}
	h.mu.Unlock()
	h.k.ReleaseAllInput()
	h.mu.Lock()
	queued := len(h.queue) > 0
	h.mu.Unlock()
	if queued {
		h.k.raiseIRQ(irqInput)
	}
}
