// Package pairing derives a 6-digit confirmation code bound to a secure session.
//
// Both sides commit to a random nonce before seeing the other's, so a man in the middle running two
// sessions cannot search for nonces that make both codes match; its chance is one in a million per attempt.
package pairing

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/secure"
)

const nonceSize = 32

// Exchange runs the commit/reveal protocol and returns the code to show the user.
func Exchange(c *secure.Conn, initiator bool) (string, error) {
	mine := make([]byte, nonceSize)
	if _, err := rand.Read(mine); err != nil {
		return "", err
	}
	var theirs []byte
	if initiator {
		if err := send(c, proto.TPairCommit, commit(c.HandshakeHash(), mine)); err != nil {
			return "", err
		}
		v, err := receive(c, proto.TPairNonce)
		if err != nil {
			return "", err
		}
		theirs = v
		if err := send(c, proto.TPairReveal, mine); err != nil {
			return "", err
		}
		return Code(c.HandshakeHash(), mine, theirs), nil
	}
	cm, err := receive(c, proto.TPairCommit)
	if err != nil {
		return "", err
	}
	if err := send(c, proto.TPairNonce, mine); err != nil {
		return "", err
	}
	theirs, err = receive(c, proto.TPairReveal)
	if err != nil {
		return "", err
	}
	if !hmac.Equal(cm, commit(c.HandshakeHash(), theirs)) {
		return "", errors.New("pairing: the other device's commitment does not match")
	}
	return Code(c.HandshakeHash(), theirs, mine), nil
}

func commit(hash, nonce []byte) []byte {
	m := hmac.New(sha256.New, hash)
	m.Write([]byte("lanbeam commit"))
	m.Write(nonce)
	return m.Sum(nil)
}

// Code computes the 6-digit code from the session hash and both nonces (initiator first).
func Code(hash, initiatorNonce, responderNonce []byte) string {
	m := hmac.New(sha256.New, hash)
	m.Write([]byte("lanbeam code"))
	m.Write(initiatorNonce)
	m.Write(responderNonce)
	v := binary.BigEndian.Uint32(m.Sum(nil)[:4]) % 1_000_000
	return fmt.Sprintf("%03d %03d", v/1000, v%1000)
}

func send(c *secure.Conn, t proto.Type, v []byte) error {
	msg, err := proto.Encode(t, proto.PairBytes{Value: v})
	if err != nil {
		return err
	}
	return c.WriteMessage(msg)
}

func receive(c *secure.Conn, t proto.Type) ([]byte, error) {
	msg, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}
	var b proto.PairBytes
	if err := proto.Decode(msg, t, &b); err != nil {
		return nil, err
	}
	if len(b.Value) != nonceSize {
		return nil, errors.New("pairing: bad value length")
	}
	return b.Value, nil
}
