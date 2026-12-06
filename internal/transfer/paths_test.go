package transfer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSafeRelPath(t *testing.T) {
	ok := map[string]string{
		"photo.jpg":          "photo.jpg",
		"album/photo.jpg":    filepath.Join("album", "photo.jpg"),
		"CON":                "_CON",
		"aux.txt":            "_aux.txt",
		"name. ":             "name",
		"a<b>c:d.txt":        "a_b_c_d.txt",
		"evil\u202eexe.txt":  "evilexe.txt",
		"tab\there.txt":      "tabhere.txt",
		"Résumé – final.pdf": "Résumé – final.pdf",
	}
	for in, want := range ok {
		got, err := SafeRelPath(in)
		if err != nil || got != want {
			t.Errorf("SafeRelPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "../etc/passwd", "a/../../b", "/abs/path", `C:\Windows\x`, `a\b`, "a//b", ".", "..", "x/./y", " . ", "\xff\xfe", strings.Repeat("d/", 40) + "f"}
	for _, in := range bad {
		if got, err := SafeRelPath(in); err == nil {
			t.Errorf("SafeRelPath(%q) = %q, want error", in, got)
		}
	}
}

func TestLongNamesAreShortenedKeepingExtension(t *testing.T) {
	got, err := SafeRelPath(strings.Repeat("é", 300) + ".tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > maxComponent || !strings.HasSuffix(got, ".gz") {
		t.Fatalf("got %d bytes: %q", len(got), got)
	}
}

func TestCollectWalksFoldersAndSkipsLinks(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "album")
	must(t, os.MkdirAll(filepath.Join(root, "sub"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644))
	must(t, os.WriteFile(filepath.Join(root, "sub", "b.txt"), []byte("bb"), 0o644))
	secret := filepath.Join(dir, "secret.txt")
	must(t, os.WriteFile(secret, []byte("s"), 0o644))
	if runtime.GOOS != "windows" {
		must(t, os.Symlink(secret, filepath.Join(root, "link.txt")))
	}
	got, err := Collect([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]int64{}
	for _, s := range got {
		paths[s.Meta.Path] = s.Meta.Size
	}
	if len(paths) != 2 || paths["album/a.txt"] != 1 || paths["album/sub/b.txt"] != 2 {
		t.Fatalf("unexpected files: %v", paths)
	}
}

func TestValidateOfferRejectsDuplicatesAndBadSizes(t *testing.T) {
	if _, err := ValidateOffer(metas("a.txt", "A.TXT")); err == nil {
		t.Fatal("case-insensitive duplicate accepted")
	}
	m := metas("a.txt")
	m[0].Size = -1
	if _, err := ValidateOffer(m); err == nil {
		t.Fatal("negative size accepted")
	}
	if _, err := ValidateOffer(nil); err == nil {
		t.Fatal("empty offer accepted")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
