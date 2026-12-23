package config

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/irbis-sh/zen-desktop/internal/constants"
	"github.com/irbis-sh/zen-desktop/internal/i18n"
)

var (
	// ConfigDir is the path to the directory storing the application configuration.
	ConfigDir string
	// DataDir is the path to the directory storing the application data.
	DataDir string
	// Version is the current version of the application. Set at compile time for production builds using ldflags (see tasks in the /tasks/build directory).
	Version = "development"
)

//go:embed default-config.json
var defaultConfig embed.FS

type UpdatePolicyType string

const (
	UpdatePolicyAutomatic UpdatePolicyType = "automatic"
	UpdatePolicyPrompt    UpdatePolicyType = "prompt"
	UpdatePolicyDisabled  UpdatePolicyType = "disabled"
)

type RoutingMode string

const (
	RoutingModeBlocklist RoutingMode = "blocklist"
	RoutingModeAllowlist RoutingMode = "allowlist"
)

type RoutingConfig struct {
	Mode     RoutingMode `json:"mode"`
	AppPaths []string    `json:"appPaths"`
}

// KeyStorageType says where the root CA's private key is stored.
type KeyStorageType string

const (
	// KeyStorageDisk keeps the key in a PEM file in the data directory.
	KeyStorageDisk KeyStorageType = "disk"
	// KeyStorageHardware keeps the key in the Secure Enclave (macOS) or the TPM (Windows).
	KeyStorageHardware KeyStorageType = "hardware"
)

type FilterListType string

const (
	FilterListTypeGeneral          FilterListType = "general"
	FilterListTypeAds              FilterListType = "ads"
	FilterListTypePrivacy          FilterListType = "privacy"
	FilterListTypeMalware          FilterListType = "malware"
	FilterListTypeRegional         FilterListType = "regional"
	FilterListTypeDigitalWellbeing FilterListType = "digitalWellbeing"
	FilterListTypeCustom           FilterListType = "custom"
)

type FilterList struct {
	Name    string         `json:"name"`
	Type    FilterListType `json:"type"`
	URL     string         `json:"url"`
	Enabled bool           `json:"enabled"`
	Trusted bool           `json:"trusted"`
	Locales []string       `json:"locales"`
}

// Config stores and manages the configuration for the application.
// Although all fields are public, this is only for use by the JSON marshaller.
// All access to the Config should be done through the exported methods.
type Config struct {
	mu sync.RWMutex

	Filter struct {
		FilterLists []FilterList `json:"filterLists"`
		// Deprecated: use Rules.
		MyRules []string `json:"myRules"`
		Rules   []string `json:"rules"`
		// Deprecated: assets are served by the proxy itself, under constants.LocalEndpointHost.
		// omitempty keeps the dead key out of fresh configs; configs stamped by the
		// v0.17.0 migration carry a non-zero value and keep serialising it.
		AssetPort int `json:"assetPort,omitempty"`
	} `json:"filter"`
	Certmanager struct {
		CAInstalled bool `json:"caInstalled"`
		// KeyStorage describes the installed CA, not a pending choice. It only changes after the
		// old CA has been uninstalled, so it always matches the CA that CAInstalled refers to.
		KeyStorage KeyStorageType `json:"keyStorage"`
	} `json:"certmanager"`
	Proxy struct {
		Port         int           `json:"port"`
		IgnoredHosts []string      `json:"ignoredHosts"`
		PACPort      int           `json:"pacPort"`
		Routing      RoutingConfig `json:"routing"`
	} `json:"proxy"`
	UpdatePolicy UpdatePolicyType `json:"updatePolicy"`
	// DNS is at the top level, rather than under Proxy, so that system-wide DNS can use it
	// too.
	DNS DNSConfig `json:"dns"`

	Locale string `json:"locale"`
	// HideToMenuBarOnClose is macOS-only. It adds the menu bar item, and closing the
	// window then hides the Dock icon. default-config.json turns it on for new installs,
	// on every OS. There is deliberately no migration: older configs lack the key and
	// keep it off, so that the Dock icon doesn't disappear after an update.
	HideToMenuBarOnClose bool `json:"hideToMenuBarOnClose"`

	// firstLaunch is true if the application is being run for the first time.
	firstLaunch bool
}

type DebugData struct {
	EnabledFilterListURLs []string       `json:"enabledFilterListURLs"`
	Rules                 []string       `json:"rules"`
	Platform              string         `json:"platform"`
	Architecture          string         `json:"architecture"`
	Version               string         `json:"version"`
	KeyStorage            KeyStorageType `json:"keyStorage"`
	// DNSServer is "unknown" for a value that isn't in dnsServers. Debug data goes into
	// public issues, and a hand-edited config can hold a URL with an account ID there.
	// For the same reason, the custom URL and the system domains are left out.
	DNSServer string `json:"dnsServer"`
}

func (c *Config) ExportDebugData() (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var enabledFilterListURLs []string
	for _, filterList := range c.Filter.FilterLists {
		if filterList.Enabled {
			enabledFilterListURLs = append(enabledFilterListURLs, filterList.URL)
		}
	}
	debugData := DebugData{
		EnabledFilterListURLs: enabledFilterListURLs,
		Rules:                 c.Filter.Rules,
		Platform:              runtime.GOOS,
		Architecture:          runtime.GOARCH,
		Version:               Version,
		KeyStorage:            c.Certmanager.KeyStorage,
		DNSServer:             debugDNSServer(c.DNS.Server),
	}
	jsonData, err := json.MarshalIndent(debugData, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal debug data: %w", err)
	}
	return string(jsonData), nil
}

func debugDNSServer(server DNSServer) string {
	switch {
	case server == "":
		return string(DNSServerSystem)
	case isKnownDNSServer(server):
		return string(server)
	default:
		return "unknown"
	}
}

func init() {
	var err error
	ConfigDir, err = getConfigDir()
	if err != nil {
		log.Fatalf("failed to get config dir: %v", err)
	}
	stat, err := os.Stat(ConfigDir)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(ConfigDir, 0755); err != nil {
			log.Fatalf("failed to create config dir: %v", err)
		}
		stat, err = os.Stat(ConfigDir)
	}
	if err != nil {
		log.Fatalf("failed to stat config dir: %v", err)
	}
	if !stat.IsDir() {
		log.Fatalf("config dir is not a directory: %s", ConfigDir)
	}

	DataDir, err = getDataDir()
	if err != nil {
		log.Fatalf("failed to get data dir: %v", err)
	}
	stat, err = os.Stat(DataDir)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(DataDir, 0755); err != nil {
			log.Fatalf("failed to create data dir: %v", err)
		}
		stat, err = os.Stat(DataDir)
	}
	if err != nil {
		log.Fatalf("failed to stat data dir: %v", err)
	}
	if !stat.IsDir() {
		log.Fatalf("data dir is not a directory: %s", DataDir)
	}
}

func New() (*Config, error) {
	c := &Config{}

	configFile := filepath.Join(ConfigDir, "config.json")
	var configData []byte
	if _, err := os.Stat(configFile); !os.IsNotExist(err) {
		configData, err = os.ReadFile(configFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read config file: %v", err)
		}
	} else {
		configData, err = defaultConfig.ReadFile("default-config.json")
		if err != nil {
			return nil, fmt.Errorf("failed to read default config file: %v", err)
		}
		// The default config reflects every migration, so record them all as
		// applied, and do it before writing the config, so that no config exists
		// without the record. RunMigrations only runs later, and some processes
		// exit before then, such as zen --uninstall-ca. Without the record, the
		// next launch would take the config for one from before v0.3.0 and run
		// every legacy migration over it, which duplicates filter lists.
		if err := writeAppliedMigrations(len(migrations)); err != nil {
			return nil, fmt.Errorf("failed to write applied migrations file: %v", err)
		}
		if err := writeLastMigration(); err != nil {
			return nil, fmt.Errorf("failed to write last migration file: %v", err)
		}
		if err := os.WriteFile(configFile, configData, 0644); err != nil {
			return nil, fmt.Errorf("failed to write config file: %v", err)
		}
		c.firstLaunch = true
	}

	if err := json.Unmarshal(configData, c); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %v", err)
	}
	i18n.SetLocale(c.Locale)

	return c, nil
}

// GetFilterLists returns the list of enabled filter lists.
func (c *Config) GetFilterLists() []FilterList {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Filter.FilterLists
}

// AddFilterList adds a new filter list to the list of enabled filter lists.
func (c *Config) AddFilterList(list FilterList) error {
	return c.update(func() error {
		for _, existingList := range c.Filter.FilterLists {
			if existingList.URL == list.URL {
				return fmt.Errorf("filter list with the URL '%s' already exists", list.URL)
			}
		}

		c.Filter.FilterLists = append(c.Filter.FilterLists, list)
		return nil
	})
}

// AddFilterLists adds the lists whose URLs aren't in the config yet. Unlike
// [Config.AddFilterList], it skips an existing URL without an error, because an import
// often overlaps with the lists the user already has.
func (c *Config) AddFilterLists(lists []FilterList) error {
	return c.update(func() error {
	outer:
		for _, list := range lists {
			for _, existingList := range c.Filter.FilterLists {
				if existingList.URL == list.URL {
					continue outer
				}
			}
			c.Filter.FilterLists = append(c.Filter.FilterLists, list)
		}
		return nil
	})
}

// RemoveFilterList removes a filter list from the list of enabled filter lists.
func (c *Config) RemoveFilterList(url string) error {
	return c.update(func() error {
		for i, filterList := range c.Filter.FilterLists {
			if filterList.URL == url {
				c.Filter.FilterLists = append(c.Filter.FilterLists[:i], c.Filter.FilterLists[i+1:]...)
				break
			}
		}
		return nil
	})
}

// ToggleFilterList toggles the enabled state of a filter list.
func (c *Config) ToggleFilterList(url string, enabled bool) error {
	return c.update(func() error {
		for i, filterList := range c.Filter.FilterLists {
			if filterList.URL == url {
				c.Filter.FilterLists[i].Enabled = enabled
				break
			}
		}
		return nil
	})
}

// GetTargetTypeFilterLists returns the list of filter lists with particular type.
func (c *Config) GetTargetTypeFilterLists(targetType FilterListType) []FilterList {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var filterLists []FilterList
	for _, filterList := range c.Filter.FilterLists {
		if filterList.Type == targetType {
			filterLists = append(filterLists, filterList)
		}
	}
	return filterLists
}

func (c *Config) GetFilterListsByLocales(searchLocales []string) []FilterList {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(searchLocales) == 0 {
		return nil
	}

	exactLocales := make(map[string]struct{}, len(searchLocales))
	langLocales := make(map[string]struct{}, len(searchLocales))
	for _, locale := range searchLocales {
		locale = strings.TrimSpace(locale)
		if locale == "" {
			continue
		}
		exactLocales[locale] = struct{}{}
		if dash := strings.IndexByte(locale, '-'); dash != -1 {
			langLocales[locale[:dash]] = struct{}{}
		} else {
			langLocales[locale] = struct{}{}
		}
	}

	var filterLists []FilterList
outer:
	for _, filterList := range c.Filter.FilterLists {
		for _, locale := range filterList.Locales {
			if strings.IndexByte(locale, '-') != -1 {
				if _, ok := exactLocales[locale]; ok {
					filterLists = append(filterLists, filterList)
					continue outer
				}
			} else {
				if _, ok := langLocales[locale]; ok {
					filterLists = append(filterLists, filterList)
					continue outer
				}
			}
		}
	}
	return filterLists
}

func (c *Config) GetRules() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Filter.Rules
}

func (c *Config) SetRules(rules []string) error {
	return c.update(func() error {
		c.Filter.Rules = rules
		return nil
	})
}

// GetPort returns the port the proxy is set to listen on.
func (c *Config) GetPort() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Proxy.Port
}

// SetPort sets the port the proxy is set to listen on.
func (c *Config) SetPort(port int) error {
	return c.update(func() error {
		c.Proxy.Port = port
		return nil
	})
}

// GetIgnoredHosts returns the list of ignored hosts.
func (c *Config) GetIgnoredHosts() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Proxy.IgnoredHosts
}

// SetIgnoredHosts sets the list of ignored hosts.
func (c *Config) SetIgnoredHosts(hosts []string) error {
	return c.update(func() error {
		c.Proxy.IgnoredHosts = hosts
		return nil
	})
}

// GetDNS returns the DNS settings.
func (c *Config) GetDNS() DNSConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.DNS
}

func (c *Config) GetRouting() RoutingConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Proxy.Routing
}

func (c *Config) SetRouting(routing RoutingConfig) error {
	dedupedPaths := make([]string, 0, len(routing.AppPaths))
	seen := make(map[string]struct{}, len(routing.AppPaths))
	for _, path := range routing.AppPaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		dedupedPaths = append(dedupedPaths, path)
	}
	routing.AppPaths = dedupedPaths

	return c.update(func() error {
		c.Proxy.Routing = routing
		return nil
	})
}

// GetCAInstalled returns whether the CA is installed.
func (c *Config) GetCAInstalled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Certmanager.CAInstalled
}

// SetCAInstalled sets whether the CA is installed.
func (c *Config) SetCAInstalled(caInstalled bool) {
	_ = c.update(func() error {
		c.Certmanager.CAInstalled = caInstalled
		return nil
	})
}

// GetKeyStorage returns where the installed CA's private key is stored.
func (c *Config) GetKeyStorage() KeyStorageType {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Certmanager.KeyStorage
}

// SetKeyStorage records where the CA's private key is stored. It must only be called while no CA
// is installed, which App.SetCAKeyStorage ensures.
func (c *Config) SetKeyStorage(storage KeyStorageType) error {
	return c.update(func() error {
		c.Certmanager.KeyStorage = storage
		return nil
	})
}

func (c *Config) GetPACPort() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Proxy.PACPort
}

// SetPACPort sets the port the PAC server is set to listen on.
func (c *Config) SetPACPort(port int) error {
	if port < 0 || port > 65535 {
		return fmt.Errorf("port must be between 0 and 65535")
	}

	return c.update(func() error {
		c.Proxy.PACPort = port
		return nil
	})
}

func (c *Config) GetVersion() string {
	return Version
}

func (c *Config) GetUpdatePolicy() UpdatePolicyType {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.UpdatePolicy
}

func (c *Config) SetUpdatePolicy(p UpdatePolicyType) error {
	return c.update(func() error {
		c.UpdatePolicy = p
		return nil
	})
}

func (c *Config) GetLocale() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.Locale
}

func (c *Config) SetLocale(l string) error {
	return c.update(func() error {
		c.Locale = l
		// Before the save rather than after, so that a failed save leaves the
		// pages matching the in-memory locale, which the frontend already shows.
		i18n.SetLocale(l)
		return nil
	})
}

func (c *Config) GetHideToMenuBarOnClose() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.HideToMenuBarOnClose
}

// SetHideToMenuBarOnClose only saves the setting; App.SetHideToMenuBarOnClose applies it.
func (c *Config) SetHideToMenuBarOnClose(enabled bool) error {
	return c.update(func() error {
		c.HideToMenuBarOnClose = enabled
		return nil
	})
}

func (c *Config) GetFirstLaunch() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.firstLaunch
}

func GetCacheDir() (string, error) {
	var appName string
	switch runtime.GOOS {
	case "darwin", "windows":
		appName = constants.AppName
	case "linux":
		appName = constants.AppNameLowercase
	default:
		panic("unsupported platform")
	}

	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName, "filters"), nil
}

// update wraps config update operations. It acquires the config lock,
// executes the provided callback, and then saves the config.
//
// Any error encountered is returned to the caller. The callback is expected
// to modify the config and must not acquire the lock itself.
func (c *Config) update(fn func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := fn(); err != nil {
		log.Printf("config update failed: %v", err)
		return err
	}
	if err := c.saveLocked(); err != nil {
		err = fmt.Errorf("save config: %w", err)
		log.Printf("config update failed: %v", err)
		return err
	}
	return nil
}

// saveLocked saves the config to disk.
// The caller must hold c's write lock.
func (c *Config) saveLocked() error {
	configData, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	configFile := filepath.Join(ConfigDir, "config.json")
	err = os.WriteFile(configFile, configData, 0644)
	if err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}
