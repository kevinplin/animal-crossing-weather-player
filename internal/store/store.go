// Package store keeps the app's shared state (song tag overrides, playlist
// order and the weather location) in one small JSON file on disk.
//
// Every device that opens the app sees the same state. Writes go to a temp
// file that is then renamed over the old one, so a crash never leaves a
// half-written file behind.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Tags says when a song plays. A nil Hour means any hour; a nil Weather means
// any weather.
type Tags struct {
	Hour    *int    `json:"hour"`
	Weather *string `json:"weather"`
}

// Location is the place used for the live weather.
type Location struct {
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Name string  `json:"name"`
}

type state struct {
	Version   int             `json:"version"`
	Overrides map[string]Tags `json:"overrides"`
	Order     []string        `json:"order"`
	Location  *Location       `json:"location,omitempty"`
}

// Store is safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	st   state
}

// Open loads the state file at path, or starts empty if it does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path, st: state{Version: 1, Overrides: map[string]Tags{}}}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(b, &s.st); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if s.st.Overrides == nil {
		s.st.Overrides = map[string]Tags{}
	}
	s.st.Version = 1
	return s, nil
}

// Override returns the saved tags for a song, if any.
func (s *Store) Override(id string) (Tags, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.st.Overrides[id]
	return t, ok
}

// SetOverride saves the tags for a song.
func (s *Store) SetOverride(id string, t Tags) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.Overrides[id] = t
	return s.saveLocked()
}

// DeleteOverride removes the saved tags for a song.
func (s *Store) DeleteOverride(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.st.Overrides[id]; !ok {
		return nil
	}
	delete(s.st.Overrides, id)
	return s.saveLocked()
}

// Forget removes everything saved about a song (its tags and its place in the order).
func (s *Store) Forget(ids ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
		delete(s.st.Overrides, id)
	}
	kept := s.st.Order[:0]
	for _, id := range s.st.Order {
		if !drop[id] {
			kept = append(kept, id)
		}
	}
	s.st.Order = kept
	return s.saveLocked()
}

// Order returns the saved playlist order (song ids).
func (s *Store) Order() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.st.Order...)
}

// SetOrder saves a new playlist order. Ids from the old order that are not in
// the new one and not in known (for example songs on a folder that is not
// mounted right now) are kept at the end, so they get their place back later.
func (s *Store) SetOrder(order []string, known func(id string) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool, len(order))
	out := make([]string, 0, len(order))
	for _, id := range order {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range s.st.Order {
		if !seen[id] && !known(id) {
			seen[id] = true
			out = append(out, id)
		}
	}
	s.st.Order = out
	return s.saveLocked()
}

// Location returns the saved weather location, or nil.
func (s *Store) Location() *Location {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.Location == nil {
		return nil
	}
	l := *s.st.Location
	return &l
}

// SetLocation saves the weather location; nil clears it.
func (s *Store) SetLocation(l *Location) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.Location = l
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.st, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	f, err := os.CreateTemp(dir, ".state-*.json")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after a successful rename
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
