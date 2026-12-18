package core

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseMountOwner parses the optional guest file owner written as UID or
// UID:GID. It reports set=false for an empty value, which means go-linux's
// default owner 1000:1000.
func ParseMountOwner(raw string) (uid, gid uint32, set bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0, false, nil
	}
	parts := strings.Split(raw, ":")
	if len(parts) > 2 {
		return 0, 0, false, fmt.Errorf("guest 属主格式应为 UID 或 UID:GID，例如 999:999")
	}
	u, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 32)
	if err != nil {
		return 0, 0, false, fmt.Errorf("guest 属主 UID 无效: %q", parts[0])
	}
	uid = uint32(u)
	gid = uid
	if len(parts) == 2 {
		g, err := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 32)
		if err != nil {
			return 0, 0, false, fmt.Errorf("guest 属主 GID 无效: %q", parts[1])
		}
		gid = uint32(g)
	}
	return uid, gid, true, nil
}

// FormatMountOwner returns the normalized UID:GID form used by UI and state.
func FormatMountOwner(uid, gid uint32) string {
	return fmt.Sprintf("%d:%d", uid, gid)
}
