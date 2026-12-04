package app

import (
	"context"
	"log"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	trayWatcher     = "org.kde.StatusNotifierWatcher"
	trayWatcherPath = "/StatusNotifierWatcher"
)

func (d *desktop) watchTrayHost() func() bool {
	ctx := d.app.Context()
	unavailable := func() bool { return false }
	// Use our own connection so the signal matches can be removed on shutdown
	// without interfering with Wails' tray connection.
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return unavailable
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	setup, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := conn.AddMatchSignalContext(setup,
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, trayWatcher),
	); err != nil {
		log.Printf("watch tray service: %v", err)
		conn.Close()
		return unavailable
	}
	if err := conn.AddMatchSignalContext(setup, dbus.WithMatchObjectPath(trayWatcherPath)); err != nil {
		log.Printf("watch tray host: %v", err)
		conn.Close()
		return unavailable
	}
	available := func() bool {
		query, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		var registered dbus.Variant
		err := conn.Object(trayWatcher, trayWatcherPath).
			CallWithContext(query, "org.freedesktop.DBus.Properties.Get", 0, trayWatcher, "IsStatusNotifierHostRegistered").
			Store(&registered)
		return err == nil && registered.Value() == true
	}
	go func() {
		defer conn.Close()
		select {
		case <-d.started:
		case <-ctx.Done():
			return
		}
		for watching := true; ctx.Err() == nil; {
			d.windowMu.Lock()
			if d.hidden && (!watching || !available()) && ctx.Err() == nil {
				d.showWindowLocked()
			}
			d.windowMu.Unlock()

			if !watching {
				return
			}
			select {
			case _, watching = <-signals:
			case <-ctx.Done():
				return
			}
		}
	}()
	return available
}
