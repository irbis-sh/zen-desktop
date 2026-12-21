package app

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/irbis-sh/zen-desktop/internal/autostart"
	"github.com/irbis-sh/zen-desktop/internal/config"
	"github.com/irbis-sh/zen-desktop/internal/constants"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icons/tray.png
var trayIcon []byte

type desktop struct {
	app    *application.App
	window *application.WebviewWindow
	// windowURL is the frontend's address, which the tray panel loads too.
	windowURL  string
	protection *application.MenuItem
	// protectionOn is whether the protection item reads "Stop".
	protectionOn atomic.Bool
	// hideOnClose is whether closing the window hides it instead of quitting.
	hideOnClose bool
	trayMenu    *application.Menu
	// tray is nil on macOS until the menu bar setting is first on.
	tray   *application.SystemTray
	trayMu sync.Mutex
	// menuBar is the macOS setting to hide to the menu bar on close.
	menuBar atomic.Bool
	// started is closed once the Wails application has started. It is separate from
	// App.startupDone, which is closed earlier, when the services start: Show does
	// nothing before the application has started, and a second instance can call
	// showWindow before that.
	started chan struct{}
}

func Run(zen *App, assets fs.FS, hidden bool) error {
	d := &desktop{
		hideOnClose: trayAvailable(),
		started:     make(chan struct{}),
	}
	zen.desktop = d
	activationPolicy := application.ActivationPolicyRegular
	if runtime.GOOS == "darwin" {
		d.menuBar.Store(zen.config.GetHideToMenuBarOnClose())
		// The login item passes --hidden. Without the menu bar item that would leave
		// only the Dock icon, so the window opens as it always has on macOS.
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
		// Wails discards its own log in production builds, so without this a startup
		// failure, such as a missing session bus on Linux, exits without a trace.
		ErrorHandler: func(err error) { log.Printf("wails: %v", err) },
		Mac:          application.MacOptions{ActivationPolicy: activationPolicy},
		Linux:        application.LinuxOptions{ProgramName: constants.AppNameLowercase, DisableQuitOnLastWindowClosed: true},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WndProcInterceptor: func(_ uintptr, msg uint32, wParam, _ uintptr) (uintptr, bool) {
				// Wails calls Quit on WM_ENDSESSION even when Windows cancels the session end.
				const wmEndSession = 0x0016
				return 0, msg == wmEndSession && wParam == 0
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
	d.windowURL = windowURL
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
		// Disabling the button does not stop the Window menu and its shortcut from
		// entering full screen, which Wails allows by default.
		Mac: application.MacWindow{CollectionBehavior: application.MacWindowCollectionBehaviorFullScreenNone},
		// Not SystemDefault, with which Wails re-applies the OS theme whenever it
		// changes, overriding the one SetWindowTheme set.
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
		close(d.started)
	})
	return d.app.Run()
}

func (a *App) setupTray() {
	d := a.desktop
	menu := d.app.Menu.New()
	menu.Add("Open").OnClick(func(*application.Context) { d.showWindow() })
	d.protection = menu.Add("Start").OnClick(func(*application.Context) {
		// Decided by what the item showed, not by the proxy's state: StartProxy and
		// StopProxy do nothing when repeated, so a second click during a slow start
		// or stop does not undo the first.
		if d.protectionOn.Load() {
			a.StopProxy()
		} else {
			a.StartProxy()
		}
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { d.app.Quit() })
	d.trayMenu = menu

	// On macOS the Dock icon reopens the window, so the menu bar item is only there
	// while the setting that hides the Dock icon is on.
	if runtime.GOOS != "darwin" || d.menuBar.Load() {
		d.setTrayVisible(true)
	}
}

// SetHideToMenuBarOnClose saves the macOS menu bar setting and applies it.
func (a *App) SetHideToMenuBarOnClose(enabled bool) error {
	if runtime.GOOS != "darwin" {
		return errors.New("the menu bar setting is only available on macOS")
	}
	if err := a.config.SetHideToMenuBarOnClose(enabled); err != nil {
		return err
	}
	d := a.desktop
	d.menuBar.Store(enabled)
	d.setTrayVisible(enabled)
	if enabled {
		// A login item written by an earlier version lacks --hidden.
		m := autostart.Manager{}
		if on, err := m.IsEnabled(); err == nil && on {
			if err := m.Enable(); err != nil {
				log.Printf("failed to update the login item: %v", err)
			}
		}
	}
	return nil
}

// ShowWindow opens the main window. The tray panel calls it.
func (a *App) ShowWindow() {
	a.desktop.showWindow()
}

// IsProxyRunning reports whether the proxy is running. The tray panel asks when it
// loads, since it can be created after the events that told the main window.
func (a *App) IsProxyRunning() bool {
	return a.desktop.protectionOn.Load()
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
	d.trayMu.Lock()
	defer d.trayMu.Unlock()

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
	case "darwin":
		tray.SetTemplateIcon(trayIcon)
		// A left click opens the panel. A right click still opens the menu.
		tray.AttachWindow(d.newTrayPanel()).WindowOffset(6)
	case "windows":
		tray.SetIcon(trayIcon).OnClick(tray.ShowMenu)
	case "linux":
		// Without a label, Wails names the StatusNotifier item "Wails". Not on macOS,
		// where the label is drawn next to the menu bar icon.
		tray.SetLabel(constants.AppName)
		// The tray item is not a menu, so hosts send a left click as Activate.
		tray.SetIcon(trayIcon).OnClick(d.showWindow)
	}
	d.tray = tray
}

// newTrayPanel creates the window that opens under the menu bar item: the frontend's
// tray view, which has no frame and hides when it loses focus.
func (d *desktop) newTrayPanel() *application.WebviewWindow {
	return d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "tray",
		URL:             d.windowURL + "#tray",
		Width:           280,
		Height:          372,
		Frameless:       true,
		DisableResize:   true,
		AlwaysOnTop:     true,
		Hidden:          true,
		HideOnFocusLost: true,
		HideOnEscape:    true,
		// Over full-screen apps and on every Space, as menu bar panels are.
		Mac: application.MacWindow{
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
	})
}

func (d *desktop) onWindowClosing(event *application.WindowEvent) {
	event.Cancel()
	if !d.hideOnClose {
		d.app.Quit()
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
		d.protectionOn.Store(running)
	})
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
