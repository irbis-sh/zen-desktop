package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

type frontendEvents struct {
	event *application.EventManager
}

func newFrontendEvents(event *application.EventManager) *frontendEvents {
	return &frontendEvents{event: event}
}

func (e *frontendEvents) emit(channel string, payload any) {
	e.event.Emit(channel, payload)
}
