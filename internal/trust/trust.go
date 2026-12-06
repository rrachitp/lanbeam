// Package trust stores the devices this device has paired with.
package trust

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/rrachitp/lanbeam/internal/atomicfile"
	"github.com/rrachitp/lanbeam/internal/identity"
)

// MaxDevices caps the number of paired devices.
const MaxDevices = 256

// Device is a paired device.
type Device struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	PublicKey  []byte    `json:"publicKey"`
	PairedAt   time.Time `json:"pairedAt"`
	LastSeen   time.Time `json:"lastSeen"`
	AutoAccept bool      `json:"autoAccept"`
	Addr       string    `json:"addr,omitempty"`
	Port       int       `json:"port,omitempty"`
}

// Store is a thread-safe, file-backed set of paired devices.
type Store struct {
	mu      sync.Mutex
	path    string
	devices map[string]Device
}

// Open loads the store at path. A missing file means no paired devices.
func Open(path string) (*Store, error) {
	s := &Store{path: path, devices: map[string]Device{}}
	data, err := atomicfile.ReadLimited(path, 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Device
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	for _, d := range list {
		if len(d.PublicKey) != 32 || identity.IDFromPublic(d.PublicKey) != d.ID {
			continue
		}
		d.Name = CleanName(d.Name)
		s.devices[d.ID] = d
	}
	return s, nil
}

// Get returns the device with this ID.
func (s *Store) Get(id string) (Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[id]
	return d, ok
}

// IsTrusted reports whether key belongs to a paired device.
func (s *Store) IsTrusted(key []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[identity.IDFromPublic(key)]
	return ok && subtle.ConstantTimeCompare(d.PublicKey, key) == 1
}

// IsTrustedID reports whether a device ID is paired.
func (s *Store) IsTrustedID(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.devices[id]
	return ok
}

// List returns paired devices sorted by name.
func (s *Store) List() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Device, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Add stores a newly paired device.
func (s *Store) Add(key []byte, name string) (Device, error) {
	if len(key) != 32 {
		return Device{}, errors.New("trust: bad public key")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := identity.IDFromPublic(key)
	if _, exists := s.devices[id]; !exists && len(s.devices) >= MaxDevices {
		return Device{}, errors.New("trust: too many paired devices")
	}
	now := time.Now().UTC()
	d := Device{ID: id, Name: CleanName(name), PublicKey: append([]byte(nil), key...), PairedAt: now, LastSeen: now}
	s.devices[id] = d
	return d, s.saveLocked()
}

// Update changes a paired device with fn and saves.
func (s *Store) Update(id string, fn func(*Device)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[id]
	if !ok {
		return errors.New("trust: unknown device")
	}
	fn(&d)
	d.Name = CleanName(d.Name)
	s.devices[id] = d
	return s.saveLocked()
}

// Remove forgets a device.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.devices, id)
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	list := make([]Device, 0, len(s.devices))
	for _, d := range s.devices {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(s.path, data, 0o600)
}

// CleanName trims a device name to 64 printable characters.
func CleanName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == '\u202e' || r == '\u202d' {
			continue
		}
		out = append(out, r)
		if len(out) == 64 {
			break
		}
	}
	s := string(out)
	for len(s) > 0 && (s[0] == ' ' || s[len(s)-1] == ' ') {
		if s[0] == ' ' {
			s = s[1:]
		} else {
			s = s[:len(s)-1]
		}
	}
	if s == "" {
		return "Unnamed device"
	}
	return s
}
