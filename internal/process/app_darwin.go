package process

/*
#include <errno.h>
#include <sys/types.h>

// Defined in process_darwin.c
int find_responsible_pid(pid_t pid);
*/
import "C"

import (
	"errors"
	"log"
	"strings"
	"sync"
)

var (
	errResponsiblePIDUnavailable     = errors.New("responsibility_get_pid_responsible_for_pid is unavailable")
	logResponsiblePIDUnavailableOnce sync.Once
)

// appOf returns the app that a process works for, with Via set to the process,
// or the process itself if it works for no other app.
//
// Processes inside an app bundle, such as Chrome's helpers and the app's own
// XPC services, need no lookup: their path already names the app. System
// frameworks, though, run some XPC services outside any bundle, one instance
// per app. WebKit's networking process, for example, makes the requests of
// Safari, Mail and every app with a web view. launchd starts these services,
// so their parent PID is 1, but the kernel records the app that asked for them
// as the "responsible process". That is what this function returns.
//
// The lookup is limited to XPC services. For other processes the responsible
// process is whatever started them: curl run from Ghostty would count as
// Ghostty, so selecting a terminal for routing would capture its commands.
//
// The limit doesn't help with apps started from a terminal, though. An XPC
// service inherits its client's responsible process, so a web view in an app
// run from Ghostty, as `wails dev` does, resolves to Ghostty. Apps opened from
// Finder, the Dock or `open` resolve to themselves.
func appOf(info Info) Info {
	return resolveApp(info, responsiblePID, pidExecutablePath)
}

func resolveApp(info Info, responsibleOf func(PID) (PID, error), pathOf func(PID) (string, error)) Info {
	if strings.Contains(info.ExecutablePath, ".app/") {
		return info
	}
	if !strings.Contains(info.ExecutablePath, ".xpc/Contents/MacOS/") {
		return info
	}

	responsible, err := responsibleOf(info.PID)
	if err != nil {
		return info
	}
	// The lookup returns -1 when it fails, for example for a process of another
	// user, such as root, or one that has exited. It returns the process itself
	// for services that launchd starts on its own.
	if responsible <= 0 || responsible == info.PID {
		return info
	}

	path, err := pathOf(responsible)
	// A service can work for a daemon rather than an app, such as Spotlight's
	// SetStoreUpdateService for spotlightknowledged. Its requests stay with the
	// service.
	if err != nil || !strings.Contains(path, ".app/") {
		return info
	}
	return Info{PID: responsible, ExecutablePath: path, Via: &info}
}

// responsiblePID returns the PID that macOS holds responsible for pid, or -1 if
// the lookup fails.
//
// It uses responsibility_get_pid_responsible_for_pid, a private function, so it
// returns errResponsiblePIDUnavailable if a macOS release removes it.
func responsiblePID(pid PID) (PID, error) {
	ret := C.find_responsible_pid(C.pid_t(pid))
	if ret == -C.ENOSYS {
		logResponsiblePIDUnavailableOnce.Do(func() { log.Print(errResponsiblePIDUnavailable) })
		return 0, errResponsiblePIDUnavailable
	}
	return PID(ret), nil
}
