package state

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	"github.com/is-equal/dale/internal/sched"
)

// Ledger holds the claims of this dale in a file that it keeps locked while it lives.
type Ledger struct {
	store *Store
	own   *os.File
}

type claimsFile struct {
	Version int
	Claims  []sched.Claim
}

func (s *Store) Ledger() (*Ledger, error) {
	l := &Ledger{store: s}
	// Under the short lock, so that no other dale sees the file before it is locked.
	err := s.locked(func() error {
		f, err := openPrivate(filepath.Join(s.dir, "claims", rand.Text()))
		if err != nil {
			return err
		}
		l.own = f
		_, err = lockFile(f, false)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("open the claims: %w", err)
	}
	return l, nil
}

// Update gives fn the claims of all live dales, under the short lock. It keeps the returned
// claims that do not have Elsewhere.
func (l *Ledger) Update(fn func([]sched.Claim) []sched.Claim) error {
	return l.store.locked(func() error {
		claims, err := l.read()
		if err != nil {
			return fmt.Errorf("read the claims: %w", err)
		}
		mine := claimsFile{Version: version}
		for _, c := range fn(claims) {
			if !c.Elsewhere {
				mine.Claims = append(mine.Claims, c)
			}
		}
		if err := rewrite(l.own, mine); err != nil {
			return fmt.Errorf("write the claims: %w", err)
		}
		return nil
	})
}

func (l *Ledger) read() ([]sched.Claim, error) {
	dir := filepath.Dir(l.own.Name())
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var claims []sched.Claim
	for _, entry := range entries {
		if entry.Name() == filepath.Base(l.own.Name()) {
			var mine claimsFile
			if _, err := l.own.Seek(0, 0); err != nil {
				return nil, err
			}
			if decode(l.own, &mine) == nil {
				claims = append(claims, mine.Claims...)
			}
			continue
		}
		for _, c := range readOther(filepath.Join(dir, entry.Name())) {
			c.Elsewhere = true
			claims = append(claims, c)
		}
	}
	return claims, nil
}

// readOther gives the claims of another dale, and removes the file of a dead one.
func readOther(path string) []sched.Claim {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	dead, err := lockFile(f, false)
	var file claimsFile
	if err != nil || dead || decode(f, &file) != nil {
		file.Claims = nil
	}
	f.Close() // before the removal, because Windows keeps an open file
	if dead {
		os.Remove(path)
	}
	return file.Claims
}

func (l *Ledger) Close() error {
	return l.store.locked(func() error {
		if err := l.own.Close(); err != nil {
			return err
		}
		return os.Remove(l.own.Name())
	})
}
