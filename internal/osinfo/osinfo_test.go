package osinfo

import "testing"

func TestAccentFromABGR(t *testing.T) {
	if got := AccentFromABGR(0xFFD47800); got != "#0078D4" {
		t.Fatalf("got %s", got)
	}
}
