//go:build linux && arm64

// Command vessel-pty-test is a small interactive program for checking a
// terminal session in a Vessel Linux/arm64 instance.
//
// Build it for the guest:
//
//	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/vessel-pty-test
//
// Then run it inside the guest's terminal:
//
//	./vessel-pty-test
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const prompt = "pty-test> "

var outputMu sync.Mutex

func out(format string, args ...any) {
	outputMu.Lock()
	defer outputMu.Unlock()
	fmt.Printf(format, args...)
}

func isTTY(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

func windowSize() string {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return "unavailable (" + err.Error() + ")"
	}
	return fmt.Sprintf("%d cols x %d rows (%d x %d pixels)", ws.Col, ws.Row, ws.Xpixel, ws.Ypixel)
}

func printHelp() {
	out(`commands:
  help       show this help
  size       print the PTY window size
  color      16/256/true-color, bold, underline, box drawing and CJK samples
  cursor     animate a progress line with carriage returns
  clear      send CSI 2J + CSI H to clear and home the screen
  title      ask the terminal emulator to set its title (OSC 2)
  exit       leave this test program (Ctrl+D also works)

Anything else is echoed back. Press Ctrl+C to send SIGINT: this program
catches it, reports it and keeps running. Resize the window to see SIGWINCH.
`)
}

func printColorDemo() {
	out("\x1b[0m")
	out("basic:   \x1b[31mred\x1b[0m \x1b[32mgreen\x1b[0m \x1b[33myellow\x1b[0m " +
		"\x1b[34mblue\x1b[0m \x1b[35mmagenta\x1b[0m \x1b[36mcyan\x1b[0m\n")
	out("styles:  \x1b[1mbold\x1b[0m \x1b[2mdim\x1b[0m \x1b[3mitalic\x1b[0m " +
		"\x1b[4munderline\x1b[0m \x1b[7mreverse\x1b[0m \x1b[9mstrike\x1b[0m\n")
	out("256:     \x1b[38;5;196m196\x1b[0m \x1b[38;5;46m46\x1b[0m " +
		"\x1b[38;5;33m33\x1b[0m \x1b[38;5;226m226\x1b[0m \x1b[48;5;24m bg24 \x1b[0m\n")
	out("true:    \x1b[38;2;255;120;80m#ff7850\x1b[0m \x1b[38;2;80;200;160m#50c8a0\x1b[0m\n")
	out("wide:    \u4f60\u597d\uff0c\u4e16\u754c \u00b7 \u3053\u3093\u306b\u3061\u306f \u00b7 \ud55c\uad6d\uc5b4 \u00b7 \U0001f680\n")
	out("box:     \u250c\u2500\u252c\u2500\u2510\n" +
		"         \u2502a\u2502b\u2502\n" +
		"         \u2514\u2500\u2534\u2500\u2518\n")
	out("\x1b[0m")
}

func cursorDemo() {
	const width = 24
	out("cursor demo: ")
	for i := 0; i <= width; i++ {
		out("\r\x1b[2Kcursor demo: [%s%s] %3d%%",
			strings.Repeat("=", i), strings.Repeat(".", width-i), i*100/width)
		time.Sleep(35 * time.Millisecond)
	}
	out("\r\x1b[2Kcursor demo: done\n")
}

func main() {
	fmt.Println("Vessel PTY test program")
	fmt.Println("=======================")
	fmt.Printf("build:    %s/%s (%s, %s)\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), runtime.Compiler)
	if host, err := os.Hostname(); err == nil {
		fmt.Printf("host:     %s\n", host)
	}
	fmt.Printf("pid:      %d\n", os.Getpid())
	fmt.Printf("terms:    stdin=%v stdout=%v stderr=%v\n", isTTY(os.Stdin), isTTY(os.Stdout), isTTY(os.Stderr))
	fmt.Printf("TERM:     %q (COLORTERM=%q)\n", os.Getenv("TERM"), os.Getenv("COLORTERM"))
	fmt.Printf("window:   %s\n", windowSize())

	if !isTTY(os.Stdin) || !isTTY(os.Stdout) {
		fmt.Println("not a TTY: run this program inside Vessel's terminal session.")
		os.Exit(2)
	}

	printHelp()
	fmt.Println("Your input is line-edited by the PTY; try left/right, Home/End and Up/Down.")
	fmt.Println("Press Ctrl+C after typing some text: the current line is discarded and SIGINT is caught.")
	fmt.Println()

	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	go func() {
		for range interrupts {
			out("\n[SIGINT] Ctrl+C received; process is still alive.\n%s", prompt)
		}
	}()

	resizes := make(chan os.Signal, 1)
	signal.Notify(resizes, syscall.SIGWINCH)
	go func() {
		for range resizes {
			out("\n[SIGWINCH] window is now %s\n%s", windowSize(), prompt)
		}
	}()

	input := bufio.NewReader(os.Stdin)
	for {
		out("%s", prompt)
		line, err := input.ReadString('\n')
		if err != nil && len(line) == 0 {
			if err == io.EOF {
				fmt.Println("\nstdin closed (Ctrl+D); goodbye.")
				return
			}
			fmt.Printf("\nread error: %v\n", err)
			os.Exit(1)
		}
		line = strings.TrimRight(line, "\r\n")
		switch strings.TrimSpace(line) {
		case "":
			continue
		case "help":
			printHelp()
		case "size":
			out("window: %s\n", windowSize())
		case "color":
			printColorDemo()
		case "cursor":
			cursorDemo()
		case "clear":
			out("\x1b[2J\x1b[H")
			fmt.Println("Vessel PTY test program - screen cleared")
		case "title":
			out("\x1b]2;Vessel PTY Test\x07title requested: Vessel PTY Test\n")
		case "exit", "quit":
			fmt.Println("goodbye.")
			return
		default:
			out("echo: %q\n", line)
		}
	}
}
