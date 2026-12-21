//go:build !windows

package app

import "github.com/wailsapp/wails/v3/pkg/application"

func initialWindowTheme() application.Theme { return application.SystemDefault }

// SetWindowTheme sets the theme of the window's title bar on Windows, where it would
// otherwise follow the OS instead of Zen's theme. It does nothing on other platforms.
func (a *App) SetWindowTheme(bool) {}
