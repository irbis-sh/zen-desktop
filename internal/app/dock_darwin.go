package app

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdbool.h>

// Defined in dock_darwin.m
void setDockIconVisible(bool visible);
*/
import "C"

// setDockIconVisible shows or hides Zen's Dock icon. Wails only sets the activation
// policy at launch. It must be called on the main thread.
func setDockIconVisible(visible bool) {
	C.setDockIconVisible(C.bool(visible))
}
