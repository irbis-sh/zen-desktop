package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irbis-sh/zen-desktop/internal/process"
	"github.com/irbis-sh/zen-desktop/internal/routing"
)

// TestNetDialerIsBounded pins the property every outbound path leans on: the shared
// dialers must impose a usable connect timeout. Zero is no timeout at all and hands the
// wait back to the OS - over two minutes on Linux. Negative is degenerate the other
// way: net.Dialer reads it as an already-expired deadline, so every dial fails at once.
// The behavioural tests here supply a timeout of their own, so none of them can catch
// either. What is pinned is the bound, not the value; 60s stays open to retuning.
func TestNetDialerIsBounded(t *testing.T) {
	t.Parallel()

	p := newTestProxy(t, &net.Resolver{})

	if p.netDialer.Timeout <= 0 {
		t.Fatalf("netDialer.Timeout = %v, want > 0: an unbounded dial leaves the wait to the OS connect timeout", p.netDialer.Timeout)
	}
	if p.dnsDialer.Timeout <= 0 {
		t.Fatalf("dnsDialer.Timeout = %v, want > 0: an unbounded dial leaves the wait to the OS connect timeout", p.dnsDialer.Timeout)
	}
}

// TestBodyOutlastsResponseHeaderTimeout holds the proxy to the only bound it may impose
// on a response: the wait for headers. Once headers arrive the body may take as long as
// it takes, which is what large downloads, SSE and long-lived streams all depend on.
func TestBodyOutlastsResponseHeaderTimeout(t *testing.T) {
	t.Parallel()

	const (
		headerTimeout = 250 * time.Millisecond
		// Kept a multiple of headerTimeout rather than equal to it, so that retuning either
		// constant cannot land a write on top of the header deadline.
		chunkDelay = 2 * headerTimeout
		chunks     = 4
	)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		rc := http.NewResponseController(w)
		// Flush the headers before the first sleep. The deadline being exercised runs only
		// until headers arrive, so without this the first body write would also be the
		// first header byte and the test would measure the wrong thing.
		w.WriteHeader(http.StatusOK)
		rc.Flush()

		// Total body time is chunks*chunkDelay, well past headerTimeout.
		for range chunks {
			time.Sleep(chunkDelay)
			io.WriteString(w, "x")
			rc.Flush()
		}
	}))
	defer target.Close()

	addr := startTestProxy(t, func(p *Proxy) {
		p.requestTransport.ResponseHeaderTimeout = headerTimeout
	})
	client := proxyClient(t, addr)

	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatalf("get through proxy: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if want := strings.Repeat("x", chunks); string(body) != want {
		t.Fatalf("body = %q, want %q", body, want)
	}
}

// TestStallBeforeHeadersReturns502 covers the bound itself: a server that accepts the
// connection and then never answers must not hold the client open indefinitely.
func TestStallBeforeHeadersReturns502(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-release
	}))
	// Defer order is load-bearing. httptest.Server.Close waits for in-flight
	// handlers, and this handler only returns once released - the proxy hanging up
	// upstream does not wake it. Defers run last-in-first-out, so releasing must be
	// deferred after Close to run before it.
	defer target.Close()
	defer close(release)

	addr := startTestProxy(t, func(p *Proxy) {
		p.requestTransport.ResponseHeaderTimeout = 100 * time.Millisecond
	})
	client := proxyClient(t, addr)

	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatalf("get through proxy: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadGateway)
	}
}

// TestTunnelForwardsTraffic covers the CONNECT path end to end, so that changes to how
// the tunnel dials cannot quietly break the tunnel itself. No TLS is involved: httptest
// listens on 127.0.0.1, and proxyConnect sends bare IPs down the tunnel rather than
// MITM'ing them.
func TestTunnelForwardsTraffic(t *testing.T) {
	t.Parallel()

	const want = "through the tunnel"
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, want)
	}))
	defer target.Close()

	addr := startTestProxy(t, nil)

	conn, br, resp := connectThrough(t, addr, target.Listener.Addr().String())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	req, err := http.NewRequest(http.MethodGet, target.URL, nil)
	if err != nil {
		t.Fatalf("build tunnelled request: %v", err)
	}
	if err := req.Write(conn); err != nil {
		t.Fatalf("write tunnelled request: %v", err)
	}

	tunnelled, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatalf("read tunnelled response: %v", err)
	}
	defer tunnelled.Body.Close()

	body, err := io.ReadAll(tunnelled.Body)
	if err != nil {
		t.Fatalf("read tunnelled body: %v", err)
	}
	if string(body) != want {
		t.Fatalf("body = %q, want %q", body, want)
	}
}

// TestTunnelPassesUpstreamEOFToClient covers a server that sends a response and closes
// while the client stays connected and sends nothing more. The client must get all of
// the response, then EOF, instead of waiting for more.
func TestTunnelPassesUpstreamEOFToClient(t *testing.T) {
	t.Parallel()

	want := bytes.Repeat([]byte("x"), 1<<20)
	upstream := startTunnelUpstream(t, func(conn net.Conn) {
		if _, err := bufio.NewReader(conn).ReadString('\n'); err != nil {
			return
		}
		conn.Write(want)
	})

	conn, br, resp := connectThrough(t, startTestProxy(t, nil), upstream)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if _, err := io.WriteString(conn, "request\n"); err != nil {
		t.Fatalf("write request: %v", err)
	}

	got, err := io.ReadAll(br)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}
}

// TestTunnelPassesClientEOFToUpstream covers a client that half-closes after sending its
// request, and a server that answers only once it reads EOF.
func TestTunnelPassesClientEOFToUpstream(t *testing.T) {
	t.Parallel()

	const want = "response"
	upstream := startTunnelUpstream(t, func(conn net.Conn) {
		if _, err := io.ReadAll(conn); err != nil {
			return
		}
		io.WriteString(conn, want)
	})

	conn, br, resp := connectThrough(t, startTestProxy(t, nil), upstream)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if _, err := io.WriteString(conn, "request"); err != nil {
		t.Fatalf("write request: %v", err)
	}
	if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatalf("close write: %v", err)
	}

	got, err := io.ReadAll(br)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if string(got) != want {
		t.Fatalf("response = %q, want %q", got, want)
	}
}

// TestTunnelClosesBothOnUpstreamReset covers an upstream connection that fails while
// the client waits for a response and sends nothing. The tunnel must close both sides
// without waiting for the client, which an EOF passed on with CloseWrite would do.
func TestTunnelClosesBothOnUpstreamReset(t *testing.T) {
	t.Parallel()

	client, clientSide := tcpPair(t)
	upstream, upstreamSide := tcpPair(t)

	done := make(chan struct{})
	go func() {
		linkBidirectionalTunnel(clientSide, upstreamSide)
		close(done)
	}()

	// With a zero linger, Close sends a reset instead of a FIN.
	if err := upstream.(*net.TCPConn).SetLinger(0); err != nil {
		t.Fatalf("set linger: %v", err)
	}
	upstream.Close()

	select {
	case <-done:
	case <-time.After(backstopTimeout):
		t.Fatal("tunnel still open after the upstream reset")
	}
	if _, err := client.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("client read = %v, want EOF", err)
	}
}

// TestStopClosesTunnels checks both ends of a tunnel. The client and the server send
// nothing, so only the proxy can end it.
func TestStopClosesTunnels(t *testing.T) {
	t.Parallel()

	upstreamClosed := make(chan struct{})
	upstream := startTunnelUpstream(t, func(conn net.Conn) {
		conn.Read(make([]byte, 1))
		close(upstreamClosed)
	})

	p := newTestProxy(t, nil)
	_, br, resp := connectThrough(t, serveTestProxy(t, p), upstream)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if err := p.Stop(); err != nil {
		t.Fatalf("stop proxy: %v", err)
	}

	checkClosed(t, br)
	receive(t, upstreamClosed, "upstream connection still open after Stop")
}

// TestCancelEndsHalfClosedTunnel covers Stop reaching a tunnel whose client has sent its
// EOF and whose server stays silent. Closing the client's side doesn't end that one: the
// tunnel only reads from the server.
func TestCancelEndsHalfClosedTunnel(t *testing.T) {
	t.Parallel()

	type dialFunc = func(ctx context.Context, network, addr string) (net.Conn, error)
	tests := []struct {
		name   string
		tunnel func(w net.Conn, r *http.Request, dial dialFunc)
	}{
		{"tunnel", tunnel},
		{"non-TLS client", func(w net.Conn, r *http.Request, dial dialFunc) { tunnelNonTLS(w, r, dial, nil) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Through a Proxy, neither end could tell whether the tunnel had ended, so the
			// test calls the tunnel function itself.
			client, clientSide := tcpPair(t)
			upstream, upstreamSide := tcpPair(t)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			req := httptest.NewRequestWithContext(ctx, http.MethodConnect, "upstream.example:443", nil)
			done := make(chan struct{})
			go func() {
				tt.tunnel(clientSide, req, func(context.Context, string, string) (net.Conn, error) { return upstreamSide, nil })
				close(done)
			}()

			if err := client.(*net.TCPConn).CloseWrite(); err != nil {
				t.Fatalf("close write: %v", err)
			}
			if _, err := upstream.Read(make([]byte, 1)); err != io.EOF {
				t.Fatalf("upstream read = %v, want EOF", err)
			}

			cancel()
			receive(t, done, "tunnel still open after the cancel")
		})
	}
}

// TestStopClosesMITMSessions covers a session that has served a request and is idle, as
// a browser's usually is when the user turns Zen off.
func TestStopClosesMITMSessions(t *testing.T) {
	t.Parallel()

	p, addr := startLocalEndpointProxy(t, noopFilter{}, nil)
	conn := mitmHandshake(t, addr, localTestHost+":443", localTestHost)

	req, err := http.NewRequest(http.MethodGet, "https://"+localTestHost+"/", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	roundTrip(t, conn, req)

	if err := p.Stop(); err != nil {
		t.Fatalf("stop proxy: %v", err)
	}

	checkClosed(t, conn)
}

// TestStopAbortsRequestsInFlight checks that Stop drops a request that is waiting for
// its response, without waiting for it. An error page would blame the network.
func TestStopAbortsRequestsInFlight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		scheme      string
		http2       bool
		startServer func(http.Handler) *httptest.Server
	}{
		{"plain HTTP", "http", false, httptest.NewServer},
		{"MITM", "https", false, httptest.NewTLSServer},
		{"MITM over HTTP/2", "https", true, httptest.NewTLSServer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handling := make(chan struct{}, 1)
			srv := tt.startServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				handling <- struct{}{}
				<-r.Context().Done()
			}))
			// Close waits for the handler, which a regression would leave running.
			t.Cleanup(func() {
				srv.CloseClientConnections()
				srv.Close()
			})

			p, target := newUpstreamTestProxy(t, srv)
			client := proxyClient(t, serveTestProxy(t, p))
			transport := client.Transport.(*http.Transport)
			transport.ForceAttemptHTTP2 = tt.http2
			transport.TLSClientConfig = &tls.Config{
				InsecureSkipVerify: true, // #nosec G402 -- the MITM certificate is self-signed on purpose; trust is not under test.
			}

			status := make(chan int, 1) // 0 if the request failed
			go func() {
				resp, err := client.Get(tt.scheme + "://" + target + "/")
				if err != nil {
					status <- 0
					return
				}
				resp.Body.Close()
				status <- resp.StatusCode
			}()
			receive(t, handling, "request never reached the server")

			if err := p.Stop(); err != nil {
				t.Fatalf("stop proxy: %v", err)
			}

			if got := receive(t, status, "request still in flight after Stop"); got != 0 {
				t.Fatalf("status = %d, want no response", got)
			}
		})
	}
}

// TestStopClosesConnectionsBeforeCancel checks the order that keeps a plain-HTTP client from
// getting an error page: its connection is closed before its request is cancelled.
func TestStopClosesConnectionsBeforeCancel(t *testing.T) {
	t.Parallel()

	f := newWaitingFilter()
	p := newTestProxy(t, nil)
	p.filter = f
	conn := dialProxy(t, serveTestProxy(t, p))
	if _, err := io.WriteString(conn, "GET http://upstream.example/ HTTP/1.1\r\nHost: upstream.example\r\n\r\n"); err != nil {
		t.Fatalf("write request: %v", err)
	}
	receive(t, f.handling, "request never reached the filter")

	stopServing := p.stopServing
	p.stopServing = func() {
		checkClosed(t, conn)
		stopServing()
	}
	if err := p.Stop(); err != nil {
		t.Fatalf("stop proxy: %v", err)
	}
}

// TestStopCancelsMITMRequestWithUnreadBody covers an upload that Stop interrupts. Until the
// body has been read, net/http doesn't notice that an HTTP/1.1 client's connection closed,
// so the request has to be cancelled as well.
func TestStopCancelsMITMRequestWithUnreadBody(t *testing.T) {
	t.Parallel()

	f := newWaitingFilter()
	p := newTestProxy(t, nil)
	p.filter = f
	p.certGenerator = selfSignedCertGenerator{}
	conn := mitmHandshake(t, serveTestProxy(t, p), upstreamTestHost+":443", upstreamTestHost)
	if _, err := io.WriteString(conn, "POST / HTTP/1.1\r\nHost: "+upstreamTestHost+"\r\nContent-Length: 1\r\n\r\n"); err != nil {
		t.Fatalf("write request: %v", err)
	}
	receive(t, f.handling, "request never reached the filter")

	if err := p.Stop(); err != nil {
		t.Fatalf("stop proxy: %v", err)
	}

	receive(t, f.cancelled, "request still running after Stop")
	checkClosed(t, conn)
}

// TestStopDuringDialSendsNoResponse covers a client whose upstream connection is still
// being opened. A 502 would blame the server.
func TestStopDuringDialSendsNoResponse(t *testing.T) {
	t.Parallel()

	const target = "upstream.example:80"
	tests := []struct {
		name string
		send func(t *testing.T, conn net.Conn)
	}{
		{"tunnel", func(t *testing.T, conn net.Conn) { writeConnect(t, conn, target) }},
		{"WebSocket", func(t *testing.T, conn net.Conn) { writeUpgrade(t, conn, "http://"+target+"/", true) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dialing := make(chan struct{}, 1)
			p := newTestProxy(t, &net.Resolver{
				PreferGo: true,
				Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
					select {
					case dialing <- struct{}{}:
					default:
					}
					<-ctx.Done()
					return nil, ctx.Err()
				},
			})
			p.addTransparentAddr(target)

			conn := dialProxy(t, serveTestProxy(t, p))
			tt.send(t, conn)
			receive(t, dialing, "proxy never dialled the server")

			if err := p.Stop(); err != nil {
				t.Fatalf("stop proxy: %v", err)
			}

			checkClosed(t, conn)
		})
	}
}

// TestHijackAfterStopClosesConnection covers a CONNECT that the proxy takes over while
// Stop runs: too late for the server to close its connection, and after the cancel.
func TestHijackAfterStopClosesConnection(t *testing.T) {
	t.Parallel()

	p, _ := startLocalEndpointProxy(t, noopFilter{}, nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	srv := httptest.NewUnstartedServer(p)
	srv.Config.BaseContext = func(net.Listener) context.Context { return ctx }
	srv.Start()
	t.Cleanup(srv.Close)

	conn := dialProxy(t, srv.Listener.Addr().String())
	writeConnect(t, conn, localTestHost+":443")

	// The proxy may get as far as the 200.
	if _, err := io.Copy(io.Discard, conn); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("connection still open")
	}
}

// TestRejectedCertificateTunnelsAddress covers a client that pins its server's certificate:
// it rejects Zen's, and its next connection must reach the server.
func TestRejectedCertificateTunnelsAddress(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(answerOrEcho))
	t.Cleanup(srv.Close)
	p, target := newUpstreamTestProxy(t, srv)
	proxyAddr := serveTestProxy(t, p)
	pinned := &tls.Config{ServerName: upstreamTestHost, RootCAs: certPoolOf(srv), MinVersion: tls.VersionTLS12}

	conn, br, _ := connectThrough(t, proxyAddr, target)
	if err := tls.Client(conn, pinned).Handshake(); err == nil {
		t.Fatal("handshake succeeded, want the client to reject the self-signed leaf")
	}
	// The proxy closes the connection once it has recorded the failure.
	_, _ = io.Copy(io.Discard, br)

	conn, _, _ = connectThrough(t, proxyAddr, target)
	if err := tls.Client(conn, pinned).Handshake(); err != nil {
		t.Fatalf("second handshake: %v, want it to reach the server", err)
	}
}

// TestUpstreamTLSFailureTunnelsAddress covers a server that doesn't speak TLS on the port.
func TestUpstreamTLSFailureTunnelsAddress(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(answerOrEcho))
	t.Cleanup(srv.Close)
	p, target := newUpstreamTestProxy(t, srv)

	if status, _ := mitmGet(t, serveTestProxy(t, p), target, upstreamTestHost); status != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", status, http.StatusBadGateway)
	}

	if !p.isTransparent(target) {
		t.Fatalf("isTransparent(%q) = false, want true", target)
	}
}

// TestTransparentAddrIsExact guards against a web page turning off filtering for a site by
// making TLS fail on a port of its choice.
func TestTransparentAddrIsExact(t *testing.T) {
	t.Parallel()

	p := newTestProxy(t, nil)
	p.addTransparentAddr("www.example.com:80")

	for _, addr := range []string{"www.example.com:443", "sub.www.example.com:80", "example.com:80"} {
		if p.isTransparent(addr) {
			t.Errorf("isTransparent(%q) = true, want false", addr)
		}
	}
}

// TestNonTLSClientIsTunnelled covers a client that sends something other than TLS after
// its CONNECT, as browsers do for ws:// and for WebRTC TURN over TCP. A web page picks the
// address for both, so they must not affect later connections to it.
func TestNonTLSClientIsTunnelled(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(answerOrEcho))
	t.Cleanup(srv.Close)
	p, target := newUpstreamTestProxy(t, srv)

	conn, _, resp := connectThrough(t, serveTestProxy(t, p), target)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	websocketEcho(t, conn, "http://"+target+"/", false)

	if p.isTransparent(target) {
		t.Fatalf("isTransparent(%q) = true, want false", target)
	}
}

// TestShortNonTLSOpeningIsTunnelled covers a client that sends less than a TLS record
// header and then waits for the server, as a SOCKS5 greeting does.
func TestShortNonTLSOpeningIsTunnelled(t *testing.T) {
	t.Parallel()

	const greeting, reply = "\x05\x01\x00", "\x05\x00"
	upstream := startTunnelUpstream(t, func(conn net.Conn) {
		got := make([]byte, len(greeting))
		if _, err := io.ReadFull(conn, got); err == nil && string(got) == greeting {
			io.WriteString(conn, reply)
		}
	})
	_, port, err := net.SplitHostPort(upstream)
	if err != nil {
		t.Fatalf("split upstream address: %v", err)
	}

	p := newTestProxy(t, (&fakeDNS{}).resolver())
	p.certGenerator = selfSignedCertGenerator{}
	conn, br, _ := connectThrough(t, serveTestProxy(t, p), net.JoinHostPort(upstreamTestHost, port))
	if _, err := io.WriteString(conn, greeting); err != nil {
		t.Fatalf("write greeting: %v", err)
	}

	got := make([]byte, len(reply))
	if _, err := io.ReadFull(br, got); err != nil {
		t.Fatalf("read reply: %v", err)
	}
	if string(got) != reply {
		t.Fatalf("reply = %q, want %q", got, reply)
	}
}

// TestTrailingDotIsNotExempted guards against a web page loading a blocked host unfiltered
// by adding a dot to its name, which makes the handshake with the proxy fail.
func TestTrailingDotIsNotExempted(t *testing.T) {
	t.Parallel()

	p := newTestProxy(t, nil)
	p.certGenerator = selfSignedCertGenerator{}

	// Go's client leaves the dot out of the hello, so it is put in here.
	hello := goClientHello(t, &tls.Config{ServerName: "blocked.test-", MinVersion: tls.VersionTLS12})
	dotted := bytes.Replace(hello, []byte("blocked.test-"), []byte("blocked.test."), 1)
	if bytes.Equal(dotted, hello) {
		t.Fatal("server name not found in the hello")
	}

	conn, br, _ := connectThrough(t, serveTestProxy(t, p), "blocked.test.:443")
	if _, err := conn.Write(dotted); err != nil {
		t.Fatalf("write hello: %v", err)
	}
	answer, err := io.ReadAll(br)
	if err != nil {
		t.Fatalf("read answer: %v", err)
	}
	const recordTypeAlert = 21
	if len(answer) == 0 || answer[0] != recordTypeAlert {
		t.Fatalf("answer = %x, want a TLS alert", answer)
	}

	if p.isTransparent("blocked.test.:443") {
		t.Fatal(`isTransparent("blocked.test.:443") = true, want false`)
	}
}

// upstreamTestHost is a name that httptest's certificate covers. A CONNECT to a server's IP
// address would be tunnelled rather than MITM'd.
const upstreamTestHost = "upstream.example.com"

// localTestHost stands in for the local endpoint hostname. It sits under the
// reserved .test TLD, so a regression that sends it down a real tunnel can only
// fail resolution, never reach an actual host.
const localTestHost = "local.test"

// TestLocalEndpointServedOverCONNECT pins the endpoint's happy path: a CONNECT to the
// local host is MITM'd and answered by the local handler directly, with no upstream
// round trip involved.
func TestLocalEndpointServedOverCONNECT(t *testing.T) {
	t.Parallel()

	_, addr := startLocalEndpointProxy(t, noopFilter{}, nil)

	body := localEndpointGet(t, addr, localTestHost+":443")
	if body != localEndpointBody {
		t.Fatalf("body = %q, want %q", body, localEndpointBody)
	}
}

// TestLocalEndpointHostIsCaseInsensitive pins that a client sending the authority in a
// different case still reaches the handler rather than a tunnel.
func TestLocalEndpointHostIsCaseInsensitive(t *testing.T) {
	t.Parallel()

	_, addr := startLocalEndpointProxy(t, noopFilter{}, nil)

	body := localEndpointGet(t, addr, "LOCAL.TEST:443")
	if body != localEndpointBody {
		t.Fatalf("body = %q, want %q", body, localEndpointBody)
	}
}

// TestLocalEndpointWinsOverTransparentAddrs guards the check ordering in proxyConnect:
// a TLS failure elsewhere can land an address on transparentAddrs, and for any other host
// that means tunnelling from then on. The local endpoint must keep being served - a
// tunnel would dial the hostname for real and break the endpoint until restart.
func TestLocalEndpointWinsOverTransparentAddrs(t *testing.T) {
	t.Parallel()

	p, addr := startLocalEndpointProxy(t, noopFilter{}, nil)
	p.addTransparentAddr(localTestHost + ":443")

	body := localEndpointGet(t, addr, localTestHost+":443")
	if body != localEndpointBody {
		t.Fatalf("body = %q, want %q", body, localEndpointBody)
	}
}

// TestLocalEndpointServedOverPlainHTTP covers the proxyHTTP path: nothing injects
// plain-http URLs, but the endpoint behaves the same on both schemes.
func TestLocalEndpointServedOverPlainHTTP(t *testing.T) {
	t.Parallel()

	_, addr := startLocalEndpointProxy(t, noopFilter{}, nil)

	if body := localEndpointPlainGet(t, addr); body != localEndpointBody {
		t.Fatalf("body = %q, want %q", body, localEndpointBody)
	}
}

// TestLocalEndpointTLSFailureDoesNotDisableMITM pins the transparentAddrs exemption:
// for any other host a failed MITM handshake records the address and tunnels it from
// then on. The endpoint must not be recorded and keeps being MITM'd instead.
func TestLocalEndpointTLSFailureDoesNotDisableMITM(t *testing.T) {
	t.Parallel()

	p, addr := startLocalEndpointProxy(t, noopFilter{}, nil)

	conn, _, resp := connectThrough(t, addr, localTestHost+":443")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	// A verifying client is the production trigger: it rejects the self-signed
	// leaf with a bad-certificate alert, which the server sees as a TLS error.
	tlsConn := tls.Client(conn, &tls.Config{ServerName: localTestHost, MinVersion: tls.VersionTLS12})
	if err := tlsConn.Handshake(); err == nil {
		t.Fatal("handshake succeeded, want the client to reject the self-signed leaf")
	}
	// The client-side failure does not order with the server's bookkeeping;
	// proxyConnect closing the connection on return does, so drain until then.
	_, _ = io.Copy(io.Discard, conn)

	if p.isTransparent(localTestHost + ":443") {
		t.Fatal("a failed handshake put the local endpoint on transparentAddrs")
	}

	if body := localEndpointGet(t, addr, localTestHost+":443"); body != localEndpointBody {
		t.Fatalf("body = %q, want %q", body, localEndpointBody)
	}
}

// TestLocalEndpointWinsOverTunnelRoute guards the remaining check ordering in
// proxyConnect and proxyHTTP: a process routed past the filter has every other
// host tunnelled, and a tunnel would dial the endpoint's hostname for real. The
// consulted flag keeps the test honest: if the proxy ever stops consulting the
// route, this fails instead of passing vacuously.
func TestLocalEndpointWinsOverTunnelRoute(t *testing.T) {
	t.Parallel()

	var consulted atomic.Bool
	tunnelEverything := func(string) routing.Route {
		consulted.Store(true)
		return routing.Tunnel
	}
	_, addr := startLocalEndpointProxy(t, noopFilter{}, tunnelEverything)

	if body := localEndpointGet(t, addr, localTestHost+":443"); body != localEndpointBody {
		t.Fatalf("CONNECT body = %q, want %q", body, localEndpointBody)
	}

	if body := localEndpointPlainGet(t, addr); body != localEndpointBody {
		t.Fatalf("plain-HTTP body = %q, want %q", body, localEndpointBody)
	}

	if !consulted.Load() {
		t.Fatal("route was never consulted, so the check ordering went unexercised")
	}
}

// TestLocalEndpointImmuneToFilter pins that no filter rule can block the endpoint:
// on the CONNECT path its requests never reach the filter (the local handler
// replaces the round-tripping one), and on the plain-HTTP path the endpoint check
// runs before the filter. The blocked.test probe proves the filter is live rather
// than accidentally disconnected.
func TestLocalEndpointImmuneToFilter(t *testing.T) {
	t.Parallel()

	_, addr := startLocalEndpointProxy(t, blockEverythingFilter{}, nil)

	if status, body := mitmGet(t, addr, "blocked.test:443", "blocked.test"); status != http.StatusForbidden || body != blockedBody {
		t.Fatalf("blocked.test: status = %d, body = %q, want %d, %q", status, body, http.StatusForbidden, blockedBody)
	}

	if body := localEndpointGet(t, addr, localTestHost+":443"); body != localEndpointBody {
		t.Fatalf("CONNECT body = %q, want %q", body, localEndpointBody)
	}

	if body := localEndpointPlainGet(t, addr); body != localEndpointBody {
		t.Fatalf("plain-HTTP body = %q, want %q", body, localEndpointBody)
	}
}

// TestFilterResponseSentAsIsOverPlainHTTP guards against writing the filter's response
// in its wire form, which sends a 200 with the real status line as the start of the body.
func TestFilterResponseSentAsIsOverPlainHTTP(t *testing.T) {
	t.Parallel()

	addr := startTestProxy(t, func(p *Proxy) { p.filter = blockEverythingFilter{} })

	resp, err := proxyClient(t, addr).Get("http://blocked.test/")
	if err != nil {
		t.Fatalf("get through proxy: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden || string(body) != blockedBody {
		t.Fatalf("status = %d, body = %q, want %d, %q", resp.StatusCode, body, http.StatusForbidden, blockedBody)
	}
}

// TestUnknownProcessFollowsRoute checks that a request whose process can't be
// identified still goes to the route function, as an empty path. Allowlist
// mode relies on this to tunnel such requests rather than filter them. It also
// checks that only Filter filters: Direct traffic that reaches the proxy anyway
// is tunnelled.
func TestUnknownProcessFollowsRoute(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "upstream")
	}))
	// Cleanup, not defer: the parallel subtests run after this function returns.
	t.Cleanup(upstream.Close)

	tests := []struct {
		name       string
		route      routing.Route
		wantStatus int
	}{
		{name: "filter", route: routing.Filter, wantStatus: http.StatusForbidden},
		{name: "tunnel", route: routing.Tunnel, wantStatus: http.StatusOK},
		{name: "direct", route: routing.Direct, wantStatus: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestProxy(t, nil)
			p.filter = blockEverythingFilter{}
			var gotPaths []string
			p.route = func(processPath string) routing.Route {
				gotPaths = append(gotPaths, processPath)
				return tt.route
			}
			defer p.Stop()

			// A request built by httptest carries no local address, so process
			// lookup fails.
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, upstream.URL, nil))

			if len(gotPaths) != 1 || gotPaths[0] != "" {
				t.Errorf("route called with %q, want one call with \"\"", gotPaths)
			}
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

// TestWriteRespOverHTTP2 sends responses over one HTTP/2 connection, half of them reset
// mid-body. Every client has its own fill byte, so a copy buffer used by two responses at
// once shows up as a corrupted body, or as a race under -race. A reset is the risky case:
// a failed Write must not return while the server can still read from the buffer, or the
// next response would overwrite it mid-send.
func TestWriteRespOverHTTP2(t *testing.T) {
	t.Parallel()

	const (
		clients  = 8
		rounds   = 25
		bodySize = 256 << 10 // Several trips through the 32 KB copy buffer.
	)

	aborted := make(chan struct{}, clients*rounds)

	mux := http.NewServeMux()
	mux.HandleFunc("/whole/{fill}", func(w http.ResponseWriter, r *http.Request) {
		body := io.LimitReader(fillReader(r.PathValue("fill")[0]), bodySize)
		writeResp(w, &http.Response{StatusCode: http.StatusOK, ContentLength: bodySize, Body: io.NopCloser(body)})
	})
	mux.HandleFunc("/endless/{fill}", func(w http.ResponseWriter, r *http.Request) {
		// The body never ends, so the only correct way out of writeResp is the abort panic.
		// It must carry on to the server, which resets the stream because of it.
		defer func() {
			v := recover()
			if v == http.ErrAbortHandler {
				aborted <- struct{}{}
			}
			if v != nil {
				panic(v)
			}
		}()
		writeResp(w, &http.Response{StatusCode: http.StatusOK, ContentLength: -1, Body: io.NopCloser(fillReader(r.PathValue("fill")[0]))})
	})

	srv := httptest.NewUnstartedServer(mux)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	client := srv.Client()
	client.Timeout = backstopTimeout

	var wg sync.WaitGroup
	for i := range clients {
		fill := 'a' + byte(i)
		wg.Go(func() {
			for range rounds {
				if i%2 == 0 {
					if _, err := readHTTP2(client, fmt.Sprintf("%s/endless/%c", srv.URL, fill), 64<<10); err != nil {
						t.Errorf("reading start of body: %v", err)
						return
					}
					select {
					case <-aborted:
					case <-time.After(backstopTimeout):
						t.Error("a handler did not abort after a client reset its stream")
						return
					}
					continue
				}

				// One byte past the end, so that the read reaches EOF.
				body, err := readHTTP2(client, fmt.Sprintf("%s/whole/%c", srv.URL, fill), bodySize+1)
				if err != nil {
					t.Errorf("reading body: %v", err)
					return
				}
				if !bytes.Equal(body, bytes.Repeat([]byte{fill}, bodySize)) {
					t.Errorf("body for fill %c is corrupted", fill)
					return
				}
			}
		})
	}
	wg.Wait()
}

// TestCNAMEBlock runs the check on each path a request can take. tracked.test doesn't
// resolve, so a request that got past the check would fail with a 502 instead of the
// filter's 403.
func TestCNAMEBlock(t *testing.T) {
	t.Parallel()

	addr := startTestProxy(t, func(p *Proxy) {
		p.filter = &cnameFilter{}
		p.certGenerator = selfSignedCertGenerator{}
		p.cnames = func(_ context.Context, host string) []string {
			if host == "tracked.test" {
				return []string{"tracker.example"}
			}
			return nil
		}
	})

	t.Run("plain HTTP", func(t *testing.T) {
		t.Parallel()

		resp, err := proxyClient(t, addr).Get("http://tracked.test/")
		if err != nil {
			t.Fatalf("get through proxy: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusForbidden)
		}
	})

	t.Run("decrypted tunnel", func(t *testing.T) {
		t.Parallel()

		if status, _ := mitmGet(t, addr, "tracked.test:443", "tracked.test"); status != http.StatusForbidden {
			t.Errorf("status = %d, want %d", status, http.StatusForbidden)
		}
	})

	t.Run("wss handshake", func(t *testing.T) {
		t.Parallel()

		req, err := http.NewRequest(http.MethodGet, "https://tracked.test/", nil)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		if status, _ := mitmDo(t, addr, "tracked.test:443", req); status != http.StatusForbidden {
			t.Errorf("status = %d, want %d", status, http.StatusForbidden)
		}
	})
}

func TestNoCNAMECheckWithoutCNAMEs(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(upstream.Close)
	f := &cnameFilter{}
	addr := startTestProxy(t, func(p *Proxy) { p.filter = f })

	resp, err := proxyClient(t, addr).Get(upstream.URL)
	if err != nil {
		t.Fatalf("get through proxy: %v", err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK || f.calls.Load() != 0 {
		t.Errorf("status = %d with %d checks, want %d with none", resp.StatusCode, f.calls.Load(), http.StatusOK)
	}
}

// backstopTimeout keeps a regression from hanging CI. It sits far above every delay
// these tests exercise, so it never fires on a healthy path.
const backstopTimeout = 10 * time.Second

// newTestProxy builds a Proxy without starting it.
func newTestProxy(t *testing.T, resolver *net.Resolver) *Proxy {
	t.Helper()

	p, err := NewProxy(noopFilter{}, unusedCertGenerator{}, 0, nil, "", nil, resolver, nil)
	if err != nil {
		t.Fatalf("create proxy: %v", err)
	}

	return p
}

// newUpstreamTestProxy returns a Proxy that MITMs, without starting it, and target, an
// address on upstreamTestHost that reaches srv through p.
func newUpstreamTestProxy(t *testing.T, srv *httptest.Server) (p *Proxy, target string) {
	t.Helper()

	p = newTestProxy(t, (&fakeDNS{}).resolver())
	p.certGenerator = selfSignedCertGenerator{}
	if srv.Certificate() != nil {
		p.requestTransport.TLSClientConfig = &tls.Config{RootCAs: certPoolOf(srv)}
	}
	return p, fmt.Sprintf("%s:%d", upstreamTestHost, srv.Listener.Addr().(*net.TCPAddr).Port)
}

// localEndpointBody is what the local endpoint handler installed by
// startLocalEndpointProxy answers every request with.
const localEndpointBody = "served locally"

// startLocalEndpointProxy starts a proxy configured to serve a handler on
// localTestHost and returns it along with its address.
func startLocalEndpointProxy(t *testing.T, f filter, route RouteFunc) (*Proxy, string) {
	t.Helper()

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, localEndpointBody)
	})
	p, err := NewProxy(f, selfSignedCertGenerator{}, 0, route, localTestHost, handler, nil, nil)
	if err != nil {
		t.Fatalf("create proxy: %v", err)
	}

	port, err := p.Start()
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	t.Cleanup(func() {
		if err := p.Stop(); err != nil {
			t.Errorf("stop proxy: %v", err)
		}
	})

	return p, fmt.Sprintf("127.0.0.1:%d", port)
}

// localEndpointGet CONNECTs to target through the proxy at proxyAddr, completes the
// MITM TLS handshake, and returns the body of a GET / served inside the tunnel.
func localEndpointGet(t *testing.T, proxyAddr, target string) string {
	t.Helper()

	_, body := mitmGet(t, proxyAddr, target, localTestHost)
	return body
}

// localEndpointPlainGet requests http://localTestHost/ through the proxy at
// proxyAddr - the proxyHTTP path, no tunnel - and returns the body.
func localEndpointPlainGet(t *testing.T, proxyAddr string) string {
	t.Helper()

	resp, err := proxyClient(t, proxyAddr).Get("http://" + localTestHost + "/")
	if err != nil {
		t.Fatalf("get through proxy: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(body)
}

// mitmGet CONNECTs to target through the proxy at proxyAddr, completes the MITM
// TLS handshake with serverName, and returns the status and body of a GET
// https://serverName/ served inside the tunnel.
func mitmGet(t *testing.T, proxyAddr, target, serverName string) (int, string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, "https://"+serverName+"/", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	return mitmDo(t, proxyAddr, target, req)
}

// mitmDo CONNECTs to target through the proxy at proxyAddr, completes the MITM TLS
// handshake with req's host, and returns the status and body of req's response inside
// the tunnel.
func mitmDo(t *testing.T, proxyAddr, target string, req *http.Request) (int, string) {
	t.Helper()

	return roundTrip(t, mitmHandshake(t, proxyAddr, target, req.URL.Hostname()), req)
}

// roundTrip sends req on conn and returns the status and body of the response.
func roundTrip(t *testing.T, conn io.ReadWriter, req *http.Request) (int, string) {
	t.Helper()

	if err := req.Write(conn); err != nil {
		t.Fatalf("write request: %v", err)
	}

	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	return resp.StatusCode, string(body)
}

// mitmHandshake CONNECTs to target through the proxy at proxyAddr, completes the MITM TLS
// handshake with serverName, and returns the TLS connection.
func mitmHandshake(t *testing.T, proxyAddr, target, serverName string) *tls.Conn {
	t.Helper()

	conn, _, resp := connectThrough(t, proxyAddr, target)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	tlsConn := tls.Client(conn, &tls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: true, // #nosec G402 -- the MITM certificate is self-signed on purpose; trust is not under test.
	})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS handshake: %v", err)
	}
	return tlsConn
}

// startTestProxy starts a proxy and returns its address. configure, if non-nil, may
// change the proxy's fields before it begins serving; it has to run there, because the
// serving goroutines that Start launches read those fields without synchronisation.
func startTestProxy(t *testing.T, configure func(*Proxy)) string {
	t.Helper()

	p := newTestProxy(t, nil)

	if configure != nil {
		configure(p)
	}

	return serveTestProxy(t, p)
}

// serveTestProxy starts p and returns its address. Change p's fields before calling it,
// for the reason given at startTestProxy.
func serveTestProxy(t *testing.T, p *Proxy) string {
	t.Helper()

	port, err := p.Start()
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	t.Cleanup(func() {
		if err := p.Stop(); err != nil {
			t.Errorf("stop proxy: %v", err)
		}
	})

	return fmt.Sprintf("127.0.0.1:%d", port)
}

// proxyClient returns a client that routes its requests through the proxy at addr.
func proxyClient(t *testing.T, addr string) *http.Client {
	t.Helper()

	proxyURL, err := url.Parse("http://" + addr)
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}

	return &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
		Timeout:   backstopTimeout,
	}
}

// connectThrough asks the proxy at proxyAddr to tunnel to target and returns the reply
// along with the connection and reader it arrived on, so a caller that got a 200 can
// keep speaking down the tunnel. Read what follows from the returned reader, not from
// the reply: a 200 to CONNECT carries no body, so everything after the status line has
// already been buffered here.
func connectThrough(t *testing.T, proxyAddr, target string) (net.Conn, *bufio.Reader, *http.Response) {
	t.Helper()

	conn := dialProxy(t, proxyAddr)
	req := writeConnect(t, conn, target)

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatalf("read CONNECT response: %v", err)
	}

	return conn, br, resp
}

// noopFilter passes every request and response through untouched.
type noopFilter struct{}

func (noopFilter) HandleRequest(*http.Request, process.Info) (*http.Response, error) {
	return nil, nil
}

func (noopFilter) HandleCNAMEs(*http.Request, func() []string, process.Info) *http.Response {
	return nil
}

func (noopFilter) HandleResponse(*http.Request, *http.Response, process.Info) error {
	return nil
}

// cnameFilter passes every request through HandleRequest, and blocks it in HandleCNAMEs
// if its host has a CNAME chain.
type cnameFilter struct {
	noopFilter
	calls atomic.Int32
}

func (f *cnameFilter) HandleCNAMEs(_ *http.Request, cnames func() []string, _ process.Info) *http.Response {
	f.calls.Add(1)
	if len(cnames()) == 0 {
		return nil
	}
	return &http.Response{StatusCode: http.StatusForbidden, Header: make(http.Header), Body: http.NoBody}
}

// blockedBody is what blockEverythingFilter answers every request with.
const blockedBody = "blocked by test filter"

// blockEverythingFilter blocks every request with a canned response, standing in
// for a filter list rule that happens to match Zen's own assets.
type blockEverythingFilter struct {
	noopFilter
}

func (blockEverythingFilter) HandleRequest(*http.Request, process.Info) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(blockedBody)),
	}, nil
}

// waitingFilter holds a request until its context ends. It takes a single request.
type waitingFilter struct {
	noopFilter
	handling  chan struct{} // closed when the request arrives
	cancelled chan struct{} // closed when the request's context ends
}

func newWaitingFilter() waitingFilter {
	return waitingFilter{handling: make(chan struct{}), cancelled: make(chan struct{})}
}

func (f waitingFilter) HandleRequest(req *http.Request, _ process.Info) (*http.Response, error) {
	close(f.handling)
	<-req.Context().Done()
	close(f.cancelled)
	return &http.Response{StatusCode: http.StatusNoContent}, nil
}

// unusedCertGenerator satisfies NewProxy's non-nil check. Certificates are only
// generated for MITM'd CONNECT requests, so it is never called on the plain-HTTP
// path these tests exercise.
type unusedCertGenerator struct{}

func (unusedCertGenerator) GetCertificate(string) (*tls.Certificate, error) {
	return nil, errors.New("not implemented")
}

// selfSignedCertGenerator mints a throwaway self-signed leaf per host, standing in
// for the CA-backed generator on MITM paths.
type selfSignedCertGenerator struct{}

func (selfSignedCertGenerator) GetCertificate(host string) (*tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}

	return &tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  key,
	}, nil
}

// fillReader is an endless body of one repeated byte. It has no WriteTo, like a body from
// upstream. A bytes.Reader has one, and io.CopyBuffer would then skip writeResp's buffer.
type fillReader byte

func (f fillReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(f)
	}
	return len(p), nil
}

// readHTTP2 GETs url and reads at most limit bytes of the body. It fails if the server didn't
// answer over HTTP/2. Closing a body that has more to come resets the stream.
func readHTTP2(client *http.Client, url string, limit int64) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.ProtoMajor != 2 {
		return nil, fmt.Errorf("got %s, want HTTP/2", resp.Proto)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// writeConnect sends a CONNECT to target, and returns it for reading the response.
func writeConnect(t *testing.T, conn io.Writer, target string) *http.Request {
	t.Helper()

	req := &http.Request{
		Method: http.MethodConnect,
		// Opaque rather than Path: Request.Write only emits the authority form that
		// CONNECT requires when the URL carries no path.
		URL:    &url.URL{Opaque: target},
		Host:   target,
		Header: make(http.Header),
	}
	if err := req.Write(conn); err != nil {
		t.Fatalf("write CONNECT: %v", err)
	}
	return req
}

// dialProxy returns a new connection to the proxy at addr. Its reads and writes fail after
// backstopTimeout.
func dialProxy(t *testing.T, addr string) net.Conn {
	t.Helper()

	conn, err := net.DialTimeout("tcp", addr, backstopTimeout)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(backstopTimeout)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	return conn
}

// receive returns the next value from ch, or the zero value once ch is closed. If neither
// arrives in time, it fails the test with the message failure. It gives up well before
// backstopTimeout, when the test connections' deadlines would end a connection or a
// request that the proxy left open.
func receive[T any](t *testing.T, ch <-chan T, failure string) T {
	t.Helper()

	select {
	case v := <-ch:
		return v
	case <-time.After(backstopTimeout / 2):
		t.Fatal(failure)
		panic("unreachable")
	}
}

// checkClosed fails the test unless the connection r reads from was closed. The connection
// needs a read deadline.
func checkClosed(t *testing.T, r io.Reader) {
	t.Helper()

	n, err := r.Read(make([]byte, 1))
	if n > 0 || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("read = %d, %v, want a closed connection", n, err)
	}
}

// startTunnelUpstream starts a server that accepts one connection, passes it to serve,
// and closes it when serve returns. It returns the server's address.
func startTunnelUpstream(t *testing.T, serve func(net.Conn)) string {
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
		if err := conn.SetDeadline(time.Now().Add(backstopTimeout)); err != nil {
			return
		}
		serve(conn)
	}()

	return ln.Addr().String()
}

// tcpPair returns both ends of a loopback TCP connection. Reads and writes on either end
// fail after backstopTimeout.
func tcpPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	dialed, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { dialed.Close() })
	accepted, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	t.Cleanup(func() { accepted.Close() })

	deadline := time.Now().Add(backstopTimeout)
	for _, c := range []net.Conn{dialed, accepted} {
		if err := c.SetDeadline(deadline); err != nil {
			t.Fatalf("set deadline: %v", err)
		}
	}
	return dialed, accepted
}
