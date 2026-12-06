package secure_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/rrachitp/lanbeam/internal/identity"
	"github.com/rrachitp/lanbeam/internal/secure"
	"github.com/rrachitp/lanbeam/internal/testutil"
)

func TestHandshakeAuthenticatesBothSides(t *testing.T) {
	a, b, ia, ib := testutil.SecurePair(t)
	if !bytes.Equal(a.RemoteKey(), ib.Key.Public) || !bytes.Equal(b.RemoteKey(), ia.Key.Public) {
		t.Fatal("remote keys do not match identities")
	}
	if !bytes.Equal(a.HandshakeHash(), b.HandshakeHash()) {
		t.Fatal("handshake hashes differ")
	}
}

func TestLargeMessageRoundTrip(t *testing.T) {
	a, b, _, _ := testutil.SecurePair(t)
	msg := make([]byte, 300_000)
	_, _ = rand.Read(msg)
	go func() { _ = a.WriteMessage(msg) }()
	got, err := b.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatal("message corrupted")
	}
}

func TestMessageLimit(t *testing.T) {
	a, b, _, _ := testutil.SecurePair(t)
	b.MaxMessage = 100_000
	go func() { _ = a.WriteMessage(make([]byte, 200_000)) }()
	if _, err := b.ReadMessage(); !errors.Is(err, secure.ErrMessageTooLarge) {
		t.Fatalf("expected ErrMessageTooLarge, got %v", err)
	}
}

type flipper struct {
	net.Conn
	n int
}

func (f *flipper) Write(p []byte) (int, error) {
	f.n++
	if f.n == 3 && len(p) > 10 {
		q := append([]byte(nil), p...)
		q[len(q)-1] ^= 0x01
		return f.Conn.Write(q)
	}
	return f.Conn.Write(p)
}

func TestTamperedFrameIsRejected(t *testing.T) {
	ra, rb := testutil.TCPPair(t)
	ia, _ := identity.Generate()
	ib, _ := identity.Generate()
	a, b, _, _ := testutil.SecureOver(t, &flipper{Conn: ra}, rb, ia, ib)
	go func() { _ = a.WriteMessage([]byte("hello, this will be tampered with")) }()
	_ = b.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := b.ReadMessage(); err == nil {
		t.Fatal("tampered frame was accepted")
	}
}
