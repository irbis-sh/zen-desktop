package app

import (
	"context"
	"log"
	"runtime"
)

func (a *App) OnDOMReady(context.Context) {
	if runtime.GOOS != "darwin" {
		return
	}
	<-a.startupDone
	if err := a.systrayMgr.ConfigureMenuBar(a.startHidden, a.config.GetHideToMenuBarOnClose); err != nil {
		log.Printf("configure menu bar: %v", err)
	}
}
