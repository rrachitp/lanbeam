// Package settings loads and saves lanbeam's preferences.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/rrachitp/lanbeam/internal/atomicfile"
	"github.com/rrachitp/lanbeam/internal/trust"
)

// DefaultPort is the TCP port lanbeam listens on when it is free.
const DefaultPort = 47613

// Settings are the user's preferences.
type Settings struct {
	DeviceName      string          `json:"deviceName"`
	DownloadDir     string          `json:"downloadDir"`
	Port            int             `json:"port"`
	Discoverable    bool            `json:"discoverable"`
	AskBeforeSaving bool            `json:"askBeforeSaving"`
	CopyTextToClip  bool            `json:"copyTextToClipboard"`
	Appearance      json.RawMessage `json:"appearance,omitempty"`
}

// Defaults returns the settings used on first start.
func Defaults() Settings {
	name, _ := os.Hostname()
	dir := ""
	if home, err := os.UserHomeDir(); err == nil {
		dir = filepath.Join(home, "Downloads", "lanbeam")
	}
	return Settings{DeviceName: trust.CleanName(name), DownloadDir: dir, Port: DefaultPort, Discoverable: true, AskBeforeSaving: true}
}

// Normalize fixes out-of-range values.
func (s *Settings) Normalize() {
	d := Defaults()
	s.DeviceName = trust.CleanName(s.DeviceName)
	if s.Port < 1024 || s.Port > 65535 {
		s.Port = d.Port
	}
	if s.DownloadDir == "" || !filepath.IsAbs(s.DownloadDir) {
		s.DownloadDir = d.DownloadDir
	}
	if len(s.Appearance) > 4096 || (len(s.Appearance) > 0 && !json.Valid(s.Appearance)) {
		s.Appearance = nil
	}
}

// Store is a thread-safe settings file.
type Store struct {
	mu   sync.Mutex
	path string
	cur  Settings
}

// Open reads settings from path, falling back to defaults for a missing or unreadable file.
func Open(path string) *Store {
	s := &Store{path: path, cur: Defaults()}
	data, err := atomicfile.ReadLimited(path, 64<<10)
	if err == nil {
		v := Defaults()
		if json.Unmarshal(data, &v) == nil {
			s.cur = v
		}
	}
	s.cur.Normalize()
	return s
}

// Get returns a copy of the current settings.
func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

// Set validates, stores and saves new settings.
func (s *Store) Set(v Settings) (Settings, error) {
	v.Normalize()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return Settings{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := atomicfile.Write(s.path, data, 0o600); err != nil {
		return s.cur, err
	}
	s.cur = v
	return v, nil
}

// ConfigDir returns the per-user folder for lanbeam's files.
func ConfigDir() (string, error) {
	if dir := os.Getenv("LANBEAM_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", errors.New("could not find a per-user config folder")
	}
	return filepath.Join(base, "lanbeam"), nil
}
