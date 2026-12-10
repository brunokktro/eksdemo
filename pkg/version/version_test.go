package version

import "testing"

func TestGetVersion(t *testing.T) {
	saved := version
	defer func() { version = saved }()

	version = ""
	if got := GetVersion(); got != "dev" {
		t.Errorf("GetVersion() with no build flags = %q, want %q", got, "dev")
	}

	version = "0.19.0"
	if got := GetVersion(); got != "0.19.0" {
		t.Errorf("GetVersion() = %q, want %q", got, "0.19.0")
	}
}
