package app

import (
	_ "embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"runtime"
	"sync/atomic"

	"github.com/irbis-sh/zen-desktop/internal/autostart"
	"github.com/irbis-sh/zen-desktop/internal/config"
	"github.com/irbis-sh/zen-desktop/internal/constants"
	"github.com/irbis-sh/zen-desktop/internal/i18n"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icons/tray.png
var trayIcon []byte

// trayIconOff is the shield in grey, shown while protection is off.
//
//go:embed icons/tray-off.png
var trayIconOff []byte

// trayIconDarwin has padding around the shield. Wails scales the image to the full
// thickness of the menu bar (22 pt), and menu bar icons are normally about 16 pt tall.
//
//go:embed icons/tray-darwin.png
var trayIconDarwin []byte

// trayIconDarwinOff is the shield as an outline, shown while protection is off.
//
//go:embed icons/tray-darwin-off.png
var trayIconDarwinOff []byte

type desktop struct {
	app    *application.App
	window *application.WebviewWindow
	// status is the disabled line at the top of the tray menu.
	status     *application.MenuItem
	open       *application.MenuItem
	protection *application.MenuItem
	quit       *application.MenuItem
	// protectionOn is the state the tray shows. It can lag behind App.proxyOn.
	protectionOn atomic.Bool
	// hideOnClose is whether closing the window hides it instead of quitting.
	hideOnClose bool
	trayMenu    *application.Menu
	// tray is nil on macOS until the menu bar setting is first on.
	tray *application.SystemTray
	// menuBar is the macOS menu bar setting. It stays false on other systems, whatever the config says.
	menuBar atomic.Bool
	// started is closed later than App.startupDone, once the application has started:
	// Show does nothing before that, and a second instance can call showWindow by then.
	started chan struct{}
}

// Run creates the application with its window and tray, and blocks until the app exits.
// hidden starts it without showing the window. macOS ignores hidden unless the menu bar
// setting is on.
func Run(zen *App, assets fs.FS, hidden bool) error {
	// First, because a migration can change settings that are read below.
	zen.config.RunMigrations()

	d := &desktop{
		hideOnClose: trayAvailable(),
		started:     make(chan struct{}),
	}
	zen.desktop = d
	activationPolicy := application.ActivationPolicyRegular
	if runtime.GOOS == "darwin" {
		d.menuBar.Store(zen.config.GetHideToMenuBarOnClose())
		// Without the menu bar item, a hidden start would leave only the Dock icon.
		hidden = hidden && d.menuBar.Load()
		if hidden {
			// No Dock icon either, until showWindow brings it back.
			activationPolicy = application.ActivationPolicyAccessory
		}
	}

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
		// Wails discards its own log in production builds, startup failures included.
		ErrorHandler: func(err error) { log.Printf("wails: %v", err) },
		Mac:          application.MacOptions{ActivationPolicy: activationPolicy},
		Linux:        application.LinuxOptions{ProgramName: constants.AppNameLowercase, DisableQuitOnLastWindowClosed: true},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WndProcInterceptor: func(_ uintptr, msg uint32, wParam, _ uintptr) (uintptr, bool) {
				const wmEndSession = 0x0016
				if msg != wmEndSession {
					return 0, false
				}
				zen.sessionEnding.Store(wParam != 0)
				// Wails calls Quit on WM_ENDSESSION even when Windows cancels the session end.
				return 0, wParam == 0
			},
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               constants.InstanceID,
			OnSecondInstanceLaunch: zen.onSecondInstanceLaunch,
		},
	}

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
		// DisableResize alone leaves the maximise button enabled.
		MaximiseButtonState: application.ButtonDisabled,
		// The button's state does not stop full screen from the Window menu.
		Mac: application.MacWindow{CollectionBehavior: application.MacWindowCollectionBehaviorFullScreenNone},
		// With SystemDefault, Wails re-applies the OS theme over SetWindowTheme's.
		Windows: application.WindowsWindow{Theme: initialWindowTheme()},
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
		if d.tray != nil {
			// See setTrayVisible.
			d.tray.Show()
		}
		close(d.started)
	})
	return d.app.Run()
}

func (a *App) setupTray() {
	d := a.desktop
	menu := d.app.Menu.New()
	// refreshTray sets the labels.
	d.status = menu.Add("").SetEnabled(false)
	menu.AddSeparator()
	d.open = menu.Add("").OnClick(func(*application.Context) { d.showWindow() })
	d.protection = menu.Add("").OnClick(func(*application.Context) {
		// Decided by what the label showed, so a second click during a slow start
		// or stop repeats the first instead of undoing it.
		if d.protectionOn.Load() {
			a.StopProxy()
		} else {
			a.StartProxy()
		}
	})
	menu.AddSeparator()
	d.quit = menu.Add("").OnClick(func(*application.Context) { d.app.Quit() })
	d.trayMenu = menu
	d.refreshTray()

	// macOS only has the item while the menu bar setting is on.
	if runtime.GOOS != "darwin" || d.menuBar.Load() {
		d.setTrayVisible(true)
	}
}

// SetHideToMenuBarOnClose saves the macOS menu bar setting and applies it.
func (a *App) SetHideToMenuBarOnClose(enabled bool) error {
	if err := a.config.SetHideToMenuBarOnClose(enabled); err != nil {
		return err
	}
	d := a.desktop
	d.menuBar.Store(enabled)
	// On the main thread, so that creating the item cannot interleave with refreshTray.
	application.InvokeSync(func() { d.setTrayVisible(enabled) })
	return nil
}

// SetLocale saves the locale and applies it to the tray.
func (a *App) SetLocale(locale string) error {
	err := a.config.SetLocale(locale)
	// Even after a failed save, because the locale has changed in memory.
	application.InvokeAsync(a.desktop.refreshTray)
	return err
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

// setTrayVisible shows or hides the tray item, creating it when first shown.
func (d *desktop) setTrayVisible(visible bool) {
	if d.tray != nil {
		if visible {
			d.tray.Show()
		} else {
			d.tray.Hide()
		}
		return
	}
	if !visible {
		return
	}

	tray := d.app.SystemTray.New().SetMenu(d.trayMenu)
	tray.SetTooltip(constants.AppName)
	switch runtime.GOOS {
	case "windows":
		tray.OnClick(tray.ShowMenu)
	case "linux":
		// Without a label, Wails names the StatusNotifier item "Wails".
		tray.SetLabel(constants.AppName)
		// The tray item is not a menu, so hosts send a left click as Activate.
		tray.OnClick(d.showWindow)
	}
	d.tray = tray
	setTrayIcon(tray, d.protectionOn.Load())
	// macOS remembers that an earlier run hid the item and applies that to a new one.
	// This does nothing before the application has started, so Run repeats it then.
	tray.Show()
}

func (d *desktop) onWindowClosing(event *application.WindowEvent) {
	event.Cancel()
	if !d.hideOnClose {
		d.app.Quit()
		return
	}
	if runtime.GOOS == "darwin" && !d.menuBar.Load() {
		// Hiding the app, as v2 did, returns focus to the previous app and lets Cmd+Tab bring the window back.
		application.InvokeAsync(d.app.Hide)
		return
	}
	d.window.Hide()
	if d.menuBar.Load() {
		application.InvokeAsync(func() { setDockIconVisible(false) })
	}
}

func (d *desktop) showWindow() {
	<-d.started
	if runtime.GOOS == "darwin" {
		// Does nothing unless the menu bar setting hid the Dock icon.
		application.InvokeSync(func() { setDockIconVisible(true) })
	}
	d.window.Show()
	d.window.UnMinimise()
	d.window.Focus()
}

// setTrayIcon sets the shield for whether protection is on. While it is off, the shield
// is an outline on macOS and grey elsewhere, where an outline could be hard to see.
func setTrayIcon(tray *application.SystemTray, on bool) {
	if runtime.GOOS == "darwin" {
		icon := trayIconDarwinOff
		if on {
			icon = trayIconDarwin
		}
		tray.SetTemplateIcon(icon)
		return
	}
	icon := trayIconOff
	if on {
		icon = trayIcon
	}
	tray.SetIcon(icon)
}

// showProtection updates the tray's icon and menu for whether protection is on.
func (d *desktop) showProtection(on bool) {
	// Proxy transitions hold proxyMu. The native quit hook can be waiting for that lock.
	application.InvokeAsync(func() {
		d.protectionOn.Store(on)
		d.refreshTray()
	})
}

// refreshTray updates the tray's icon and menu labels for protectionOn and the current
// locale. Call it on the main thread, so that updates cannot interleave.
func (d *desktop) refreshTray() {
	on := d.protectionOn.Load()
	statusKey, protectionKey := "tray.protectionOff", "tray.start"
	if on {
		statusKey, protectionKey = "tray.protectionOn", "tray.stop"
	}
	l := i18n.Current()
	d.status.SetLabel(l.T(statusKey))
	d.open.SetLabel(l.T("tray.open"))
	d.protection.SetLabel(l.T(protectionKey))
	d.quit.SetLabel(l.T("tray.quit"))
	if d.tray != nil {
		setTrayIcon(d.tray, on)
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
