//go:build windows

package egress

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const echoTimeout = 4 * time.Second

var (
	iphlpapi            = syscall.NewLazyDLL("iphlpapi.dll")
	procIcmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho    = iphlpapi.NewProc("IcmpSendEcho")
)

// pingHost sends an IPv4 echo request through the Windows ICMP helper.
// IcmpSendEcho needs no elevated privileges, unlike a raw ICMP socket,
// and uses the host's routing and proxy rules. A reply counts only when
// Windows reports IP_SUCCESS for it; a timeout or an ICMP error from the
// path is returned as an error for the stack to drop or refuse.
func pingHost(ctx context.Context, addr netip.Addr, payload []byte) error {
	addr = addr.Unmap()
	if !addr.Is4() {
		return errors.New("egress: ICMP echo needs an IPv4 address")
	}
	if len(payload) > 0xffff {
		return errors.New("egress: ICMP echo payload is too large")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	timeout := echoTimeout
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return context.DeadlineExceeded
		}
		timeout = min(timeout, remaining)
	}

	handle, _, callErr := procIcmpCreateFile.Call()
	if handle == 0 || handle == uintptr(syscall.InvalidHandle) {
		return fmt.Errorf("icmp echo: IcmpCreateFile: %w", callErr)
	}
	defer procIcmpCloseHandle.Call(handle)

	ip := addr.As4()
	// IPAddr carries the address in network byte order. Its numeric value
	// as a Windows ULONG is therefore the little-endian reading of ip.
	destination := binary.LittleEndian.Uint32(ip[:])
	var data uintptr
	if len(payload) > 0 {
		data = uintptr(unsafe.Pointer(&payload[0]))
	}
	// sizeof(ICMP_ECHO_REPLY) is 40 on 64-bit Windows and 36 on 32-bit;
	// Windows requires room for the header, the request data and eight
	// extra bytes, so the aligned 64-byte allowance covers both.
	reply := make([]byte, 64+len(payload)+16)
	count, _, callErr := procIcmpSendEcho.Call(
		handle,
		uintptr(destination),
		data,
		uintptr(len(payload)),
		0,
		uintptr(unsafe.Pointer(&reply[0])),
		uintptr(len(reply)),
		uintptr(timeout.Milliseconds()),
	)
	runtime.KeepAlive(payload)
	runtime.KeepAlive(reply)
	if count == 0 {
		return fmt.Errorf("icmp echo to %s: %w", addr, callErr)
	}
	// ICMP_ECHO_REPLY.Status is the second DWORD, in host byte order.
	if status := binary.LittleEndian.Uint32(reply[4:8]); status != 0 {
		return fmt.Errorf("icmp echo to %s: reply status %d", addr, status)
	}
	return nil
}
