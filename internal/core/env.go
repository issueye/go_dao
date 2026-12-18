package core

import (
	"fmt"
	"strings"
)

// ParseEnvLines parses the textarea format used by the per-instance
// environment settings: one KEY=value per line, blank lines and # comments
// ignored. A later duplicate key replaces the earlier one.
func ParseEnvLines(raw string) ([]string, error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	var out []string
	index := map[string]int{}
	for i, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || !validEnvName(key) {
			return nil, fmt.Errorf("第 %d 行环境变量无效：需要 KEY=value，KEY 只能包含字母、数字和下划线且不能以数字开头", i+1)
		}
		if strings.ContainsAny(value, "\x00\r\n") {
			return nil, fmt.Errorf("第 %d 行环境变量 %s 的值包含换行或控制字符", i+1, key)
		}
		entry := key + "=" + value
		if at, exists := index[key]; exists {
			out[at] = entry
		} else {
			index[key] = len(out)
			out = append(out, entry)
		}
	}
	return out, nil
}

// ValidateEnv checks a persisted MachineSpec.Env list.
func ValidateEnv(env []string) error {
	for i, kv := range env {
		key, value, ok := strings.Cut(kv, "=")
		if !ok || !validEnvName(key) {
			return fmt.Errorf("第 %d 个环境变量需要 KEY=value，KEY 无效", i+1)
		}
		if strings.ContainsAny(value, "\x00\r\n") {
			return fmt.Errorf("环境变量 %s 的值包含换行或控制字符", key)
		}
	}
	return nil
}

// FormatEnvLines is the textarea representation of an environment list.
func FormatEnvLines(env []string) string {
	return strings.Join(env, "\n")
}
