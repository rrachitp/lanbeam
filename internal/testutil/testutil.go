// Package testutil has helpers shared by tests.
package testutil

import (
	"net"
	"testing"
	"time"

	"github.com/rrachitp/lanbeam/internal/identity"
	"github.com/rrachitp/lanbeam/internal/secure"
)

// TCPPair returns two connected TCP connections on loopback.
func TCPPair(t testing.TB) (net.Conn, net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	ch := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			ch <- nil
			return
		}
		ch <- c
	}()
	a, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	b := <-ch
	if b == nil {
		t.Fatal("accept failed")
	}
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	return a, b
}

// SecurePair returns two secure connections and the identities used.
func SecurePair(t testing.TB) (*secure.Conn, *secure.Conn, *identity.Identity, *identity.Identity) {
	t.Helper()
	ia, _ := identity.Generate()
	ib, _ := identity.Generate()
	a, b := TCPPair(t)
	return SecureOver(t, a, b, ia, ib)
}

// SecureOver runs the handshake over existing connections.
func SecureOver(t testing.TB, a, b net.Conn, ia, ib *identity.Identity) (*secure.Conn, *secure.Conn, *identity.Identity, *identity.Identity) {
	t.Helper()
	type res struct {
		c   *secure.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := secure.Server(b, ib.Key, 5*time.Second)
		ch <- res{c, err}
	}()
	ca, err := secure.Client(a, ia.Key, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := <-ch
	if r.err != nil {
		t.Fatal(r.err)
	}
	return ca, r.c, ia, ib
}
