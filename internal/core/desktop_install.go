package core

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// DesktopPackages is the Alpine desktop stack installed by the
// one-click desktop setup: Xorg on the kwfb framebuffer with evdev
// input, jwm (taskbar + start menu, lighter than openbox's stack)
// and a terminal. font-misc-misc is the small X bitmap font set
// xterm/jwm fall back to (font-dejavu was ~10MB installed); the
// root background comes from the jwm config, so no xsetroot.
// font-cantarell (119KiB) gives jwm a scalable sans for its
// taskbar/menu (no CJK font: menu labels stay English).
// Closure on Alpine 3.22 aarch64: 96 packages, ~103MiB download,
// ~307MiB installed (mesa/llvm pulled by xorg-server dominate;
// the openbox set was 107 packages, ~109MiB / ~321MiB).
var DesktopPackages = []string{
	"xorg-server", "xf86-video-fbdev", "xf86-input-evdev",
	"jwm", "xterm", "font-misc-misc", "font-cantarell",
}

// IsAlpineImage reports whether an OCI reference names a plain
// Alpine image (the only family the one-click desktop install
// supports: it drives apk). Variants like redis:7-alpine are not
// plain Alpine and return false.
func IsAlpineImage(ref string) bool {
	ref = strings.TrimSpace(strings.ToLower(ref))
	if ref == "" {
		return false
	}
	// Strip digest and tag.
	if i := strings.Index(ref, "@"); i >= 0 {
		ref = ref[:i]
	}
	last := ref[strings.LastIndex(ref, "/")+1:]
	if i := strings.Index(last, ":"); i >= 0 {
		last = last[:i]
	}
	return last == "alpine"
}

// DesktopXorgConf is the Xorg configuration for the kwfb
// framebuffer (/dev/fb0) and kwinput evdev devices: event0 is the
// keyboard, event2 the absolute pointer (tablet) the desktop tab
// drives. ServerLayout must name CoreKeyboard/CorePointer or Xorg
// starts without input.
const DesktopXorgConf = `Section "ServerLayout"
    Identifier "vessel"
    Screen 0 "screen"
    InputDevice "keyboard" "CoreKeyboard"
    InputDevice "tablet" "CorePointer"
EndSection

Section "Device"
    Identifier "fbdev"
    Driver "fbdev"
    Option "fbdev" "/dev/fb0"
EndSection

Section "Screen"
    Identifier "screen"
    Device "fbdev"
    DefaultDepth 24
EndSection

Section "InputDevice"
    Identifier "keyboard"
    Driver "evdev"
    Option "Device" "/dev/input/event0"
EndSection

Section "InputDevice"
    Identifier "tablet"
    Driver "evdev"
    Option "Device" "/dev/input/event2"
EndSection
`

// DesktopJwmrc is the minimal jwm configuration: taskbar with a
// start menu (terminal entry), clock, and a solid desktop
// background (replacing xsetroot).
const DesktopJwmrc = `<?xml version="1.0"?>
<JWM>
  <RootMenu label="Start" labeled="false" height="24">
    <Program label="Terminal">xterm</Program>
    <Separator/>
    <Restart label="Restart JWM"/>
    <Exit label="Exit"/>
  </RootMenu>
  <Tray x="0" y="-1" width="0" height="28">
    <TrayButton label="Start">root:1</TrayButton>
    <TaskList maxwidth="200"/>
    <Spacer width="4"/>
    <Clock format="%H:%M"/>
  </Tray>
  <Desktops width="1" height="1">
    <Background type="solid">#4682b4</Background>
  </Desktops>
  <WindowStyle>
    <Font>Cantarell-10</Font>
    <Width>4</Width>
    <Height>22</Height>
  </WindowStyle>
  <TrayStyle>
    <Font>Cantarell-10</Font>
  </TrayStyle>
  <MenuStyle>
    <Font>Cantarell-10</Font>
  </MenuStyle>
  <FocusModel>click</FocusModel>
  <MoveMode>opaque</MoveMode>
  <ResizeMode>opaque</ResizeMode>
</JWM>
`

// DesktopStartScript starts Xorg + jwm + xterm detached, with
// logs under /tmp. It is idempotent: an already-running Xorg is
// left alone.
const DesktopStartScript = `#!/bin/sh
if pidof Xorg >/dev/null 2>&1; then
  echo "Xorg already running"
  exit 0
fi
mkdir -p /tmp/.X11-unix
chmod 1777 /tmp/.X11-unix
Xorg :0 -config /etc/X11/vessel-xorg.conf -noreset >/tmp/vessel-xorg.log 2>&1 &
for i in $(seq 1 50); do
  [ -S /tmp/.X11-unix/X0 ] && break
  sleep 0.2
done
export DISPLAY=:0
export HOME=${HOME:-/root}
jwm -f /etc/jwm/vessel.jwmrc >/tmp/vessel-jwm.log 2>&1 &
xterm -geometry 100x30+40+40 >/tmp/vessel-xterm.log 2>&1 &
echo "desktop started"
`

// desktopStage is one exec step of the install.
type desktopStage struct {
	name    string
	command string
	timeout time.Duration
}

// DesktopInstallStages returns the guest commands of the one-click
// install, in order. Output of the long apk step goes to a guest
// log file and only the tail comes back, so the exec output limit
// is not hit; the exit code is echoed and checked by the caller.
func DesktopInstallStages() []desktopStage {
	pkgs := strings.Join(DesktopPackages, " ")
	return []desktopStage{
		{
			name:    "检查 apk",
			command: "command -v apk >/dev/null && echo apk-ok || { echo 'guest 里没有 apk，不是 Alpine 镜像'; exit 1; }",
			timeout: time.Minute,
		},
		{
			// xterm/jwm 在 community 仓库，Alpine
			// 镜像默认只启用 main，不启用会报 no such package。
			name: "启用 community 仓库",
			command: "grep -q '/community' /etc/apk/repositories || " +
				"sed -n 's|/main$|/community|p' /etc/apk/repositories | head -n 1 >> /etc/apk/repositories; " +
				"apk update >/tmp/vessel-apk-update.log 2>&1; ec=$?; tail -n 5 /tmp/vessel-apk-update.log; exit $ec",
			timeout: 5 * time.Minute,
		},
		{
			name: "安装桌面包（xorg-server、jwm 等，约 103MB）",
			command: "apk add --no-cache " + pkgs +
				" >/tmp/vessel-desktop-install.log 2>&1; ec=$?; tail -n 20 /tmp/vessel-desktop-install.log; echo \"apk-exit:$ec\"; exit $ec",
			timeout: 15 * time.Minute,
		},
		{
			name: "写入 Xorg 配置与启动脚本",
			command: "mkdir -p /etc/X11 /etc/jwm && cat > /etc/X11/vessel-xorg.conf <<'EOF'\n" +
				DesktopXorgConf + "EOF\n" +
				"cat > /etc/jwm/vessel.jwmrc <<'EOF'\n" +
				DesktopJwmrc + "EOF\n" +
				"cat > /usr/local/bin/vessel-desktop <<'EOF'\n" +
				DesktopStartScript + "EOF\n" +
				"chmod +x /usr/local/bin/vessel-desktop && echo config-ok",
			timeout: time.Minute,
		},
		{
			name:    "启动 Xorg + jwm + xterm",
			command: "/usr/local/bin/vessel-desktop; sleep 2; pidof Xorg >/dev/null && pidof jwm >/dev/null && echo desktop-running || { tail -n 30 /tmp/vessel-xorg.log; tail -n 20 /tmp/vessel-jwm.log; exit 1; }",
			timeout: 2 * time.Minute,
		},
	}
}

// InstallDesktop runs the one-click desktop install inside a live
// instance, reporting each stage through progress (stage name, then
// the stage's output tail). It blocks for the whole install
// (minutes under emulation); callers run it off the UI thread and
// must guard against concurrent runs for the same instance.
func (m *Manager) InstallDesktop(ctx context.Context, id string, progress func(stage, output string)) error {
	for _, st := range DesktopInstallStages() {
		if progress != nil {
			progress(st.name, "")
		}
		sctx, cancel := context.WithTimeout(ctx, st.timeout)
		res, err := m.Exec(sctx, id, st.command)
		cancel()
		out := strings.TrimSpace(res.Stdout + res.Stderr)
		if progress != nil && out != "" {
			progress(st.name, out)
		}
		if err != nil {
			return fmt.Errorf("%s失败: %w", st.name, err)
		}
		if res.ExitCode != 0 {
			return desktopStageError(st.name, res.ExitCode, out)
		}
	}
	return nil
}

// desktopStageError formats a failed stage. Exit 137 is the shell
// reporting its child died by SIGKILL — in the guest that is the
// OOM killer (exec timeouts surface as context errors, not 137),
// so say so instead of a bare "Killed".
func desktopStageError(stage string, exitCode int, out string) error {
	if exitCode == 137 {
		return fmt.Errorf("%s失败（退出码 137）：guest 内进程被系统杀死，疑似内存不足（OOM）。请调大实例内存（桌面安装至少 %dMB）后重试。%s",
			stage, DesktopMinMemoryMB, tailLines(out, 5))
	}
	return fmt.Errorf("%s失败（退出码 %d）: %s", stage, exitCode, tailLines(out, 5))
}

func tailLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// DesktopMinMemoryMB is the guest memory the one-click desktop
// install needs. The guest overlay lives on a tmpfs sized 80% of
// RAM, and apk's index plus ~307MB of installed desktop packages
// (mesa/llvm dominate) land there.
// On real hardware a 512MB instance OOM-killed apk (shell exit
// 137) installing llvm20-libs, a large mesa dependency. The jwm
// set was measured installing cleanly at 1024MB (overlay 325MB
// used of 798MB, 619MB RAM available afterwards; apk downloads
// stream with --no-cache), so the floor is 1024MB.
const DesktopMinMemoryMB = 1024

// NeedsDesktopMemoryUpgrade reports whether an instance's memory
// is below what the desktop install needs (0 means the manager's
// 256MB default, also below).
func NeedsDesktopMemoryUpgrade(memoryMB int) bool {
	return memoryMB < DesktopMinMemoryMB
}

// AlpineRepoHost is where apk fetches the desktop packages from.
const AlpineRepoHost = "dl-cdn.alpinelinux.org"

// EgressVerdict reports what rules say about host:port, mirroring
// the go-linux netrule semantics: a matching deny always wins, a
// matching allow permits, anything else is denied by default.
// Host patterns: "*", "*.example.com", "example.*", or an exact
// name (case-insensitive, trailing dot ignored). IP/CIDR patterns
// never match a name here — the resolved address is not known
// before the lookup the rules gate. Empty Ports means all ports.
func EgressVerdict(rules []EgressRule, host string, port int) (allowed, denied bool) {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, r := range rules {
		if len(r.Ports) > 0 {
			found := false
			for _, p := range r.Ports {
				if p == port {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if !egressHostMatches(r.Host, name) {
			continue
		}
		switch r.Effect {
		case "deny":
			denied = true
		case "allow":
			allowed = true
		}
	}
	if denied {
		allowed = false
	}
	return allowed, denied
}

func egressHostMatches(pattern, name string) bool {
	p := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(pattern), "."))
	switch {
	case p == "*":
		return true
	case strings.HasPrefix(p, "*."):
		suffix := p[1:] // ".example.com"
		return strings.HasSuffix(name, suffix) && len(name) > len(suffix)
	case strings.HasSuffix(p, ".*"):
		stem := p[:len(p)-1] // "example."
		rest, ok := strings.CutPrefix(name, stem)
		return ok && rest != "" && !strings.Contains(rest, ".")
	default:
		return p == name
	}
}
