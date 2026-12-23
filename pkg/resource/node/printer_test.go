package node

import "testing"

func TestShortName(t *testing.T) {
	tests := []struct{ name, short, suffix string }{
		{"ip-192-168-1-10.us-east-2.compute.internal", "ip-192-168-1-10.*", "us-east-2.compute.internal"},
		{"i-0123456789abcdef0.us-east-2.compute.internal", "i-0123456789abcdef0.*", "us-east-2.compute.internal"},
		{"i-0123456789abcdef0", "i-0123456789abcdef0", ""},
		{"mi-0123456789abcdef0", "mi-0123456789abcdef0", ""},
	}

	for _, tt := range tests {
		short, suffix := shortName(tt.name)
		if short != tt.short || suffix != tt.suffix {
			t.Errorf("shortName(%q) = %q, %q; want %q, %q", tt.name, short, suffix, tt.short, tt.suffix)
		}
	}
}
