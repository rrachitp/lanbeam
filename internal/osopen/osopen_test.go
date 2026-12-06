package osopen

import (
	"path/filepath"
	"testing"
)

func TestInside(t *testing.T) {
	base := filepath.Join(t.TempDir(), "dl")
	if !Inside(base, filepath.Join(base, "a", "b.txt")) || !Inside(base, base) {
		t.Fatal("expected inside")
	}
	if Inside(base, filepath.Join(base, "..", "x")) || Inside(base, filepath.Dir(base)) {
		t.Fatal("expected outside")
	}
}
