// Package secure wraps a net.Conn in a Noise XX session (X25519, ChaCha20-Poly1305, BLAKE2s).
package secure

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/flynn/noise"
)

const (
	prologue = "lanbeam/1"
	// MaxFrame is the largest Noise message.
	MaxFrame = 65535
	tagSize  = 16
	// MaxPlain is the largest plaintext payload of a single frame (one byte is used for flags).
	MaxPlain = MaxFrame - tagSize - 1
	flagMore = 0x01
	// DefaultMaxMessage limits reassembled messages from the peer.
	DefaultMaxMessage = 4 << 20
)

var suite = noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashBLAKE2s)

// ErrMessageTooLarge is returned when the peer sends a message above the read limit.
var ErrMessageTooLarge = errors.New("secure: message too large")

// Conn is an encrypted, authenticated, message-oriented connection.
type Conn struct {
	raw        net.Conn
	enc, dec   *noise.CipherState
	hash       []byte
	remote     []byte
	readMu     sync.Mutex
	writeMu    sync.Mutex
	sendBuf    []byte
	outBuf     []byte
	MaxMessage int
}

// Client runs the initiator side of the handshake.
func Client(c net.Conn, key noise.DHKey, timeout time.Duration) (*Conn, error) {
	return handshake(c, key, true, timeout)
}

// Server runs the responder side of the handshake.
func Server(c net.Conn, key noise.DHKey, timeout time.Duration) (*Conn, error) {
	return handshake(c, key, false, timeout)
}

func handshake(c net.Conn, key noise.DHKey, initiator bool, timeout time.Duration) (*Conn, error) {
	hs, err := noise.NewHandshakeState(noise.Config{
		CipherSuite:   suite,
		Pattern:       noise.HandshakeXX,
		Initiator:     initiator,
		Prologue:      []byte(prologue),
		StaticKeypair: key,
	})
	if err != nil {
		return nil, err
	}
	if timeout > 0 {
		_ = c.SetDeadline(time.Now().Add(timeout))
		defer func() { _ = c.SetDeadline(time.Time{}) }()
	}
	sc := &Conn{raw: c, outBuf: make([]byte, 2, MaxFrame+2), MaxMessage: DefaultMaxMessage}
	write := initiator
	var cs1, cs2 *noise.CipherState
	for cs1 == nil {
		if write {
			var out []byte
			out, cs1, cs2, err = hs.WriteMessage(nil, nil)
			if err != nil {
				return nil, err
			}
			if err := sc.writeFrame(out); err != nil {
				return nil, err
			}
		} else {
			in, err := sc.readFrame()
			if err != nil {
				return nil, err
			}
			if _, cs1, cs2, err = hs.ReadMessage(nil, in); err != nil {
				return nil, fmt.Errorf("secure: handshake failed: %w", err)
			}
		}
		write = !write
	}
	if initiator {
		sc.enc, sc.dec = cs1, cs2
	} else {
		sc.enc, sc.dec = cs2, cs1
	}
	sc.hash = hs.ChannelBinding()
	sc.remote = hs.PeerStatic()
	if len(sc.remote) != 32 {
		return nil, errors.New("secure: peer sent no static key")
	}
	return sc, nil
}

// RemoteKey is the peer's authenticated long-term public key.
func (c *Conn) RemoteKey() []byte { return c.remote }

// HandshakeHash binds application data to this exact session.
func (c *Conn) HandshakeHash() []byte { return c.hash }

// RemoteAddr returns the underlying peer address.
func (c *Conn) RemoteAddr() net.Addr { return c.raw.RemoteAddr() }

// SetDeadline sets read and write deadlines on the underlying connection.
func (c *Conn) SetDeadline(t time.Time) error { return c.raw.SetDeadline(t) }

// SetReadDeadline sets the read deadline on the underlying connection.
func (c *Conn) SetReadDeadline(t time.Time) error { return c.raw.SetReadDeadline(t) }

// Close closes the underlying connection.
func (c *Conn) Close() error { return c.raw.Close() }

// WriteMessage encrypts and sends p, splitting it over several frames when needed.
func (c *Conn) WriteMessage(p []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	for {
		n := min(len(p), MaxPlain)
		flags := byte(0)
		if n < len(p) {
			flags = flagMore
		}
		c.sendBuf = append(c.sendBuf[:0], flags)
		c.sendBuf = append(c.sendBuf, p[:n]...)
		out, err := c.enc.Encrypt(c.outBuf[:2], nil, c.sendBuf)
		if err != nil {
			return err
		}
		c.outBuf = out
		binary.BigEndian.PutUint16(out[:2], uint16(len(out)-2))
		if _, err := c.raw.Write(out); err != nil {
			return err
		}
		p = p[n:]
		if flags == 0 {
			return nil
		}
	}
}

// ReadMessage receives and decrypts the next whole message.
func (c *Conn) ReadMessage() ([]byte, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	var msg []byte
	for {
		in, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		plain, err := c.dec.Decrypt(in[:0], nil, in)
		if err != nil {
			return nil, fmt.Errorf("secure: %w", err)
		}
		if len(plain) == 0 {
			return nil, errors.New("secure: empty frame")
		}
		if len(msg)+len(plain)-1 > c.MaxMessage {
			return nil, ErrMessageTooLarge
		}
		msg = append(msg, plain[1:]...)
		if plain[0]&flagMore == 0 {
			return msg, nil
		}
	}
}

func (c *Conn) writeFrame(b []byte) error {
	if len(b) > MaxFrame {
		return errors.New("secure: frame too large")
	}
	buf := make([]byte, 2+len(b))
	binary.BigEndian.PutUint16(buf, uint16(len(b)))
	copy(buf[2:], b)
	_, err := c.raw.Write(buf)
	return err
}

func (c *Conn) readFrame() ([]byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(c.raw, hdr[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(hdr[:]))
	buf := make([]byte, n)
	if _, err := io.ReadFull(c.raw, buf); err != nil {
		return nil, err
	}
	return buf, nil
}
