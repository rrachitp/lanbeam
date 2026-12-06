package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/rrachitp/lanbeam/internal/node"
	"github.com/rrachitp/lanbeam/internal/osinfo"
	"github.com/rrachitp/lanbeam/internal/osopen"
	"github.com/rrachitp/lanbeam/internal/settings"
)

// AppInfo describes the running app to the frontend.
type AppInfo struct {
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Demo     bool   `json:"demo"`
	Error    string `json:"error,omitempty"`
}

// App holds the methods bound to the frontend.
type App struct {
	ctx      context.Context
	n        *node.Node
	startErr string

	emitMu    sync.Mutex
	emitTimer *time.Timer
}

func newApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	dir, err := settings.ConfigDir()
	if err == nil {
		a.n, err = node.New(node.Options{
			ConfigDir: dir,
			Discovery: true,
			OnChange:  a.scheduleEmit,
			OnText:    a.onText,
		})
	}
	if err == nil {
		err = a.n.Start(ctx)
	}
	if err != nil {
		a.startErr = err.Error()
	}
}

func (a *App) shutdown(context.Context) {
	if a.n != nil {
		a.n.Stop()
	}
}

func (a *App) scheduleEmit() {
	a.emitMu.Lock()
	defer a.emitMu.Unlock()
	if a.emitTimer != nil || a.ctx == nil {
		return
	}
	a.emitTimer = time.AfterFunc(100*time.Millisecond, func() {
		a.emitMu.Lock()
		a.emitTimer = nil
		a.emitMu.Unlock()
		if a.n != nil {
			runtime.EventsEmit(a.ctx, "state", a.n.Snapshot())
		}
	})
}

func (a *App) onText(t node.TextItem) {
	if a.n.Settings().CopyTextToClip {
		_ = runtime.ClipboardSetText(a.ctx, t.Text)
	}
	runtime.EventsEmit(a.ctx, "text", t)
}

var errNotRunning = errors.New("lanbeam's network engine is not running")

func (a *App) node() (*node.Node, error) {
	if a.n == nil {
		return nil, errNotRunning
	}
	return a.n, nil
}

// Info returns version and start-up status.
func (a *App) Info() AppInfo {
	return AppInfo{Version: version, Platform: goruntime.GOOS, Error: a.startErr}
}

// GetState returns a full snapshot.
func (a *App) GetState() node.State {
	n, err := a.node()
	if err != nil {
		return node.State{Settings: settings.Defaults()}
	}
	return n.Snapshot()
}

// GetOSSignals returns the system's theme and accessibility settings.
func (a *App) GetOSSignals() osinfo.Signals { return osinfo.Read() }

// SetTitleBarTheme makes the native title bar follow the app theme.
func (a *App) SetTitleBarTheme(dark bool) {
	if dark {
		runtime.WindowSetDarkTheme(a.ctx)
	} else {
		runtime.WindowSetLightTheme(a.ctx)
	}
}

// PickAndSend asks for files (or a folder) and sends them.
func (a *App) PickAndSend(peerID string, folder bool) (string, error) {
	n, err := a.node()
	if err != nil {
		return "", err
	}
	var paths []string
	if folder {
		dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder to send"})
		if err != nil || dir == "" {
			return "", err
		}
		paths = []string{dir}
	} else {
		paths, err = runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose files to send"})
		if err != nil || len(paths) == 0 {
			return "", err
		}
	}
	return n.SendFiles(peerID, paths)
}

// SendPaths sends files dropped on the window.
func (a *App) SendPaths(peerID string, paths []string) (string, error) {
	n, err := a.node()
	if err != nil {
		return "", err
	}
	return n.SendFiles(peerID, paths)
}

// SendText sends a text snippet.
func (a *App) SendText(peerID, text string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.SendText(peerID, text)
}

// ReadClipboard returns the clipboard text.
func (a *App) ReadClipboard() (string, error) { return runtime.ClipboardGetText(a.ctx) }

// CopyText puts text on the clipboard.
func (a *App) CopyText(text string) error { return runtime.ClipboardSetText(a.ctx, text) }

// Pair starts pairing with a device.
func (a *App) Pair(peerID string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.Pair(peerID)
}

// ConfirmPairing answers a pairing code check.
func (a *App) ConfirmPairing(id string, ok bool) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.ConfirmPairing(id, ok)
}

// DismissPairing hides a finished pairing.
func (a *App) DismissPairing(id string) {
	if n, err := a.node(); err == nil {
		n.DismissPairing(id)
	}
}

// AddByAddress finds a device by IP address.
func (a *App) AddByAddress(address string) (node.PeerView, error) {
	n, err := a.node()
	if err != nil {
		return node.PeerView{}, err
	}
	return n.AddByAddress(a.ctx, address)
}

// Respond accepts or declines an incoming offer.
func (a *App) Respond(id string, accept bool) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.Respond(id, accept)
}

// Cancel stops a transfer.
func (a *App) Cancel(id string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.Cancel(id)
}

// Resume restarts an interrupted outgoing transfer.
func (a *App) Resume(id string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.Resume(id)
}

// Forget removes a paired device.
func (a *App) Forget(id string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.Forget(id)
}

// SetAutoAccept changes whether files from a device are saved without asking.
func (a *App) SetAutoAccept(id string, on bool) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.SetAutoAccept(id, on)
}

// RenameDevice sets a local name for a paired device.
func (a *App) RenameDevice(id, name string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	return n.RenameDevice(id, name)
}

// SaveSettings validates and stores settings. Appearance is kept as is.
func (a *App) SaveSettings(s settings.Settings) (settings.Settings, error) {
	n, err := a.node()
	if err != nil {
		return s, err
	}
	s.Appearance = n.Settings().Appearance
	return n.UpdateSettings(s)
}

// SaveAppearance stores the frontend's theme preferences.
func (a *App) SaveAppearance(raw string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	if len(raw) > 4096 || !json.Valid([]byte(raw)) {
		return errors.New("invalid appearance settings")
	}
	s := n.Settings()
	s.Appearance = json.RawMessage(raw)
	_, err = n.UpdateSettings(s)
	return err
}

// PickDownloadDir asks for a new download folder.
func (a *App) PickDownloadDir() (string, error) {
	n, err := a.node()
	if err != nil {
		return "", err
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Save received files to", DefaultDirectory: n.Settings().DownloadDir, CanCreateDirectories: true})
}

// OpenFolder shows the first saved file of a finished incoming transfer.
func (a *App) OpenFolder(transferID string) error {
	n, err := a.node()
	if err != nil {
		return err
	}
	for _, t := range n.Snapshot().Transfers {
		if t.ID != transferID || t.Folder == "" {
			continue
		}
		target := t.Folder
		if len(t.Saved) > 0 {
			target = filepath.Join(t.Folder, filepath.FromSlash(t.Saved[0]))
		}
		if !osopen.Inside(t.Folder, target) {
			return errors.New("invalid path")
		}
		return osopen.Reveal(target)
	}
	return errors.New("transfer not found")
}

// OpenDownloads opens the download folder.
func (a *App) OpenDownloads() error {
	n, err := a.node()
	if err != nil {
		return err
	}
	dir := n.Settings().DownloadDir
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	return osopen.Reveal(dir)
}

// ClearHistory removes finished transfers and text.
func (a *App) ClearHistory() {
	if n, err := a.node(); err == nil {
		n.ClearHistory()
	}
}

// ClearPartials deletes incomplete downloads.
func (a *App) ClearPartials() (int64, error) {
	n, err := a.node()
	if err != nil {
		return 0, err
	}
	return n.ClearPartials()
}

// DismissNotice removes a notice.
func (a *App) DismissNotice(i int) {
	if n, err := a.node(); err == nil {
		n.DismissNotice(i)
	}
}

func (a *App) focus(options.SecondInstanceData) {
	if a.ctx != nil {
		runtime.WindowUnminimise(a.ctx)
		runtime.WindowShow(a.ctx)
	}
}
