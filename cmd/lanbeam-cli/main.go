// Command lanbeam-cli sends and receives files from a terminal, sharing pairings with the desktop app.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/rrachitp/lanbeam/internal/node"
	"github.com/rrachitp/lanbeam/internal/settings"
)

var version = "dev"

const usage = `lanbeam-cli: encrypted file sharing on your local network.

Usage:
  lanbeam-cli id                          show this device's name and fingerprint
  lanbeam-cli peers [--seconds N]         list devices found on the network
  lanbeam-cli devices                     list paired devices
  lanbeam-cli pair TARGET                 pair with a device (both sides confirm a 6-digit code)
  lanbeam-cli send TARGET PATH...         send files or folders to a paired device
  lanbeam-cli text TARGET MESSAGE         send a text snippet to a paired device
  lanbeam-cli receive [--dir DIR] [--yes] wait for files, pairing requests and text (Ctrl+C to stop)

TARGET is a device name, its fingerprint (or the start of it), or an address like 192.168.1.20[:47613].
Global flag: --config DIR uses another settings folder (default: the desktop app's).
`

func main() {
	log.SetOutput(io.Discard)
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

type app struct {
	n       *node.Node
	out     io.Writer
	in      *bufio.Reader
	changed chan struct{}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	global := flag.NewFlagSet("lanbeam-cli", flag.ContinueOnError)
	global.SetOutput(stderr)
	configDir := global.String("config", "", "settings folder")
	showVersion := global.Bool("version", false, "print the version")
	global.Usage = func() { _, _ = fmt.Fprint(stderr, usage) }
	if err := global.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		_, _ = fmt.Fprintln(stdout, "lanbeam-cli", version)
		return 0
	}
	rest := global.Args()
	if len(rest) == 0 {
		global.Usage()
		return 2
	}
	dir := *configDir
	if dir == "" {
		var err error
		if dir, err = settings.ConfigDir(); err != nil {
			_, _ = fmt.Fprintln(stderr, "error:", err)
			return 1
		}
	}
	if err := dispatch(rest[0], rest[1:], dir, stdin, stdout, stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 2
		}
		_, _ = fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func dispatch(cmd string, args []string, dir string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	seconds := fs.Int("seconds", 5, "how long to look for devices")
	downloadDir := fs.String("dir", "", "folder for received files")
	yes := fs.Bool("yes", false, "accept files from paired devices without asking")
	if err := fs.Parse(args); err != nil {
		return err
	}
	args = fs.Args()
	need := map[string]int{"id": 0, "peers": 0, "devices": 0, "pair": 1, "send": 2, "text": 2, "receive": 0}
	min, ok := need[cmd]
	if !ok {
		return fmt.Errorf("unknown command %q (run without arguments for help)", cmd)
	}
	if len(args) < min {
		return fmt.Errorf("%s needs more arguments (run without arguments for help)", cmd)
	}
	a := &app{out: stdout, in: bufio.NewReader(stdin), changed: make(chan struct{}, 1)}
	n, err := node.New(node.Options{
		ConfigDir:   dir,
		Discovery:   cmd != "id" && cmd != "devices",
		ListenAddr:  listenAddr(cmd),
		DownloadDir: *downloadDir,
		OnChange: func() {
			select {
			case a.changed <- struct{}{}:
			default:
			}
		},
		OnText: func(t node.TextItem) { _, _ = fmt.Fprintf(stdout, "\nText from %s:\n%s\n", t.PeerName, t.Text) },
	})
	if err != nil {
		return err
	}
	a.n = n
	switch cmd {
	case "id":
		s := n.Snapshot().Self
		_, _ = fmt.Fprintf(stdout, "%s\nFingerprint: %s\n", s.Name, s.Fingerprint)
		return nil
	case "devices":
		return a.devices()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := n.Start(ctx); err != nil {
		return err
	}
	defer n.Stop()
	switch cmd {
	case "peers":
		return a.peers(ctx, time.Duration(*seconds)*time.Second)
	case "pair":
		return a.pair(ctx, args[0])
	case "send":
		return a.send(ctx, args[0], args[1:])
	case "text":
		return a.text(ctx, args[0], strings.Join(args[1:], " "))
	default:
		return a.receive(ctx, *yes)
	}
}

func listenAddr(cmd string) string {
	if cmd == "receive" {
		return ""
	}
	return ":0"
}

func (a *app) devices() error {
	list := a.n.Snapshot().Peers
	count := 0
	for _, p := range list {
		if !p.Trusted {
			continue
		}
		count++
		auto := ""
		if p.AutoAccept {
			auto = "  (auto-accept)"
		}
		_, _ = fmt.Fprintf(a.out, "%-24s %s%s\n", p.Name, p.Fingerprint, auto)
	}
	if count == 0 {
		_, _ = fmt.Fprintln(a.out, "No paired devices yet. Use: lanbeam-cli pair TARGET")
	}
	return nil
}

func (a *app) peers(ctx context.Context, d time.Duration) error {
	_, _ = fmt.Fprintf(a.out, "Looking for devices for %s...\n", d)
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
	found := 0
	for _, p := range a.n.Snapshot().Peers {
		if !p.Online {
			continue
		}
		found++
		state := "not paired"
		if p.Trusted {
			state = "paired"
		}
		_, _ = fmt.Fprintf(a.out, "%-24s %s  %-10s %s\n", p.Name, p.Fingerprint, state, strings.Join(p.Addrs, ", "))
	}
	if found == 0 {
		_, _ = fmt.Fprintln(a.out, "No devices found. Make sure lanbeam is open on the other device and both are on the same network.")
	}
	return nil
}

// resolve finds a device by address, fingerprint prefix or name.
func (a *app) resolve(ctx context.Context, target string) (node.PeerView, error) {
	if looksLikeAddress(target) {
		return a.n.AddByAddress(ctx, target)
	}
	want := strings.ToUpper(strings.ReplaceAll(target, "-", ""))
	deadline := time.Now().Add(6 * time.Second)
	for {
		var matches []node.PeerView
		for _, p := range a.n.Snapshot().Peers {
			if strings.EqualFold(p.Name, target) || (len(want) >= 4 && strings.HasPrefix(p.ID, want)) {
				matches = append(matches, p)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			return node.PeerView{}, fmt.Errorf("%q matches %d devices; use more of the fingerprint", target, len(matches))
		}
		if time.Now().After(deadline) {
			return node.PeerView{}, fmt.Errorf("no device called %q found", target)
		}
		select {
		case <-ctx.Done():
			return node.PeerView{}, ctx.Err()
		case <-a.changed:
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func looksLikeAddress(s string) bool {
	host := s
	if h, _, err := net.SplitHostPort(s); err == nil {
		host = h
	}
	return net.ParseIP(host) != nil || strings.HasSuffix(host, ".local") || strings.Contains(s, ":")
}

func (a *app) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-a.changed:
		return nil
	case <-time.After(250 * time.Millisecond):
		return nil
	}
}

func (a *app) ask(question string) bool {
	_, _ = fmt.Fprintf(a.out, "%s [y/N] ", question)
	line, _ := a.in.ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

func (a *app) pair(ctx context.Context, target string) error {
	p, err := a.resolve(ctx, target)
	if err != nil {
		return err
	}
	if p.Trusted {
		_, _ = fmt.Fprintf(a.out, "Already paired with %s.\n", p.Name)
		return nil
	}
	if err := a.n.Pair(p.ID); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(a.out, "Pairing with %s (%s)...\n", p.Name, p.Fingerprint)
	asked := map[string]bool{}
	for {
		st := a.n.Snapshot()
		for _, pv := range st.Pairings {
			if pv.PeerID != p.ID {
				continue
			}
			switch pv.State {
			case node.PairConfirm:
				if !asked[pv.ID] {
					asked[pv.ID] = true
					ok := a.ask(fmt.Sprintf("Code %s. Does %s show the same code?", pv.Code, pv.PeerName))
					_ = a.n.ConfirmPairing(pv.ID, ok)
				}
			case node.PairDone:
				_, _ = fmt.Fprintf(a.out, "Paired with %s.\n", pv.PeerName)
				return nil
			case node.PairFailed:
				return errors.New(pv.Error)
			}
		}
		for _, msg := range st.Notices {
			if strings.HasPrefix(msg, "Pairing failed") {
				return errors.New(msg)
			}
		}
		if err := a.wait(ctx); err != nil {
			return err
		}
	}
}

func (a *app) send(ctx context.Context, target string, paths []string) error {
	p, err := a.resolve(ctx, target)
	if err != nil {
		return err
	}
	id, err := a.n.SendFiles(p.ID, paths)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(a.out, "Waiting for %s to accept...\n", p.Name)
	last := ""
	for {
		var x node.TransferView
		for _, t := range a.n.Snapshot().Transfers {
			if t.ID == id {
				x = t
			}
		}
		line := progressLine(x)
		if line != last {
			_, _ = fmt.Fprintf(a.out, "\r%-70s", line)
			last = line
		}
		switch x.State {
		case node.StateDone:
			_, _ = fmt.Fprintln(a.out)
			return nil
		case node.StateDeclined, node.StateFailed, node.StateCanceled:
			_, _ = fmt.Fprintln(a.out)
			return errors.New(x.Error)
		}
		if err := a.wait(ctx); err != nil {
			_ = a.n.Cancel(id)
			return err
		}
	}
}

func progressLine(x node.TransferView) string {
	if x.State != node.StateActive || x.TotalBytes == 0 {
		return x.State
	}
	pct := float64(x.DoneBytes) * 100 / float64(x.TotalBytes)
	return fmt.Sprintf("%5.1f%%  %s of %s  %s/s", pct, humanBytes(x.DoneBytes), humanBytes(x.TotalBytes), humanBytes(int64(x.BytesPerSec)))
}

func humanBytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func (a *app) text(ctx context.Context, target, message string) error {
	p, err := a.resolve(ctx, target)
	if err != nil {
		return err
	}
	if err := a.n.SendText(p.ID, message); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(a.out, "Sent to %s.\n", p.Name)
	return nil
}

func (a *app) receive(ctx context.Context, yes bool) error {
	if yes {
		a.n.SetSessionAutoAccept(true)
	}
	st := a.n.Snapshot()
	_, _ = fmt.Fprintf(a.out, "%s is ready (fingerprint %s, port %d). Press Ctrl+C to stop.\n", st.Self.Name, st.Self.Fingerprint, st.Self.Port)
	var once sync.Map
	for {
		st = a.n.Snapshot()
		for _, pv := range st.Pairings {
			if pv.State == node.PairConfirm && pv.Incoming {
				if _, seen := once.LoadOrStore("pair"+pv.ID, true); !seen {
					ok := a.ask(fmt.Sprintf("\n%s (%s) wants to pair. Code %s. Does it match?", pv.PeerName, pv.Fingerprint, pv.Code))
					_ = a.n.ConfirmPairing(pv.ID, ok)
				}
			}
		}
		for _, x := range st.Transfers {
			if x.Outgoing {
				continue
			}
			key := x.ID + x.State
			if _, seen := once.LoadOrStore(key, true); seen {
				continue
			}
			switch x.State {
			case node.StateOffer:
				ok := a.ask(fmt.Sprintf("\n%s wants to send %d file(s), %s. Accept?", x.PeerName, x.FileCount, humanBytes(x.TotalBytes)))
				_ = a.n.Respond(x.ID, ok)
			case node.StateDone:
				_, _ = fmt.Fprintf(a.out, "Received %d file(s) from %s into %s\n", len(x.Saved), x.PeerName, x.Folder)
			case node.StateFailed, node.StateCanceled:
				_, _ = fmt.Fprintf(a.out, "Transfer from %s stopped: %s\n", x.PeerName, x.Error)
			}
		}
		if err := a.wait(ctx); err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}
	}
}
