package node

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type testNode struct {
	*Node
	mu    sync.Mutex
	texts []TextItem
}

func start(t *testing.T, name string, ask bool) *testNode {
	t.Helper()
	dir := t.TempDir()
	tn := &testNode{}
	n, err := New(Options{
		ConfigDir:       filepath.Join(dir, "config"),
		ListenAddr:      "127.0.0.1:0",
		DecisionTimeout: 5 * time.Second,
		OnText: func(item TextItem) {
			tn.mu.Lock()
			tn.texts = append(tn.texts, item)
			tn.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := n.Settings()
	s.DeviceName = name
	s.DownloadDir = filepath.Join(dir, "downloads")
	s.AskBeforeSaving = ask
	if _, err := n.settings.Set(s); err != nil {
		t.Fatal(err)
	}
	if err := n.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Stop)
	tn.Node = n
	return tn
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (n *testNode) addr() string { return "127.0.0.1:" + strconv.Itoa(n.Port()) }

func (n *testNode) pairing() (PairingView, bool) {
	for _, p := range n.Snapshot().Pairings {
		return p, true
	}
	return PairingView{}, false
}

func (n *testNode) transfer(id string) (TransferView, bool) {
	for _, x := range n.Snapshot().Transfers {
		if id == "" || x.ID == id {
			return x, true
		}
	}
	return TransferView{}, false
}

func pair(t *testing.T, a, b *testNode) {
	t.Helper()
	peer, err := a.AddByAddress(context.Background(), b.addr())
	if err != nil {
		t.Fatal(err)
	}
	if peer.Name != b.Settings().DeviceName || peer.Trusted {
		t.Fatalf("unexpected peer %+v", peer)
	}
	if err := a.Pair(peer.ID); err != nil {
		t.Fatal(err)
	}
	var pa, pb PairingView
	waitFor(t, "codes on both sides", func() bool {
		var ok1, ok2 bool
		pa, ok1 = a.pairing()
		pb, ok2 = b.pairing()
		return ok1 && ok2 && pa.State == PairConfirm && pb.State == PairConfirm
	})
	if pa.Code != pb.Code || pa.Code == "" || !pb.Incoming || pa.Incoming {
		t.Fatalf("pairing views disagree: %+v / %+v", pa, pb)
	}
	_ = a.ConfirmPairing(pa.ID, true)
	_ = b.ConfirmPairing(pb.ID, true)
	waitFor(t, "pairing to finish", func() bool {
		pa, _ = a.pairing()
		pb, _ = b.pairing()
		return pa.State == PairDone && pb.State == PairDone
	})
	if !a.trust.IsTrustedID(b.ident.ID) || !b.trust.IsTrustedID(a.ident.ID) {
		t.Fatal("devices are not trusted after pairing")
	}
}

func TestPairAndSendFiles(t *testing.T) {
	a := start(t, "Laptop", true)
	b := start(t, "Desktop", true)
	pair(t, a, b)

	src := filepath.Join(t.TempDir(), "holiday")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte("lanbeam "), 50_000)
	if err := os.WriteFile(filepath.Join(src, "beach.raw"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := a.SendFiles(b.ident.ID, []string{src})
	if err != nil {
		t.Fatal(err)
	}
	var offer TransferView
	waitFor(t, "the offer", func() bool {
		var ok bool
		offer, ok = b.transfer("")
		return ok && offer.State == StateOffer
	})
	if offer.FileCount != 1 || offer.TotalBytes != int64(len(content)) || offer.PeerName != "Laptop" {
		t.Fatalf("unexpected offer %+v", offer)
	}
	if err := b.Respond(offer.ID, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "both sides to finish", func() bool {
		x, _ := a.transfer(id)
		y, _ := b.transfer(offer.ID)
		return x.State == StateDone && y.State == StateDone
	})
	got, err := os.ReadFile(filepath.Join(b.Settings().DownloadDir, "holiday", "beach.raw"))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("received file differs: %v", err)
	}
}

func TestDeclineAndUnpairedDevices(t *testing.T) {
	a := start(t, "Phone-ish", true)
	b := start(t, "Tower", true)
	if _, err := a.AddByAddress(context.Background(), b.addr()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SendFiles(b.ident.ID, []string{os.Args[0]}); err == nil || !strings.Contains(err.Error(), "pair") {
		t.Fatalf("sending to an unpaired device should fail, got %v", err)
	}
	pair(t, a, b)
	id, err := a.SendFiles(b.ident.ID, []string{os.Args[0]})
	if err != nil {
		t.Fatal(err)
	}
	var offer TransferView
	waitFor(t, "the offer", func() bool {
		var ok bool
		offer, ok = b.transfer("")
		return ok && offer.State == StateOffer
	})
	_ = b.Respond(offer.ID, false)
	waitFor(t, "the decline", func() bool {
		x, _ := a.transfer(id)
		return x.State == StateDeclined
	})
}

func TestAutoAcceptAndText(t *testing.T) {
	a := start(t, "Alpha", true)
	b := start(t, "Beta", false)
	pair(t, a, b)
	if err := a.SendText(b.ident.ID, "https://example.com/meeting"); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	got := len(b.texts) == 1 && b.texts[0].Text == "https://example.com/meeting" && b.texts[0].PeerName == "Alpha"
	b.mu.Unlock()
	if !got {
		t.Fatal("text was not delivered")
	}
	id, err := a.SendFiles(b.ident.ID, []string{os.Args[0]})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "auto-accepted transfer", func() bool {
		x, _ := a.transfer(id)
		return x.State == StateDone
	})
}

func TestPairingDeclined(t *testing.T) {
	a := start(t, "One", true)
	b := start(t, "Two", true)
	peer, err := a.AddByAddress(context.Background(), b.addr())
	if err != nil {
		t.Fatal(err)
	}
	_ = a.Pair(peer.ID)
	waitFor(t, "code", func() bool { p, ok := b.pairing(); return ok && p.State == PairConfirm })
	pb, _ := b.pairing()
	_ = b.ConfirmPairing(pb.ID, false)
	waitFor(t, "failure on the initiator", func() bool { p, _ := a.pairing(); return p.State == PairFailed })
	if a.trust.IsTrustedID(b.ident.ID) || b.trust.IsTrustedID(a.ident.ID) {
		t.Fatal("a declined pairing must not trust either device")
	}
}

func TestOpenRejectsWrongIdentity(t *testing.T) {
	a := start(t, "A", true)
	b := start(t, "B", true)
	c := start(t, "C", true)
	if _, err := a.AddByAddress(context.Background(), b.addr()); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.peers[c.ident.ID] = &peer{id: c.ident.ID, name: "C", addrs: []string{"127.0.0.1"}, port: b.Port(), lastSeen: time.Now()}
	a.mu.Unlock()
	if _, _, err := a.open(context.Background(), c.ident.ID, "probe"); !errors.Is(err, ErrIdentityMismatch) {
		t.Fatalf("expected ErrIdentityMismatch, got %v", err)
	}
}
