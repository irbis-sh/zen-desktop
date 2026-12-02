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

// appExecutablePath returns the executable of the app that the process works
// for.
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
func appExecutablePath(pid PID, executablePath string) string {
	return resolveAppExecutablePath(pid, executablePath, responsiblePID, pidExecutablePath)
}

func resolveAppExecutablePath(pid PID, executablePath string, responsibleOf func(PID) (PID, error), pathOf func(PID) (string, error)) string {
	if strings.Contains(executablePath, ".app/") {
		return executablePath
	}
	if !strings.Contains(executablePath, ".xpc/Contents/MacOS/") {
		return executablePath
	}

	responsible, err := responsibleOf(pid)
	if err != nil {
		return executablePath
	}
	// The lookup returns -1 for processes without a responsible one, such as
	// those run by root, and the process itself for services that launchd
	// starts on its own.
	if responsible <= 0 || responsible == pid {
		return executablePath
	}

	path, err := pathOf(responsible)
	// Shared services, such as nsurlsessiond, can name a daemon rather than an
	// app. Their requests stay with the service.
	if err != nil || !strings.Contains(path, ".app/") {
		return executablePath
	}
	return path
}

// responsiblePID returns the PID that macOS holds responsible for pid, or -1 if
// there is none.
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
