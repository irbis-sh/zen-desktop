package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestHideToMenuBarDefaultAndPersistence(t *testing.T) {
	previousDir := ConfigDir
	ConfigDir = t.TempDir()
	t.Cleanup(func() { ConfigDir = previousDir })

	var cfg Config
	if err := json.Unmarshal([]byte("{}"), &cfg); err != nil {
		t.Fatalf("load legacy configuration: %v", err)
	}
	if cfg.GetHideToMenuBarOnClose() {
		t.Fatal("legacy config enabled hide to menu bar")
	}

	if err := cfg.SetHideToMenuBarOnClose(true); err != nil {
		t.Fatalf("enable hide to menu bar: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(ConfigDir, "config.json"))
	if err != nil {
		t.Fatalf("read saved configuration: %v", err)
	}
	var reloaded Config
	if err := json.Unmarshal(data, &reloaded); err != nil {
		t.Fatalf("decode saved configuration: %v", err)
	}
	if !reloaded.GetHideToMenuBarOnClose() {
		t.Fatal("hide to menu bar was not saved")
	}
}

func TestHideToMenuBarSaveFailureRestoresPreference(t *testing.T) {
	previousDir := ConfigDir
	ConfigDir = filepath.Join(t.TempDir(), "missing")
	t.Cleanup(func() { ConfigDir = previousDir })

	var cfg Config
	if err := cfg.SetHideToMenuBarOnClose(true); err == nil {
		t.Fatal("save to missing directory succeeded")
	}
	if cfg.GetHideToMenuBarOnClose() {
		t.Fatal("failed save changed the in-memory preference")
	}
}
