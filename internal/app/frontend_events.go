package app

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type frontendEvents struct {
	event              *application.EventManager
	proxyEventMu       sync.Mutex
	proxyEventsReady   bool
	pendingProxyEvents []proxyEvent
}

func newFrontendEvents(event *application.EventManager) *frontendEvents {
	return &frontendEvents{event: event}
}

func (e *frontendEvents) emit(channel string, payload any) {
	e.event.Emit(channel, payload)
}
