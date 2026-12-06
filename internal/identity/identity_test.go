package identity

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestLoadOrCreatePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "device.key")
	a, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID || string(a.Key.Public) != string(b.Key.Public) {
		t.Fatal("identity changed between loads")
	}
	if info, err := os.Stat(path); err == nil && info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("key file is readable by others: %v", info.Mode())
	}
}

func TestIDFormat(t *testing.T) {
	id, _ := Generate()
	if !regexp.MustCompile(`^[A-HJ-NP-Z2-9]{16}$`).MatchString(id.ID) {
		t.Fatalf("unexpected ID %q", id.ID)
	}
	if fp := Fingerprint(id.ID); !regexp.MustCompile(`^(\w{4}-){3}\w{4}$`).MatchString(fp) {
		t.Fatalf("unexpected fingerprint %q", fp)
	}
}

func TestCorruptKeyIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "device.key")
	if err := os.WriteFile(path, []byte("not hex"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(path); err == nil {
		t.Fatal("expected an error for a corrupt key")
	}
}
