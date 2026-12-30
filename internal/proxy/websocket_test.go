package proxy

import (
	"bufio"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestWebsocketForwardsFrameSentWithHandshake covers a server that speaks first, as
// chat and live-update servers often do: its first frame goes out in the same write as
// the 101, so the proxy reads both in one go. The frame must still reach the client.
func TestWebsocketForwardsFrameSentWithHandshake(t *testing.T) {
	t.Parallel()

	// An unmasked text frame carrying "hello" (RFC 6455, section 5.2).
	const greeting = "\x81\x05hello"
	upstream := startCannedUpstream(t, "HTTP/1.1 101 Switching Protocols\r\n"+
		"Upgrade: websocket\r\n"+
		"Connection: Upgrade\r\n"+
		"\r\n"+
		greeting)

	// A raw connection rather than proxyClient: the client's timeout stops bounding reads
	// once a 101 hands over the connection, so without the deadline a regression hangs.
	conn, err := net.DialTimeout("tcp", startTestProxy(t, nil), backstopTimeout)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(backstopTimeout)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	br := websocketUpgrade(t, conn, "http://"+upstream+"/", true)

	got := make([]byte, len(greeting))
	if _, err := io.ReadFull(br, got); err != nil {
		t.Fatalf("read greeting: %v", err)
	}
	if string(got) != greeting {
		t.Fatalf("greeting = %q, want %q", got, greeting)
	}
}

// TestWebsocketPassesUpstreamEOFToClient covers a server that closes the connection
// after the handshake while the client waits for a frame. The client must get EOF.
func TestWebsocketPassesUpstreamEOFToClient(t *testing.T) {
	t.Parallel()

	upstream := startCannedUpstream(t, "HTTP/1.1 101 Switching Protocols\r\n"+
		"Upgrade: websocket\r\n"+
		"Connection: Upgrade\r\n"+
		"\r\n")

	conn, err := net.DialTimeout("tcp", startTestProxy(t, nil), backstopTimeout)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(backstopTimeout)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	br := websocketUpgrade(t, conn, "http://"+upstream+"/", true)

	if _, err := br.ReadByte(); err != io.EOF {
		t.Fatalf("read = %v, want EOF", err)
	}
}

// TestWebsocketRejectedCertificateTunnelsAddress covers a server whose certificate Zen rejects but
// the client accepts, such as a self-signed one. The client's next connection must reach it.
func TestWebsocketRejectedCertificateTunnelsAddress(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(answerOrEcho))
	t.Cleanup(srv.Close)
	p, target := newUpstreamTestProxy(t, srv)
	p.requestTransport.TLSClientConfig = nil // don't trust srv
	proxyAddr := serveTestProxy(t, p)

	conn := mitmHandshake(t, proxyAddr, target, upstreamTestHost)
	req := writeUpgrade(t, conn, "https://"+target+"/", false)
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatalf("read handshake response: %v", err)
	}
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadGateway)
	}

	websocketEcho(t, mitmHandshake(t, proxyAddr, target, upstreamTestHost), "https://"+target+"/", false)
}

// TestWebsocketRefusedHelloIsNotExempted covers a server that refuses Go's hello. It may
// still accept the client's, which ordinary requests are sent with, so filtering stays on.
func TestWebsocketRefusedHelloIsNotExempted(t *testing.T) {
	t.Parallel()

	srv := httptest.NewUnstartedServer(http.HandlerFunc(answerOrEcho))
	srv.TLS = &tls.Config{
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			return nil, errors.New("hello refused")
		},
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	p, target := newUpstreamTestProxy(t, srv)

	conn := mitmHandshake(t, serveTestProxy(t, p), target, upstreamTestHost)
	req := writeUpgrade(t, conn, "https://"+target+"/", false)
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatalf("read handshake response: %v", err)
	}
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadGateway)
	}

	if p.isTransparent(target) {
		t.Fatalf("isTransparent(%q) = true, want false", target)
	}
}

// TestStopClosesWebsockets covers both ways a WebSocket reaches the proxy: over plain
// HTTP, and inside a MITM session.
func TestStopClosesWebsockets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		startServer func(http.Handler) *httptest.Server
		connect     func(t *testing.T, proxyAddr, target string) *bufio.Reader
	}{
		{"plain HTTP", httptest.NewServer, func(t *testing.T, proxyAddr, target string) *bufio.Reader {
			return websocketUpgrade(t, dialProxy(t, proxyAddr), "http://"+target+"/", true)
		}},
		{"MITM", httptest.NewTLSServer, func(t *testing.T, proxyAddr, target string) *bufio.Reader {
			return websocketUpgrade(t, mitmHandshake(t, proxyAddr, target, upstreamTestHost), "https://"+target+"/", false)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			upstreamEnded := make(chan struct{})
			srv := tt.startServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				answerOrEcho(w, r)
				close(upstreamEnded)
			}))
			t.Cleanup(srv.Close)
			p, target := newUpstreamTestProxy(t, srv)
			br := tt.connect(t, serveTestProxy(t, p), target)

			if err := p.Stop(); err != nil {
				t.Fatalf("stop proxy: %v", err)
			}

			checkClosed(t, br)
			receive(t, upstreamEnded, "upstream connection still open after Stop")
		})
	}
}

// TestStopEndsWebsocketHandshake covers a server that never answers the upgrade. The proxy
// is then only reading from the server, so closing the client's side isn't enough. The
// client must not get a 502 for the handshake that Stop cut short.
func TestStopEndsWebsocketHandshake(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		startServer func(http.Handler) *httptest.Server
		sendUpgrade func(t *testing.T, proxyAddr, target string) net.Conn
	}{
		{"plain HTTP", httptest.NewServer, func(t *testing.T, proxyAddr, target string) net.Conn {
			conn := dialProxy(t, proxyAddr)
			writeUpgrade(t, conn, "http://"+target+"/", true)
			return conn
		}},
		{"MITM", httptest.NewTLSServer, func(t *testing.T, proxyAddr, target string) net.Conn {
			conn := mitmHandshake(t, proxyAddr, target, upstreamTestHost)
			writeUpgrade(t, conn, "https://"+target+"/", false)
			return conn
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handling := make(chan struct{})
			upstreamEnded := make(chan struct{})
			srv := tt.startServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				close(handling)
				<-r.Context().Done()
				close(upstreamEnded)
			}))
			// Close waits for the handler, which a regression would leave running.
			t.Cleanup(func() {
				srv.CloseClientConnections()
				srv.Close()
			})
			p, target := newUpstreamTestProxy(t, srv)
			conn := tt.sendUpgrade(t, serveTestProxy(t, p), target)
			receive(t, handling, "upgrade never reached the server")

			if err := p.Stop(); err != nil {
				t.Fatalf("stop proxy: %v", err)
			}

			receive(t, upstreamEnded, "upstream connection still open after Stop")
			checkClosed(t, conn)
		})
	}
}

// startCannedUpstream starts a server that accepts one connection, reads a request
// from it, and answers with reply in a single write. It returns the server's address.
func startCannedUpstream(t *testing.T, reply string) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// Closing with the request unread would send a RST, which can discard the reply
		// before the proxy reads it.
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		io.WriteString(conn, reply)
	}()

	return ln.Addr().String()
}

// websocketUpgrade sends a WebSocket upgrade request for target over conn, written in
// proxy form if viaProxy is set, and fails unless the answer is a 101. It returns the
// reader to read the frames that follow from.
func websocketUpgrade(t *testing.T, conn io.ReadWriter, target string, viaProxy bool) *bufio.Reader {
	t.Helper()

	req := writeUpgrade(t, conn, target, viaProxy)

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatalf("read handshake response: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusSwitchingProtocols)
	}
	return br
}

// writeUpgrade sends the upgrade request described at websocketUpgrade, and returns it for
// reading the response.
func writeUpgrade(t *testing.T, conn io.Writer, target string, viaProxy bool) *http.Request {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	write := req.Write
	if viaProxy {
		write = req.WriteProxy
	}
	if err := write(conn); err != nil {
		t.Fatalf("write request: %v", err)
	}
	return req
}
