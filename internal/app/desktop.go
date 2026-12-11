package app

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"runtime"

	"github.com/irbis-sh/zen-desktop/internal/autostart"
	"github.com/irbis-sh/zen-desktop/internal/config"
	"github.com/irbis-sh/zen-desktop/internal/constants"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icons/tray.png
var trayIcon []byte

type desktop struct {
	app        *application.App
	window     *application.WebviewWindow
	protection *application.MenuItem
	// hideOnClose is whether closing the window hides it instead of quitting.
	hideOnClose bool
	started     chan struct{}
}

func Run(zen *App, assets fs.FS, hidden bool) error {
	d := &desktop{
		hideOnClose: trayAvailable(),
		started:     make(chan struct{}),
	}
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
		PostShutdown: zen.RunPendingRestart,
		Linux:        application.LinuxOptions{ProgramName: constants.AppNameLowercase, DisableQuitOnLastWindowClosed: true},
		Windows:      application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               singleInstanceID(runtime.GOOS, constants.InstanceID),
			OnSecondInstanceLaunch: zen.onSecondInstanceLaunch,
		},
	}
	setWindowsOptions(&options)

	d.app = application.New(options)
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
		Hidden:        hidden,
	})
	zen.setupTray()
	// Unregister the hook before shutdown closes the window, so it cannot cancel that close.
	d.app.OnShutdown(d.window.RegisterHook(events.Common.WindowClosing, d.onWindowClosing))
	if runtime.GOOS == "darwin" {
		menu := d.app.Menu.New()
		menu.AddRole(application.AppMenu)
		menu.AddRole(application.EditMenu)
		menu.AddRole(application.WindowMenu)
		d.app.Menu.Set(menu)
	}

	d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		close(d.started)
	})
	return d.app.Run()
}

func (a *App) setupTray() {
	if runtime.GOOS == "darwin" {
		// v2 had no menu bar item on macOS; the Dock icon reopens the window.
		return
	}
	d := a.desktop
	tray := d.app.SystemTray.New()
	menu := d.app.Menu.New()
	menu.Add("Open").OnClick(func(*application.Context) { d.showWindow() })
	d.protection = menu.Add("Start").OnClick(func(*application.Context) {
		if a.proxyRunning() {
			a.StopProxy()
		} else {
			a.StartProxy()
		}
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { d.app.Quit() })

	tray.SetIcon(trayIcon).SetMenu(menu)
	tray.SetTooltip(constants.AppName)
	switch runtime.GOOS {
	case "windows":
		tray.OnClick(tray.ShowMenu)
	case "linux":
		// The tray item is not a menu, so hosts send a left click as Activate.
		tray.OnClick(d.showWindow)
	}
}

func (d *desktop) onWindowClosing(event *application.WindowEvent) {
	event.Cancel()
	if !d.hideOnClose {
		d.app.Quit()
		return
	}
	d.window.Hide()
}

func (d *desktop) showWindow() {
	<-d.started
	d.window.Show()
	if d.window.IsMinimised() {
		d.window.UnMinimise()
	}
	d.window.Focus()
}

func (d *desktop) setProtectionLabel(running bool) {
	if d.protection == nil {
		return
	}
	label := "Start"
	if running {
		label = "Stop"
	}
	// Proxy transitions hold proxyMu. The native quit hook can be waiting for that lock.
	application.InvokeAsync(func() {
		d.protection.SetLabel(label)
	})
}

func (a *App) proxyRunning() bool {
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
		a.StartProxy()
	}
}

func parseLaunchArgs(args []string) (start, hidden bool) {
	for _, arg := range args {
		if arg == "-start" || arg == "--start" {
			start = true
		}
		if arg == "-hidden" || arg == "--hidden" {
			hidden = true
		}
	}
	return start, hidden
}
