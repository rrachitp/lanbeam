// Package identity holds this device's long-term X25519 key and the IDs derived from public keys.
package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/flynn/noise"
	"golang.org/x/crypto/curve25519"

	"github.com/rrachitp/lanbeam/internal/atomicfile"
)

// Identity is a device key pair plus its derived ID.
type Identity struct {
	Key noise.DHKey
	ID  string
}

var b32 = base32.NewEncoding("ABCDEFGHJKLMNPQRSTUVWXYZ23456789").WithPadding(base32.NoPadding)

// IDFromPublic derives a stable 16-character device ID (80 bits) from a public key.
func IDFromPublic(pub []byte) string {
	sum := sha256.Sum256(pub)
	return b32.EncodeToString(sum[:10])
}

// Fingerprint formats an ID in groups of four for display, e.g. "K3F2-9QXA-7MBD-2HTR".
func Fingerprint(id string) string {
	var parts []string
	for i := 0; i < len(id); i += 4 {
		end := min(i+4, len(id))
		parts = append(parts, id[i:end])
	}
	return strings.Join(parts, "-")
}

// FromPrivate rebuilds an identity from a 32-byte private key.
func FromPrivate(priv []byte) (*Identity, error) {
	if len(priv) != 32 {
		return nil, errors.New("private key must be 32 bytes")
	}
	pub, err := curve25519.X25519(priv, curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	key := noise.DHKey{Private: append([]byte(nil), priv...), Public: pub}
	return &Identity{Key: key, ID: IDFromPublic(pub)}, nil
}

// Generate creates a new random identity.
func Generate() (*Identity, error) {
	priv := make([]byte, 32)
	if _, err := rand.Read(priv); err != nil {
		return nil, err
	}
	return FromPrivate(priv)
}

// LoadOrCreate reads the key file at path, creating it (mode 0600) if it does not exist.
func LoadOrCreate(path string) (*Identity, error) {
	data, err := atomicfile.ReadLimited(path, 1024)
	if err == nil {
		priv, decErr := hex.DecodeString(strings.TrimSpace(string(data)))
		if decErr != nil {
			return nil, fmt.Errorf("device key %s is corrupt: %w", path, decErr)
		}
		return FromPrivate(priv)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	id, err := Generate()
	if err != nil {
		return nil, err
	}
	if err := atomicfile.Write(path, []byte(hex.EncodeToString(id.Key.Private)+"\n"), 0o600); err != nil {
		return nil, err
	}
	return id, nil
}
