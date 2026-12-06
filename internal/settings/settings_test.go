package settings

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalize(t *testing.T) {
	s := Settings{DeviceName: "", Port: 80, DownloadDir: "relative/path", Appearance: []byte("{not json")}
	s.Normalize()
	if s.Port != DefaultPort || !filepath.IsAbs(s.DownloadDir) || s.Appearance != nil || s.DeviceName == "" {
		t.Fatalf("not normalized: %+v", s)
	}
}

func TestRoundTripAndCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	st := Open(path)
	v := st.Get()
	v.DeviceName = "Studio"
	v.Appearance = []byte(`{"mode":"dark"}`)
	if _, err := st.Set(v); err != nil {
		t.Fatal(err)
	}
	got := Open(path).Get()
	var compact bytes.Buffer
	_ = json.Compact(&compact, got.Appearance)
	if got.DeviceName != "Studio" || compact.String() != `{"mode":"dark"}` {
		t.Fatalf("settings not restored: %+v", got)
	}
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Open(path).Get(); got.Port != DefaultPort {
		t.Fatalf("corrupt file should give defaults: %+v", got)
	}
}
