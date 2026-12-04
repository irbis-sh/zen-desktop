package app

import "testing"

func TestSingleInstanceID(t *testing.T) {
	t.Parallel()

	const (
		devID     = "340f21c9-4827-4ba0-9c2b-c4ec2b8b01d5"
		prodID    = "a7bad8a9-cadb-4ae9-86b3-2e9e81049cb8"
		releaseID = "0bfa1855-41ca-492a-aede-e7c5c281a64d"
	)

	tests := []struct {
		name string
		goos string
		id   string
		want string
	}{
		{"linux development uuid starting with a digit", "linux", devID, "org.wails_app_340f21c9_4827_4ba0_9c2b_c4ec2b8b01d5"},
		{"linux production uuid starting with a digit", "linux", releaseID, "org.wails_app_0bfa1855_41ca_492a_aede_e7c5c281a64d"},
		{"linux production uuid starting with a letter", "linux", prodID, "org.wails_app_a7bad8a9_cadb_4ae9_86b3_2e9e81049cb8"},
		{"macos uuid preserved", "darwin", devID, devID},
		{"windows uuid preserved", "windows", releaseID, releaseID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := singleInstanceID(tt.goos, tt.id); got != tt.want {
				t.Errorf("singleInstanceID(%q, %q) = %q, want %q", tt.goos, tt.id, got, tt.want)
			}
		})
	}
}
