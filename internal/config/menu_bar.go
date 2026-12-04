package config

import "fmt"

func (c *Config) GetHideToMenuBarOnClose() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.HideToMenuBarOnClose
}

func (c *Config) SetHideToMenuBarOnClose(enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	previous := c.HideToMenuBarOnClose
	if previous == enabled {
		return nil
	}
	c.HideToMenuBarOnClose = enabled
	if err := c.saveLocked(); err != nil {
		// Roll back the in-memory value. The shared writer is not atomic.
		c.HideToMenuBarOnClose = previous
		return fmt.Errorf("save close preference: %w", err)
	}
	return nil
}
