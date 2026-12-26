package system

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
)

// Env is the environment that dale builds for the programs. It has the rules of one system: on
// Windows the case of a name does not count.
//
// The values are behind two pointers so that fmt never prints them, because they have secrets.
type Env struct{ ref **environment }

// environment shares its map with its clones until one of them changes it, because most tasks change nothing.
type environment struct {
	goos   string
	vars   map[string]Variable
	shared atomic.Bool // parallel tasks clone the same one
}

// own gives a map that no clone reads.
func (s *environment) own() map[string]Variable {
	if s.shared.Load() {
		s.vars = maps.Clone(s.vars)
		s.shared.Store(false)
	}
	return s.vars
}

type Variable struct{ Name, Value string }

// NewEnv takes the lines of os.Environ.
func NewEnv(goos string, lines []string) Env {
	state := &environment{goos: goos, vars: map[string]Variable{}}
	e := Env{ref: &state}
	for _, line := range lines {
		// Windows has names that start with "=", such as "=C:".
		if i := strings.Index(line[min(1, len(line)):], "="); i >= 0 {
			e.Set(line[:i+1], line[i+2:])
		}
	}
	return e
}

func (e Env) state() *environment { return *e.ref }

func (e Env) key(name string) string {
	if e.state().goos == "windows" {
		return strings.ToUpper(name)
	}
	return name
}

func (e Env) Lookup(name string) (string, bool) {
	v, ok := e.state().vars[e.key(name)]
	return v.Value, ok
}

func (e Env) get(name string) string {
	value, _ := e.Lookup(name)
	return value
}

func (e Env) Set(name, value string) {
	if before, ok := e.state().vars[e.key(name)]; ok {
		name = before.Name
	}
	e.state().own()[e.key(name)] = Variable{name, value}
}

func (e Env) Unset(name string) { delete(e.state().own(), e.key(name)) }

func (e Env) Clone() Env {
	e.state().shared.Store(true)
	state := &environment{goos: e.state().goos, vars: e.state().vars}
	state.shared.Store(true)
	return Env{ref: &state}
}

// Environ gives the lines for a program, in a fixed order.
func (e Env) Environ() []string {
	lines := make([]string, 0, len(e.state().vars))
	for _, v := range e.state().vars {
		lines = append(lines, v.Name+"="+v.Value)
	}
	slices.Sort(lines)
	return lines
}

func (e Env) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "environment") }
