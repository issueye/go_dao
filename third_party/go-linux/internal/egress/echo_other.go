//go:build !windows

package egress

import (
	"context"
	"net/netip"

	"github.com/goccy/go-linux/internal/netstack"
)

// pingHost is not implemented on hosts other than Windows yet. Reporting
// ErrDenied preserves the stack's previous ICMP behaviour there.
func pingHost(context.Context, netip.Addr, []byte) error {
	return netstack.ErrDenied
}
