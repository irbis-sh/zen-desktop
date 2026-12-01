package process

import (
	"errors"
	"os"
	"testing"
)

func TestResolveAppExecutablePath(t *testing.T) {
	t.Parallel()

	const (
		servicePID = PID(100)
		appPID     = PID(200)
		daemonPID  = PID(300)

		webKitNetworking = "/System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit.Networking.xpc/Contents/MacOS/com.apple.WebKit.Networking"
		safari           = "/System/Volumes/Preboot/Cryptexes/App/System/Applications/Safari.app/Contents/MacOS/Safari"
	)
	paths := map[PID]string{
		appPID:    safari,
		daemonPID: "/usr/libexec/nsurlsessiond",
	}

	tests := []struct {
		name           string
		path           string
		responsible    PID
		responsibleErr error
		wantPath       string
		wantNoLookup   bool
	}{
		{
			name:         "app helper",
			path:         "/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/1/Helpers/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper",
			wantPath:     "/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/1/Helpers/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper",
			wantNoLookup: true,
		},
		{
			name:         "xpc service inside an app",
			path:         "/Applications/Foo.app/Contents/XPCServices/Bar.xpc/Contents/MacOS/Bar",
			wantPath:     "/Applications/Foo.app/Contents/XPCServices/Bar.xpc/Contents/MacOS/Bar",
			wantNoLookup: true,
		},
		{
			name:         "command-line tool",
			path:         "/usr/bin/curl",
			wantPath:     "/usr/bin/curl",
			wantNoLookup: true,
		},
		{
			name:        "framework service for an app",
			path:        webKitNetworking,
			responsible: appPID,
			wantPath:    safari,
		},
		{
			name:        "framework service without a responsible process",
			path:        webKitNetworking,
			responsible: -1,
			wantPath:    webKitNetworking,
		},
		{
			name:        "framework service responsible for itself",
			path:        webKitNetworking,
			responsible: servicePID,
			wantPath:    webKitNetworking,
		},
		{
			name:        "framework service for a daemon",
			path:        webKitNetworking,
			responsible: daemonPID,
			wantPath:    webKitNetworking,
		},
		{
			name:        "framework service for an exited process",
			path:        webKitNetworking,
			responsible: 400,
			wantPath:    webKitNetworking,
		},
		{
			name:           "lookup unavailable",
			path:           webKitNetworking,
			responsibleErr: errResponsiblePIDUnavailable,
			wantPath:       webKitNetworking,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lookedUp := false
			responsible := func(pid PID) (PID, error) {
				lookedUp = true
				if pid != servicePID {
					t.Errorf("responsible(%d), want pid %d", pid, servicePID)
				}
				return tt.responsible, tt.responsibleErr
			}
			pathOf := func(pid PID) (string, error) {
				if path, ok := paths[pid]; ok {
					return path, nil
				}
				return "", errors.New("no such process")
			}

			got := resolveAppExecutablePath(servicePID, tt.path, responsible, pathOf)
			if got != tt.wantPath {
				t.Errorf("resolveAppExecutablePath(%q) = %q, want %q", tt.path, got, tt.wantPath)
			}
			if tt.wantNoLookup && lookedUp {
				t.Errorf("resolveAppExecutablePath(%q) looked up the responsible process, want no lookup", tt.path)
			}
		})
	}
}

// TestResponsiblePIDAvailable fails if a macOS release removes the private
// function that attributes system services to apps.
func TestResponsiblePIDAvailable(t *testing.T) {
	t.Parallel()

	pid, err := responsiblePID(PID(os.Getpid()))
	if err != nil {
		t.Fatalf("responsiblePID: %v", err)
	}
	if pid == 0 {
		t.Errorf("responsiblePID = 0, want a PID or -1")
	}
}
