package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// initialWindowTheme is the title bar's theme until the frontend calls SetWindowTheme.
func initialWindowTheme() application.Theme {
	if w32.IsCurrentlyDarkMode() {
		return application.Dark
	}
	return application.Light
}

// SetWindowTheme sets the theme of the window's title bar on Windows, where it would
// otherwise follow the OS instead of Zen's theme. It does nothing on other platforms.
func (a *App) SetWindowTheme(dark bool) {
	application.InvokeAsync(func() {
		w32.SetTheme(uintptr(a.desktop.window.NativeWindow()), dark)
	})
}
