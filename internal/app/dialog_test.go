package app

import (
	"errors"
	"testing"
)

func TestFileDialogResult(t *testing.T) {
	t.Parallel()

	failure := errors.New("cannot open dialog")
	tests := []struct {
		name     string
		path     string
		err      error
		wantPath string
		wantErr  error
	}{
		{name: "selection", path: "filters.json", wantPath: "filters.json"},
		{name: "empty selection"},
		{name: "windows cancellation", err: errors.New("cancelled by user")},
		{name: "dialog failure", err: failure, wantErr: failure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path, err := fileDialogResult(tt.path, tt.err)
			if path != tt.wantPath || !errors.Is(err, tt.wantErr) {
				t.Errorf("fileDialogResult(%q, %v) = %q, %v, want %q, %v", tt.path, tt.err, path, err, tt.wantPath, tt.wantErr)
			}
		})
	}
}
