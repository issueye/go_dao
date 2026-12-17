package egress

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/goccy/go-linux/internal/netrule"
	"github.com/goccy/go-linux/internal/netstack"
	"github.com/goccy/go-linux/net"
)

type echoCall struct {
	addr    netip.Addr
	payload []byte
}

func echoBackend(t *testing.T, allow []*net.AllowPolicy, deny []*net.DenyPolicy, hooks Hooks, calls *[]echoCall) *Backend {
	t.Helper()
	access, err := netrule.CompilePolicies(allow, deny)
	if err != nil {
		t.Fatal(err)
	}
	if hooks.Echo == nil {
		hooks.Echo = func(_ context.Context, addr netip.Addr, payload []byte) error {
			*calls = append(*calls, echoCall{addr: addr, payload: append([]byte(nil), payload...)})
			return nil
		}
	}
	lookup := func(_ context.Context, name string) ([]netip.Addr, error) {
		if name == "www.baidu.com" {
			return []netip.Addr{netip.MustParseAddr("198.18.1.236")}, nil
		}
		return nil, nil
	}
	return NewWith(access, hooks, lookup, nil)
}

func TestEchoFollowsEgressRules(t *testing.T) {
	ctx := context.Background()
	resolved := netip.MustParseAddr("198.18.1.236")
	unlistedPublic := netip.MustParseAddr("223.5.5.5")
	private := netip.MustParseAddr("192.168.1.10")
	payload := []byte("vessel-ping-payload")

	t.Run("an allowed name covers the address the guest was given", func(t *testing.T) {
		var calls []echoCall
		b := echoBackend(t, []*net.AllowPolicy{net.Allow("www.baidu.com")}, nil, Hooks{}, &calls)
		if _, err := b.Lookup(ctx, "www.baidu.com"); err != nil {
			t.Fatal(err)
		}
		if err := b.Echo(ctx, resolved, payload); err != nil {
			t.Fatalf("Echo: %v", err)
		}
		if len(calls) != 1 || calls[0].addr != resolved || string(calls[0].payload) != string(payload) {
			t.Fatalf("host echo calls = %+v", calls)
		}
	})

	t.Run("an address the guest did not resolve is denied", func(t *testing.T) {
		var calls []echoCall
		b := echoBackend(t, []*net.AllowPolicy{net.Allow("www.baidu.com")}, nil, Hooks{}, &calls)
		if err := b.Echo(ctx, unlistedPublic, payload); !errors.Is(err, netstack.ErrDenied) {
			t.Fatalf("Echo = %v, want ErrDenied", err)
		}
		if len(calls) != 0 {
			t.Fatalf("denied echo reached the host: %+v", calls)
		}
	})

	t.Run("a port-restricted allow rule does not permit echo", func(t *testing.T) {
		var calls []echoCall
		b := echoBackend(t, []*net.AllowPolicy{net.Allow("www.baidu.com").Port(80, 443)}, nil, Hooks{}, &calls)
		if _, err := b.Lookup(ctx, "www.baidu.com"); err != nil {
			t.Fatal(err)
		}
		if err := b.Echo(ctx, resolved, payload); !errors.Is(err, netstack.ErrDenied) {
			t.Fatalf("Echo = %v, want ErrDenied", err)
		}
		if len(calls) != 0 {
			t.Fatalf("port-restricted echo reached the host: %+v", calls)
		}
	})

	t.Run("allow all covers public addresses but private ones need permission", func(t *testing.T) {
		var calls []echoCall
		b := echoBackend(t, []*net.AllowPolicy{net.AllowAll()}, nil, Hooks{}, &calls)
		if err := b.Echo(ctx, unlistedPublic, payload); err != nil {
			t.Fatalf("Echo(public): %v", err)
		}
		if err := b.Echo(ctx, private, payload); !errors.Is(err, netstack.ErrDenied) {
			t.Fatalf("Echo(private) = %v, want ErrDenied", err)
		}
		if len(calls) != 1 || calls[0].addr != unlistedPublic {
			t.Fatalf("host echo calls = %+v", calls)
		}
	})

	t.Run("allow private lets an allowed rule reach a private address", func(t *testing.T) {
		var calls []echoCall
		b := echoBackend(t, []*net.AllowPolicy{net.AllowAll().AllowPrivateIP()}, nil, Hooks{}, &calls)
		if err := b.Echo(ctx, private, payload); err != nil {
			t.Fatalf("Echo(private): %v", err)
		}
	})

	t.Run("deny wins over allow", func(t *testing.T) {
		var calls []echoCall
		b := echoBackend(t, []*net.AllowPolicy{net.AllowAll()}, []*net.DenyPolicy{net.Deny("223.5.5.5")}, Hooks{}, &calls)
		if err := b.Echo(ctx, unlistedPublic, payload); !errors.Is(err, netstack.ErrDenied) {
			t.Fatalf("Echo = %v, want ErrDenied", err)
		}
		if len(calls) != 0 {
			t.Fatalf("denied echo reached the host: %+v", calls)
		}
	})

	t.Run("permit decides destinations no rule decides", func(t *testing.T) {
		var calls []echoCall
		var asked net.Destination
		hooks := Hooks{
			Permit: func(_ context.Context, to net.Destination) bool {
				asked = to
				return to.Network == "icmp" && to.Addr == unlistedPublic
			},
		}
		b := echoBackend(t, nil, nil, hooks, &calls)
		if err := b.Echo(ctx, unlistedPublic, payload); err != nil {
			t.Fatalf("Echo: %v", err)
		}
		if asked.Network != "icmp" || asked.Addr != unlistedPublic || asked.Port != 0 {
			t.Fatalf("Permit asked about %+v", asked)
		}
		if len(calls) != 1 {
			t.Fatalf("host echo calls = %+v", calls)
		}
	})
}
