package node

import (
	"encoding/json"
	"sync"

	"github.com/rrachitp/lanbeam/internal/atomicfile"
)

const maxHistory = 200

type historyStore struct {
	mu    sync.Mutex
	path  string
	items []TransferView
}

func openHistory(path string) *historyStore {
	h := &historyStore{path: path}
	if data, err := atomicfile.ReadLimited(path, 8<<20); err == nil {
		var items []TransferView
		if json.Unmarshal(data, &items) == nil {
			for _, v := range items {
				if v.ID != "" && isFinished(v.State) {
					v.Resumable = false
					h.items = append(h.items, v)
				}
			}
		}
	}
	if len(h.items) > maxHistory {
		h.items = h.items[len(h.items)-maxHistory:]
	}
	return h
}

func (h *historyStore) list() []TransferView {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]TransferView(nil), h.items...)
}

func (h *historyStore) add(v TransferView) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.items {
		if h.items[i].ID == v.ID {
			h.items = append(h.items[:i], h.items[i+1:]...)
			break
		}
	}
	h.items = append(h.items, v)
	if len(h.items) > maxHistory {
		h.items = h.items[len(h.items)-maxHistory:]
	}
	h.saveLocked()
}

func (h *historyStore) clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.items = nil
	h.saveLocked()
}

func (h *historyStore) saveLocked() {
	if data, err := json.Marshal(h.items); err == nil {
		_ = atomicfile.Write(h.path, data, 0o600)
	}
}
