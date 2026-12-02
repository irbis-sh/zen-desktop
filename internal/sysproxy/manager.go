// Package sysproxy implements [Manager], providing a unified, cross-platform interface for configuring system proxies.
//
// sysproxy uses PAC (Proxy Auto-Config) as the configuration method due to the extensive use of proxy exceptions.
// While declarative configuration methods also support exceptions, they often impose strict limits on the number
// of characters that can be specified. For example, the ProxyOverride registry key on Windows is limited to
// approximately 2000 characters, and the equivalent setting on macOS has a limit of around 650 characters.
// In contrast, PAC files can typically be up to 1MB in size, which is more than sufficient for our use case.
//
// To discover more about PAC, see:
// https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Proxy_servers_and_tunneling/Proxy_Auto-Configuration_PAC_file
package sysproxy

import (
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"time"

	"github.com/irbis-sh/zen-desktop/internal/process"
	"github.com/irbis-sh/zen-desktop/internal/routing"
)

var ErrUnsupportedDesktopEnvironment = errors.New("system proxy configuration is currently only supported on GNOME and KDE")

// RouteFunc returns the route for traffic from processPath, which is empty for
// a process Zen couldn't identify.
type RouteFunc func(processPath string) routing.Route

type Manager struct {
	pacPort  int
	server   *http.Server
	listener net.Listener
	// systemProxySet is true from a successful setSystemProxy until a successful
	// unsetSystemProxy, so that Clear retries a failed unset after the server is gone.
	systemProxySet bool

	// Platform functions, replaceable in tests.
	setSystemProxy   func(pacURL string) error
	unsetSystemProxy func() error
}

// NewManager creates a new system proxy Manager.
// The PAC server will listen on the given pacPort.
// If pacPort is 0, a random port will be chosen.
func NewManager(pacPort int) *Manager {
	return &Manager{
		pacPort:          pacPort,
		setSystemProxy:   setSystemProxy,
		unsetSystemProxy: unsetSystemProxy,
	}
}

// SetPACPort sets the port the PAC server will listen on the next time it is started.
// If pacPort is 0, a random port will be chosen. It has no effect on an already-running server.
func (m *Manager) SetPACPort(pacPort int) {
	m.pacPort = pacPort
}

// Set configures the system proxy to use the proxy server listening on the given port.
func (m *Manager) Set(proxyPort int, userConfiguredExcludedHosts []string, route RouteFunc) error {
	if route == nil {
		return fmt.Errorf("route is nil")
	}

	pac := renderPac(proxyPort, userConfiguredExcludedHosts)

	actualPort, err := m.makeServer(pac, route)
	if err != nil {
		return fmt.Errorf("make server: %v", err)
	}

	pacURL := fmt.Sprintf("http://127.0.0.1:%d/proxy.pac?v=%d", actualPort, rand.Uint64()) // #nosec G404 -- cache-busting value, not a secret
	if err := m.setSystemProxy(pacURL); err != nil {
		err = fmt.Errorf("set system proxy with URL %q: %w", pacURL, err)
		if errors.Is(err, ErrUnsupportedDesktopEnvironment) {
			// The user points their browser at the PAC URL by hand, so leave the server up.
			return err
		}
		// Nobody will use the server, and the caller never reaches Clear on this path.
		// setSystemProxy writes per network service or per config key, so undo whatever
		// it managed to write before releasing the port.
		if unsetErr := m.unsetSystemProxy(); unsetErr != nil {
			log.Printf("warning: unset system proxy after failed set: %v", unsetErr)
		}
		if closeErr := m.closeServer(); closeErr != nil {
			log.Printf("warning: close PAC server after failed set: %v", closeErr)
		}
		return err
	}
	m.systemProxySet = true

	return nil
}

// Clear removes the system proxy configuration and stops the PAC server.
// The server is closed even if the system-level unset fails, and a failed unset
// is retried on the next call.
func (m *Manager) Clear() error {
	if m.server == nil && !m.systemProxySet {
		log.Println("warning: trying to clear system proxy without setting it first")
		return nil
	}

	var closeErr error
	if m.server != nil {
		closeErr = m.closeServer()
	}
	unsetErr := m.unsetSystemProxy()
	if unsetErr == nil {
		m.systemProxySet = false
	}
	return errors.Join(closeErr, unsetErr)
}

// closeServer stops the PAC server and guarantees its port is free on return,
// so a fixed PAC port can be bound again by the next Set.
// http.Server.Close only closes listeners that Serve has already registered, and
// Serve runs on its own goroutine, so closing the listener ourselves is what
// actually releases the port. The server goes first so that Serve, if it has not
// run yet, sees the shutdown and returns ErrServerClosed instead of logging an
// accept error. The listener's Close error is dropped on purpose: once Serve has
// registered it, Server.Close has already closed it.
func (m *Manager) closeServer() error {
	err := m.server.Close()
	m.listener.Close()
	m.server, m.listener = nil, nil
	return err
}

// makeServer starts an HTTP server that serves the PAC file.
// It returns the actual port the server is listening on, which may be different from the requested port if the latter is 0.
func (m *Manager) makeServer(pac []byte, route RouteFunc) (int, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/proxy.pac", func(w http.ResponseWriter, r *http.Request) {
		responsePAC := pac
		if route(processPathForRequest(r)) == routing.Direct {
			responsePAC = directPAC
		}

		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.WriteHeader(http.StatusOK)
		w.Write(responsePAC)
	})

	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", m.pacPort))
	if err != nil {
		return -1, fmt.Errorf("listen: %v", err)
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	log.Printf("PAC server listening on port %d", actualPort)

	// Assign the fields only once the listener is bound, so a failed bind does not
	// orphan a server from a previous Set.
	server := &http.Server{
		Handler:      mux,
		ReadTimeout:  time.Minute,
		WriteTimeout: time.Minute,
	}
	m.server, m.listener = server, listener

	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("error serving PAC: %v", err)
		}
	}()

	return actualPort, nil
}

func processPathForRequest(r *http.Request) string {
	processInfo, err := process.FindByRequest(r)
	if err != nil {
		log.Printf("error finding PAC request process: %v", err)
	}

	return processInfo.AppExecutablePath
}
