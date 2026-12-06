package warp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Store persists accounts as a JSON file (0600) inside the data directory.
//
// The file is shared between the running service and CLI commands such as
// `lightwarp register` or `lightwarp import`, possibly run as root. Every
// change therefore happens under an exclusive file lock as read-modify-write
// on the latest file content (no lost updates), the file keeps the owner of
// the data directory (so `sudo lightwarp ...` cannot lock the service out),
// and readers pick up changes made by other processes.
type Store struct {
	dir   string
	path  string
	lock  string
	mu    sync.Mutex
	list  []*Account
	stamp fileStamp
}

// fileStamp identifies one version of the file. Every write is a rename of
// a new file, so the inode changes even when size and mtime collide.
type fileStamp struct {
	fi   os.FileInfo
	mod  time.Time
	size int64
}

func (a fileStamp) same(b fileStamp) bool {
	if a.fi == nil || b.fi == nil {
		return a.fi == nil && b.fi == nil
	}
	return os.SameFile(a.fi, b.fi) && a.mod.Equal(b.mod) && a.size == b.size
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
	s := &Store{
		dir:  dir,
		path: filepath.Join(dir, "accounts.json"),
		lock: filepath.Join(dir, ".accounts.lock"),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

// Path returns the backing file.
func (s *Store) Path() string { return s.path }

func stampOf(fi os.FileInfo) fileStamp { return fileStamp{fi: fi, mod: fi.ModTime(), size: fi.Size()} }

// loadLocked (re)reads the file. Caller holds s.mu.
func (s *Store) loadLocked() error {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.list, s.stamp = nil, fileStamp{}
		return nil
	}
	if err != nil {
		return err
	}
	var f storeFile
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	// A hand-edited file may hold "null" entries; they carry nothing, so
	// they are dropped (and disappear with the next write). Entries that
	// are present but unusable are kept, see Active and Invalid.
	list := f.Accounts[:0]
	for _, a := range f.Accounts {
		if a == nil {
			continue
		}
		a.normalize()
		list = append(list, a)
	}
	s.list = list
	if fi, err := os.Stat(s.path); err == nil {
		s.stamp = stampOf(fi)
	}
	return nil
}

// refreshLocked reloads when another process changed the file.
func (s *Store) refreshLocked() {
	fi, err := os.Stat(s.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if s.stamp.fi != nil {
			s.list, s.stamp = nil, fileStamp{}
		}
	case err == nil && !stampOf(fi).same(s.stamp):
		_ = s.loadLocked() // keep the last good list if the file is unreadable
	}
}

// All returns a snapshot of all stored accounts, including changes made by
// other processes since the last call.
func (s *Store) All() []*Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshLocked()
	out := make([]*Account, len(s.list))
	copy(out, s.list)
	return out
}

// Active returns the accounts that are enabled and valid.
func (s *Store) Active() []*Account {
	var out []*Account
	for _, a := range s.All() {
		if !a.Disabled && a.Validate() == nil {
			out = append(out, a)
		}
	}
	return out
}

// BadAccount is a stored entry that cannot be used.
type BadAccount struct {
	Index int // 1-based position in the file
	Short string
	Err   error
}

// Invalid lists the stored entries that Active leaves out because they are
// broken (missing keys or addresses).
func (s *Store) Invalid() []BadAccount {
	var out []BadAccount
	for i, a := range s.All() {
		if err := a.Validate(); err != nil {
			out = append(out, BadAccount{Index: i + 1, Short: shortSafe(a), Err: err})
		}
	}
	return out
}

func shortSafe(a *Account) string {
	if a.ID != "" || !a.PrivateKey.IsZero() {
		return a.Short()
	}
	return "?"
}

var errNilAccount = errors.New("nil account")

// Lookup returns the current stored version of the account with this key.
func (s *Store) Lookup(key Key) *Account {
	for _, a := range s.All() {
		if a.PrivateKey == key {
			return a
		}
	}
	return nil
}

// mutate applies fn to the freshest file content under the file lock and
// writes the result.
func (s *Store) mutate(fn func(list []*Account) []*Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := lockFile(s.lock, s.dir)
	if err != nil {
		return fmt.Errorf("lock %s: %w", s.lock, err)
	}
	defer unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	list := fn(s.list)
	if err := s.writeLocked(list); err != nil {
		return err
	}
	s.list = list
	return nil
}

func indexOf(list []*Account, key Key) int {
	for i, a := range list {
		if a.PrivateKey == key {
			return i
		}
	}
	return -1
}

// Add appends accounts. Accounts whose private key already exists are
// updated in place instead of duplicated.
func (s *Store) Add(accs ...*Account) error {
	for _, a := range accs {
		if a == nil {
			return errNilAccount
		}
	}
	return s.mutate(func(list []*Account) []*Account {
		for _, a := range accs {
			if i := indexOf(list, a.PrivateKey); i >= 0 {
				list[i] = a
			} else {
				list = append(list, a)
			}
		}
		return list
	})
}

// Update stores changed fields of an existing account (or adds it).
func (s *Store) Update(a *Account) error { return s.Add(a) }

// Remove deletes an account (matched by private key).
func (s *Store) Remove(a *Account) error {
	if a == nil {
		return errNilAccount
	}
	return s.mutate(func(list []*Account) []*Account {
		if i := indexOf(list, a.PrivateKey); i >= 0 {
			list = append(list[:i], list[i+1:]...)
		}
		return list
	})
}

// Replace swaps old for repl at the same position (keeps the slot order
// stable across restarts).
func (s *Store) Replace(old, repl *Account) error {
	if old == nil || repl == nil {
		return errNilAccount
	}
	return s.mutate(func(list []*Account) []*Account {
		i := indexOf(list, old.PrivateKey)
		if i < 0 {
			if j := indexOf(list, repl.PrivateKey); j >= 0 {
				list[j] = repl
				return list
			}
			return append(list, repl)
		}
		// Drop repl if it is already listed elsewhere (e.g. a spare).
		if j := indexOf(list, repl.PrivateKey); j >= 0 && j != i {
			list = append(list[:j], list[j+1:]...)
			if j < i {
				i--
			}
		}
		list[i] = repl
		return list
	})
}

// Swap puts repl at old's position and moves old to the end of the list,
// where it stays as a spare (used by unique_ip: old still works).
func (s *Store) Swap(old, repl *Account) error {
	if old == nil || repl == nil {
		return errNilAccount
	}
	return s.mutate(func(list []*Account) []*Account {
		if j := indexOf(list, repl.PrivateKey); j >= 0 {
			list = append(list[:j], list[j+1:]...)
		}
		i := indexOf(list, old.PrivateKey)
		if i < 0 {
			return append(list, repl)
		}
		cur := list[i]
		list[i] = repl
		return append(list, cur)
	})
}

// writeLocked writes atomically (temp file + fsync + rename) and keeps the
// ownership of the existing file or, for a new file, of the data directory.
func (s *Store) writeLocked(list []*Account) error {
	b, err := json.MarshalIndent(storeFile{Version: 1, Accounts: list}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp-" + strconv.Itoa(os.Getpid())
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	ref := s.path
	if _, err := os.Stat(ref); err != nil {
		ref = s.dir
	}
	matchOwner(tmp, ref)
	if err := os.Rename(tmp, s.path); err != nil {
		os.Remove(tmp)
		return err
	}
	syncDir(s.dir)
	if fi, err := os.Stat(s.path); err == nil {
		s.stamp = stampOf(fi)
	}
	return nil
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
		// An account without a device ID (imported from a WireGuard file)
		// goes by its public key, as Short shows it.
		id := a.ID
		if id == "" {
			id = a.PrivateKey.Public().String()
		}
		if id == ref || (len(ref) >= 4 && strings.HasPrefix(id, ref)) {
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
