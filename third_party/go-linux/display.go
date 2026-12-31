package linux

import "github.com/goccy/go-linux/internal/kernel"

// DisplayConfig offers the guest a framebuffer (/dev/fb0) and evdev
// input devices: a keyboard, a relative mouse and an absolute
// pointer (tablet), as /dev/input/event0..2. The zero value offers
// neither, and the guest registers no such device.
//
// With a display, Machine.Frame reads the picture a guest program
// draws, and the Send*/Move*/Wheel methods inject input. There is
// no GPU: the framebuffer is software-rendered by the guest, and a
// frame read mid-draw may be torn.
type DisplayConfig struct {
	// Enabled offers the devices.
	Enabled bool
	// Width and Height are the size wanted when a program first opens
	// /dev/fb0; the kernel fits it to its limits (at most 1M pixels).
	// Zero selects 640x480.
	Width, Height int
}

// Frame is a copy of the guest's framebuffer: Height rows of Stride
// bytes in Format (a DRM fourcc: FormatXRGB8888 or FormatARGB8888,
// 32-bit pixels, little endian B, G, R, X/A).
type Frame = kernel.Frame

// Frame formats (DRM fourccs).
const (
	FormatXRGB8888 = kernel.FormatXRGB8888
	FormatARGB8888 = kernel.FormatARGB8888
)

// Input device numbers, the bits of Machine.InputOpen's mask.
const (
	InputKeyboard = kernel.InputKeyboard
	InputMouse    = kernel.InputMouse
	InputTablet   = kernel.InputTablet
)

// Frame copies the current framebuffer. It reports false while no
// guest program has /dev/fb0 open, or the machine has no display.
func (vm *Machine) Frame() (Frame, bool) { return vm.kernel.Frame() }

// InputOpen is the mask of input devices some guest program has
// open. A press is delivered only while its device is open, so a
// host window should send keys to the guest's console instead while
// the keyboard bit is clear.
func (vm *Machine) InputOpen() uint32 { return vm.kernel.InputOpen() }

// SendKey presses or releases a key by Linux key code
// (input-event-codes.h, e.g. 30 for A, 28 for Enter). It reports
// whether the guest gets it.
func (vm *Machine) SendKey(code uint16, down bool) bool {
	return vm.kernel.SendKey(code, down)
}

// SendMouseButton presses or releases a relative-mouse button
// (0x110 left, 0x111 right, 0x112 middle).
func (vm *Machine) SendMouseButton(code uint16, down bool) bool {
	return vm.kernel.SendMouseButton(code, down)
}

// SendTabletButton presses or releases a button of the absolute
// pointer, which desktops read.
func (vm *Machine) SendTabletButton(code uint16, down bool) bool {
	return vm.kernel.SendTabletButton(code, down)
}

// MoveMouse queues relative pointer motion in pixels.
func (vm *Machine) MoveMouse(dx, dy int) bool { return vm.kernel.MoveMouse(dx, dy) }

// MovePointer moves the absolute pointer to (x, y), normalised 0..1
// from the left and top edges of the picture (clamped).
func (vm *Machine) MovePointer(x, y float64) bool { return vm.kernel.MovePointer(x, y) }

// Wheel queues wheel clicks on the absolute pointer: positive is
// away from the user (up).
func (vm *Machine) Wheel(clicks int) bool { return vm.kernel.Wheel(clicks) }

// ReleaseAllInput releases every key and button the guest saw
// pressed, e.g. when the host window loses focus.
func (vm *Machine) ReleaseAllInput() { vm.kernel.ReleaseAllInput() }
