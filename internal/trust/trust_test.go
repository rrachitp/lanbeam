package trust

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rrachitp/lanbeam/internal/identity"
)

func TestAddReloadForget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paired.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := identity.Generate()
	if _, err := s.Add(id.Key.Public, "  Kitchen\x07 PC  "); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := s2.Get(id.ID)
	if !ok || d.Name != "Kitchen PC" || !s2.IsTrusted(id.Key.Public) {
		t.Fatalf("device not restored: %+v", d)
	}
	other, _ := identity.Generate()
	if s2.IsTrusted(other.Key.Public) {
		t.Fatal("unknown key trusted")
	}
	if err := s2.Remove(id.ID); err != nil || s2.IsTrustedID(id.ID) {
		t.Fatal("device not removed")
	}
}

func TestTamperedEntriesAreDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paired.json")
	id, _ := identity.Generate()
	bad := `[{"id":"AAAAAAAAAAAAAAAA","name":"x","publicKey":"` + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" + `"}]`
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.List()) != 0 || s.IsTrusted(id.Key.Public) {
		t.Fatal("an entry whose ID does not match its key was loaded")
	}
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{"": "Unnamed device", "  ": "Unnamed device", "a\u202eb": "ab", "Rachit's PC": "Rachit's PC"}
	for in, want := range cases {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := CleanName(string(make([]rune, 0)) + "123456789012345678901234567890123456789012345678901234567890123456789"); len([]rune(got)) != 64 {
		t.Errorf("name not truncated: %d", len(got))
	}
}
