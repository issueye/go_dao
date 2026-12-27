package linux

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/goccy/go-linux/internal/netstack"
)

// recordingBackend stands in for the host egress rules of a networkBackend.
type recordingBackend struct {
	tcp  []netip.AddrPort
	udp  []netip.AddrPort
	echo []netip.Addr
}

func (b *recordingBackend) Lookup(context.Context, string) ([]netip.Addr, error) {
	return nil, errors.New("not used")
}

func (b *recordingBackend) DialTCP(_ context.Context, addr netip.AddrPort) (netstack.Conn, error) {
	b.tcp = append(b.tcp, addr)
	return nil, nil
}

func (b *recordingBackend) DialUDP(_ context.Context, addr netip.AddrPort) (netstack.Conn, error) {
	b.udp = append(b.udp, addr)
	return nil, nil
}

func (b *recordingBackend) Echo(_ context.Context, addr netip.Addr, _ []byte) error {
	b.echo = append(b.echo, addr)
	return nil
}

func TestNetworkLeavesUnassignedAddressesToEgress(t *testing.T) {
	ctx := context.Background()
	owned := netip.MustParseAddr("198.18.0.1")
	// A host proxy's fake-IP DNS hands out addresses in RFC 2544 space too.
	// Only addresses actually given to members belong to the network.
	external := netip.MustParseAddr("198.18.1.236")
	network := &Network{members: map[string]member{
		"offline": {addr: owned, disconnected: true},
	}}
	host := &recordingBackend{}
	b := &networkBackend{Backend: host, joins: []NetworkJoin{{Network: network, Name: "app"}}}

	tcpAddr := netip.AddrPortFrom(external, 80)
	if _, err := b.DialTCP(ctx, tcpAddr); err != nil {
		t.Fatalf("DialTCP(unassigned) = %v", err)
	}
	udpAddr := netip.AddrPortFrom(external, 53)
	if _, err := b.DialUDP(ctx, udpAddr); err != nil {
		t.Fatalf("DialUDP(unassigned) = %v", err)
	}
	if err := b.Echo(ctx, external, []byte("ping")); err != nil {
		t.Fatalf("Echo(unassigned) = %v", err)
	}
	if len(host.tcp) != 1 || host.tcp[0] != tcpAddr {
		t.Fatalf("egress TCP calls = %v, want %v", host.tcp, tcpAddr)
	}
	if len(host.udp) != 1 || host.udp[0] != udpAddr {
		t.Fatalf("egress UDP calls = %v, want %v", host.udp, udpAddr)
	}
	if len(host.echo) != 1 || host.echo[0] != external {
		t.Fatalf("egress echo calls = %v, want %v", host.echo, external)
	}

	// An address the network really handed out is still internal-only:
	// while its member is disconnected it leads nowhere, never outside.
	if _, err := b.DialTCP(ctx, netip.AddrPortFrom(owned, 80)); !errors.Is(err, netstack.ErrDenied) {
		t.Fatalf("DialTCP(owned, disconnected) = %v, want ErrDenied", err)
	}
	if _, err := b.DialUDP(ctx, netip.AddrPortFrom(owned, 53)); !errors.Is(err, netstack.ErrDenied) {
		t.Fatalf("DialUDP(owned, disconnected) = %v, want ErrDenied", err)
	}
	if err := b.Echo(ctx, owned, []byte("ping")); !errors.Is(err, netstack.ErrDenied) {
		t.Fatalf("Echo(owned) = %v, want ErrDenied", err)
	}
	if len(host.tcp) != 1 || len(host.udp) != 1 || len(host.echo) != 1 {
		t.Fatal("an owned internal address reached the external backend")
	}
}

func TestNetworkAssignsRequestedMemberAddresses(t *testing.T) {
	var network Network
	alpha := netip.MustParseAddr("172.30.0.1")
	beta := netip.MustParseAddr("172.30.0.2")
	if err := network.join("alpha", false, nil, alpha, nil); err != nil {
		t.Fatalf("join alpha: %v", err)
	}
	if err := network.join("beta", false, nil, beta, nil); err != nil {
		t.Fatalf("join beta: %v", err)
	}
	if got, ok := network.own("alpha"); !ok || got != alpha {
		t.Fatalf("alpha address = %v, %v", got, ok)
	}
	if got, ok := network.own("beta"); !ok || got != beta {
		t.Fatalf("beta address = %v, %v", got, ok)
	}
	if err := network.join("copycat", false, nil, beta, nil); err == nil {
		t.Fatal("two members were allowed to share one address")
	}
	if err := network.join("bad", false, nil, netip.MustParseAddr("127.0.0.1"), nil); err == nil {
		t.Fatal("loopback was accepted as a member address")
	}

	host := &recordingBackend{}
	b := &networkBackend{Backend: host, joins: []NetworkJoin{{Network: &network, Name: "alpha"}}}
	if err := b.Echo(context.Background(), beta, []byte("ping")); err != nil {
		t.Fatalf("Echo(beta) = %v, want virtual link reply", err)
	}
	if len(host.echo) != 0 {
		t.Fatalf("member echo left the virtual network: %v", host.echo)
	}
}

func TestNetworkAutoAddressSkipsRequestedOnes(t *testing.T) {
	var network Network
	first := netip.MustParseAddr("198.18.0.1")
	if err := network.join("first", false, nil, first, nil); err != nil {
		t.Fatal(err)
	}
	if err := network.join("auto", false, nil, netip.Addr{}, nil); err != nil {
		t.Fatal(err)
	}
	got, ok := network.own("auto")
	if !ok || got.String() != "198.18.0.2" {
		t.Fatalf("automatic address = %v, %v; want 198.18.0.2", got, ok)
	}
}
