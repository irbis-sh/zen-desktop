package routing

import (
	"runtime"
	"testing"

	"github.com/irbis-sh/zen-desktop/internal/config"
)

func TestPolicyRoute(t *testing.T) {
	t.Parallel()

	selected := []string{"/usr/bin/browser"}
	tests := []struct {
		name     string
		mode     config.RoutingMode
		appPaths []string
		path     string
		want     Route
	}{
		{name: "blocklist selected", mode: config.RoutingModeBlocklist, appPaths: selected, path: "/usr/bin/browser", want: Direct},
		{name: "blocklist unselected", mode: config.RoutingModeBlocklist, appPaths: selected, path: "/usr/bin/other", want: Filter},
		{name: "blocklist unknown", mode: config.RoutingModeBlocklist, appPaths: selected, path: "", want: Filter},
		{name: "empty blocklist", mode: config.RoutingModeBlocklist, path: "/usr/bin/other", want: Filter},
		{name: "blocklist blank entry", mode: config.RoutingModeBlocklist, appPaths: []string{"", "  "}, path: "", want: Filter},
		{name: "allowlist selected", mode: config.RoutingModeAllowlist, appPaths: selected, path: "/usr/bin/browser", want: Filter},
		{name: "allowlist unselected", mode: config.RoutingModeAllowlist, appPaths: selected, path: "/usr/bin/other", want: Tunnel},
		{name: "allowlist unknown", mode: config.RoutingModeAllowlist, appPaths: selected, path: "", want: Tunnel},
		{name: "empty allowlist", mode: config.RoutingModeAllowlist, path: "/usr/bin/other", want: Direct},
		{name: "empty allowlist unknown", mode: config.RoutingModeAllowlist, path: "", want: Direct},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			policy := NewPolicy(config.RoutingConfig{Mode: tt.mode, AppPaths: tt.appPaths})
			if got := policy.Route(tt.path); got != tt.want {
				t.Errorf("Route(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestDarwinAppBundleMatchesNestedExecutables(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "darwin" {
		t.Skip("macOS-specific test")
	}

	policy := NewPolicy(config.RoutingConfig{
		Mode:     config.RoutingModeAllowlist,
		AppPaths: []string{"/Applications/Foo.app"},
	})

	if got := policy.Route("/Applications/Foo.app/Contents/MacOS/Foo"); got != Filter {
		t.Fatalf("Route of a nested executable = %v, want Filter: the .app bundle should match it", got)
	}
	if got := policy.Route("/Applications/Foobar.app/Contents/MacOS/Foobar"); got != Tunnel {
		t.Fatalf("Route outside the bundle = %v, want Tunnel: a path prefix should not match", got)
	}
}
