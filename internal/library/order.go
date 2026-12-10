package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"sync"
)

// The leading dot keeps this out of the fs loader and syncedNameRe.
const orderIndexName = ".order.json"

// OrderStore persists the canonical image order as a JSON array sidecar in the
// images directory. Safe for concurrent use.
type OrderStore struct {
	root    *os.Root
	flushMu sync.Mutex
}

// LoadOrderStore reads the saved order from root; returns nil names when absent or corrupt.
func LoadOrderStore(log *slog.Logger, root *os.Root) (*OrderStore, []string, error) {
	s := &OrderStore{root: root}
	f, err := root.OpenFile(orderIndexName, os.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("library: open order index: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		log.Warn("library: read order index failed, ignoring", "err", err)
		return s, nil, nil
	}
	var names []string
	if err := json.Unmarshal(data, &names); err != nil {
		log.Warn("library: parse order index failed, ignoring", "err", err)
		return s, nil, nil
	}
	return s, names, nil
}

// Save writes the order durably through the images root.
func (s *OrderStore) Save(names []string) error {
	data, err := json.Marshal(names)
	if err != nil {
		return fmt.Errorf("library: marshal order index: %w", err)
	}
	return writeLocked(s.root, orderIndexName, &s.flushMu, data)
}

// writeLocked writes data to name, serialized by mu.
func writeLocked(root *os.Root, name string, mu *sync.Mutex, data []byte) error {
	mu.Lock()
	defer mu.Unlock()
	return WriteFile(root, name, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
