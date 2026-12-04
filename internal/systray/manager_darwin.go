package systray

/*
#cgo LDFLAGS: -framework AppKit
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>

bool zenConfigureMenuBar(uintptr_t handle, const char *name, const void *icon, size_t iconLength, bool startHidden);
void zenShowWindow(void);
void zenDestroyMenuBar(void);
*/
import "C"

import (
	"context"
	_ "embed"
	"errors"
	"runtime/cgo"
	"sync"
	"unsafe"

	"github.com/irbis-sh/zen-desktop/internal/i18n"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Vector template derived from assets/logo.svg.
//
//go:embed zen-template.pdf
var zenTemplate []byte

type Manager struct {
	name        string
	ctx         context.Context
	hideOnClose func() bool
	mu          sync.Mutex
	handle      cgo.Handle
	quitting    bool
}

func NewManager(name string, _, _ func()) (*Manager, error) {
	if name == "" {
		return nil, errors.New("app name is empty")
	}
	return &Manager{name: name}, nil
}

func (m *Manager) Init(ctx context.Context) error {
	m.ctx = ctx
	return nil
}

func (m *Manager) ConfigureMenuBar(startHidden bool, hideOnClose func() bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.quitting {
		return errors.New("application is quitting")
	}
	if m.handle != 0 {
		return nil
	}
	name := C.CString(m.name)
	defer C.free(unsafe.Pointer(name))

	m.hideOnClose = hideOnClose
	handle := cgo.NewHandle(m)
	if !C.zenConfigureMenuBar(C.uintptr_t(handle), name, unsafe.Pointer(&zenTemplate[0]), C.size_t(len(zenTemplate)), C.bool(startHidden)) {
		handle.Delete()
		return errors.New("install macOS menu bar item and window actions")
	}
	m.handle = handle
	return nil
}

func (m *Manager) ShowWindow(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.quitting {
		return
	}
	if m.handle != 0 {
		C.zenShowWindow()
		return
	}
	runtime.Show(ctx)
	runtime.WindowUnminimise(ctx)
	runtime.WindowShow(ctx)
}

func (m *Manager) Quit() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.quitting = true
	if m.handle != 0 {
		C.zenDestroyMenuBar()
		m.handle.Delete()
		m.handle = 0
	}
}

func (m *Manager) OnProxyStarted() {}

func (m *Manager) OnProxyStopped() {}

//export zenMenuBarShouldHideOnClose
func zenMenuBarShouldHideOnClose(handle C.uintptr_t) C.bool {
	m := cgo.Handle(handle).Value().(*Manager)
	return C.bool(m.hideOnClose())
}

//export zenMenuBarQuit
func zenMenuBarQuit(handle C.uintptr_t) {
	runtime.Quit(cgo.Handle(handle).Value().(*Manager).ctx)
}

//export zenMenuBarTitle
func zenMenuBarTitle(key *C.char) *C.char {
	return C.CString(i18n.Current().T(C.GoString(key)))
}
