package core

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Desktop image template: the desktop stack preinstalled into a
// Vesselfile-built image, so new desktop instances boot with it
// instead of apk-downloading ~231MB into the tmpfs overlay on
// every restart. The template is an ordinary build recipe (named
// DesktopTemplateRecipeName) whose Vesselfile is generated from
// the same DesktopPackages and config constants the one-click
// install uses, so the two paths cannot drift apart. The recipe
// builds FROM alpine with build-time network allowed; the result
// is referenced by new instances through the existing BuildID
// create path.
//
// Staleness: DesktopTemplateHash fingerprints the base image,
// package list and every config/script the template bakes in. The
// hash is written into the image as the VESSEL_DESKTOP_TEMPLATE
// env (visible in the build record's config) and as
// /etc/vessel-desktop-template in the guest. When the package
// list or configs change, the hash changes and a previously built
// template no longer matches: the UI prompts a rebuild instead of
// silently using the old image.
const (
	DesktopTemplateRecipeName = "桌面镜像模板（jwm + Firefox）"
	DesktopTemplateBase       = "alpine:3.22"
	DesktopTemplateEnvKey     = "VESSEL_DESKTOP_TEMPLATE"
	desktopTemplateMarkerFile = "/etc/vessel-desktop-template"
)

// DesktopTemplateHash fingerprints everything baked into the
// desktop template image.
func DesktopTemplateHash() string {
	h := sha256.New()
	fmt.Fprintf(h, "vessel-desktop-template-v1\nbase=%s\n", DesktopTemplateBase)
	for _, p := range DesktopPackages {
		fmt.Fprintf(h, "pkg %s\n", p)
	}
	for _, s := range []string{
		DesktopXorgConf, DesktopJwmrc, DesktopStartScript,
		DesktopBrowserScript, DesktopFirefoxPolicies,
	} {
		fmt.Fprintf(h, "config %d\n%s\n", len(s), s)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// desktopConfigCommand writes the Xorg/jwm/browser configs and
// start scripts into the guest and stamps the template marker.
// It is shared verbatim by the one-click install stage and the
// template image build (base64-wrapped there, because a
// Vesselfile RUN is one logical line and cannot carry heredocs).
func desktopConfigCommand() string {
	return "mkdir -p /etc/X11 /etc/jwm /usr/lib/firefox-esr/distribution && cat > /usr/lib/firefox-esr/distribution/policies.json <<'EOF'\n" +
		DesktopFirefoxPolicies + "EOF\n" +
		"cat > /etc/X11/vessel-xorg.conf <<'EOF'\n" +
		DesktopXorgConf + "EOF\n" +
		"cat > /etc/jwm/vessel.jwmrc <<'EOF'\n" +
		DesktopJwmrc + "EOF\n" +
		"cat > /usr/local/bin/vessel-desktop <<'EOF'\n" +
		DesktopStartScript + "EOF\n" +
		"cat > /usr/local/bin/vessel-browser <<'EOF'\n" +
		DesktopBrowserScript + "EOF\n" +
		"printf '%s\\n' '" + DesktopTemplateHash() + "' > " + desktopTemplateMarkerFile + "\n" +
		"chmod +x /usr/local/bin/vessel-desktop /usr/local/bin/vessel-browser && echo config-ok"
}

// desktopStartCommand starts the already-installed desktop and
// verifies Xorg and jwm came up.
func desktopStartCommand() string {
	return "/usr/local/bin/vessel-desktop; sleep 2; pidof Xorg >/dev/null && pidof jwm >/dev/null && echo desktop-running || { tail -n 30 /tmp/vessel-xorg.log; tail -n 20 /tmp/vessel-jwm.log; exit 1; }"
}

// DesktopImageVesselfile generates the template recipe. The apk
// install is split into RUN steps (base desktop, then browser)
// so no single step hits the build's per-RUN timeout on a slow
// link. The config script is the exact one-click install script,
// base64-wrapped.
func DesktopImageVesselfile() string {
	var base, browser []string
	for _, p := range DesktopPackages {
		if p == "firefox-esr" || p == "ca-certificates" || p == "font-wqy-zenhei" {
			browser = append(browser, p)
		} else {
			base = append(base, p)
		}
	}
	cfg := base64.StdEncoding.EncodeToString([]byte(desktopConfigCommand()))
	return fmt.Sprintf(`# Vessel 桌面镜像模板：由桌面包单自动生成，请勿手改（改动会被下次构建覆盖）。
# 模板指纹 %s（包单或配置变化时指纹变化，旧镜像会提示重建）。
FROM %s
ENV %s=%s
RUN grep -q '/community' /etc/apk/repositories || sed -n 's|/main$|/community|p' /etc/apk/repositories | head -n 1 >> /etc/apk/repositories; apk add --no-cache %s
RUN apk add --no-cache %s
RUN echo %s | base64 -d | sh
CMD ["/bin/sh"]
`, DesktopTemplateHash(), DesktopTemplateBase,
		DesktopTemplateEnvKey, DesktopTemplateHash(),
		strings.Join(base, " "), strings.Join(browser, " "), cfg)
}

// DesktopTemplateMarker returns the template hash baked into a
// built image's config, or "" when the image is not a desktop
// template.
func DesktopTemplateMarker(cfg VesselfileImageConfig) string {
	for _, kv := range cfg.Env {
		if v, ok := strings.CutPrefix(kv, DesktopTemplateEnvKey+"="); ok {
			return v
		}
	}
	return ""
}

// DesktopInstalled reports whether the guest already has the
// desktop stack (template image, or a previous one-click install
// in this boot), so the desktop tab can start it without
// installing anything.
func (m *Manager) DesktopInstalled(ctx context.Context, id string) (bool, error) {
	sctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	res, err := m.Exec(sctx, id,
		"test -x /usr/local/bin/vessel-desktop && test -x /usr/local/bin/vessel-browser && "+
			"command -v Xorg >/dev/null && command -v jwm >/dev/null && command -v firefox-esr >/dev/null && echo desktop-installed")
	if err != nil {
		return false, err
	}
	return res.ExitCode == 0 && strings.Contains(res.Stdout, "desktop-installed"), nil
}

// StartDesktop starts an already-installed desktop (no apk, no
// download) and verifies Xorg and jwm are running.
func (m *Manager) StartDesktop(ctx context.Context, id string, progress func(stage, output string)) error {
	stage := "启动 Xorg + jwm + xterm"
	if progress != nil {
		progress(stage, "")
	}
	sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := m.Exec(sctx, id, desktopStartCommand())
	out := strings.TrimSpace(res.Stdout + res.Stderr)
	if progress != nil && out != "" {
		progress(stage, out)
	}
	if err != nil {
		return fmt.Errorf("%s失败: %w", stage, err)
	}
	if res.ExitCode != 0 {
		return desktopStageError(stage, res.ExitCode, out)
	}
	return nil
}
