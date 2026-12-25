//go:build !linux

package proxy

import "syscall"

// dialControl is nil outside Linux. macOS gives up on a dead connection after 20 to 50 s
// by itself. Windows documents a retransmission limit of its own
// (TcpMaxDataRetransmissions), but a VPN coming up was never measured there. If
// connections there hang after a VPN comes up, TCP_MAXRT is Windows' equivalent of
// TCP_USER_TIMEOUT.
var dialControl func(network, address string, c syscall.RawConn) error
