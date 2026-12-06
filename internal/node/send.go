package node

import (
	"context"
	"errors"
	"os"
	"time"
	"unicode/utf8"

	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/secure"
	"github.com/rrachitp/lanbeam/internal/transfer"
)

const maxViewFiles = 50

func fileViews(metas []proto.FileMeta) []FileView {
	out := make([]FileView, 0, min(len(metas), maxViewFiles))
	for _, m := range metas[:min(len(metas), maxViewFiles)] {
		out = append(out, FileView{Path: m.Path, Size: m.Size})
	}
	return out
}

func (n *Node) peerName(id string) string {
	if d, ok := n.trust.Get(id); ok {
		return d.Name
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if p, ok := n.peers[id]; ok {
		return p.name
	}
	return id
}

// SendFiles offers files and folders to a paired device and returns the transfer ID.
func (n *Node) SendFiles(peerID string, paths []string) (string, error) {
	if !n.trust.IsTrustedID(peerID) {
		return "", errors.New("pair with this device before sending files")
	}
	sources, err := transfer.Collect(paths)
	if err != nil {
		return "", err
	}
	metas := make([]proto.FileMeta, len(sources))
	var total int64
	for i, s := range sources {
		metas[i] = s.Meta
		total += s.Meta.Size
	}
	x := &xfer{sources: sources, view: TransferView{
		ID: newID(), PeerID: peerID, PeerName: n.peerName(peerID), Outgoing: true,
		Files: fileViews(metas), FileCount: len(metas), TotalBytes: total, StartedAt: time.Now(),
	}}
	n.mu.Lock()
	n.transfers[x.view.ID] = x
	n.order = append(n.order, x.view.ID)
	n.mu.Unlock()
	n.startSend(x)
	return x.view.ID, nil
}

// Resume restarts a failed or cancelled outgoing transfer; the receiver continues from its partial files.
func (n *Node) Resume(id string) error {
	n.mu.Lock()
	x, ok := n.transfers[id]
	if !ok || !x.view.Outgoing || x.sources == nil || !isFinished(x.view.State) || x.view.State == StateDone {
		n.mu.Unlock()
		return errors.New("this transfer can't be resumed")
	}
	x.view.StartedAt = time.Now()
	x.view.Error = ""
	n.mu.Unlock()
	n.startSend(x)
	return nil
}

func (n *Node) startSend(x *xfer) {
	ctx, cancel := context.WithCancel(n.ctx)
	n.mu.Lock()
	x.cancel = cancel
	x.view.State = StateWaiting
	x.view.DoneBytes = 0
	x.view.BytesPerSec = 0
	x.view.Resumable = false
	n.mu.Unlock()
	n.changed()
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		defer cancel()
		n.runSend(ctx, x)
	}()
}

func (n *Node) runSend(ctx context.Context, x *xfer) {
	sc, _, err := n.open(ctx, x.view.PeerID, proto.PurposeSend)
	if err != nil {
		n.finish(x, StateFailed, err.Error(), true)
		return
	}
	defer func() { _ = sc.Close() }()
	n.mu.Lock()
	x.conn = sc
	n.mu.Unlock()
	metas := make([]proto.FileMeta, len(x.sources))
	for i, s := range x.sources {
		metas[i] = s.Meta
	}
	if err := writeMsg(sc, proto.TOffer, proto.Offer{TransferID: x.view.ID, Files: metas}); err != nil {
		n.finish(x, StateFailed, err.Error(), true)
		return
	}
	_ = sc.SetReadDeadline(time.Now().Add(n.opts.DecisionTimeout + 30*time.Second))
	msg, err := sc.ReadMessage()
	var resp proto.Response
	if err == nil {
		err = proto.Decode(msg, proto.TResponse, &resp)
	}
	_ = sc.SetReadDeadline(time.Time{})
	if err != nil {
		n.sendFailed(ctx, x, err)
		return
	}
	if !resp.Accepted {
		reason := resp.Reason
		if reason == "" {
			reason = "Declined on " + x.view.PeerName + "."
		}
		n.finish(x, StateDeclined, reason, false)
		return
	}
	var resumed int64
	for i, o := range resp.Offsets {
		if i < len(x.sources) && o > 0 && o <= x.sources[i].Meta.Size {
			resumed += o
		}
	}
	n.mu.Lock()
	x.view.State = StateActive
	x.view.ResumedFrom = resumed
	x.view.DoneBytes = resumed
	x.lastDone = resumed
	n.mu.Unlock()
	n.changed()
	done, err := transfer.Send(ctx, sc, x.sources, resp.Offsets, n.progress(x))
	if err != nil {
		n.sendFailed(ctx, x, err)
		return
	}
	n.mu.Lock()
	x.view.Saved = done.Saved
	n.mu.Unlock()
	n.finish(x, StateDone, "", false)
}

func (n *Node) sendFailed(ctx context.Context, x *xfer, err error) {
	var ce *proto.CanceledError
	switch {
	case ctx.Err() != nil:
		n.finish(x, StateCanceled, "You cancelled this transfer.", true)
	case errors.As(err, &ce):
		n.finish(x, StateCanceled, ce.Error(), true)
	default:
		n.finish(x, StateFailed, friendly(err), true)
	}
}

func friendly(err error) string {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return "The other device stopped responding."
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) && ne.Timeout() {
		return "The other device stopped responding."
	}
	return "Connection lost: " + err.Error()
}

func (n *Node) progress(x *xfer) func(int64) {
	last := time.Now()
	return func(delta int64) {
		n.mu.Lock()
		x.view.DoneBytes += delta
		n.mu.Unlock()
		if time.Since(last) > 150*time.Millisecond {
			last = time.Now()
			n.changed()
		}
	}
}

func (n *Node) finish(x *xfer, state, msg string, resumable bool) {
	n.mu.Lock()
	x.view.State = state
	x.view.Error = msg
	x.view.FinishedAt = time.Now()
	x.view.BytesPerSec = 0
	x.view.Resumable = resumable && x.view.Outgoing && x.sources != nil
	x.conn = nil
	x.cancel = nil
	v := x.view
	n.mu.Unlock()
	n.history.add(v)
	n.changed()
}

// Cancel stops a transfer or declines an offer.
func (n *Node) Cancel(id string) error {
	n.mu.Lock()
	x, ok := n.transfers[id]
	if !ok {
		n.mu.Unlock()
		return errors.New("unknown transfer")
	}
	conn, cancel, decision := x.conn, x.cancel, x.decision
	n.mu.Unlock()
	if decision != nil {
		select {
		case decision <- false:
		default:
		}
		return nil
	}
	if conn != nil {
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		_ = writeMsg(conn, proto.TCancel, proto.Cancel{Reason: "cancelled by the user"})
	}
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	return nil
}

// Respond accepts or declines an incoming offer.
func (n *Node) Respond(id string, accept bool) error {
	n.mu.Lock()
	x, ok := n.transfers[id]
	var ch chan bool
	if ok {
		ch = x.decision
	}
	n.mu.Unlock()
	if ch == nil {
		return errors.New("that offer is no longer waiting")
	}
	select {
	case ch <- accept:
	default:
	}
	return nil
}

// SendText sends a text snippet to a paired device.
func (n *Node) SendText(peerID, text string) error {
	if text == "" {
		return errors.New("nothing to send")
	}
	if len(text) > MaxTextBytes || !utf8.ValidString(text) {
		return errors.New("text is too long (64 KB at most)")
	}
	if !n.trust.IsTrustedID(peerID) {
		return errors.New("pair with this device before sending text")
	}
	ctx, cancel := context.WithTimeout(n.ctx, 20*time.Second)
	defer cancel()
	sc, _, err := n.open(ctx, peerID, proto.PurposeSend)
	if err != nil {
		return err
	}
	defer func() { _ = sc.Close() }()
	_ = sc.SetDeadline(time.Now().Add(15 * time.Second))
	if err := writeMsg(sc, proto.TOffer, proto.Offer{TransferID: newID(), Text: text}); err != nil {
		return err
	}
	msg, err := sc.ReadMessage()
	var resp proto.Response
	if err == nil {
		err = proto.Decode(msg, proto.TResponse, &resp)
	}
	if err != nil {
		return err
	}
	if !resp.Accepted {
		return errors.New("the other device refused the text: " + resp.Reason)
	}
	n.addText(TextItem{ID: newID(), PeerID: peerID, PeerName: n.peerName(peerID), Text: text, At: time.Now()})
	return nil
}

func (n *Node) addText(t TextItem) {
	n.mu.Lock()
	n.texts = append([]TextItem{t}, n.texts...)
	if len(n.texts) > 50 {
		n.texts = n.texts[:50]
	}
	n.mu.Unlock()
	n.changed()
}

type message struct {
	data []byte
	err  error
}

func (n *Node) receiveOffer(sc *secure.Conn, peerID string) {
	_ = sc.SetReadDeadline(time.Now().Add(30 * time.Second))
	raw, err := sc.ReadMessage()
	var offer proto.Offer
	if err == nil {
		err = proto.Decode(raw, proto.TOffer, &offer)
	}
	_ = sc.SetReadDeadline(time.Time{})
	if err != nil {
		return
	}
	decline := func(reason string) {
		_ = writeMsg(sc, proto.TResponse, proto.Response{Accepted: false, Reason: reason})
	}
	name := n.peerName(peerID)
	if len(offer.Files) == 0 {
		if offer.Text == "" || len(offer.Text) > MaxTextBytes || !utf8.ValidString(offer.Text) {
			decline("invalid text")
			return
		}
		if err := writeMsg(sc, proto.TResponse, proto.Response{Accepted: true}); err != nil {
			return
		}
		item := TextItem{ID: newID(), PeerID: peerID, PeerName: name, Text: offer.Text, At: time.Now(), Incoming: true}
		n.addText(item)
		if n.opts.OnText != nil {
			n.opts.OnText(item)
		}
		return
	}
	if offer.Text != "" {
		decline("an offer can't mix text and files")
		return
	}
	s := n.settings.Get()
	if n.opts.DownloadDir != "" {
		s.DownloadDir = n.opts.DownloadDir
	}
	plan, err := transfer.NewPlan(s.DownloadDir, sc.RemoteKey(), offer.Files)
	if err != nil {
		decline(err.Error())
		if !errors.Is(err, transfer.ErrUnsafePath) {
			n.notice("Refused files from " + name + ": " + err.Error())
		}
		return
	}
	x := &xfer{decision: make(chan bool, 1), view: TransferView{
		ID: newID(), PeerID: peerID, PeerName: name, Files: fileViews(offer.Files), FileCount: len(offer.Files),
		TotalBytes: plan.Total, ResumedFrom: plan.Have, State: StateOffer, StartedAt: time.Now(), Folder: s.DownloadDir,
	}}
	ctx, cancel := context.WithCancel(n.ctx)
	defer cancel()
	n.mu.Lock()
	x.cancel = cancel
	x.conn = sc
	n.transfers[x.view.ID] = x
	n.order = append(n.order, x.view.ID)
	n.mu.Unlock()
	n.changed()

	msgs := make(chan message, 1)
	go func() {
		defer close(msgs)
		for {
			m, err := sc.ReadMessage()
			select {
			case msgs <- message{m, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	n.mu.Lock()
	auto := !s.AskBeforeSaving || n.sessionAuto
	n.mu.Unlock()
	if d, ok := n.trust.Get(peerID); ok && d.AutoAccept {
		auto = true
	}
	accepted := auto
	if !auto {
		timer := time.NewTimer(n.opts.DecisionTimeout)
		select {
		case accepted = <-x.decision:
		case m, ok := <-msgs:
			timer.Stop()
			reason := "The sender cancelled."
			if ok && m.err != nil {
				reason = "The sender disconnected."
			}
			n.clearDecision(x)
			n.finish(x, StateCanceled, reason, false)
			return
		case <-timer.C:
			decline("no answer")
			n.clearDecision(x)
			n.finish(x, StateDeclined, "No answer within "+n.opts.DecisionTimeout.String()+".", false)
			return
		case <-ctx.Done():
			n.clearDecision(x)
			n.finish(x, StateCanceled, "Stopped.", false)
			return
		}
		timer.Stop()
	}
	n.clearDecision(x)
	if !accepted {
		decline("declined")
		n.finish(x, StateDeclined, "You declined these files.", false)
		return
	}
	if err := writeMsg(sc, proto.TResponse, proto.Response{Accepted: true, Offsets: plan.Offsets()}); err != nil {
		n.finish(x, StateFailed, friendly(err), false)
		return
	}
	n.mu.Lock()
	x.view.State = StateActive
	x.view.DoneBytes = plan.Have
	x.lastDone = plan.Have
	n.mu.Unlock()
	n.changed()
	next := func() ([]byte, error) {
		select {
		case m, ok := <-msgs:
			if !ok {
				return nil, errors.New("connection closed")
			}
			return m.data, m.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	saved, err := transfer.Receive(ctx, sc, next, plan, n.progress(x))
	if err != nil {
		var ce *proto.CanceledError
		switch {
		case ctx.Err() != nil:
			n.finish(x, StateCanceled, "You cancelled this transfer. Partial data is kept so it can be resumed.", false)
		case errors.As(err, &ce):
			n.finish(x, StateCanceled, ce.Error()+". Partial data is kept so it can be resumed.", false)
		default:
			n.finish(x, StateFailed, friendly(err)+". Partial data is kept so the sender can resume.", false)
		}
		return
	}
	n.mu.Lock()
	x.view.Saved = saved
	n.mu.Unlock()
	n.finish(x, StateDone, "", false)
}

func (n *Node) clearDecision(x *xfer) {
	n.mu.Lock()
	x.decision = nil
	n.mu.Unlock()
}
