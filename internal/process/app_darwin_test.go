package process

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

func TestResolveApp(t *testing.T) {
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
		wantApp        bool
	}{
		{
			name:        "app helper",
			path:        "/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/1/Helpers/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper",
			responsible: appPID,
		},
		{
			name:        "xpc service inside an app",
			path:        "/Applications/Foo.app/Contents/XPCServices/Bar.xpc/Contents/MacOS/Bar",
			responsible: appPID,
		},
		{
			name:        "command-line tool",
			path:        "/usr/bin/curl",
			responsible: appPID,
		},
		{
			name:        "framework service for an app",
			path:        webKitNetworking,
			responsible: appPID,
			wantApp:     true,
		},
		{
			name:        "framework service without a responsible process",
			path:        webKitNetworking,
			responsible: -1,
		},
		{
			name:        "framework service responsible for itself",
			path:        webKitNetworking,
			responsible: servicePID,
		},
		{
			name:        "framework service for a daemon",
			path:        webKitNetworking,
			responsible: daemonPID,
		},
		{
			name:        "framework service for an exited process",
			path:        webKitNetworking,
			responsible: 400,
		},
		{
			name:           "lookup unavailable",
			path:           webKitNetworking,
			responsibleErr: errResponsiblePIDUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			responsible := func(pid PID) (PID, error) {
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

			service := Info{PID: servicePID, ExecutablePath: tt.path}
			want := service
			if tt.wantApp {
				want = Info{PID: appPID, ExecutablePath: safari, Via: &service}
			}

			got := resolveApp(service, responsible, pathOf)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("resolveApp(%q) = %+v, want %+v", tt.path, got, want)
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
