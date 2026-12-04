package app

import (
	"errors"
	"testing"
)

func TestQuitStopsProtectionOnce(t *testing.T) {
	t.Parallel()

	var q quitState
	calls := 0
	stop := func() error {
		calls++
		return nil
	}
	confirm := func(err error) { t.Fatalf("confirm after successful cleanup: %v", err) }
	if !q.request(stop, confirm) {
		t.Fatal("successful cleanup did not permit quit")
	}
	if !q.request(stop, confirm) {
		t.Fatal("approved quit did not stay approved")
	}
	if calls != 1 {
		t.Errorf("calls to StopProxy = %d, want 1", calls)
	}
}

func TestQuitCancellationClearsRestart(t *testing.T) {
	t.Parallel()

	var q quitState
	if !q.armRestart(true) {
		t.Fatal("could not arm restart")
	}
	cleanupErr := errors.New("clear system proxy")
	confirmed := 0
	stop := func() error { return cleanupErr }
	confirm := func(err error) {
		if !errors.Is(err, cleanupErr) {
			t.Fatalf("confirmation error = %v, want %v", err, cleanupErr)
		}
		confirmed++
	}
	if q.request(stop, confirm) {
		t.Fatal("quit permitted after failed cleanup")
	}
	if q.request(stop, confirm) {
		t.Fatal("quit permitted while confirmation was pending")
	}
	if confirmed != 1 {
		t.Errorf("confirmation count = %d, want 1", confirmed)
	}
	q.resolve(false)
	if q.inProgress() {
		t.Fatal("quit still pending after user cancelled")
	}
	if !q.request(func() error { return nil }, confirm) {
		t.Fatal("could not quit after cancellation")
	}
	if restart, _ := q.pendingRestart(); restart {
		t.Fatal("restart remained armed after cancellation")
	}
}

func TestConfirmedRestartRetainsProtectionState(t *testing.T) {
	t.Parallel()

	var q quitState
	if !q.armRestart(true) {
		t.Fatal("could not arm restart")
	}
	if restart, _ := q.pendingRestart(); restart {
		t.Fatal("restart released before quit")
	}
	if q.request(func() error { return errors.New("clear system proxy") }, func(error) {}) {
		t.Fatal("quit permitted before confirmation")
	}
	q.resolve(true)
	if restart, start := q.pendingRestart(); !restart || !start {
		t.Errorf("pendingRestart() = %v, %v, want true, true", restart, start)
	}
}

func TestParseLaunchArgs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		args       []string
		wantStart  bool
		wantHidden bool
	}{
		{name: "login item", args: []string{"Zen", "--start", "--hidden"}, wantStart: true, wantHidden: true},
		{name: "restart", args: []string{"Zen", "-start"}, wantStart: true},
		{name: "normal launch", args: []string{"Zen"}},
		{name: "unrecognized arguments", args: []string{"Zen", "start", "hidden", "--uninstall-ca"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			start, hidden := parseLaunchArgs(tt.args)
			if start != tt.wantStart || hidden != tt.wantHidden {
				t.Errorf("parseLaunchArgs(%q) = %v, %v, want %v, %v", tt.args, start, hidden, tt.wantStart, tt.wantHidden)
			}
		})
	}
}
