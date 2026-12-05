package sysproxy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/irbis-sh/zen-desktop/internal/routing"
)

// These tests bind real ports and are deliberately not parallel: parallel runs
// only add freePort collisions, and on macOS a loaded loopback can make Dial to
// an unbound port briefly succeed.

func TestClearClosesServerOnUnsupportedDE(t *testing.T) {
	port := freePort(t)
	m := newTestManager(port)
	m.unsetSystemProxy = func() error { return ErrUnsupportedDesktopEnvironment }

	if err := m.Set(1234, nil, filterAll); err != nil {
		t.Fatalf("first Set: %v", err)
	}

	err := m.Clear()
	if !errors.Is(err, ErrUnsupportedDesktopEnvironment) {
		t.Fatalf("Clear error = %v, want ErrUnsupportedDesktopEnvironment", err)
	}
	if m.server != nil || m.listener != nil {
		t.Fatal("server or listener not nil after Clear")
	}
	assertPortFree(t, port)

	// The regression: a second Set on the same fixed port must succeed.
	if err := m.Set(1234, nil, filterAll); err != nil {
		t.Fatalf("second Set on the same port: %v", err)
	}
	t.Cleanup(func() { m.Clear() })
	getPAC(t, port)
}

func TestSetOnOccupiedPortKeepsPreviousServer(t *testing.T) {
	port := freePort(t)
	m := newTestManager(port)
	if err := m.Set(1234, nil, filterAll); err != nil {
		t.Fatalf("first Set: %v", err)
	}
	t.Cleanup(func() { m.Clear() })
	previous := m.server

	// The port is now held by the manager's own server.
	if err := m.Set(1234, nil, filterAll); err == nil {
		t.Fatal("second Set on the occupied port succeeded, want error")
	}
	if m.server != previous {
		t.Fatal("m.server was replaced by a failed Set")
	}
	getPAC(t, port)
}

func TestSetClosesServerOnSystemProxyFailure(t *testing.T) {
	port := freePort(t)
	m := newTestManager(port)
	m.setSystemProxy = func(string) error { return errors.New("boom") }
	unsetCalled := false
	m.unsetSystemProxy = func() error { unsetCalled = true; return nil }

	if err := m.Set(1234, nil, filterAll); err == nil {
		t.Fatal("Set succeeded, want error")
	}
	if m.server != nil || m.listener != nil {
		t.Fatal("server or listener not nil after failed Set")
	}
	if !unsetCalled {
		t.Fatal("unsetSystemProxy not called: partial system proxy writes were not rolled back")
	}
	assertPortFree(t, port)

	m.setSystemProxy = func(string) error { return nil }
	if err := m.Set(1234, nil, filterAll); err != nil {
		t.Fatalf("Set after failed Set: %v", err)
	}
	t.Cleanup(func() { m.Clear() })
}

func TestSetKeepsServerOnUnsupportedDE(t *testing.T) {
	port := freePort(t)
	m := newTestManager(port)
	m.setSystemProxy = func(string) error { return ErrUnsupportedDesktopEnvironment }
	unsetCalled := false
	m.unsetSystemProxy = func() error { unsetCalled = true; return nil }

	err := m.Set(1234, nil, filterAll)
	if !errors.Is(err, ErrUnsupportedDesktopEnvironment) {
		t.Fatalf("Set error = %v, want ErrUnsupportedDesktopEnvironment", err)
	}
	if unsetCalled {
		t.Fatal("unsetSystemProxy called on the unsupported-DE path")
	}
	t.Cleanup(func() { m.Clear() })
	if m.server == nil {
		t.Fatal("m.server nil: the PAC server must stay up for manual browser configuration")
	}
	getPAC(t, port)
}

func TestClearRetriesFailedUnset(t *testing.T) {
	m := newTestManager(freePort(t))
	unsetCalls := 0
	m.unsetSystemProxy = func() error {
		unsetCalls++
		if unsetCalls == 1 {
			return errors.New("boom")
		}
		return nil
	}

	if err := m.Set(1234, nil, filterAll); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := m.Clear(); err == nil {
		t.Fatal("first Clear should report the failed unset")
	}
	if err := m.Clear(); err != nil {
		t.Fatalf("second Clear: %v", err)
	}
	if unsetCalls != 2 {
		t.Fatalf("unsetSystemProxy called %d times, want 2: the failed unset was not retried", unsetCalls)
	}

	if err := m.Clear(); err != nil {
		t.Fatalf("third Clear: %v", err)
	}
	if unsetCalls != 2 {
		t.Fatalf("unsetSystemProxy called %d times after a successful unset, want 2", unsetCalls)
	}
}

func TestPACForRoute(t *testing.T) {
	tests := []struct {
		name       string
		route      routing.Route
		wantDirect bool
	}{
		{"filter", routing.Filter, false},
		{"tunnel", routing.Tunnel, false},
		{"direct", routing.Direct, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			port := freePort(t)
			m := newTestManager(port)
			if err := m.Set(1234, nil, func(string) routing.Route { return tt.route }); err != nil {
				t.Fatalf("Set: %v", err)
			}
			defer m.Clear()

			body := getPAC(t, port)
			if gotDirect := bytes.Equal(body, directPAC); gotDirect != tt.wantDirect {
				t.Errorf("served direct PAC = %v, want %v", gotDirect, tt.wantDirect)
			}
		})
	}
}

func filterAll(string) routing.Route { return routing.Filter }

// newTestManager returns a Manager whose platform functions succeed without touching the OS.
func newTestManager(pacPort int) *Manager {
	m := NewManager(pacPort)
	m.setSystemProxy = func(string) error { return nil }
	m.unsetSystemProxy = func() error { return nil }
	return m
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return port
}

// assertPortFree binds the port to prove nothing holds it. A failed Dial would
// not prove that: on macOS under load, Dial to an unbound port can succeed and
// only then be reset.
func assertPortFree(t *testing.T, port int) {
	t.Helper()
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("port %d still held: %v", port, err)
	}
	l.Close()
}

func getPAC(t *testing.T, port int) []byte {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/proxy.pac", port))
	if err != nil {
		t.Fatalf("GET proxy.pac: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET proxy.pac status = %d, want 200", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read proxy.pac: %v", err)
	}
	return body
}
