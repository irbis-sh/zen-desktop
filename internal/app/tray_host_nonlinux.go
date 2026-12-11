//go:build !linux

package app

func trayAvailable() bool { return true }
