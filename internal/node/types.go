package node

import (
	"time"

	"github.com/rrachitp/lanbeam/internal/settings"
)

// Transfer states.
const (
	StateWaiting  = "waiting"
	StateOffer    = "offer"
	StateActive   = "active"
	StateDone     = "done"
	StateDeclined = "declined"
	StateCanceled = "canceled"
	StateFailed   = "failed"
)

// Pairing states.
const (
	PairExchanging = "exchanging"
	PairConfirm    = "confirm"
	PairWaiting    = "waiting"
	PairDone       = "done"
	PairFailed     = "failed"
)

// Self describes this device.
type Self struct {
	ID          string   `json:"id"`
	Fingerprint string   `json:"fingerprint"`
	Name        string   `json:"name"`
	Port        int      `json:"port"`
	Addrs       []string `json:"addrs"`
}

// PeerView is a device shown in the UI: discovered, added by address, or paired.
type PeerView struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Fingerprint string    `json:"fingerprint"`
	Addrs       []string  `json:"addrs"`
	Port        int       `json:"port"`
	Online      bool      `json:"online"`
	Trusted     bool      `json:"trusted"`
	AutoAccept  bool      `json:"autoAccept"`
	LastSeen    time.Time `json:"lastSeen"`
	PairedAt    time.Time `json:"pairedAt"`
}

// FileView is one file of a transfer.
type FileView struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// TransferView is a transfer shown in the UI.
type TransferView struct {
	ID          string     `json:"id"`
	PeerID      string     `json:"peerId"`
	PeerName    string     `json:"peerName"`
	Outgoing    bool       `json:"outgoing"`
	Files       []FileView `json:"files"`
	FileCount   int        `json:"fileCount"`
	TotalBytes  int64      `json:"totalBytes"`
	DoneBytes   int64      `json:"doneBytes"`
	ResumedFrom int64      `json:"resumedFrom"`
	State       string     `json:"state"`
	Error       string     `json:"error,omitempty"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  time.Time  `json:"finishedAt,omitzero"`
	BytesPerSec float64    `json:"bytesPerSec"`
	Saved       []string   `json:"saved,omitempty"`
	Folder      string     `json:"folder,omitempty"`
	Resumable   bool       `json:"resumable"`
}

// PairingView is a pairing in progress.
type PairingView struct {
	ID          string `json:"id"`
	PeerID      string `json:"peerId"`
	PeerName    string `json:"peerName"`
	Fingerprint string `json:"fingerprint"`
	Code        string `json:"code"`
	Incoming    bool   `json:"incoming"`
	State       string `json:"state"`
	Error       string `json:"error,omitempty"`
}

// TextItem is a text snippet sent or received.
type TextItem struct {
	ID       string    `json:"id"`
	PeerID   string    `json:"peerId"`
	PeerName string    `json:"peerName"`
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
	Incoming bool      `json:"incoming"`
}

// State is a full snapshot for the UI.
type State struct {
	Self      Self              `json:"self"`
	Peers     []PeerView        `json:"peers"`
	Transfers []TransferView    `json:"transfers"`
	Pairings  []PairingView     `json:"pairings"`
	Texts     []TextItem        `json:"texts"`
	Settings  settings.Settings `json:"settings"`
	Notices   []string          `json:"notices"`
}

// MaxTextBytes limits text snippets.
const MaxTextBytes = 64 << 10
