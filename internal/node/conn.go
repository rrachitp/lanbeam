package node

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/rrachitp/lanbeam/internal/identity"
	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/secure"
	"github.com/rrachitp/lanbeam/internal/trust"
)

const helloTimeout = 10 * time.Second

// ErrIdentityMismatch means the device at an address is not the device that was expected.
var ErrIdentityMismatch = errors.New("the device at that address has a different identity; it may be a different device or an impostor")

func (n *Node) targets(peerID string) ([]string, int) {
	n.mu.Lock()
	var addrs []string
	port := 0
	if p, ok := n.peers[peerID]; ok {
		addrs = append(addrs, p.addrs...)
		port = p.port
	}
	n.mu.Unlock()
	if d, ok := n.trust.Get(peerID); ok && d.Addr != "" {
		addrs = mergeAddrs(addrs, []string{d.Addr})
		if port == 0 {
			port = d.Port
		}
	}
	return addrs, port
}

func (n *Node) dialAny(ctx context.Context, addrs []string, port int) (net.Conn, error) {
	if len(addrs) == 0 || port == 0 {
		return nil, errors.New("that device is not reachable right now")
	}
	var lastErr error
	d := net.Dialer{Timeout: 3 * time.Second}
	for _, a := range addrs {
		c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(a, strconv.Itoa(port)))
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("could not connect: %w", lastErr)
}

// open connects to a known device and verifies its identity.
func (n *Node) open(ctx context.Context, peerID, purpose string) (*secure.Conn, proto.HelloAck, error) {
	addrs, port := n.targets(peerID)
	raw, err := n.dialAny(ctx, addrs, port)
	if err != nil {
		return nil, proto.HelloAck{}, err
	}
	sc, ack, err := n.handshake(raw, purpose)
	if err != nil {
		return nil, ack, err
	}
	if identity.IDFromPublic(sc.RemoteKey()) != peerID {
		_ = sc.Close()
		return nil, ack, ErrIdentityMismatch
	}
	return sc, ack, nil
}

func (n *Node) handshake(raw net.Conn, purpose string) (*secure.Conn, proto.HelloAck, error) {
	sc, err := secure.Client(raw, n.ident.Key, n.opts.HandshakeTime)
	if err != nil {
		_ = raw.Close()
		return nil, proto.HelloAck{}, err
	}
	var ack proto.HelloAck
	fail := func(err error) (*secure.Conn, proto.HelloAck, error) {
		_ = sc.Close()
		return nil, ack, err
	}
	msg, err := proto.Encode(proto.THello, proto.Hello{Version: proto.Version, Name: n.settings.Get().DeviceName, Port: n.Port(), Purpose: purpose})
	if err != nil {
		return fail(err)
	}
	_ = sc.SetDeadline(time.Now().Add(helloTimeout))
	if err := sc.WriteMessage(msg); err != nil {
		return fail(err)
	}
	reply, err := sc.ReadMessage()
	if err != nil {
		return fail(err)
	}
	if err := proto.Decode(reply, proto.THelloAck, &ack); err != nil {
		return fail(err)
	}
	_ = sc.SetDeadline(time.Time{})
	ack.Name = trust.CleanName(ack.Name)
	if ack.Error != "" {
		return fail(errors.New(ack.Error))
	}
	n.remember(sc, ack.Name, ack.Port, false)
	return sc, ack, nil
}

// remember records a device seen on a connection.
func (n *Node) remember(sc *secure.Conn, name string, port int, manual bool) string {
	id := identity.IDFromPublic(sc.RemoteKey())
	host, _, _ := net.SplitHostPort(sc.RemoteAddr().String())
	if port > 0 && port <= 65535 && host != "" {
		n.mu.Lock()
		e, ok := n.peers[id]
		if !ok {
			e = &peer{id: id}
			n.peers[id] = e
		}
		e.name = name
		e.port = port
		e.addrs = mergeAddrs([]string{host}, e.addrs)
		e.lastSeen = time.Now()
		e.manual = e.manual || manual
		n.mu.Unlock()
		if n.trust.IsTrusted(sc.RemoteKey()) {
			_ = n.trust.Update(id, func(d *trust.Device) {
				d.LastSeen = time.Now().UTC()
				d.Addr = host
				d.Port = port
			})
		}
	}
	return id
}

// AddByAddress contacts host:port, learns the device's identity and lists it as a nearby device.
func (n *Node) AddByAddress(ctx context.Context, address string) (PeerView, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		host, port = address, strconv.Itoa(defaultPort())
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 || host == "" {
		return PeerView{}, errors.New("enter an address like 192.168.1.20 or 192.168.1.20:47613")
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := n.dialAny(cctx, []string{host}, p)
	if err != nil {
		return PeerView{}, err
	}
	sc, ack, err := n.handshake(raw, proto.PurposeProbe)
	if err != nil {
		return PeerView{}, err
	}
	defer func() { _ = sc.Close() }()
	id := n.remember(sc, ack.Name, ack.Port, true)
	n.changed()
	for _, v := range n.Snapshot().Peers {
		if v.ID == id {
			return v, nil
		}
	}
	return PeerView{}, errors.New("device disappeared")
}

func defaultPort() int { return 47613 }

func (n *Node) handleInbound(raw net.Conn) {
	sc, err := secure.Server(raw, n.ident.Key, n.opts.HandshakeTime)
	if err != nil {
		_ = raw.Close()
		return
	}
	closeConn := true
	defer func() {
		if closeConn {
			_ = sc.Close()
		}
	}()
	_ = sc.SetDeadline(time.Now().Add(helloTimeout))
	msg, err := sc.ReadMessage()
	if err != nil {
		return
	}
	var hello proto.Hello
	if err := proto.Decode(msg, proto.THello, &hello); err != nil {
		return
	}
	ack := proto.HelloAck{Version: proto.Version, Name: n.settings.Get().DeviceName, Port: n.Port()}
	if hello.Version != proto.Version {
		ack.Error = fmt.Sprintf("version mismatch: this device speaks protocol %d, yours %d; update lanbeam on both", proto.Version, hello.Version)
		_ = writeMsg(sc, proto.THelloAck, ack)
		return
	}
	name := trust.CleanName(hello.Name)
	id := n.remember(sc, name, hello.Port, false)
	ack.Trusted = n.trust.IsTrusted(sc.RemoteKey())
	if hello.Purpose == proto.PurposeSend && !ack.Trusted {
		ack.Error = "this device is not paired with yours; pair first"
	}
	if err := writeMsg(sc, proto.THelloAck, ack); err != nil || ack.Error != "" {
		return
	}
	_ = sc.SetDeadline(time.Time{})
	n.changed()
	switch hello.Purpose {
	case proto.PurposePair:
		n.runPairing(sc, id, name, true)
	case proto.PurposeSend:
		n.receiveOffer(sc, id)
	}
}

func writeMsg(sc *secure.Conn, t proto.Type, v any) error {
	msg, err := proto.Encode(t, v)
	if err != nil {
		return err
	}
	return sc.WriteMessage(msg)
}
