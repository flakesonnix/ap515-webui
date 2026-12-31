// Package store persists the desired AP515 configuration and an
// append-only history of actions taken against the device.
//
// The store directory holds two files:
//
//   - desired.json: the last desired ap515.DesiredConfig. By design
//     DesiredConfig contains no secrets — placeholders and flags only
//     (real credentials live outside this file, e.g. in ap515.Secrets).
//   - history.jsonl: one JSON HistoryEntry per line, chronological.
//
// Files are written with 0600 permissions (and the directory with 0700)
// as defense in depth, even though desired.json is not expected to hold
// secrets by design.
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
)

// HistoryEntry is one recorded action against the device.
type HistoryEntry struct {
	Time    time.Time `json:"time"`
	Action  string    `json:"action"`
	OK      bool      `json:"ok"`
	Message string    `json:"message"`
	ESSIDs  []string  `json:"essids,omitempty"`
}

// Store persists files in a directory. The directory holds desired.json
// (no secrets — placeholders/flags only by design of ap515.DesiredConfig)
// and history.jsonl, written with 0600 permissions as defense in depth.
type Store struct {
	dir string
	mu  sync.Mutex
}

// New returns a Store rooted at dir. The directory is created lazily
// (0700) by SaveDesired and AppendHistory.
func New(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) desiredPath() string {
	return filepath.Join(s.dir, "desired.json")
}

func (s *Store) historyPath() string {
	return filepath.Join(s.dir, "history.jsonl")
}

// Desired reads <dir>/desired.json.
//
// If the file does not exist it returns (zero, false, nil). Corrupt
// JSON is an error. On success it returns (cfg, true, nil).
func (s *Store) Desired() (ap515.DesiredConfig, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var cfg ap515.DesiredConfig
	data, err := os.ReadFile(s.desiredPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, false, nil
		}
		return cfg, false, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ap515.DesiredConfig{}, false, fmt.Errorf("desired.json: %w", err)
	}
	return cfg, true, nil
}

// SaveDesired atomically writes cfg to <dir>/desired.json: the directory
// is created with 0700, JSON is marshaled with indentation, written to a
// temp file in the same directory (0600), renamed over desired.json, and
// the final file is chmodded to 0600.
func (s *Store) SaveDesired(cfg ap515.DesiredConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.dir, ".desired-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, s.desiredPath()); err != nil {
		return err
	}
	renamed = true
	return os.Chmod(s.desiredPath(), 0o600)
}

// AppendHistory appends e as one JSON line to <dir>/history.jsonl,
// creating the directory (0700) and file (0600) if needed. If e.Time is
// zero it is set to time.Now().UTC(). No fsync is performed.
func (s *Store) AppendHistory(e HistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	f, err := os.OpenFile(s.historyPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// History returns the last limit entries from <dir>/history.jsonl in
// chronological (file) order. A limit <= 0 means 100. A missing file
// yields an empty, non-nil slice. Blank lines are skipped; a corrupt
// line is an error naming its line number.
func (s *Store) History(limit int) ([]HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = 100
	}

	entries := make([]HistoryEntry, 0)
	f, err := os.Open(s.historyPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return entries, nil
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e HistoryEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("history.jsonl: line %d: %w", lineNo, err)
		}
		entries = append(entries, e)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	return entries, nil
}
