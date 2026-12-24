package terminal

import (
	"strings"
	"testing"
	"time"
)

// OpenVirtual gives a live screen on a terminal of the test, for the tests that import a package that
// imports this one. seen draws it, and gives its lines.
func OpenVirtual(t *testing.T, cols int) (screen Screen, seen func() []string) {
	term := newTerminal(t, cols, 24)
	l := newLive(term.device(), time.Now)
	return l, func() []string {
		l.turn()
		text := strings.TrimRight(term.text(), "\n")
		if text == "" {
			return nil
		}
		return strings.Split(text, "\n")
	}
}

// Up rounds as the screen does.
var Up = up
