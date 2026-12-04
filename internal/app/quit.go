package app

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
)

type quitPhase uint8

const (
	quitIdle quitPhase = iota
	quitChecking
	quitApproved
)

type quitState struct {
	mu           sync.Mutex
	phase        quitPhase
	restart      bool
	restartStart bool
}

func (a *App) shouldQuit() bool {
	return a.quit.request(a.StopProxy, func(err error) {
		go a.confirmQuit(err)
	})
}

func (a *App) confirmQuit(err error) {
	d := a.desktop
	d.showWindow()
	dialog := d.app.Dialog.Question().
		SetTitle("Quit error").
		SetMessage(fmt.Sprintf("We've encountered an error while shutting down the proxy: %v. Do you want to quit anyway?", err)).
		AttachToWindow(d.window)
	yes := dialog.AddButton("Yes").OnClick(func() {
		a.quit.resolve(true)
		go d.app.Quit()
	})
	no := dialog.AddButton("No").OnClick(func() {
		a.quit.resolve(false)
	})
	dialog.SetDefaultButton(yes).SetCancelButton(no).Show()
}

func (a *App) RestartApplication() error {
	if a.quit.armRestart(a.GetProxyRunning()) {
		a.desktop.app.Quit()
	}
	return nil
}

func (a *App) runPendingRestart() {
	pending, start := a.quit.pendingRestart()
	if !pending {
		return
	}

	args := []string{}
	if start {
		args = append(args, "--start")
	}
	cmd := exec.Command(os.Args[0], args...) // #nosec G204 G702 -- re-executing our own binary with a fixed argv is ok
	if err := cmd.Start(); err != nil {
		log.Printf("failed to restart application: %v", err)
	}
}

func (q *quitState) request(stop func() error, confirm func(error)) bool {
	q.mu.Lock()
	switch q.phase {
	case quitApproved:
		q.mu.Unlock()
		return true
	case quitChecking:
		q.mu.Unlock()
		return false
	}
	q.phase = quitChecking
	q.mu.Unlock()

	if err := stop(); err != nil {
		confirm(err)
		return false
	}
	q.resolve(true)
	return true
}

func (q *quitState) resolve(allow bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if allow {
		q.phase = quitApproved
		return
	}
	q.phase = quitIdle
	q.restart = false
	q.restartStart = false
}

func (q *quitState) inProgress() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.phase != quitIdle
}

func (q *quitState) armRestart(start bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.phase != quitIdle || q.restart {
		return false
	}
	q.restart, q.restartStart = true, start
	return true
}

func (q *quitState) pendingRestart() (restart, start bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.phase == quitApproved && q.restart, q.restartStart
}
