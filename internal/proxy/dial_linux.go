package proxy

import (
	"fmt"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const userTimeout = 30 * time.Second

var dialControl = setUserTimeout

// setUserTimeout makes the kernel drop a connection whose sent data has gone
// unacknowledged for userTimeout. Without it, Linux retransmits for about 15 minutes,
// even when a VPN that came up is routing the connection's packets into a tunnel that
// drops them.
//
// A connection with nothing unacknowledged, such as an idle one or a stalled download,
// takes longer: the kernel checks the limit there only when a keep-alive probe is due.
// With dialKeepAlive at 30 s, the first probe goes out after 30 s idle, and the check
// when the next is due, 15 s later, ends the connection, 45 s in.
//
// The option also applies while connecting, so a dial gives up after userTimeout, before
// dialTimeout.
func setUserTimeout(network, _ string, c syscall.RawConn) error {
	// A TCP option on any other socket would fail the dial.
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil
	}
	var err error
	if cerr := c.Control(func(fd uintptr) {
		err = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT, int(userTimeout.Milliseconds()))
	}); cerr != nil {
		return cerr
	}
	if err != nil {
		return fmt.Errorf("set TCP_USER_TIMEOUT: %w", err)
	}
	return nil
}
