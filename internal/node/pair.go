package node

import (
	"context"
	"errors"
	"time"

	"github.com/rrachitp/lanbeam/internal/identity"
	"github.com/rrachitp/lanbeam/internal/pairing"
	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/secure"
)

const maxPairings = 4

// Pair starts pairing with a nearby device. Both users must confirm the same 6-digit code.
func (n *Node) Pair(peerID string) error {
	if n.trust.IsTrustedID(peerID) {
		return errors.New("already paired")
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		ctx, cancel := context.WithTimeout(n.ctx, 20*time.Second)
		sc, ack, err := n.open(ctx, peerID, proto.PurposePair)
		cancel()
		if err != nil {
			n.notice("Pairing failed: " + err.Error())
			return
		}
		n.runPairing(sc, peerID, ack.Name, false)
	}()
	return nil
}

// ConfirmPairing records the local user's answer for a pairing.
func (n *Node) ConfirmPairing(id string, accept bool) error {
	n.mu.Lock()
	p, ok := n.pairings[id]
	n.mu.Unlock()
	if !ok {
		return errors.New("that pairing is no longer active")
	}
	select {
	case p.decision <- accept:
	default:
	}
	return nil
}

// DismissPairing hides a finished pairing.
func (n *Node) DismissPairing(id string) {
	n.mu.Lock()
	if p, ok := n.pairings[id]; ok && (p.view.State == PairDone || p.view.State == PairFailed) {
		delete(n.pairings, id)
	}
	n.mu.Unlock()
	n.changed()
}

func (n *Node) runPairing(sc *secure.Conn, peerID, name string, incoming bool) {
	defer func() { _ = sc.Close() }()
	n.mu.Lock()
	active := 0
	for _, p := range n.pairings {
		if p.view.State == PairDone || p.view.State == PairFailed {
			continue
		}
		active++
		if p.view.PeerID == peerID {
			active = maxPairings
		}
	}
	if active >= maxPairings {
		n.mu.Unlock()
		return
	}
	ps := &pairState{
		view:     PairingView{ID: newID(), PeerID: peerID, PeerName: name, Fingerprint: identity.Fingerprint(peerID), Incoming: incoming, State: PairExchanging},
		key:      append([]byte(nil), sc.RemoteKey()...),
		decision: make(chan bool, 1),
		conn:     sc,
	}
	n.pairings[ps.view.ID] = ps
	n.mu.Unlock()
	n.changed()

	fail := func(msg string) {
		n.setPair(ps, func(v *PairingView) {
			v.State = PairFailed
			v.Error = msg
		})
	}
	_ = sc.SetDeadline(time.Now().Add(20 * time.Second))
	code, err := pairing.Exchange(sc, !incoming)
	_ = sc.SetDeadline(time.Time{})
	if err != nil {
		fail("Could not agree on a code: " + err.Error())
		return
	}
	n.setPair(ps, func(v *PairingView) {
		v.Code = code
		v.State = PairConfirm
	})

	remote := make(chan bool, 1)
	go func() {
		msg, err := sc.ReadMessage()
		var r proto.PairResult
		if err == nil {
			err = proto.Decode(msg, proto.TPairResult, &r)
		}
		remote <- err == nil && r.Accepted
	}()
	timer := time.NewTimer(n.opts.DecisionTimeout)
	defer timer.Stop()

	var local, theirs *bool
	for local == nil || theirs == nil {
		select {
		case v := <-ps.decision:
			if local != nil {
				continue
			}
			local = &v
			_ = sc.SetDeadline(time.Now().Add(5 * time.Second))
			_ = writeMsg(sc, proto.TPairResult, proto.PairResult{Accepted: v})
			_ = sc.SetDeadline(time.Time{})
			if !v {
				fail("You cancelled pairing.")
				return
			}
			n.setPair(ps, func(v *PairingView) { v.State = PairWaiting })
		case v := <-remote:
			theirs = &v
			if !v {
				fail("Pairing was declined or cancelled on " + name + ".")
				return
			}
		case <-timer.C:
			fail("Pairing timed out.")
			return
		case <-n.ctx.Done():
			return
		}
	}
	if _, err := n.trust.Add(ps.key, name); err != nil {
		fail(err.Error())
		return
	}
	n.remember(sc, name, n.peerPort(peerID), false)
	n.setPair(ps, func(v *PairingView) { v.State = PairDone })
}

func (n *Node) peerPort(id string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	if p, ok := n.peers[id]; ok {
		return p.port
	}
	return 0
}

func (n *Node) setPair(ps *pairState, fn func(*PairingView)) {
	n.mu.Lock()
	fn(&ps.view)
	n.mu.Unlock()
	n.changed()
}
