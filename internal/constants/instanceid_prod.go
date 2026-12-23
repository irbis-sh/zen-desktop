//go:build prod

package constants

// InstanceID is the unique identifier for the application instance. It must be a
// valid D-Bus name: dot-separated, with no element starting with a digit.
// This should be overridden at build time using ldflags:
//
//	-ldflags "-X 'github.com/irbis-sh/zen-desktop/internal/constants.InstanceID=sh.irbis.zen.id_<uuid>'"
//
// If not overridden, falls back to a default ID.
var InstanceID = "sh.irbis.zen.id_a7bad8a9_cadb_4ae9_86b3_2e9e81049cb8"
