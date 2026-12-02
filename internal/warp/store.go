package warp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store persists accounts as a JSON file (0600) inside the data directory.
type Store struct {
	path string
	mu   sync.Mutex
	list []*Account
}

type storeFile struct {
	Version  int        `json:"version"`
	Accounts []*Account `json:"accounts"`
}

// OpenStore loads (or creates) <dir>/accounts.json.
func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "accounts.json")}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f storeFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	s.list = f.Accounts
	return s, nil
}

// Path returns the backing file.
func (s *Store) Path() string { return s.path }

// All returns a snapshot of all stored accounts.
func (s *Store) All() []*Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Account, len(s.list))
	copy(out, s.list)
	return out
}

// Active returns accounts that are not disabled.
func (s *Store) Active() []*Account {
	var out []*Account
	for _, a := range s.All() {
		if !a.Disabled {
			out = append(out, a)
		}
	}
	return out
}

// Add appends accounts and saves. Accounts whose private key already exists
// are updated in place instead of duplicated.
func (s *Store) Add(accs ...*Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range accs {
		replaced := false
		for i, old := range s.list {
			if old.PrivateKey == a.PrivateKey {
				s.list[i] = a
				replaced = true
				break
			}
		}
		if !replaced {
			s.list = append(s.list, a)
		}
	}
	return s.saveLocked()
}

// Remove deletes an account (matched by private key) and saves.
func (s *Store) Remove(a *Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.list {
		if old.PrivateKey == a.PrivateKey {
			s.list = append(s.list[:i], s.list[i+1:]...)
			break
		}
	}
	return s.saveLocked()
}

// Replace swaps old for repl at the same position (keeps the slot order
// stable across restarts) and saves.
func (s *Store) Replace(old, repl *Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.list {
		if a.PrivateKey == old.PrivateKey {
			// Drop repl if it is already listed elsewhere (e.g. a spare).
			for j, b := range s.list {
				if j != i && b.PrivateKey == repl.PrivateKey {
					s.list = append(s.list[:j], s.list[j+1:]...)
					if j < i {
						i--
					}
					break
				}
			}
			s.list[i] = repl
			return s.saveLocked()
		}
	}
	s.list = append(s.list, repl)
	return s.saveLocked()
}

// Save writes the current state (after in-place edits of *Account values).
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(storeFile{Version: 1, Accounts: s.list}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Find resolves "3" (1-based index), a device id or an id prefix.
func (s *Store) Find(ref string) (*Account, int, error) {
	all := s.All()
	var idx int
	if _, err := fmt.Sscanf(ref, "%d", &idx); err == nil && fmt.Sprint(idx) == ref {
		if idx < 1 || idx > len(all) {
			return nil, 0, fmt.Errorf("no account #%d (have %d)", idx, len(all))
		}
		return all[idx-1], idx, nil
	}
	var found *Account
	pos := 0
	for i, a := range all {
		if a.ID == ref || (len(ref) >= 4 && len(a.ID) >= len(ref) && a.ID[:len(ref)] == ref) {
			if found != nil {
				return nil, 0, fmt.Errorf("%q matches more than one account", ref)
			}
			found, pos = a, i+1
		}
	}
	if found == nil {
		return nil, 0, fmt.Errorf("no account matches %q", ref)
	}
	return found, pos, nil
}
