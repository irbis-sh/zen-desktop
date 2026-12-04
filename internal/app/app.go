package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irbis-sh/zen-desktop/internal/asset"
	"github.com/irbis-sh/zen-desktop/internal/certgen"
	"github.com/irbis-sh/zen-desktop/internal/certstore"
	"github.com/irbis-sh/zen-desktop/internal/config"
	"github.com/irbis-sh/zen-desktop/internal/constants"
	"github.com/irbis-sh/zen-desktop/internal/dns/doh"
	"github.com/irbis-sh/zen-desktop/internal/dns/resolver"
	"github.com/irbis-sh/zen-desktop/internal/filter/whitelistserver"
	"github.com/irbis-sh/zen-desktop/internal/filterliststore"
	"github.com/irbis-sh/zen-desktop/internal/hwkey"
	"github.com/irbis-sh/zen-desktop/internal/logger"
	"github.com/irbis-sh/zen-desktop/internal/netmon"
	"github.com/irbis-sh/zen-desktop/internal/proxy"
	"github.com/irbis-sh/zen-desktop/internal/redacted"
	"github.com/irbis-sh/zen-desktop/internal/routing"
	"github.com/irbis-sh/zen-desktop/internal/selfupdate"
	"github.com/irbis-sh/zen-desktop/internal/sysproxy"
	"github.com/irbis-sh/zen-desktop/internal/systray"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx context.Context
	// name is the name of the application.
	name string
	// startupDone is closed once the application has fully started.
	// It ensures that all dependencies are fully initialized
	// before frontend-bound methods can use them.
	startupDone        chan struct{}
	startOnDomReady    bool
	startHidden        bool
	config             *config.Config
	frontendEvents     *frontendEvents
	proxy              *proxy.Proxy
	proxyOn            bool
	systemProxyManager *sysproxy.Manager
	// proxyMu ensures that proxy is only started or stopped once at a time.
	proxyMu sync.Mutex
	// buildAbort cancels the in-flight filter build; nil when no build is
	// running. proxyMu serialises builds, so buildAbortMu only guards against
	// StopProxy reading the func while buildFilter sets or clears it.
	buildAbortMu sync.Mutex
	buildAbort   context.CancelCauseFunc
	// stopPending is a best-effort latch for StartProxy calls already queued
	// on proxyMu when a StopProxy arrives: the abort can only reach the build
	// in flight, and a queued start winning the mutex ahead of the stop would
	// otherwise run a fresh build the stop then waits out. Best-effort
	// because overlapping stops can clear each other's flag; the window this
	// closes is the common one.
	stopPending atomic.Bool
	certStore   *certstore.DiskCertStore
	// hardwareKeyMu serialises hwkey.Available probes, and hardwareKeyOK records that the last one
	// passed. On Windows every probe creates and deletes the same named TPM key, so two at once
	// can break each other. The Settings page asks on every visit, and a probe can take a second
	// there. Failures are not cached, so a TPM that was briefly busy does not hide the setting
	// until restart.
	hardwareKeyMu   sync.Mutex
	hardwareKeyOK   bool
	systrayMgr      *systray.Manager
	filterListStore *filterliststore.FilterListStore
	whitelistSrv    *whitelistserver.Server
	// resolver is nil when the proxy uses the OS resolver.
	resolver *resolver.Resolver
	// netMonitor is nil when resolver is.
	netMonitor *netmon.Monitor
	// dnsStatus is the running resolver's last status. Its Mode is empty when no resolver
	// runs. It has its own lock, not proxyMu, for two reasons: the resolver calls back with
	// its lock held while StopProxy closes the resolver with proxyMu held, and GetDNSStatus
	// must not wait out a filter build, which StartProxy runs with proxyMu held.
	dnsStatusMu sync.Mutex
	dnsStatus   resolver.Status
	restartMu   sync.Mutex
	// pendingRestart records an armed restart.
	pendingRestart      bool
	pendingRestartStart bool
}

// NewApp initializes the app.
func NewApp(name string, appConfig *config.Config, startOnDomReady, startHidden bool) (*App, error) {
	if name == "" {
		return nil, errors.New("name is empty")
	}
	if appConfig == nil {
		return nil, errors.New("config is nil")
	}

	certStore, err := certstore.NewDiskCertStore(appConfig, config.DataDir, constants.OrgName)
	if err != nil {
		return nil, fmt.Errorf("failed to create cert store: %v", err)
	}

	cacheDir, err := config.GetCacheDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get cache dir: %v", err)
	}
	filterListStore, err := filterliststore.New(cacheDir)
	if err != nil {
		return nil, fmt.Errorf("failed to create filter list store: %v", err)
	}

	systemProxyManager := sysproxy.NewManager(appConfig.GetPACPort())

	return &App{
		name:               name,
		startupDone:        make(chan struct{}),
		config:             appConfig,
		certStore:          certStore,
		startOnDomReady:    startOnDomReady,
		startHidden:        startHidden,
		systemProxyManager: systemProxyManager,
		filterListStore:    filterListStore,
	}, nil
}

// commonStartup defines startup procedures common to all platforms.
func (a *App) commonStartup(ctx context.Context) {
	a.ctx = ctx

	systrayMgr, err := systray.NewManager(a.name, func() {
		a.StartProxy()
	}, func() {
		a.StopProxy()
	})
	if err != nil {
		log.Fatalf("failed to initialize systray manager: %v", err)
	}

	a.systrayMgr = systrayMgr
	a.frontendEvents = newFrontendEvents(ctx)
	a.config.RunMigrations()
	a.systrayMgr.Init(ctx)

	su, err := selfupdate.NewSelfUpdater(a.config, a.frontendEvents)
	if err != nil {
		log.Printf("failed to initialize self-updater: %v", err)
	} else if su != nil {
		go su.RunScheduledUpdateChecks()
	}

	time.AfterFunc(time.Second, func() {
		// This is a workaround for the issue where not all React components are mounted in time.
		// StartProxy requires an active event listener on the frontend to show the user the correct proxy state.
		// TODO: implement a more reliable solution.
		if a.startOnDomReady {
			a.StartProxy()
		}
	})

	close(a.startupDone)
}

// BeforeClose runs when the user asks to quit. Returning true prevents the
// window from closing.
func (a *App) BeforeClose(ctx context.Context) bool {
	log.Println("shutting down")
	if err := a.StopProxy(); err != nil {
		if goruntime.GOOS == "darwin" {
			a.systrayMgr.ShowWindow(ctx)
		}
		dialog, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type:          runtime.QuestionDialog,
			Title:         "Quit error",
			Message:       fmt.Sprintf("We've encountered an error while shutting down the proxy: %v. Do you want to quit anyway?", err),
			Buttons:       []string{"Yes", "No"},
			DefaultButton: "Yes",
			CancelButton:  "No",
		})
		if err != nil {
			return false
		}
		if dialog != "Yes" {
			// The quit was cancelled; don't leave a relaunch armed for a
			// later normal quit.
			a.restartMu.Lock()
			a.pendingRestart = false
			a.restartMu.Unlock()
			return true
		}
		return false
	}
	a.systrayMgr.Quit()
	return false
}

// StartProxy starts the proxy.
func (a *App) StartProxy() (err error) {
	<-a.startupDone
	defer func() {
		// You might see this pattern both in this file and throughout the application.
		// It is used in functions that get called by the frontend, in which case we cannot log the error at the caller level.
		switch {
		case err == nil:
			log.Println("proxy started successfully")
		case errors.Is(err, errBuildAborted):
			log.Println("proxy start aborted")
		default:
			log.Printf("error starting proxy: %v", err)
		}
	}()

	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()

	if a.proxyOn {
		return nil
	}
	if a.stopPending.Load() {
		// A StopProxy is already queued behind us; building would only hand
		// it more to tear down.
		return errBuildAborted
	}

	log.Println("starting proxy")

	a.frontendEvents.OnProxyStarting()
	defer func() {
		switch {
		case err == nil:
			a.frontendEvents.OnProxyStarted()
		case errors.Is(err, errBuildAborted):
			// A deliberate stop, not a failure: no startError, which the
			// frontend surfaces as an error toast. The StopProxy that aborted
			// the build is waiting on proxyMu and emits stopping/stopped as
			// soon as we return, taking the frontend out of its loading state.
		default:
			a.frontendEvents.OnProxyStartError(err)
		}
	}()

	filter, whitelistSrv, assetInjector, err := a.buildFilter()
	if err != nil {
		return err
	}

	if err := whitelistSrv.Start(); err != nil {
		return fmt.Errorf("start whitelist server: %v", err)
	}
	a.whitelistSrv = whitelistSrv

	defer func() {
		if err != nil {
			if err := whitelistSrv.Stop(); err != nil {
				log.Printf("failed to stop whitelist server: %v", err)
			}
			a.whitelistSrv = nil
		}
	}()

	trustCaveat := a.certStore.Init()
	if trustCaveat != nil {
		if !errors.Is(trustCaveat, certstore.ErrNoSystemTrustStore) {
			return fmt.Errorf("initialize cert store: %v", trustCaveat)
		}
		// The store initialized successfully, but the CA could only be installed
		// into NSS databases (e.g. on NixOS). Not fatal: warn once the proxy is up.
		log.Printf("cert store init: %v", trustCaveat)
	}

	// The generator picks its issuer from the loaded CA, so it must come after Init.
	certGenerator, err := certgen.NewCertGenerator(a.certStore, constants.OrgName)
	if err != nil {
		return fmt.Errorf("create cert generator: %v", err)
	}

	routingPolicy := routing.NewPolicy(a.config.GetRouting())

	a.resolver = a.newResolver(a.config.GetDNS())
	var netResolver *net.Resolver
	var cnames func(ctx context.Context, host string) []string
	if a.resolver != nil {
		// Before the proxy starts, so that the resolver has the network's domains for the
		// first request.
		a.netMonitor = newNetMonitor(a.resolver)
		defer func() {
			if err != nil {
				a.closeResolver()
			}
		}()
		netResolver = a.resolver.NetResolver()
		cnames = a.resolver.CNAMEs
	}

	a.proxy, err = proxy.NewProxy(filter, certGenerator, a.config.GetPort(), routingPolicy.ShouldProxy, constants.LocalEndpointHost, asset.NewHandler(assetInjector), netResolver, cnames)
	if err != nil {
		return fmt.Errorf("create proxy: %v", err)
	}

	port, err := a.proxy.Start()
	if err != nil {
		return fmt.Errorf("start proxy: %v", err)
	}

	a.systemProxyManager.SetPACPort(a.config.GetPACPort())
	if err := a.systemProxyManager.Set(port, a.config.GetIgnoredHosts(), routingPolicy.ShouldProxy); err != nil {
		if errors.Is(err, sysproxy.ErrUnsupportedDesktopEnvironment) {
			a.frontendEvents.OnUnsupportedDE(err)
		} else {
			if stopErr := a.proxy.Stop(); stopErr != nil {
				return fmt.Errorf("stop proxy: %v, set system proxy: %v", stopErr, err)
			}
			return fmt.Errorf("set system proxy: %v", err)
		}
	}

	a.proxyOn = true

	a.systrayMgr.OnProxyStarted()

	if trustCaveat != nil {
		a.frontendEvents.OnCASystemTrustUnavailable(trustCaveat)
	}

	return nil
}

// newResolver returns the resolver dnsConfig selects, or nil for the OS resolver. It
// logs Server only once DoHServer has accepted it, which makes it one of the constants.
// It never logs CustomURL, which can hold an account ID, as NextDNS's do, nor an unknown
// Server, which may be a URL pasted into the wrong field.
func (a *App) newResolver(dnsConfig config.DNSConfig) *resolver.Resolver {
	url, bootstrap, ok := dnsConfig.DoHServer()
	switch {
	case ok:
		log.Printf("resolving upstream hosts through DoH server %s", dnsConfig.Server)
		return resolver.New(doh.NewClient(url, bootstrap), dnsConfig.SystemDomains, func(s resolver.Status) {
			if s.Mode == resolver.StatusFailing {
				// The error can hold a custom server's URL or host. A certificate error can
				// also name the network the user is on, since a login page's certificate
				// lists its domains. The settings page shows it as it is: unlike a log, it
				// isn't shared.
				log.Printf("DNS status: %s (%s)", s.Mode, redacted.Redacted(s.Error))
			} else {
				log.Printf("DNS status: %s", s.Mode)
			}
			a.setDNSStatus(s)
		})
	case dnsConfig.Server == config.DNSServerCustom:
		log.Println("custom DNS server has no URL, using the OS resolver")
	case dnsConfig.Server != "" && dnsConfig.Server != config.DNSServerSystem:
		log.Println("unknown DNS server in config, using the OS resolver")
	}
	return nil
}

// newNetMonitor returns a monitor that keeps r up to date with the network. Its callbacks
// take only r's lock, never proxyMu, which Close is called with.
func newNetMonitor(r *resolver.Resolver) *netmon.Monitor {
	return netmon.New(
		func(s netmon.State) {
			// The domains can name the network the user is on, such as an employer's.
			log.Printf("DNS routing: %d network domains (%s), VPN handles all DNS: %t",
				len(s.Domains), redacted.Redacted(strings.Join(s.Domains, " ")), s.VPNHandlesAllDNS)
			r.SetRouting(s.Domains, s.VPNHandlesAllDNS)
		},
		func() {
			log.Println("network changed")
			r.NetworkChanged()
		},
	)
}

// closeResolver closes the network monitor and then the resolver, so that no monitor
// callback reaches a closed resolver.
func (a *App) closeResolver() {
	a.netMonitor.Close()
	a.netMonitor = nil
	a.resolver.Close()
	a.resolver = nil
	// After Close, which ends the resolver's callbacks, so that the empty status is the
	// last one.
	a.setDNSStatus(resolver.Status{})
}

// setDNSStatus keeps status for GetDNSStatus and sends it to the frontend. The resolver
// makes its calls one at a time, with its lock held, so the kept status and the last one
// sent can't disagree.
func (a *App) setDNSStatus(status resolver.Status) {
	a.dnsStatusMu.Lock()
	a.dnsStatus = status
	a.dnsStatusMu.Unlock()
	a.frontendEvents.OnDNSStatus(status)
}

// GetDNSStatus returns the running resolver's last status, which has an empty Mode when
// no resolver runs. The settings page uses it for its first render, and events after
// that.
func (a *App) GetDNSStatus() resolver.Status {
	a.dnsStatusMu.Lock()
	defer a.dnsStatusMu.Unlock()
	return a.dnsStatus
}

// StopProxy stops the proxy. When a start is in flight, it aborts the filter
// build rather than waiting out filterBuildTimeout behind proxyMu.
func (a *App) StopProxy() (err error) {
	<-a.startupDone
	defer func() {
		if err != nil {
			log.Printf("error stopping proxy: %v", err)
		} else {
			log.Println("proxy stopped successfully")
		}
	}()

	a.stopPending.Store(true)
	a.abortBuild()

	a.proxyMu.Lock()
	a.stopPending.Store(false)
	defer a.proxyMu.Unlock()

	log.Println("stopping proxy")

	a.frontendEvents.OnProxyStopping()
	defer func() {
		if err != nil {
			a.frontendEvents.OnProxyStopError(err)
		} else {
			a.frontendEvents.OnProxyStopped()
		}
	}()

	if !a.proxyOn {
		return nil
	}

	if err := a.systemProxyManager.Clear(); err != nil {
		if errors.Is(err, sysproxy.ErrUnsupportedDesktopEnvironment) {
			log.Printf("system proxy not cleared (unsupported desktop environment): %v", err)
		} else {
			return fmt.Errorf("clear system proxy: %w", err)
		}
	}

	if err := a.proxy.Stop(); err != nil {
		return fmt.Errorf("stop proxy: %w", err)
	}

	// The nil check also covers a second StopProxy after the whitelist server failed to
	// stop, which leaves proxyOn set.
	if a.resolver != nil {
		a.closeResolver()
	}

	if err := a.whitelistSrv.Stop(); err != nil {
		return fmt.Errorf("stop whitelist server: %w", err)
	}

	a.whitelistSrv = nil
	a.proxy = nil
	a.proxyOn = false

	a.systrayMgr.OnProxyStopped()

	return nil
}

func (a *App) setBuildAbort(abort context.CancelCauseFunc) {
	a.buildAbortMu.Lock()
	defer a.buildAbortMu.Unlock()
	a.buildAbort = abort
}

func (a *App) abortBuild() {
	a.buildAbortMu.Lock()
	defer a.buildAbortMu.Unlock()
	if a.buildAbort != nil {
		a.buildAbort(errBuildAborted)
	}
}

// UninstallCA uninstalls the CA.
func (a *App) UninstallCA() error {
	if err := a.certStore.UninstallCA(); err != nil {
		log.Printf("failed to uninstall CA: %v", err)
		return err
	}

	return nil
}

// SetCAKeyStorage switches where the CA's private key is stored. A key cannot move between disk
// and hardware, so this uninstalls the current CA, and the next proxy start creates a new one.
func (a *App) SetCAKeyStorage(storage config.KeyStorageType) (err error) {
	defer func() {
		if err != nil {
			log.Printf("failed to set CA key storage: %v", err)
		}
	}()

	if storage != config.KeyStorageDisk && storage != config.KeyStorageHardware {
		return fmt.Errorf("unknown key storage %q", storage)
	}

	// Holding proxyMu keeps a proxy start from loading the old CA halfway through the switch.
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	if a.proxyOn {
		return errors.New("stop the proxy to change CA key storage")
	}

	if storage == config.KeyStorageHardware {
		a.hardwareKeyMu.Lock()
		err := hwkey.Available()
		a.hardwareKeyOK = err == nil
		a.hardwareKeyMu.Unlock()
		if err != nil {
			return fmt.Errorf("hardware key unavailable: %w", err)
		}
	}
	if a.config.GetCAInstalled() {
		if err := a.certStore.UninstallCA(); err != nil {
			return fmt.Errorf("uninstall CA: %w", err)
		}
	} else if err := a.certStore.DiscardKey(); err != nil {
		// Not fatal: the next CA creation replaces the key anyway, and failing here would stop
		// the user from switching back to disk when the hardware is what broke.
		log.Printf("discard CA key: %v", err)
	}
	if err := a.config.SetKeyStorage(storage); err != nil {
		return err
	}

	log.Printf("CA key storage set to %s", storage)
	return nil
}

// HardwareKeyUnavailableReason returns why this device cannot keep the CA's key in hardware, or
// an empty string if it can.
func (a *App) HardwareKeyUnavailableReason() string {
	a.hardwareKeyMu.Lock()
	defer a.hardwareKeyMu.Unlock()

	if a.hardwareKeyOK {
		return ""
	}
	if err := hwkey.Available(); err != nil {
		return err.Error()
	}
	a.hardwareKeyOK = true
	return ""
}

func (a *App) OpenLogsDirectory() error {
	if err := logger.OpenLogsDirectory(); err != nil {
		log.Printf("failed to open logs directory: %v", err)
		return err
	}

	return nil
}

func (a *App) SelectAppForRouting() (string, error) {
	<-a.startupDone

	const dialogTitle = "Select app"

	switch goruntime.GOOS {
	case "darwin":
		return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
			Title:                      dialogTitle,
			DefaultDirectory:           "/Applications",
			Filters:                    []runtime.FileFilter{{DisplayName: "Applications", Pattern: "*.app"}},
			TreatPackagesAsDirectories: true,
		})
	case "windows":
		return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
			Title:   dialogTitle,
			Filters: []runtime.FileFilter{{DisplayName: "Applications", Pattern: "*.exe"}},
		})
	case "linux":
		return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
			Title: dialogTitle,
		})
	default:
		return "", fmt.Errorf("unsupported platform")
	}
}

// ExportCustomFilterLists asks for a destination and writes the custom filter
// lists there. It returns false with a nil error if the user cancels the dialog.
func (a *App) ExportCustomFilterLists() (bool, error) {
	<-a.startupDone

	customFilterLists := a.config.GetTargetTypeFilterLists(config.FilterListTypeCustom)

	if len(customFilterLists) == 0 {
		return false, errors.New("no custom filter lists to export")
	}

	data, err := json.MarshalIndent(customFilterLists, "", "  ")
	if err != nil {
		log.Printf("failed to marshal filter lists: %v", err)
		return false, err
	}

	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export Custom Filter Lists",
		DefaultFilename: "filter-lists.json",
		Filters: []runtime.FileFilter{
			{DisplayName: "JSON", Pattern: "*.json"},
		},
	})

	if err != nil {
		log.Printf("failed to open file dialog: %v", err)
		return false, err
	}

	if filePath == "" {
		return false, nil
	}

	if err := os.WriteFile(filePath, data, 0644); err != nil {
		log.Printf("failed to write filter lists to file: %v", err)
		return false, err
	}

	return true, nil
}

// ImportCustomFilterLists asks for a file and adds the filter lists in it. It
// returns false with a nil error if the user cancels the dialog.
func (a *App) ImportCustomFilterLists() (bool, error) {
	<-a.startupDone

	filePath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import Custom Filter Lists",
		Filters: []runtime.FileFilter{
			{DisplayName: "JSON", Pattern: "*.json"},
		},
	})

	if err != nil {
		return false, err
	}

	if filePath == "" {
		return false, nil
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		log.Printf("failed to read filter lists file: %v", err)
		return false, err
	}

	var filterLists []config.FilterList
	if err := json.Unmarshal(data, &filterLists); err != nil {
		log.Printf("failed to unmarshal filter lists: %v", err)
		return false, errors.New("incorrect filter lists format")
	}

	if len(filterLists) == 0 {
		return false, errors.New("no custom filter lists to import")
	}

	if err := a.config.AddFilterLists(filterLists); err != nil {
		log.Printf("failed to add filter lists: %v", err)
		return false, err
	}

	return true, nil
}

func (a *App) IsNoSelfUpdate() bool {
	return selfupdate.NoSelfUpdate == "true"
}

func (a *App) OnSecondInstanceLaunch(secondInstanceData options.SecondInstanceData) {
	start, hidden := parseLaunchArgs(secondInstanceData.Args)
	if !hidden {
		<-a.startupDone
		a.systrayMgr.ShowWindow(a.ctx)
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

// RestartApplication schedules a relaunch of the application and quits.
// The replacement process is spawned by [App.RunPendingRestart] only after the
// Wails runtime has shut down: spawning it here would race the
// single-instance lock, which this process holds until it exits, making the
// new process hand its arguments to this dying one and exit instead of
// starting up. A failure to spawn the replacement is logged, not surfaced
// to the caller.
func (a *App) RestartApplication() error {
	a.proxyMu.Lock()
	proxyOn := a.proxyOn
	a.proxyMu.Unlock()

	a.restartMu.Lock()
	a.pendingRestart, a.pendingRestartStart = true, proxyOn
	a.restartMu.Unlock()

	runtime.Quit(a.ctx)
	return nil
}

// RunPendingRestart spawns the replacement process recorded by
// [App.RestartApplication], if any. It must only be called after wails.Run has
// returned, when this process is about to release the single-instance lock.
func (a *App) RunPendingRestart() {
	a.restartMu.Lock()
	pending, start := a.pendingRestart, a.pendingRestartStart
	a.restartMu.Unlock()
	if !pending {
		return
	}

	// --hidden is deliberately not carried over: a restart is user-initiated,
	// so the window must be visible. Any flag added in future is dropped on
	// restart unless it is handled here.
	var args []string
	if start {
		args = []string{"--start"}
	}
	cmd := exec.Command(os.Args[0], args...) // #nosec G204 G702 -- re-executing our own binary with a fixed argv is ok
	if err := cmd.Start(); err != nil {
		log.Printf("failed to restart application: %v", err)
	}
}
