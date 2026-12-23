//go:build !windows

package app

import "github.com/wailsapp/wails/v3/pkg/application"

func initialWindowTheme() application.Theme { return application.SystemDefault }

// SetWindowTheme sets the Windows title bar's theme, which would otherwise follow the OS.
// It does nothing on other systems.
func (a *App) SetWindowTheme(bool) {}
