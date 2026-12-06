// Package node is lanbeam's engine: it listens for devices, pairs with them and moves files and text.
package node

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/rrachitp/lanbeam/internal/discovery"
	"github.com/rrachitp/lanbeam/internal/identity"
	"github.com/rrachitp/lanbeam/internal/secure"
	"github.com/rrachitp/lanbeam/internal/settings"
	"github.com/rrachitp/lanbeam/internal/transfer"
	"github.com/rrachitp/lanbeam/internal/trust"
)

// Options configure a Node.
type Options struct {
	ConfigDir       string
	Discovery       bool
	OnChange        func()
	OnText          func(TextItem)
	DecisionTimeout time.Duration
	HandshakeTime   time.Duration
	ListenAddr      string
	DownloadDir     string
}

// Node is a running lanbeam instance.
type Node struct {
	opts     Options
	ident    *identity.Identity
	settings *settings.Store
	trust    *trust.Store
	history  *historyStore

	mu        sync.Mutex
	peers     map[string]*peer
	transfers map[string]*xfer
	order     []string
	pairings  map[string]*pairState
	texts     []TextItem
	notices   []string
	listener  net.Listener
	port      int

	ctx         context.Context
	cancel      context.CancelFunc
	discCancel  context.CancelFunc
	inbound     chan struct{}
	wg          sync.WaitGroup
	speedTicker *time.Ticker
	sessionAuto bool
}

type peer struct {
	id       string
	name     string
	addrs    []string
	port     int
	lastSeen time.Time
	manual   bool
}

type xfer struct {
	view     TransferView
	sources  []transfer.Source
	decision chan bool
	cancel   context.CancelFunc
	conn     *secure.Conn
	lastDone int64
}

type pairState struct {
	view     PairingView
	key      []byte
	decision chan bool
	conn     *secure.Conn
}

const onlineWindow = 12 * time.Second

// New loads identity, settings and paired devices from opts.ConfigDir.
func New(opts Options) (*Node, error) {
	if opts.DecisionTimeout == 0 {
		opts.DecisionTimeout = 2 * time.Minute
	}
	if opts.HandshakeTime == 0 {
		opts.HandshakeTime = 10 * time.Second
	}
	if err := os.MkdirAll(opts.ConfigDir, 0o700); err != nil {
		return nil, err
	}
	ident, err := identity.LoadOrCreate(filepath.Join(opts.ConfigDir, "device.key"))
	if err != nil {
		return nil, err
	}
	ts, err := trust.Open(filepath.Join(opts.ConfigDir, "paired.json"))
	if err != nil {
		return nil, fmt.Errorf("paired devices file is unreadable: %w", err)
	}
	n := &Node{
		opts:      opts,
		ident:     ident,
		settings:  settings.Open(filepath.Join(opts.ConfigDir, "settings.json")),
		trust:     ts,
		history:   openHistory(filepath.Join(opts.ConfigDir, "history.json")),
		peers:     map[string]*peer{},
		transfers: map[string]*xfer{},
		pairings:  map[string]*pairState{},
		inbound:   make(chan struct{}, 8),
	}
	for _, v := range n.history.list() {
		n.transfers[v.ID] = &xfer{view: v}
		n.order = append(n.order, v.ID)
	}
	return n, nil
}

// Identity returns this device's identity.
func (n *Node) Identity() *identity.Identity { return n.ident }

// Start begins listening and, if enabled, discovery.
func (n *Node) Start(ctx context.Context) error {
	n.ctx, n.cancel = context.WithCancel(ctx)
	if err := n.listen(); err != nil {
		return err
	}
	n.restartDiscovery()
	n.speedTicker = time.NewTicker(time.Second)
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		for {
			select {
			case <-n.ctx.Done():
				return
			case <-n.speedTicker.C:
				n.tick()
			}
		}
	}()
	return nil
}

// Stop closes the listener and cancels all work.
func (n *Node) Stop() {
	if n.cancel == nil {
		return
	}
	n.cancel()
	n.mu.Lock()
	if n.listener != nil {
		_ = n.listener.Close()
	}
	for _, x := range n.transfers {
		if x.cancel != nil {
			x.cancel()
		}
	}
	for _, p := range n.pairings {
		if p.conn != nil {
			_ = p.conn.Close()
		}
	}
	n.mu.Unlock()
	n.speedTicker.Stop()
	n.wg.Wait()
}

// SetSessionAutoAccept accepts files from paired devices without asking until the node stops.
func (n *Node) SetSessionAutoAccept(on bool) {
	n.mu.Lock()
	n.sessionAuto = on
	n.mu.Unlock()
}

// Port returns the TCP port in use.
func (n *Node) Port() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.port
}

func (n *Node) listen() error {
	want := n.settings.Get().Port
	addr := ":" + strconv.Itoa(want)
	if n.opts.ListenAddr != "" {
		addr = n.opts.ListenAddr
	}
	l, err := net.Listen("tcp", addr) // #nosec G102 -- peers on the LAN must reach this port; every connection is authenticated
	if err != nil && n.opts.ListenAddr == "" {
		l, err = net.Listen("tcp", ":0") // #nosec G102 -- see above
		if err != nil {
			return err
		}
		n.notice(fmt.Sprintf("Port %d is in use, so lanbeam is using port %d for now.", want, l.Addr().(*net.TCPAddr).Port))
	}
	if err != nil {
		return err
	}
	n.mu.Lock()
	n.listener = l
	n.port = l.Addr().(*net.TCPAddr).Port
	n.mu.Unlock()
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			select {
			case n.inbound <- struct{}{}:
				n.wg.Add(1)
				go func() {
					defer n.wg.Done()
					defer func() { <-n.inbound }()
					n.handleInbound(c)
				}()
			default:
				_ = c.Close()
			}
		}
	}()
	return nil
}

func (n *Node) restartDiscovery() {
	n.mu.Lock()
	if n.discCancel != nil {
		n.discCancel()
		n.discCancel = nil
	}
	s := n.settings.Get()
	if !n.opts.Discovery || !s.Discoverable || n.ctx == nil {
		n.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(n.ctx)
	n.discCancel = cancel
	self := discovery.Peer{ID: n.ident.ID, Name: s.DeviceName, Port: n.port}
	n.mu.Unlock()
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		discovery.Run(ctx, self, n.sawPeer)
	}()
}

func (n *Node) sawPeer(p discovery.Peer) {
	n.mu.Lock()
	e, ok := n.peers[p.ID]
	if !ok {
		e = &peer{id: p.ID}
		n.peers[p.ID] = e
	}
	changed := !ok || e.name != p.Name || time.Since(e.lastSeen) > onlineWindow
	e.name = p.Name
	e.port = p.Port
	e.addrs = mergeAddrs(p.Addrs, e.addrs)
	e.lastSeen = time.Now()
	n.mu.Unlock()
	if changed {
		n.changed()
	}
}

func mergeAddrs(first, rest []string) []string {
	out := make([]string, 0, len(first)+len(rest))
	seen := map[string]bool{}
	for _, list := range [][]string{first, rest} {
		for _, a := range list {
			if !seen[a] && len(out) < 8 {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}

func (n *Node) tick() {
	n.mu.Lock()
	active := false
	for _, x := range n.transfers {
		if x.view.State != StateActive {
			continue
		}
		active = true
		delta := float64(x.view.DoneBytes - x.lastDone)
		x.lastDone = x.view.DoneBytes
		if x.view.BytesPerSec == 0 {
			x.view.BytesPerSec = delta
		} else {
			x.view.BytesPerSec = 0.6*x.view.BytesPerSec + 0.4*delta
		}
	}
	expired := false
	for _, p := range n.peers {
		if !p.manual && time.Since(p.lastSeen) > onlineWindow && time.Since(p.lastSeen) < onlineWindow+2*time.Second {
			expired = true
		}
	}
	n.mu.Unlock()
	if active || expired {
		n.changed()
	}
}

func (n *Node) changed() {
	if n.opts.OnChange != nil {
		n.opts.OnChange()
	}
}

func (n *Node) notice(msg string) {
	n.mu.Lock()
	n.notices = append(n.notices, msg)
	if len(n.notices) > 5 {
		n.notices = n.notices[len(n.notices)-5:]
	}
	n.mu.Unlock()
	n.changed()
}

// Snapshot returns the full UI state.
func (n *Node) Snapshot() State {
	s := n.settings.Get()
	trusted := map[string]trust.Device{}
	for _, d := range n.trust.List() {
		trusted[d.ID] = d
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	st := State{
		Self:     Self{ID: n.ident.ID, Fingerprint: identity.Fingerprint(n.ident.ID), Name: s.DeviceName, Port: n.port, Addrs: localAddrs()},
		Settings: s,
		Notices:  append([]string(nil), n.notices...),
		Texts:    append([]TextItem(nil), n.texts...),
	}
	ids := map[string]bool{}
	for id := range n.peers {
		ids[id] = true
	}
	for id := range trusted {
		ids[id] = true
	}
	for id := range ids {
		v := PeerView{ID: id, Fingerprint: identity.Fingerprint(id)}
		if d, ok := trusted[id]; ok {
			v.Name, v.Trusted, v.AutoAccept, v.LastSeen, v.PairedAt, v.Port = d.Name, true, d.AutoAccept, d.LastSeen, d.PairedAt, d.Port
			if d.Addr != "" {
				v.Addrs = []string{d.Addr}
			}
		}
		if p, ok := n.peers[id]; ok {
			v.Name, v.Port, v.Addrs = p.name, p.port, mergeAddrs(p.addrs, v.Addrs)
			v.Online = p.manual || time.Since(p.lastSeen) < onlineWindow
			if p.lastSeen.After(v.LastSeen) {
				v.LastSeen = p.lastSeen
			}
		}
		st.Peers = append(st.Peers, v)
	}
	sort.Slice(st.Peers, func(i, j int) bool {
		a, b := st.Peers[i], st.Peers[j]
		if a.Online != b.Online {
			return a.Online
		}
		if a.Trusted != b.Trusted {
			return a.Trusted
		}
		return a.Name < b.Name
	})
	for i := len(n.order) - 1; i >= 0; i-- {
		if x, ok := n.transfers[n.order[i]]; ok {
			st.Transfers = append(st.Transfers, x.view)
		}
	}
	for _, p := range n.pairings {
		st.Pairings = append(st.Pairings, p.view)
	}
	sort.Slice(st.Pairings, func(i, j int) bool { return st.Pairings[i].ID < st.Pairings[j].ID })
	return st
}

// Settings returns the current settings.
func (n *Node) Settings() settings.Settings { return n.settings.Get() }

// UpdateSettings validates and saves settings, restarting discovery or the listener when needed.
func (n *Node) UpdateSettings(v settings.Settings) (settings.Settings, error) {
	old := n.settings.Get()
	saved, err := n.settings.Set(v)
	if err != nil {
		return saved, err
	}
	if saved.Port != old.Port && n.ctx != nil {
		n.mu.Lock()
		l := n.listener
		n.mu.Unlock()
		if l != nil {
			_ = l.Close()
		}
		if err := n.listen(); err != nil {
			return saved, err
		}
	}
	if saved.DeviceName != old.DeviceName || saved.Discoverable != old.Discoverable || saved.Port != old.Port {
		n.restartDiscovery()
	}
	n.changed()
	return saved, nil
}

// SetAutoAccept toggles automatic acceptance of files from a paired device.
func (n *Node) SetAutoAccept(id string, on bool) error {
	err := n.trust.Update(id, func(d *trust.Device) { d.AutoAccept = on })
	n.changed()
	return err
}

// RenameDevice sets a local nickname for a paired device.
func (n *Node) RenameDevice(id, name string) error {
	err := n.trust.Update(id, func(d *trust.Device) { d.Name = name })
	n.changed()
	return err
}

// Forget removes a paired device.
func (n *Node) Forget(id string) error {
	err := n.trust.Remove(id)
	n.changed()
	return err
}

// DismissNotice removes a notice by index.
func (n *Node) DismissNotice(i int) {
	n.mu.Lock()
	if i >= 0 && i < len(n.notices) {
		n.notices = append(n.notices[:i], n.notices[i+1:]...)
	}
	n.mu.Unlock()
	n.changed()
}

// ClearHistory removes finished transfers and text snippets.
func (n *Node) ClearHistory() {
	n.mu.Lock()
	keep := n.order[:0]
	for _, id := range n.order {
		x := n.transfers[id]
		if x != nil && isFinished(x.view.State) {
			delete(n.transfers, id)
			continue
		}
		keep = append(keep, id)
	}
	n.order = keep
	n.texts = nil
	n.mu.Unlock()
	n.history.clear()
	n.changed()
}

// ClearPartials deletes incomplete downloads and returns the bytes freed.
func (n *Node) ClearPartials() (int64, error) {
	n.mu.Lock()
	for _, x := range n.transfers {
		if !x.view.Outgoing && x.view.State == StateActive {
			n.mu.Unlock()
			return 0, errors.New("wait for incoming transfers to finish first")
		}
	}
	n.mu.Unlock()
	dir := filepath.Join(n.settings.Get().DownloadDir, transfer.PartialDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var freed int64
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".part" {
			continue
		}
		if info, err := e.Info(); err == nil {
			freed += info.Size()
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
	return freed, nil
}

func isFinished(state string) bool {
	switch state {
	case StateDone, StateDeclined, StateCanceled, StateFailed:
		return true
	}
	return false
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func localAddrs() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}
