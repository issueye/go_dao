package netstack

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"testing"
	"time"
)

type echoTestBackend struct {
	reply   error
	addr    netip.Addr
	payload []byte
	called  chan struct{}
}

func (b *echoTestBackend) Lookup(context.Context, string) ([]netip.Addr, error) {
	return nil, errors.New("not used")
}

func (b *echoTestBackend) DialTCP(context.Context, netip.AddrPort) (Conn, error) {
	return nil, errors.New("not used")
}

func (b *echoTestBackend) DialUDP(context.Context, netip.AddrPort) (Conn, error) {
	return nil, errors.New("not used")
}

func (b *echoTestBackend) Echo(_ context.Context, addr netip.Addr, payload []byte) error {
	b.addr = addr
	b.payload = append([]byte(nil), payload...)
	close(b.called)
	return b.reply
}

func echoRequest(id, seq uint16, data []byte) []byte {
	msg := make([]byte, 8+len(data))
	msg[0] = 8 // echo request
	binary.BigEndian.PutUint16(msg[4:], id)
	binary.BigEndian.PutUint16(msg[6:], seq)
	copy(msg[8:], data)
	binary.BigEndian.PutUint16(msg[2:], fold(sum16(msg, 0)))
	return msg
}

func receiveFrame(t *testing.T, frames <-chan []byte) []byte {
	t.Helper()
	select {
	case frame := <-frames:
		return frame
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a frame for the guest")
		return nil
	}
}

func TestRemoteEchoIsRelayedThroughEchoer(t *testing.T) {
	backend := &echoTestBackend{called: make(chan struct{})}
	frames := make(chan []byte, 1)
	s := New(backend, func(frame []byte) {
		frames <- append([]byte(nil), frame...)
	})
	defer s.Close()

	data := []byte("vessel echo payload")
	request := echoRequest(0x1234, 7, data)
	remoteIP := netip.MustParseAddr("198.18.1.236").As4()
	dst := binary.BigEndian.Uint32(remoteIP[:])
	s.mu.Lock()
	s.icmpInput(request, guestIP, dst, nil)
	s.mu.Unlock()

	select {
	case <-backend.called:
	case <-time.After(2 * time.Second):
		t.Fatal("backend Echo was not called")
	}
	if backend.addr != netip.MustParseAddr("198.18.1.236") || !bytes.Equal(backend.payload, data) {
		t.Fatalf("host echo = %s %q", backend.addr, backend.payload)
	}

	frame := receiveFrame(t, frames)
	if len(frame) != 34+len(request) {
		t.Fatalf("reply frame length = %d, want %d", len(frame), 34+len(request))
	}
	if binary.BigEndian.Uint16(frame[12:14]) != etherIPv4 || frame[14]>>4 != 4 || frame[23] != protoICMP {
		t.Fatalf("reply is not an IPv4 ICMP frame: % x", frame[12:34])
	}
	if got := binary.BigEndian.Uint32(frame[26:30]); got != dst {
		t.Fatalf("reply source = %08x, want remote %08x", got, dst)
	}
	if got := binary.BigEndian.Uint32(frame[30:34]); got != guestIP {
		t.Fatalf("reply destination = %08x, want guest %08x", got, guestIP)
	}
	reply := frame[34:]
	if reply[0] != 0 || reply[1] != 0 {
		t.Fatalf("ICMP type/code = %d/%d, want echo reply 0/0", reply[0], reply[1])
	}
	if binary.BigEndian.Uint16(reply[4:6]) != 0x1234 || binary.BigEndian.Uint16(reply[6:8]) != 7 {
		t.Fatalf("echo id/seq = %04x/%d, want 1234/7", binary.BigEndian.Uint16(reply[4:6]), binary.BigEndian.Uint16(reply[6:8]))
	}
	if !bytes.Equal(reply[8:], data) {
		t.Fatalf("echo data = %q, want %q", reply[8:], data)
	}
	if fold(sum16(reply, 0)) != 0 {
		t.Fatal("reply has an invalid ICMP checksum")
	}
}

func TestRemoteEchoRefusalFollowsBackendPolicy(t *testing.T) {
	backend := &echoTestBackend{reply: ErrDenied, called: make(chan struct{})}
	frames := make(chan []byte, 1)
	s := New(backend, func(frame []byte) {
		frames <- append([]byte(nil), frame...)
	})
	defer s.Close()

	request := echoRequest(0x2222, 1, []byte("blocked"))
	dst := binary.BigEndian.Uint32(netip.MustParseAddr("223.5.5.5").AsSlice())
	quote := []byte("quoted request bytes")
	s.mu.Lock()
	s.icmpInput(request, guestIP, dst, quote)
	s.mu.Unlock()
	<-backend.called

	frame := receiveFrame(t, frames)
	reply := frame[34:]
	if frame[23] != protoICMP || reply[0] != 3 || reply[1] != icmpProhibited {
		t.Fatalf("refusal type/code = %d/%d, want ICMP unreachable/prohibited", reply[0], reply[1])
	}
	if got := binary.BigEndian.Uint32(frame[26:30]); got != gatewayIP {
		t.Fatalf("refusal source = %08x, want gateway %08x", got, gatewayIP)
	}
	if got := binary.BigEndian.Uint32(frame[30:34]); got != guestIP {
		t.Fatalf("refusal destination = %08x, want guest %08x", got, guestIP)
	}
	if !bytes.Equal(reply[8:], quote) {
		t.Fatalf("refusal quoted %q, want %q", reply[8:], quote)
	}
	if fold(sum16(reply, 0)) != 0 {
		t.Fatal("refusal has an invalid ICMP checksum")
	}
}
