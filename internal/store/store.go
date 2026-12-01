// Package store persists the synced collection snapshot on local disk so the
// server can render immediately and survive a failed refresh.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"discogs-library/internal/discogs"
)

// Snapshot is one point-in-time capture of the collection.
type Snapshot struct {
	SyncedAt time.Time        `json:"synced_at"`
	Records  []discogs.Record `json:"records"`
}

// Store reads and writes a snapshot at a fixed path.
type Store struct {
	path string
}

// New returns a store backed by the file at path.
func New(path string) *Store {
	return &Store{path: path}
}

// Path is the backing cache file.
func (s *Store) Path() string {
	return s.path
}

// Load reads the snapshot. A missing file returns an error satisfying
// errors.Is(err, fs.ErrNotExist) so callers can detect a first run.
func (s *Store) Load() (*Snapshot, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return nil, err
	}

	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, fmt.Errorf("store: decode %s: %w", s.path, err)
	}
	if snap.Records == nil {
		snap.Records = []discogs.Record{}
	}
	return &snap, nil
}

// Save writes the snapshot atomically: a temporary file in the same directory
// is written and fsynced before being renamed over the cache, so an interrupted
// write can never truncate or corrupt the previous good snapshot.
func (s *Store) Save(snap *Snapshot) error {
	if snap == nil {
		return fmt.Errorf("store: refusing to save a nil snapshot")
	}
	if snap.Records == nil {
		snap.Records = []discogs.Record{}
	}

	data, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("store: encode snapshot: %w", err)
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("store: create cache directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".collection-*.tmp")
	if err != nil {
		return fmt.Errorf("store: create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o644); err != nil {
		return fmt.Errorf("store: set cache permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("store: write cache: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("store: flush cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("store: close cache: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("store: replace cache: %w", err)
	}
	committed = true

	return nil
}
