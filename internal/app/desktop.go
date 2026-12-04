package app

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"sync"

	"github.com/irbis-sh/zen-desktop/internal/autostart"
	"github.com/irbis-sh/zen-desktop/internal/config"
	"github.com/irbis-sh/zen-desktop/internal/constants"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

//go:embed icons/tray.png
var trayIcon []byte

//go:embed icons/tray-template.png
var trayTemplate []byte

type desktop struct {
	app           *application.App
	window        *application.WebviewWindow
	dock          *dock.DockService
	protection    *application.MenuItem
	trayAvailable func() bool
	started       chan struct{}
	windowMu      sync.Mutex
	hidden        bool
}

func Run(zen *App, assets fs.FS, start, hidden bool) error {
	d := &desktop{started: make(chan struct{})}
	zen.desktop = d

	options := application.Options{
		Name: constants.AppName,
		Description: fmt.Sprintf(
			"Your Comprehensive Ad-Blocker and Privacy Guard\nVersion: %s\n© 2026 Zen contributors", config.Version,
		),
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Services: []application.Service{
			application.NewService(zen),
			application.NewService(zen.config),
			application.NewService(&autostart.Manager{}),
		},
		ShouldQuit:   zen.shouldQuit,
		PostShutdown: zen.runPendingRestart,
		Linux:        application.LinuxOptions{ProgramName: constants.AppNameLowercase, DisableQuitOnLastWindowClosed: true},
		Windows:      application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               singleInstanceID(runtime.GOOS, constants.InstanceID),
			OnSecondInstanceLaunch: zen.onSecondInstanceLaunch,
		},
	}
	setWindowsOptions(&options)
	if runtime.GOOS == "darwin" {
		d.dock = dock.New()
		if hidden && zen.config.GetHideToMenuBarOnClose() {
			options.Mac.ActivationPolicy = application.ActivationPolicyAccessory
		}
	}

	d.app = application.New(options)
	d.trayAvailable = d.watchTrayHost()
	d.hidden = hidden && d.trayAvailable()
	windowURL := "/"
	if runtime.GOOS != "windows" && os.Getenv("FRONTEND_DEVSERVER_URL") == "" {
		// Keep the packaged WebKit origin used by v2 so localStorage retains the theme.
		windowURL = "wails://wails/"
	}
	d.window = d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		URL:           windowURL,
		Name:          "main",
		Title:         constants.AppName,
		Width:         450,
		Height:        670,
		DisableResize: true,
		Hidden:        d.hidden,
	})
	zen.setupTray()
	// Unregister the hook before shutdown closes the window, so it cannot cancel that close.
	d.app.OnShutdown(d.window.RegisterHook(events.Common.WindowClosing, zen.onWindowClosing))
	if runtime.GOOS == "darwin" {
		menu := d.app.Menu.New()
		menu.AddRole(application.AppMenu)
		menu.AddRole(application.EditMenu)
		menu.AddRole(application.WindowMenu)
		d.app.Menu.Set(menu)
		// Replace Wails' automatic reopen so the window and Dock are restored together.
		d.app.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(event *application.ApplicationEvent) {
			event.Cancel()
			d.showWindow()
		})
	}

	d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		close(d.started)
		if start {
			_ = zen.StartProxy()
		}
	})
	return d.app.Run()
}

func (a *App) setupTray() {
	d := a.desktop
	tray := d.app.SystemTray.New()
	menu := d.app.Menu.New()
	menu.Add("Open").OnClick(func(*application.Context) { d.showWindow() })
	d.protection = menu.Add("Start").OnClick(func(*application.Context) {
		if a.GetProxyRunning() {
			_ = a.StopProxy()
		} else {
			_ = a.StartProxy()
		}
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { d.app.Quit() })

	tray.SetIcon(trayIcon).SetMenu(menu)
	tray.SetTooltip(constants.AppName)
	switch runtime.GOOS {
	case "darwin":
		tray.SetTemplateIcon(trayTemplate).OnClick(func() { go d.showWindow() })
	case "windows":
		tray.OnClick(tray.ShowMenu)
	case "linux":
		// The tray item is not a menu, so hosts send a left click as Activate.
		tray.OnClick(d.showWindow)
	}
}

func (a *App) onWindowClosing(event *application.WindowEvent) {
	event.Cancel()
	if a.quit.inProgress() {
		return
	}
	d := a.desktop
	d.windowMu.Lock()
	if !d.trayAvailable() {
		d.windowMu.Unlock()
		d.app.Quit()
		return
	}
	defer d.windowMu.Unlock()

	d.window.Hide()
	d.hidden = true
	if d.dock != nil && a.config.GetHideToMenuBarOnClose() {
		d.dock.HideAppIcon()
	}
}

func (d *desktop) showWindow() {
	<-d.started
	d.windowMu.Lock()
	defer d.windowMu.Unlock()
	d.showWindowLocked()
}

func (d *desktop) showWindowLocked() {
	if d.dock != nil && d.hidden {
		// DockService synchronously dispatches to AppKit's main queue.
		d.dock.ShowAppIcon()
	}
	d.hidden = false
	d.window.Show()
	if d.window.IsMinimised() {
		d.window.UnMinimise()
	}
	d.window.Focus()
}

func (d *desktop) setProtectionLabel(running bool) {
	label := "Start"
	if running {
		label = "Stop"
	}
	// Proxy transitions hold proxyMu. The native quit hook can be waiting for that lock.
	application.InvokeAsync(func() {
		d.protection.SetLabel(label)
	})
}

func (a *App) GetProxyRunning() bool {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	return a.proxyOn
}

func (a *App) onSecondInstanceLaunch(data application.SecondInstanceData) {
	start, hidden := parseLaunchArgs(data.Args)
	if !hidden {
		a.desktop.showWindow()
	}
	if start {
		<-a.desktop.started
		_ = a.StartProxy()
	}
}

func parseLaunchArgs(args []string) (start, hidden bool) {
	for _, arg := range args {
		switch arg {
		case "-start", "--start":
			start = true
		case "-hidden", "--hidden":
			hidden = true
		}
	}
	return start, hidden
}
