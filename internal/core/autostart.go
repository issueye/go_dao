package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Login autostart registration per platform:
//   - Windows: HKCU\...\Run registry value (via reg.exe)
//   - macOS: ~/Library/LaunchAgents/dev.vessel.runtime.plist
//   - Linux: ~/.config/autostart/vessel.desktop
//
// The registered command is the current executable with no arguments
// (the desktop app). Registration is per-user and needs no admin.

const autostartName = "Vessel"

func autostartFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "LaunchAgents", "dev.vessel.runtime.plist"), nil
	case "linux":
		config := os.Getenv("XDG_CONFIG_HOME")
		if config == "" {
			config = filepath.Join(home, ".config")
		}
		return filepath.Join(config, "autostart", "vessel.desktop"), nil
	}
	return "", fmt.Errorf("平台 %s 不支持文件式自启", runtime.GOOS)
}

func autostartFileContent(exe string) string {
	if runtime.GOOS == "darwin" {
		return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>dev.vessel.runtime</string>
  <key>ProgramArguments</key>
  <array><string>%s</string></array>
  <key>RunAtLoad</key><true/>
</dict>
</plist>
`, exe)
	}
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Vessel
Exec="%s"
X-GNOME-Autostart-enabled=true
`, exe)
}

const windowsRunKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// SetAutostart registers or removes login autostart for exe.
func SetAutostart(enabled bool, exe string) error {
	if runtime.GOOS == "windows" {
		if enabled {
			cmd := exec.Command("reg", "add", windowsRunKey, "/v", autostartName,
				"/t", "REG_SZ", "/d", `"`+exe+`"`, "/f")
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("写入注册表失败: %s", strings.TrimSpace(string(out)))
			}
			return nil
		}
		cmd := exec.Command("reg", "delete", windowsRunKey, "/v", autostartName, "/f")
		_ = cmd.Run() // absent value is fine
		return nil
	}
	path, err := autostartFilePath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(autostartFileContent(exe)), 0o644)
}

// AutostartEnabled reports whether login autostart is registered.
func AutostartEnabled() bool {
	if runtime.GOOS == "windows" {
		cmd := exec.Command("reg", "query", windowsRunKey, "/v", autostartName)
		return cmd.Run() == nil
	}
	path, err := autostartFilePath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}
