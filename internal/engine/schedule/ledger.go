package schedule

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Ledger holds the claims of this dale in a file that it keeps locked while it lives. The first Update that gets the
// short lock makes the file, so a dale that another one stops at its start still shows its claims later.
type Ledger struct {
	store   *Store
	own     *os.File // nil before that
	written []Claim  // what own has
}

type claimsFile struct {
	Version int
	Claims  []Claim
}

func (s *Store) Ledger() *Ledger { return &Ledger{store: s} }

// open needs the short lock, so that no other dale sees the file before it is locked.
func (l *Ledger) open() error {
	if l.own != nil {
		return nil
	}
	f, err := openPrivate(filepath.Join(l.store.dir, "claims", rand.Text()))
	if err != nil {
		return err
	}
	if _, err := lockFile(f); err != nil {
		_ = f.Close()
		return err
	}
	l.own = f
	return nil
}

// Update gives fn the claims of all live dales, under the short lock. It keeps the returned
// claims that do not have Elsewhere. fn must not write to the screen, because a blocked screen would
// stop all the dales.
func (l *Ledger) Update(fn func([]Claim) []Claim) error {
	return l.store.locked(func() error {
		if err := l.open(); err != nil {
			return fmt.Errorf("open the claims: %w", err)
		}
		claims, err := l.read()
		if err != nil {
			return fmt.Errorf("read the claims: %w", err)
		}
		var mine []Claim
		for _, c := range fn(claims) {
			if !c.Elsewhere {
				mine = append(mine, c)
			}
		}
		if slices.Equal(mine, l.written) {
			return nil
		}
		if err := rewrite(l.own, claimsFile{version, mine}); err != nil {
			return fmt.Errorf("write the claims: %w", err)
		}
		l.written = mine
		return nil
	})
}

func (l *Ledger) read() ([]Claim, error) {
	dir := filepath.Dir(l.own.Name())
	entries, err := written(dir, isClaimsName)
	if err != nil {
		return nil, err
	}
	claims := slices.Clone(l.written)
	for _, entry := range entries {
		if entry.Name() == filepath.Base(l.own.Name()) {
			continue
		}
		for _, c := range readOther(filepath.Join(dir, entry.Name())) {
			c.Elsewhere = true
			claims = append(claims, c)
		}
	}
	return claims, nil
}

// isClaimsName tells whether rand.Text gave the name. A later Go can give longer ones.
func isClaimsName(name string) bool {
	return len(name) >= 26 && isOf(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567")
}

// readOther gives the claims of another dale, and removes the file of a dead one.
func readOther(path string) []Claim {
	if isPlainFile(path) != nil {
		return nil
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	dead, err := lockFile(f)
	var file claimsFile
	if err != nil || dead || decode(f, &file) != nil {
		file.Claims = nil
	}
	f.Close() // before the removal, because Windows keeps an open file
	if dead {
		_ = os.Remove(path) // the next reader tries again
	}
	return file.Claims
}

func (l *Ledger) Close() error {
	if l.own == nil {
		return nil
	}
	return l.store.locked(func() error {
		if err := l.own.Close(); err != nil {
			return err
		}
		return os.Remove(l.own.Name())
	})
}
