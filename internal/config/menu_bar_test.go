package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHideToMenuBarOnCloseDefaultsOff(t *testing.T) {
	c := newTestConfig(t)
	if c.GetHideToMenuBarOnClose() {
		t.Fatal("fresh config has hide on close enabled")
	}

	if err := os.WriteFile(filepath.Join(ConfigDir, "config.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if c.GetHideToMenuBarOnClose() {
		t.Fatal("config without the preference has hide on close enabled")
	}
}

func TestHideToMenuBarOnCloseSurvivesReload(t *testing.T) {
	c := newTestConfig(t)
	for _, want := range []bool{true, false} {
		if err := c.SetHideToMenuBarOnClose(want); err != nil {
			t.Fatal(err)
		}
		reloaded, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if got := reloaded.GetHideToMenuBarOnClose(); got != want {
			t.Errorf("reloaded hide on close = %t, want %t", got, want)
		}
	}
}

func TestHideToMenuBarOnCloseSaveFailureKeepsPreviousPreference(t *testing.T) {
	c := newTestConfig(t)
	if err := c.SetHideToMenuBarOnClose(true); err != nil {
		t.Fatal(err)
	}
	validDir := ConfigDir
	ConfigDir = filepath.Join(t.TempDir(), "missing")
	if err := c.SetHideToMenuBarOnClose(false); err == nil {
		t.Fatal("SetHideToMenuBarOnClose returned nil for a missing config directory")
	}
	if !c.GetHideToMenuBarOnClose() {
		t.Error("in-memory preference changed after a failed save")
	}
	ConfigDir = validDir
	reloaded, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.GetHideToMenuBarOnClose() {
		t.Error("saved preference changed after a failed save")
	}
}
