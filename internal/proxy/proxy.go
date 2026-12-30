package proxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"strings"
	"sync"
	"time"

	"github.com/irbis-sh/zen-desktop/internal/process"
	"github.com/irbis-sh/zen-desktop/internal/redacted"
	"github.com/irbis-sh/zen-desktop/internal/routing"
)

const (
	dialTimeout           = 60 * time.Second
	dialKeepAlive         = 30 * time.Second
	tlsHandshakeTimeout   = 20 * time.Second
	responseHeaderTimeout = 3 * time.Minute
	idleConnTimeout       = 90 * time.Second

	maxIdleConns        = 512
	maxIdleConnsPerHost = 16
)

// certGenerator is an interface capable of generating certificates for the proxy.
type certGenerator interface {
	GetCertificate(host string) (*tls.Certificate, error)
}

// filter is an interface capable of filtering HTTP requests.
type filter interface {
	HandleRequest(*http.Request, process.Info) (*http.Response, error)
	HandleCNAMEs(req *http.Request, cnames func() []string, processInfo process.Info) *http.Response
	HandleResponse(*http.Request, *http.Response, process.Info) error
}

// RouteFunc returns the route for requests from processPath, which is empty
// for a process the proxy couldn't identify. The proxy filters requests routed
// [routing.Filter] and forwards the rest unchanged, without MITM.
type RouteFunc func(processPath string) routing.Route

// Proxy is a forward HTTP/HTTPS proxy that can filter requests.
type Proxy struct {
	filter             filter
	certGenerator      certGenerator
	port               int
	server             *http.Server
	stopServing        context.CancelFunc // ends the context of every request; set by Start
	requestTransport   *http.Transport
	requestClient      *http.Client
	unfilteredClient   *http.Client // like requestClient, but dials with netDialer
	netDialer          *net.Dialer  // filtered traffic dials only through p.dial, which picks the dialer
	dnsDialer          *net.Dialer  // nil without a resolver
	route              RouteFunc
	localHost          string
	localHandler       http.Handler
	transparentAddrs   map[string]struct{} // host:port, as in the CONNECT request
	transparentAddrsMu sync.RWMutex

	// cnames returns host's CNAME chain. It is nil without a resolver.
	cnames func(ctx context.Context, host string) []string
}

// NewProxy creates a proxy. localHost and localHandler, when set, name a host
// the proxy answers for itself: requests to it are served by localHandler
// instead of being forwarded upstream. Both must be set together or both left
// empty.
//
// resolver, when set, looks up the upstream hosts that contain a dot (see dial).
// With resolver nil, the OS resolves every host. cnames, when set, returns an upstream
// host's CNAME chain, which the filter then checks. With route nil, every
// request is filtered.
func NewProxy(filter filter, certGenerator certGenerator, port int, route RouteFunc, localHost string, localHandler http.Handler, resolver *net.Resolver, cnames func(ctx context.Context, host string) []string) (*Proxy, error) {
	if filter == nil {
		return nil, errors.New("filter is nil")
	}
	if certGenerator == nil {
		return nil, errors.New("certGenerator is nil")
	}
	if (localHost == "") != (localHandler == nil) {
		return nil, errors.New("localHost and localHandler must be set together")
	}

	p := &Proxy{
		filter:           filter,
		certGenerator:    certGenerator,
		port:             port,
		route:            route,
		localHost:        localHost,
		localHandler:     localHandler,
		transparentAddrs: make(map[string]struct{}),
		cnames:           cnames,
	}

	p.netDialer = &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: dialKeepAlive,
		Control:   dialControl,
	}
	if resolver != nil {
		d := *p.netDialer
		d.Resolver = resolver
		p.dnsDialer = &d
	}
	p.requestTransport = &http.Transport{
		DialContext:           p.dial,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		MaxIdleConns:          maxIdleConns,
		MaxIdleConnsPerHost:   maxIdleConnsPerHost,
		IdleConnTimeout:       idleConnTimeout,
	}
	p.requestClient = newRequestClient(p.requestTransport)
	// Unfiltered traffic looks up hosts with the OS resolver, as the app would without
	// Zen: the user left the app alone, so its lookups shouldn't go to the DNS server
	// chosen for Zen, or be blocked by it. It gets a transport of its own, so that a
	// connection opened through one resolver is never reused for traffic meant for the
	// other.
	unfilteredTransport := p.requestTransport.Clone()
	unfilteredTransport.DialContext = p.netDialer.DialContext
	p.unfilteredClient = newRequestClient(unfilteredTransport)

	return p, nil
}

func newRequestClient(transport *http.Transport) *http.Client {
	return &http.Client{
		// Timeout is deliberately unset: it covers the response body read, which would make
		// it exactly the total budget the timeouts above rule out. Ending a transfer is the
		// client's call.
		Transport: transport,
		// Let the client handle any redirects.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Start starts the proxy on the given address.
//
// If Proxy was configured with a port of 0, the actual port will be returned.
func (p *Proxy) Start() (int, error) {
	p.server = &http.Server{
		Handler: p,
		// WriteTimeout is deliberately unset: it caps the whole handler, response write
		// included, and would truncate large downloads and long-lived streams.
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Cancelling this context ends the context of every request, including the CONNECTs and
	// WebSockets, whose connections are hijacked. See Stop.
	servingCtx, stopServing := context.WithCancel(context.Background())
	p.server.BaseContext = func(net.Listener) context.Context { return servingCtx }
	p.stopServing = stopServing

	listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", "127.0.0.1", p.port))
	if err != nil {
		return 0, fmt.Errorf("listen: %v", err)
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	log.Printf("proxy listening on port %d", actualPort)

	go func() {
		if err := p.server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("serve: %v", err)
		}
	}()

	return actualPort, nil
}

// Stop stops the proxy. It closes every client connection, including tunnels and
// WebSockets, without waiting for the requests in flight. Some of those may still be
// ending when Stop returns.
func (p *Proxy) Stop() error {
	var err error
	if p.server != nil {
		// A browser would keep using a connection left open after the user turned Zen off,
		// and this proxy and its filter would keep serving it. Close skips the hijacked
		// ones: the code that hijacks a connection also closes it when the request's
		// context is cancelled.
		//
		// Close comes first. It stops accepting connections, so clients can't reconnect to
		// this proxy, and it closes the others before the cancel fails their requests, so
		// clients don't get an error page.
		err = p.server.Close()
		p.stopServing()
	}

	// Left alone, idle upstream connections and their read and write goroutines outlive
	// the proxy until idleConnTimeout. A request that is only now ending can still leave
	// one behind.
	p.requestClient.CloseIdleConnections()
	p.unfilteredClient.CloseIdleConnections()

	if err != nil {
		return fmt.Errorf("close server: %w", err)
	}

	return nil
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	processInfo, err := process.FindByRequest(r)
	if err != nil {
		log.Printf("error finding request process: %v", err)
	}

	shouldFilter := p.route == nil || p.route(processInfo.ExecutablePath) == routing.Filter

	if r.Method == http.MethodConnect {
		p.proxyConnect(w, r, processInfo, shouldFilter)
	} else {
		p.proxyHTTP(w, r, processInfo, shouldFilter)
	}
}

// proxyHTTP proxies the HTTP request to the remote server.
func (p *Proxy) proxyHTTP(w http.ResponseWriter, r *http.Request, processInfo process.Info, shouldFilter bool) {
	if p.isLocalEndpoint(r.URL.Hostname()) {
		// Nothing references the local endpoint over plain HTTP; served anyway
		// so the host behaves the same on both schemes.
		p.localHandler.ServeHTTP(w, r)
		return
	}

	if shouldFilter {
		if filterResp := p.filterRequest(r, processInfo); filterResp != nil {
			writeResp(w, filterResp)
			return
		}
	}

	if _, ok := r.Header["User-Agent"]; !ok {
		// If the outbound request doesn't have a User-Agent header set,
		// don't send the default Go HTTP client User-Agent.
		r.Header.Set("User-Agent", "")
	}

	dial, client := p.dial, p.requestClient
	if !shouldFilter {
		dial, client = p.netDialer.DialContext, p.unfilteredClient
	}

	if isWS(r) {
		hijackAndTunnelWebsocket(w, r, dial)
		return
	}

	r.RequestURI = ""
	r.Close = false

	// Check before removeHopHeaders strips Te.
	teTrailers := headerContains(r.Header, "Te", "trailers")

	removeHopHeaders(r.Header)

	if teTrailers {
		r.Header.Set("Te", "trailers")
	}

	var (
		roundTripMutex sync.Mutex
		roundTripDone  bool
	)
	trace := &httptrace.ClientTrace{
		Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
			roundTripMutex.Lock()
			defer roundTripMutex.Unlock()
			if roundTripDone {
				return nil
			}
			h := w.Header()
			for k, vv := range header {
				for _, v := range vv {
					h.Add(k, v)
				}
			}
			w.WriteHeader(code)
			clear(h)
			return nil
		},
	}
	r = r.WithContext(httptrace.WithClientTrace(r.Context(), trace))

	resp, err := client.Do(r) // #nosec G704 -- this is a proxy; forwarding requests is its purpose
	roundTripMutex.Lock()
	roundTripDone = true
	roundTripMutex.Unlock()
	if err != nil {
		log.Printf("error making request: %v", redacted.Redacted(err)) // The error might contain information about the hostname we are connecting to.
		writeUpstreamError(w, r, err)
		return
	}
	defer resp.Body.Close()

	removeHopHeaders(resp.Header)

	if shouldFilter {
		if err := p.filter.HandleResponse(r, resp, processInfo); err != nil {
			log.Printf("error handling response by filter: %v", err)
			writeFilterError(w, r, err)
			return
		}
	}

	writeResp(w, resp)
}

// proxyConnect proxies the initial CONNECT and subsequent data between the
// client and the remote server.
func (p *Proxy) proxyConnect(w http.ResponseWriter, connReq *http.Request, processInfo process.Info, shouldFilter bool) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		log.Fatal("http server does not support hijacking")
	}

	clientConn, _, err := hj.Hijack()
	if err != nil {
		log.Printf("hijacking connection(%s): %v", redacted.Redacted(connReq.Host), err)
		return
	}
	defer clientConn.Close()
	// Everything below runs on ctx rather than on connReq's own context, which Stop cancels.
	// ctx ends only once clientConn is closed, so whatever fails because of Stop can't send
	// the client an error.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer context.AfterFunc(connReq.Context(), func() {
		clientConn.Close()
		cancel()
	})()
	connReq = connReq.WithContext(ctx)

	host, _, err := net.SplitHostPort(connReq.Host)
	if err != nil {
		log.Printf("splitting host and port(%s): %v", redacted.Redacted(connReq.Host), err)
		return
	}

	// The local-endpoint check runs before every path that could tunnel:
	// a tunnel would dial the hostname for real, and nothing out there
	// answers for it. Checking first also keeps a TLS failure that lands the
	// address on transparentAddrs from silently breaking the endpoint until
	// restart.
	isLocal := p.isLocalEndpoint(host)

	if !isLocal && !shouldFilter {
		tunnel(clientConn, connReq, p.netDialer.DialContext)
		return
	}

	if !isLocal && (p.isTransparent(connReq.Host) || net.ParseIP(host) != nil) {
		// TODO: implement upstream certificate sniffing
		// https://docs.mitmproxy.org/stable/concepts-howmitmproxyworks/#complication-1-whats-the-remote-hostname
		tunnel(clientConn, connReq, p.dial)
		return
	}

	tlsCert, err := p.certGenerator.GetCertificate(host)
	if err != nil {
		log.Printf("getting certificate(%s): %v", redacted.Redacted(connReq.Host), err)
		return
	}

	if _, err := clientConn.Write([]byte("HTTP/1.1 200 OK\r\n\r\n")); err != nil {
		log.Printf("writing 200 OK to client(%s): %v", redacted.Redacted(connReq.Host), err)
		return
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{*tlsCert},
		NextProtos:   []string{"h2", "http/1.1"},
		MinVersion:   tls.VersionTLS12,
	}

	var (
		tlsClientConn = clientConn
		upstream      = p.requestTransport
	)
	if !isLocal {
		hello, err := readClientHello(clientConn)
		if errors.Is(err, errNotTLS) {
			// Not a reason to stop MITM'ing the host. A web page can make the browser send
			// such bytes to any host and port, with a WebRTC TURN server URL for example.
			tunnelNonTLS(clientConn, connReq, p.dial, hello)
			return
		}
		tlsClientConn = newReplayConn(clientConn, hello)
		// Any other read error needs no handling here: the handshake below reads the same
		// bytes and reports the problem itself.
		if err == nil {
			upstream = p.mirroringTransport(hello)
			// A request still in flight when the client hangs up can return its connection
			// to the pool after this runs. An HTTP/1.1 connection then closes at once, but an
			// HTTP/2 one stays open until idleConnTimeout.
			defer upstream.CloseIdleConnections()
		}
	}

	tlsConn := tls.Server(tlsClientConn, tlsConfig)
	defer tlsConn.Close()

	// Perform the TLS handshake manually so we can capture TLS errors
	// and add the address to transparentAddrs before entering the server loop.
	// The local endpoint isn't added: it is always MITM'd (see isLocal), so an
	// entry would have no effect and the log line would be wrong.
	//
	// Nor is a name with a trailing dot, or a web page could load a blocked host
	// unfiltered by adding a dot to its name. The handshake for such a name fails in
	// browsers: Chromium and Firefox send the dot in the ClientHello, which crypto/tls
	// rejects, while Safari rejects the dot in the certificate. Refusing the CONNECT
	// instead would not help: Safari then goes on to the PAC script's DIRECT.
	if err := tlsConn.HandshakeContext(context.Background()); err != nil {
		if !isLocal && !strings.HasSuffix(host, ".") && isTLSError(err) {
			p.addTransparentAddr(connReq.Host)
		}
		log.Printf("TLS handshake(%s): %v", redacted.Redacted(connReq.Host), err)
		return
	}

	ln := newSingleConnListener(tlsConn)

	var handler http.Handler
	if isLocal {
		// The local endpoint is served directly, not round-tripped: its
		// requests deliberately skip the filter, so no filter-list rule can
		// block Zen's own assets.
		handler = p.localHandler
	} else {
		handler = p.connectHandler(connReq, ln, processInfo, upstream)
	}

	srv := &http.Server{
		Handler:   handler,
		TLSConfig: tlsConfig,
		// Closing clientConn doesn't end every request: over HTTP/1.1, the server doesn't
		// notice while a request body is unread, or after a WebSocket's hijack.
		BaseContext: func(net.Listener) context.Context { return ctx },
		ConnState: func(_ net.Conn, state http.ConnState) {
			if state == http.StateClosed {
				ln.Close()
			}
		},
		ReadHeaderTimeout: 20 * time.Second,
	}

	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		log.Printf("serving connection(%s): %v", redacted.Redacted(connReq.Host), err)
	}
}

// connectHandler returns an http.Handler that processes requests on a CONNECT-tunnelled TLS connection.
func (p *Proxy) connectHandler(connReq *http.Request, ln *singleConnListener, processInfo process.Info, upstream http.RoundTripper) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req.URL.Host = connReq.Host
		req.URL.Scheme = "https"
		req.RequestURI = ""
		req.Close = false

		// Filter request, before upgrading to websockets, to match/block wss:// handshake
		if filterResp := p.filterRequest(req, processInfo); filterResp != nil {
			writeResp(w, filterResp)
			if filterResp.Body != nil {
				filterResp.Body.Close()
			}
			return
		}

		if _, ok := req.Header["User-Agent"]; !ok {
			// If the outbound request doesn't have a User-Agent header set,
			// don't send the default Go HTTP client User-Agent.
			req.Header.Set("User-Agent", "")
		}

		// WebSocket upgrade is only done over HTTP/1.1.
		if isWS(req) && req.ProtoMajor == 1 {
			p.proxyWebsocketTLS(w, req)
			ln.Close()
			return
		}

		// Check before removeHopHeaders strips Te.
		teTrailers := headerContains(req.Header, "Te", "trailers")

		removeHopHeaders(req.Header)

		if teTrailers {
			req.Header.Set("Te", "trailers")
		}

		// Go's HTTP server always sets a non-nil value for req.Body.
		// RoundTrip interprets a non-nil Body as chunked, which causes strict servers to reject the request.
		if req.ContentLength == 0 {
			req.Body = nil
		}

		var (
			roundTripMutex sync.Mutex
			roundTripDone  bool
		)
		trace := &httptrace.ClientTrace{
			Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
				roundTripMutex.Lock()
				defer roundTripMutex.Unlock()
				if roundTripDone {
					return nil
				}
				h := w.Header()
				for k, vv := range header {
					for _, v := range vv {
						h.Add(k, v)
					}
				}
				w.WriteHeader(code)
				// Clear headers, which is not done automatically by ResponseWriter.WriteHeader() for 1xx responses.
				clear(h)
				return nil
			},
		}
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

		resp, err := upstream.RoundTrip(req)
		roundTripMutex.Lock()
		roundTripDone = true
		roundTripMutex.Unlock()
		if err != nil {
			if isTLSError(err) {
				p.addTransparentAddr(connReq.Host)
			}
			log.Printf("roundtrip(%s): %v", redacted.Redacted(connReq.Host), err)
			writeUpstreamError(w, req, err)
			return
		}
		defer resp.Body.Close()

		removeHopHeaders(resp.Header)

		if err := p.filter.HandleResponse(req, resp, processInfo); err != nil {
			log.Printf("error handling response by filter for %q: %v", redacted.Redacted(req.URL), err)
			writeFilterError(w, req, err)
			return
		}

		writeResp(w, resp)
	})
}

// filterRequest returns the response to send instead of forwarding req: the filter's
// own, or a block for a target in the CNAME chain of req's host. It returns nil if req
// should be forwarded.
func (p *Proxy) filterRequest(req *http.Request, processInfo process.Info) *http.Response {
	resp, err := p.filter.HandleRequest(req, processInfo)
	if err != nil {
		log.Printf("handling request for %q: %v", redacted.Redacted(req.URL), err)
	}
	if resp != nil || p.cnames == nil {
		return resp
	}
	return p.filter.HandleCNAMEs(req, func() []string { return p.cnames(req.Context(), req.URL.Hostname()) }, processInfo)
}

// isLocalEndpoint reports whether host names the proxy's own local endpoint.
func (p *Proxy) isLocalEndpoint(host string) bool {
	return p.localHandler != nil && strings.EqualFold(host, p.localHost)
}

// isTransparent reports whether an earlier TLS failure exempted addr from MITM.
func (p *Proxy) isTransparent(addr string) bool {
	p.transparentAddrsMu.RLock()
	defer p.transparentAddrsMu.RUnlock()

	_, ok := p.transparentAddrs[addr]
	return ok
}

// addTransparentAddr stops the proxy from MITM'ing further connections to addr, a
// host:port. It covers neither other ports nor subdomains: a web page can make TLS fail
// on a port of its choice, such as https://example.com:80, and that must not turn off
// filtering for the rest of the site.
func (p *Proxy) addTransparentAddr(addr string) {
	log.Printf("no longer MITM'ing %s", redacted.Redacted(addr))

	p.transparentAddrsMu.Lock()
	defer p.transparentAddrsMu.Unlock()

	p.transparentAddrs[addr] = struct{}{}
}

// tunnel tunnels the connection between the client and the remote server
// without inspecting the traffic, dialing the server with dial.
func tunnel(w net.Conn, r *http.Request, dial func(ctx context.Context, network, addr string) (net.Conn, error)) {
	remoteConn, err := dial(r.Context(), "tcp", r.Host) // #nosec G704 -- this is a proxy; forwarding connections is its purpose
	if err != nil {
		log.Printf("dialing remote(%s): %v", redacted.Redacted(r.Host), err)
		w.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer remoteConn.Close()
	// On Stop, proxyConnect closes only the client's side. If the client has already sent
	// its EOF, the tunnel is left reading from the server, which may stay silent.
	defer context.AfterFunc(r.Context(), func() { remoteConn.Close() })()

	if _, err := w.Write([]byte("HTTP/1.1 200 OK\r\n\r\n")); err != nil {
		log.Printf("writing 200 OK to client(%s): %v", redacted.Redacted(r.Host), err)
		return
	}

	linkBidirectionalTunnel(w, remoteConn)
}

// tunnelNonTLS tunnels the connection of a client that sent something other than TLS after
// its CONNECT was answered with a 200. The bytes already read from the client, consumed, go
// to the remote server first.
func tunnelNonTLS(w net.Conn, r *http.Request, dial func(ctx context.Context, network, addr string) (net.Conn, error), consumed []byte) {
	remoteConn, err := dial(r.Context(), "tcp", r.Host) // #nosec G704 -- this is a proxy; forwarding connections is its purpose
	if err != nil {
		log.Printf("dialing remote(%s): %v", redacted.Redacted(r.Host), err)
		return
	}
	defer remoteConn.Close()
	// As in tunnel.
	defer context.AfterFunc(r.Context(), func() { remoteConn.Close() })()

	if _, err := remoteConn.Write(consumed); err != nil {
		log.Printf("writing to remote(%s): %v", redacted.Redacted(r.Host), err)
		return
	}

	linkBidirectionalTunnel(w, remoteConn)
}

// copyBufPool holds the buffers writeResp copies bodies with. io.Copy would
// allocate one per response, unless the writer has ReadFrom, which HTTP/2's
// ResponseWriter and flushWriter don't.
var copyBufPool = sync.Pool{New: func() any {
	b := make([]byte, 32<<10)
	return &b
}}

// writeResp writes the response (status code, headers, and body) to the ResponseWriter.
//
// writeResp closes resp.Body to populate trailers for HTTP/1.1 chunked responses.
// The caller's deferred Body.Close is still safe (double close is benign for HTTP response bodies).
func writeResp(w http.ResponseWriter, resp *http.Response) {
	// Announce trailers before writing the status line so net/http can
	// emit a proper Trailer header in the chunked response.
	announcedTrailers := len(resp.Trailer)
	if announcedTrailers > 0 {
		trailerKeys := make([]string, 0, len(resp.Trailer))
		for k := range resp.Trailer {
			trailerKeys = append(trailerKeys, k)
		}
		w.Header().Add("Trailer", strings.Join(trailerKeys, ", "))
	}

	for h, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(h, vv)
		}
	}

	w.WriteHeader(resp.StatusCode)

	if resp.Body != nil {
		var dst io.Writer = w
		if isStreamingResponse(resp) {
			rc := http.NewResponseController(w)
			dst = &flushWriter{w: w, flush: rc.Flush}
		}
		bufp := copyBufPool.Get().(*[]byte)
		_, err := io.CopyBuffer(dst, resp.Body, *bufp)
		// The buffer is safe to reuse after a failed Write too. The HTTP/2 server encodes DATA
		// frames on the goroutine that closes streams, so it can't read the buffer once Write
		// has returned (go.dev/issue/58446).
		copyBufPool.Put(bufp)
		// Close the body before reading trailers;
		// resp.Trailer is only populated after the body is fully consumed and closed.
		resp.Body.Close()
		if err != nil {
			panic(http.ErrAbortHandler)
		}
	}

	if len(resp.Trailer) > 0 {
		// Force chunking if we saw a response trailer.
		// This prevents net/http from calculating the length for short
		// bodies and adding a Content-Length.
		http.NewResponseController(w).Flush()
	}

	if len(resp.Trailer) == announcedTrailers {
		for h, v := range resp.Trailer {
			for _, vv := range v {
				w.Header().Add(h, vv)
			}
		}
		return
	}
	for h, v := range resp.Trailer {
		for _, vv := range v {
			w.Header().Add(http.TrailerPrefix+h, vv)
		}
	}
}

// linkBidirectionalTunnel copies between a and b in both directions until both end.
// When one direction ends cleanly, it passes the EOF on with CloseWrite and keeps
// copying the other, so each side can still read everything the other sent. When either
// fails, it closes both: a browser waiting on a dead upstream sends nothing, so the copy
// from it would otherwise block until the browser gives up.
//
// A dead upstream never acknowledges an EOF passed on to it, so a tunnel whose client has
// left lasts until the kernel stops retransmitting the FIN. Keep-alive doesn't run while
// the FIN is unacknowledged.
//
// The caller closes a and b afterwards.
func linkBidirectionalTunnel(a, b net.Conn) {
	halfClosed := make(chan bool, 2)
	go tunnelConn(a, b, halfClosed)
	go tunnelConn(b, a, halfClosed)
	if !<-halfClosed {
		a.Close()
		b.Close()
	}
	<-halfClosed
}

// tunnelConn copies from src to dst, then reports whether it passed src's EOF on to dst.
func tunnelConn(dst, src net.Conn, halfClosed chan<- bool) {
	_, err := io.Copy(dst, src)
	if err != nil {
		if !isCloseable(err) {
			log.Printf("copying: %v", err)
		}
		halfClosed <- false
		return
	}
	cw, ok := dst.(interface{ CloseWrite() error })
	halfClosed <- (ok && cw.CloseWrite() == nil)
}

// headerContains returns true if the named header contains the given value
// as a comma-separated token (case-insensitive).
func headerContains(h http.Header, name, value string) bool {
	for _, v := range h[name] {
		for _, s := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(s), value) {
				return true
			}
		}
	}
	return false
}

// isTLSError reports whether err is a TLS protocol error.
func isTLSError(err error) bool {
	return strings.Contains(err.Error(), "tls: ")
}

// isCloseable returns true if the error is one that indicates the connection
// can be closed.
func isCloseable(err error) (ok bool) {
	if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
		return true
	}
	if errors.Is(err, net.ErrClosed) {
		return true
	}

	switch err {
	case io.EOF, io.ErrClosedPipe, io.ErrUnexpectedEOF:
		return true
	default:
		return false
	}
}

// isStreamingResponse reports whether the response should be flushed
// to the client immediately (e.g. Server-Sent Events, chunked streams).
func isStreamingResponse(resp *http.Response) bool {
	if ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); ct == "text/event-stream" {
		return true
	}
	return resp.ContentLength == -1
}

// flushWriter wraps an io.Writer and calls flush after every Write
// to ensure streaming data reaches the client without buffering delay.
type flushWriter struct {
	w     io.Writer
	flush func() error
}

func (f *flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if n > 0 {
		f.flush()
	}
	return n, err
}

// Hop-by-hop headers. These are removed when sent to the backend.
// As of RFC 7230, hop-by-hop headers are required to appear in the
// Connection header field. These are the headers defined by the
// obsoleted RFC 2616 (section 13.5.1) and are used for backward
// compatibility.
var hopHeaders = []string{
	"Connection",
	"Proxy-Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",      // canonicalized version of "TE"
	"Trailer", // spelling per https://www.rfc-editor.org/errata_search.php?eid=4522
	"Transfer-Encoding",
	"Upgrade",
}

func removeHopHeaders(header http.Header) {
	// RFC 7230, section 6.1: Remove headers listed in the "Connection" header.
	for _, f := range header["Connection"] {
		for _, sf := range strings.Split(f, ",") {
			if sf = strings.TrimSpace(sf); sf != "" {
				header.Del(sf)
			}
		}
	}
	// RFC 2616, section 13.5.1: Remove a set of known hop-by-hop headers.
	// This behavior is superseded by the RFC 7230 Connection header, but
	// preserve it for backwards compatibility.
	for _, h := range hopHeaders {
		header.Del(h)
	}
}
