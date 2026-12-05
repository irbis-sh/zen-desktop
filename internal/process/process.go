// Package process provides the process information Zen needs for local HTTP requests.
package process

import "errors"

// PID identifies an operating system process.
type PID int

// Info describes the process behind a local request connection. PID and
// ExecutablePath identify the process the request is made for, usually the
// connection's owner.
type Info struct {
	PID            PID
	ExecutablePath string
	// Via is the connection's owner when it makes the request for another
	// process, and nil otherwise. On macOS this is a system service such as
	// WebKit's networking process, which makes the requests of Safari, Mail and
	// every app with a web view.
	Via *Info
}

var (
	// ErrNotFound is returned when no matching process is found.
	ErrNotFound = errors.New("process not found")
)

// Name returns a best-effort display name for the process.
//
// Its meaning is operating system dependent. The returned name may come from
// process metadata rather than the executable filename, may be truncated, and
// is not guaranteed to be stable over the lifetime of the process.
//
// Name is intended for display and diagnostics. Callers that need a stable
// identifier should use PID or ExecutablePath instead.
func (info Info) Name() (string, error) {
	if info.PID == 0 {
		return "", ErrNotFound
	}
	return pidName(info.PID, info.ExecutablePath)
}
