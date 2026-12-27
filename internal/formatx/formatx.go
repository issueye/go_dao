// Package formatx holds Vessel's pure display formatting helpers,
// extracted from internal/app so they can be tested and reused
// without the UI package.
package formatx

import (
	"fmt"
	"strings"
	"time"
)

func Bytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func Timestamp(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02 15:04")
}

func Relative(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d/time.Hour))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d/(24*time.Hour)))
	default:
		return t.Format("01-02 15:04")
	}
}

func Boot(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

func Uptime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d/time.Second))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟", int(d/time.Minute))
	}
	hours := int(d / time.Hour)
	mins := int((d % time.Hour) / time.Minute)
	if mins == 0 {
		return fmt.Sprintf("%d 小时", hours)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", hours, mins)
}

func JITLabel(jit string) string {
	switch jit {
	case "no":
		return "解释执行"
	case "region":
		return "Region JIT"
	case "basic":
		return "BasicBlock JIT"
	default:
		return "自动加速"
	}
}

func Trimmed(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func OneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	return Trimmed(s, max)
}

func ShortErr(err error, max int) string {
	if err == nil {
		return ""
	}
	return Trimmed(err.Error(), max)
}
