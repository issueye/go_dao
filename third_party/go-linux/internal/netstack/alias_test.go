package netstack

import (
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"testing"
)

type refusedTCPBackend struct{ echoTestBackend }

func (b *refusedTCPBackend) DialTCP(context.Context, netip.AddrPort) (Conn, error) {
	return nil, errors.New("connection refused for test")
}

// A guest may send from an address aliased on eth0 (Vessel assigns each
// member its own /32). Replies must return to that source address, not to
// the stack's fixed primary guestIP.
func TestTCPRepliesGoToTheGuestsActualSourceAddress(t *testing.T) {
	frames := make(chan []byte, 1)
	s := New(&refusedTCPBackend{}, func(frame []byte) {
		frames <- append([]byte(nil), frame...)
	})
	defer s.Close()

	source := netip.MustParseAddr("172.30.0.1").As4()
	remote := netip.MustParseAddr("172.30.0.2").As4()
	guest := binary.BigEndian.Uint32(source[:])
	server := binary.BigEndian.Uint32(remote[:])
	syn := make([]byte, 20)
	binary.BigEndian.PutUint16(syn[0:], 40000)
	binary.BigEndian.PutUint16(syn[2:], 8080)
	binary.BigEndian.PutUint32(syn[4:], 1000)
	syn[12] = 5 << 4
	syn[13] = flagSYN
	binary.BigEndian.PutUint16(syn[14:], 65535)

	s.mu.Lock()
	s.tcpInput(syn, guest, server, false)
	s.mu.Unlock()
	frame := receiveFrame(t, frames)
	if len(frame) != 34+20 || frame[23] != protoTCP {
		t.Fatalf("reply is not a bare TCP segment: % x", frame)
	}
	if got := binary.BigEndian.Uint32(frame[26:30]); got != server {
		t.Fatalf("reply source = %08x, want remote %08x", got, server)
	}
	if got := binary.BigEndian.Uint32(frame[30:34]); got != guest {
		t.Fatalf("reply destination = %08x, want guest alias %08x (not 10.0.2.15)", got, guest)
	}
	segment := frame[34:]
	if flags := segment[13]; flags&(flagRST|flagACK) != flagRST|flagACK {
		t.Fatalf("TCP flags = %#x, want RST|ACK after refused host dial", flags)
	}
	if fold(sum16(segment, transportPseudo(server, guest, protoTCP, len(segment)))) != 0 {
		t.Fatal("TCP reply has an invalid checksum for the aliased source")
	}
}

func transportPseudo(src, dst uint32, proto byte, size int) uint32 {
	return src>>16 + src&0xffff + dst>>16 + dst&0xffff + uint32(proto) + uint32(size)
}
