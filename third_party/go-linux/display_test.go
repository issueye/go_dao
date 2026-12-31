package linux

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

// The guest opens /dev/fb0, paints it red, then reads two evdev
// events from the keyboard. The host reads the frame back, injects
// key A, and the guest's dump must show EV_KEY/30/1 then SYN.
func TestDisplayFramebufferAndInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	vm, err := New(Config{Display: DisplayConfig{Enabled: true, Width: 64, Height: 64}})
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()

	script := `exec 3>/dev/fb0 || exit 9
awk 'BEGIN{for(i=0;i<4096;i++)printf "%c%c%c%c",0,0,255,0}' >&3
dd if=/dev/input/event0 bs=24 count=2 2>/dev/null | od -An -tx1
exec 3>&-`
	type outcome struct {
		res Result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := vm.Exec(ctx, "sh", "-c", script)
		done <- outcome{res, err}
	}()

	// Wait for the red frame and the open keyboard.
	deadline := time.Now().Add(60 * time.Second)
	var frame Frame
	for {
		f, ok := vm.Frame()
		if ok && len(f.Pixels) >= 4 && f.Pixels[0] == 0 && f.Pixels[1] == 0 && f.Pixels[2] == 255 {
			frame = f
			if vm.InputOpen()&(1<<InputKeyboard) != 0 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no red frame with open keyboard in time (frame ok=%v, input mask=%b)", ok, vm.InputOpen())
		}
		select {
		case out := <-done:
			t.Fatalf("guest ended early: %+v err=%v", out.res, out.err)
		case <-time.After(50 * time.Millisecond):
		}
	}
	if frame.Width != 64 || frame.Height != 64 {
		t.Fatalf("frame is %dx%d, want 64x64", frame.Width, frame.Height)
	}
	if frame.Format != FormatXRGB8888 && frame.Format != FormatARGB8888 {
		t.Fatalf("frame format %#x, want XRGB8888/ARGB8888", frame.Format)
	}
	// Last pixel of the last row is red too.
	last := (frame.Height-1)*frame.Stride + (frame.Width-1)*4
	if frame.Pixels[last+2] != 255 {
		t.Fatalf("last pixel BGR = %v, want red", frame.Pixels[last:last+4])
	}

	if !vm.SendKey(30, true) { // KEY_A down
		t.Fatal("SendKey(A, down) not delivered")
	}
	out := <-done
	if out.err != nil {
		t.Fatalf("guest: %v (stderr %q)", out.err, out.res.Stderr)
	}
	hex := strings.Join(strings.Fields(out.res.Stdout), " ")
	// input_event: 16-byte timeval, then type/code/value. EV_KEY=1,
	// code 30 (0x1e), value 1; then EV_SYN=0.
	if !strings.Contains(hex, "01 00 1e 00 01 00 00 00") {
		t.Fatalf("guest evdev dump %q lacks EV_KEY A down", hex)
	}
	if !strings.HasSuffix(hex, "00 00 00 00 00 00 00 00") {
		t.Fatalf("guest evdev dump %q lacks trailing SYN_REPORT", hex)
	}
}

// Without Display the guest has no framebuffer or input devices,
// as before.
func TestNoDisplayByDefault(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	vm, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	res, err := vm.Exec(ctx, "sh", "-c", "ls /dev/fb0 /dev/input/event0 2>&1; true")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Stdout, "No such file") {
		t.Fatalf("unexpected devices without Display: %q", res.Stdout)
	}
	if _, ok := vm.Frame(); ok {
		t.Fatal("Frame reported a picture without a display")
	}
	if vm.SendKey(30, true) {
		t.Fatal("SendKey delivered without a display")
	}
}

// A snapshot keeps the display: restoring needs the same Display
// setting, through the file form too.
func TestDisplaySnapshotRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg := Config{Display: DisplayConfig{Enabled: true, Width: 64, Height: 64}}
	vm, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vm.Exec(ctx, "true"); err != nil {
		t.Fatal(err)
	}
	snap, err := vm.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	vm.Close()

	var buf bytes.Buffer
	if _, err := snap.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := ReadSnapshot(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(back, Config{}); err == nil {
		t.Fatal("restore without Display succeeded, want error")
	}
	vm2, err := Restore(back, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer vm2.Close()
	res, err := vm2.Exec(ctx, "sh", "-c", "ls /dev/fb0 /dev/input/event0")
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("restored guest devices: %+v err=%v", res, err)
	}
}
