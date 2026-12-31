package core

import (
	"fmt"

	golinux "github.com/goccy/go-linux"
)

// DisplayFrame is a copy of a running instance's framebuffer: Height
// rows of Stride bytes, 32-bit pixels little-endian B, G, R, X/A
// (DRM XRGB8888/ARGB8888). There is no vsync: a frame read while the
// guest draws may be torn.
type DisplayFrame struct {
	Width  int
	Height int
	Stride int
	Format uint32
	Pixels []byte
}

// Frame formats (DRM fourccs), as in DisplayFrame.Format.
const (
	DisplayFormatXRGB8888 = golinux.FormatXRGB8888
	DisplayFormatARGB8888 = golinux.FormatARGB8888
)

// Input device bits of Manager.DisplayInputOpen.
const (
	DisplayInputKeyboard = golinux.InputKeyboard
	DisplayInputMouse    = golinux.InputMouse
	DisplayInputTablet   = golinux.InputTablet
)

// Linux evdev button codes for the tablet/mouse.
const (
	DisplayButtonLeft   = 0x110
	DisplayButtonRight  = 0x111
	DisplayButtonMiddle = 0x112
)

func validateDisplay(spec MachineSpec) error {
	if !spec.DisplayEnabled() {
		return nil
	}
	w, h := spec.DisplaySize()
	if w < 64 || w > 4096 || h < 64 || h > 4096 {
		return fmt.Errorf("桌面分辨率 %dx%d 无效：每边须在 64..4096 之间", w, h)
	}
	if w*h > 1<<20 {
		return fmt.Errorf("桌面分辨率 %dx%d 超过内核上限（约 100 万像素）", w, h)
	}
	return nil
}

func (m *Manager) liveVM(id string) *golinux.Machine {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ins, ok := m.live[id]; ok {
		return ins.vm
	}
	return nil
}

// DisplayFrame copies the instance's current framebuffer. It reports
// false while the instance is stopped, has no display, or no guest
// program has /dev/fb0 open yet.
func (m *Manager) DisplayFrame(id string) (DisplayFrame, bool) {
	vm := m.liveVM(id)
	if vm == nil {
		return DisplayFrame{}, false
	}
	f, ok := vm.Frame()
	if !ok {
		return DisplayFrame{}, false
	}
	return DisplayFrame{Width: f.Width, Height: f.Height, Stride: f.Stride, Format: f.Format, Pixels: f.Pixels}, true
}

// DisplayInputOpen is the mask of evdev devices some guest program
// has open (DisplayInputKeyboard/Mouse/Tablet bits).
func (m *Manager) DisplayInputOpen(id string) uint32 {
	if vm := m.liveVM(id); vm != nil {
		return vm.InputOpen()
	}
	return 0
}

// DisplaySendKey presses or releases a key by Linux key code
// (input-event-codes.h). It reports whether the guest gets it.
func (m *Manager) DisplaySendKey(id string, code uint16, down bool) bool {
	vm := m.liveVM(id)
	return vm != nil && vm.SendKey(code, down)
}

// DisplaySendTabletButton presses or releases an absolute-pointer
// button (DisplayButtonLeft/Right/Middle), which desktops read.
func (m *Manager) DisplaySendTabletButton(id string, code uint16, down bool) bool {
	vm := m.liveVM(id)
	return vm != nil && vm.SendTabletButton(code, down)
}

// DisplayMovePointer moves the absolute pointer to (x, y), normalised
// 0..1 across the picture (clamped).
func (m *Manager) DisplayMovePointer(id string, x, y float64) bool {
	vm := m.liveVM(id)
	return vm != nil && vm.MovePointer(x, y)
}

// DisplayWheel queues wheel clicks: positive is away from the user.
func (m *Manager) DisplayWheel(id string, clicks int) bool {
	vm := m.liveVM(id)
	return vm != nil && vm.Wheel(clicks)
}

// DisplayReleaseAllInput releases every key/button the guest saw
// pressed, e.g. when the desktop view loses focus.
func (m *Manager) DisplayReleaseAllInput(id string) {
	if vm := m.liveVM(id); vm != nil {
		vm.ReleaseAllInput()
	}
}
