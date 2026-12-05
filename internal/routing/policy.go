// Package routing provides [Policy], which decides how Zen routes each app's
// traffic.
package routing

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/irbis-sh/zen-desktop/internal/config"
)

// Route says how Zen handles traffic from a process. The zero value is
// [Filter].
type Route int

const (
	// Filter sends traffic through Zen's filters.
	Filter Route = iota
	// Tunnel passes traffic through Zen's proxy unchanged.
	Tunnel
	// Direct sends traffic around Zen. Only the PAC server can do that, when
	// a process fetches the PAC script. Traffic that reaches the proxy anyway,
	// from a cached script or an app pointed at the proxy by hand, is tunnelled.
	Direct
)

// String returns the route's name, such as "filter".
func (r Route) String() string {
	switch r {
	case Filter:
		return "filter"
	case Tunnel:
		return "tunnel"
	case Direct:
		return "direct"
	default:
		return fmt.Sprintf("Route(%d)", int(r))
	}
}

// Policy decides how Zen routes traffic from each process.
//
// Policy is immutable after construction and safe to use concurrently as a
// callback.
type Policy struct {
	mode       config.RoutingMode
	exactPaths map[string]struct{}
	pathRoots  []string
}

// NewPolicy creates a Policy from app routing config.
func NewPolicy(routing config.RoutingConfig) *Policy {
	p := &Policy{
		mode:       routing.Mode,
		exactPaths: map[string]struct{}{},
		pathRoots:  []string{},
	}

	for _, appPath := range routing.AppPaths {
		p.addPath(appPath)
	}

	return p
}

// Route returns the route for traffic from processPath. An empty path stands
// for a process Zen couldn't identify.
//
// Apps that Zen doesn't filter are only sent Direct when no app it filters can
// be affected. The process that fetches the PAC script often does so for many
// apps:
//   - on macOS, CFNetworkAgent fetches and caches it for every app that uses
//     Apple's networking;
//   - on Windows, the WinHTTP auto-proxy service does the same for apps that
//     use WinHTTP, such as PowerShell;
//   - on GNOME, glib-pacrunner does the same for GLib apps.
//
// A direct script handed to one would send all its apps around Zen. Zen can't
// identify CFNetworkAgent, which runs as root, or the WinHTTP service, which
// runs as LocalService. It can identify glib-pacrunner, but it can't reliably
// tell a shared fetcher from an app that fetches the script for itself. So:
//   - In blocklist mode, a selected app goes Direct and everything else,
//     including unknown processes, is filtered. A shared fetcher is never a
//     selected app, so only apps that fetch the script themselves, such as
//     Chrome, are sent Direct.
//   - In allowlist mode, a selected app is filtered and everything else is
//     tunnelled, because the fetcher's apps must reach the proxy for the
//     selected ones to be filtered. With no app selected, Zen filters nothing,
//     so everything goes Direct.
func (p *Policy) Route(processPath string) Route {
	selected := p.matches(normalisePath(processPath))
	if p.mode != config.RoutingModeAllowlist {
		if selected {
			return Direct
		}
		return Filter
	}

	nothingSelected := len(p.exactPaths) == 0 && len(p.pathRoots) == 0
	switch {
	case selected:
		return Filter
	case nothingSelected:
		return Direct
	default:
		return Tunnel
	}
}

func (p *Policy) addPath(path string) {
	path = normalisePath(path)
	// An empty entry would select every process Zen can't identify, shared PAC
	// fetchers included, and blocklist mode would then send them all direct.
	if path == "" {
		return
	}

	if runtime.GOOS == "darwin" && strings.HasSuffix(path, ".app") {
		p.pathRoots = append(p.pathRoots, path)
	} else {
		p.exactPaths[path] = struct{}{}
	}
}

func (p *Policy) matches(path string) bool {
	if _, ok := p.exactPaths[path]; ok {
		return true
	}

	for _, root := range p.pathRoots {
		if strings.HasPrefix(path, root+string(filepath.Separator)) {
			return true
		}
	}

	return false
}

func normalisePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}

	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	} else {
		// EvalSymlinks calls Clean on the result, so we only run it manually if it failed.
		path = filepath.Clean(path)
	}

	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		// Filepaths are case-insensitive on Windows and macOS.
		path = strings.ToLower(path)
	}
	return path
}
