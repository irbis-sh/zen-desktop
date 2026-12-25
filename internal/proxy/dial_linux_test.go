package proxy

import (
	"net"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestDialSetsUserTimeout(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	_, port, _ := net.SplitHostPort(ln.Addr().String())

	// With a resolver, p.dial sends a dotted name to dnsDialer and an IP address to
	// netDialer.
	p := newTestProxy(t, (&fakeDNS{}).resolver())
	for _, host := range []string{"news.example", "127.0.0.1"} {
		conn, err := p.dial(t.Context(), "tcp", net.JoinHostPort(host, port))
		if err != nil {
			t.Fatalf("dial %s: %v", host, err)
		}
		t.Cleanup(func() { conn.Close() })

		rawConn, err := conn.(syscall.Conn).SyscallConn()
		if err != nil {
			t.Fatalf("get raw conn: %v", err)
		}
		var got int
		if cerr := rawConn.Control(func(fd uintptr) {
			got, err = unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT)
		}); cerr != nil {
			t.Fatalf("control: %v", cerr)
		}
		if err != nil {
			t.Fatalf("getsockopt: %v", err)
		}
		if want := int(userTimeout.Milliseconds()); got != want {
			t.Errorf("dial %s: TCP_USER_TIMEOUT = %d ms, want %d", host, got, want)
		}
	}
}
