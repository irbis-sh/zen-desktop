package app

import "strings"

func singleInstanceID(goos, uuid string) string {
	if goos != "linux" {
		return uuid
	}

	// Wails v3 rejects D-Bus name elements that start with a digit, which a UUID can.
	// The prefix keeps the name Wails v2 used for the same UUID.
	return "org.wails_app_" + strings.ReplaceAll(uuid, "-", "_")
}
