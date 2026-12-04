package app

import "fmt"

type proxyEventKind string

// Only these states are handled via frontendEvents because the proxy can only start without any input from the user.
const (
	proxyChannel                            = "proxy:action"
	proxyStarting            proxyEventKind = "starting"
	proxyStarted             proxyEventKind = "started"
	proxyStartError          proxyEventKind = "startError"
	proxyStopping            proxyEventKind = "stopping"
	proxyStopped             proxyEventKind = "stopped"
	proxyStopError           proxyEventKind = "stopError"
	unsupportedDE            proxyEventKind = "unsupportedDE"
	caSystemTrustUnavailable proxyEventKind = "caSystemTrustUnavailable"
)

type proxyEvent struct {
	Kind  proxyEventKind `json:"kind"`
	Error string         `json:"error"`
}

func (e *frontendEvents) OnProxyStarting() {
	e.emitProxyEvent(proxyEvent{Kind: proxyStarting})
}

func (e *frontendEvents) OnProxyStarted() {
	e.emitProxyEvent(proxyEvent{Kind: proxyStarted})
}

func (e *frontendEvents) OnProxyStartError(err error) {
	e.emitProxyEvent(proxyEvent{Kind: proxyStartError, Error: fmt.Sprint(err)})
}

func (e *frontendEvents) OnProxyStopping() {
	e.emitProxyEvent(proxyEvent{Kind: proxyStopping})
}

func (e *frontendEvents) OnProxyStopped() {
	e.emitProxyEvent(proxyEvent{Kind: proxyStopped})
}

func (e *frontendEvents) OnProxyStopError(err error) {
	e.emitProxyEvent(proxyEvent{Kind: proxyStopError, Error: fmt.Sprint(err)})
}

func (e *frontendEvents) OnUnsupportedDE(err error) {
	e.emitProxyEvent(proxyEvent{Kind: unsupportedDE, Error: fmt.Sprint(err)})
}

func (e *frontendEvents) OnCASystemTrustUnavailable(err error) {
	e.emitProxyEvent(proxyEvent{Kind: caSystemTrustUnavailable, Error: fmt.Sprint(err)})
}

// ProxyEventsReady releases startup notices after React has registered its listener.
// Protection can start before the WebView, including on a hidden launch.
func (a *App) ProxyEventsReady() {
	<-a.startupDone
	e := a.frontendEvents
	e.proxyEventMu.Lock()
	defer e.proxyEventMu.Unlock()
	e.proxyEventsReady = true
	for _, event := range e.pendingProxyEvents {
		e.emit(proxyChannel, event)
	}
	e.pendingProxyEvents = nil
}

func (e *frontendEvents) emitProxyEvent(event proxyEvent) {
	e.proxyEventMu.Lock()
	defer e.proxyEventMu.Unlock()
	if e.proxyEventsReady {
		e.emit(proxyChannel, event)
		return
	}
	if event.Kind == proxyStarting || event.Kind == proxyStopping {
		e.pendingProxyEvents = e.pendingProxyEvents[:0]
	}
	e.pendingProxyEvents = append(e.pendingProxyEvents, event)
}
