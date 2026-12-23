package check

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
)

// optionNames has the names that dale uses after -- in the command line. version is not here, because
// --version is only for dale alone.
var optionNames = []string{"help", "check", "fmt", "dry-run", "confirm", "env-file", "plain"}

// readyValues says what each ready value holds, for the error of a line that creates it.
var readyValues = map[string]string{
	"@root":           "the project folder",
	"@home":           "your home folder",
	"@system":         "the system of the computer",
	"@system_arch":    "the processor of the computer",
	"@system_name":    "the name of the system",
	"@system_version": "the version of the system",
	"@system_temp":    "the temporary folder of the system",
	"@system_cache":   "the cache folder of this user",
	"@args":           "the words after --",
	"@output":         "the output of a command",
	"@pipe":           "what comes through a pipe",
	"@exit_code":      "the exit code of a command",
}

// collect puts the tasks and the functions of all files in the project.
func (c *checker) collect(files []*syntax.File) {
	defined, locks := &similar{checker: c}, &similar{checker: c}
	kinds, places := map[string]string{}, map[string]diag.Place{}
	add := func(kind string, name syntax.Name) {
		if other, taken := kinds[name.Name]; taken {
			first := places[name.Name]
			c.report(diag.New(diag.NameTaken, name.At, kind, name.Name, fmt.Sprintf("%s:%d", first.File, first.Line), other))
			return
		}
		kinds[name.Name], places[name.Name] = kind, name.At
		defined.add(kind, name)
	}
	for i, file := range files {
		if i > 0 && len(file.Includes) > 0 {
			c.report(diag.New(diag.IncludeInside, file.Includes[0].At))
		}
		for _, task := range file.Tasks {
			add("task", task.Name)
			if task.Lock != nil {
				locks.add("lock", *task.Lock)
			}
			c.project.Tasks = append(c.project.Tasks, &Task{Decl: task})
		}
		for _, function := range file.Functions {
			add("function", function.Name)
			c.project.Functions = append(c.project.Functions, &Function{Decl: function})
		}
	}
	for _, file := range slices.Backward(files) {
		if file != files[0] {
			c.project.Top = append(slices.Clone(file.Top), c.project.Top...)
		}
	}
	if len(files) > 0 {
		c.project.Top = append(c.project.Top, files[0].Top...)
	}
}

// similar finds the tasks, or the locks, that a person can take one for the other.
type similar struct {
	*checker
	// folded has the first name of each group that is equal with - for _.
	folded map[string]string
}

func (s *similar) add(kind string, name syntax.Name) {
	if !lang.IsTaskName(name.Name) {
		s.report(diag.New(diag.BadName, name.At, name.Name, kind, lang.TaskName(name.Name)).
			Because("use only lower-case letters, digits, - and _"))
		return
	}
	if s.folded == nil {
		s.folded = map[string]string{}
	}
	fold := strings.ReplaceAll(name.Name, "_", "-")
	other, taken := s.folded[fold]
	if !taken {
		s.folded[fold] = name.Name
		return
	}
	if other != name.Name {
		s.report(diag.New(diag.TooSimilar, name.At, name.Name, other))
	}
}

// create gives a name its first value in this place. It reports a name that nobody can create here.
func (b *body) create(st state, v *value, h holding) {
	v.scope = b.scope
	if b.facts[fact{isSecret, b.scope, v.name}] {
		v.typ.Secret = true
	}
	isReady := strings.HasPrefix(v.name, "@")
	if isReady {
		b.reportReady(v)
	}
	// A program chooses the names of its variables, such as TF_VAR_region.
	if !isReady && v.role != EnvValue && !lang.IsValueName(v.name) {
		b.report(diag.New(diag.BadName, v.at, v.name, roleName(v.role), lang.ValueName(v.name)))
	}
	if v.typ.Secret {
		b.hide(v)
	}
	if h.nilBecause != "" {
		b.facts[fact{canBeNil, b.scope, v.name}] = true
	}
	b.changes++
	h.value, h.change = v, b.changes
	st[v.name] = h
	if _, seen := b.created[v.name]; !seen && v.role != EnvValue {
		b.created[v.name] = v.at
	}
}

// reportReady refuses the name of a ready value, also of one that dale does not have.
func (b *body) reportReady(v *value) {
	d := diag.New(diag.ReadyValue, v.at, v.name, roleName(v.role), lang.ValueName(v.name))
	if description, exists := readyValues[v.name]; exists {
		d = d.Because("dale gives " + v.name + " " + description)
	}
	b.report(d)
}

// isFree reports a name that already exists where a param, a variable or the name of a for needs a new one.
func (b *body) isFree(st state, name syntax.Name, kind string) bool {
	h, taken := st[name.Name]
	if !taken {
		return true
	}
	if h.value.scope == "" && b.scope != "" {
		b.report(diag.New(diag.AtTop, name.At, name.Name))
		return false
	}
	at := h.value.at
	b.report(diag.New(diag.NameTaken, name.At, kind, name.Name, fmt.Sprintf("%s:%d", at.File, at.Line), roleName(h.value.role)))
	return false
}

func roleName(role Role) string {
	switch role {
	case ParamValue:
		return "param"
	case EnvValue:
		return "variable"
	}
	return "value"
}

// reading says how a step reads a name.
type reading struct {
	// bare tells whether the name is not inside ${ }, so that a person could have wanted a text.
	bare bool
	// nilIsFine tells whether the step takes a value that can be nil.
	nilIsFine bool
}

// read gives the type of a name that a step uses, and reports a name that has no value here.
func (b *body) read(name *syntax.Name, st state, how reading) Type {
	h, exists := st[name.Name]
	if !exists {
		if _, ready := lang.ReadyValue(name.Name); ready {
			return b.readReady(name)
		}
		b.reportNoValue(name, st, how.bare)
		return b.mean(name, UnknownRole, unknownType, false)
	}
	b.use(h)
	if h.missing != "" {
		b.report(diag.New(diag.MaybeNoValue, name.At, name.Name).Because(h.missing))
		h.missing = ""
		st[name.Name] = h
	}
	typ := h.value.typ
	typ.CanBeNil = h.nilBecause != ""
	if typ.CanBeNil && !how.nilIsFine {
		b.report(diag.New(diag.CanBeNil, name.At, name.Name).Because(h.nilBecause + ". Ask first with if " + name.Name + " is nil"))
		h.nilBecause = ""
		st[name.Name] = h
	}
	return b.mean(name, h.value.role, typ, h.known)
}

// use counts a value as used, so that it is not an error of never-used.
func (b *body) use(h holding) {
	b.used[h.value.name] = true
	if h.value.scope == "" && !h.own {
		b.topUsed[h.value.name] = true
		b.reads[h.value.name] = true
	}
}

// hide makes a value secret in the whole task or function.
func (b *body) hide(v *value) {
	v.typ.Secret = true
	b.facts[fact{isSecret, b.scope, v.name}] = true
}

// mean records what a name stands for.
func (b *body) mean(name *syntax.Name, role Role, typ Type, known bool) Type {
	b.project.names[name] = Meaning{Role: role, Type: typ}
	b.project.types[name] = typ
	b.project.known[name] = known
	return typ
}

func readyType(name string) Type {
	switch name {
	case "@system":
		return Type{Kind: syntax.ChoiceType, Options: []string{"macos", "linux", "windows"}}
	case "@system_arch":
		return Type{Kind: syntax.ChoiceType, Options: []string{
			"amd64", "arm64", "x86", "armv5", "armv6", "armv7", "riscv64", "loong64", "ppc64", "ppc64le", "s390x",
			"mips", "mipsle", "mips64", "mips64le",
		}}
	case "@system_name":
		return Type{Kind: syntax.ChoiceType}
	case "@system_version":
		return versionType
	case "@exit_code":
		return numberType
	case "@args":
		return listOf(textType)
	}
	return textType
}

func (b *body) readReady(name *syntax.Name) Type {
	typ := b.mean(name, ReadyValue, readyType(name.Name), name.Name != "@output" && name.Name != "@exit_code" && name.Name != pipe)
	if since, _ := lang.ReadyValue(name.Name); since > lang.Current {
		b.report(diag.New(diag.TooEarly, name.At, name.Name, since.String()))
	}
	if cause := b.whyNotHere(name.Name); cause != "" {
		b.report(diag.New(diag.NotHere, name.At, name.Name, cause))
		return typ
	}
	switch name.Name {
	case "@args":
		b.usesArgs = true
	case pipe:
		if b.takesPipe != name {
			b.report(diag.New(diag.PipeNeedsName, name.At))
		}
	case "@output":
		b.project.outputs[b.here.output] = true
		if run, ok := b.here.output.(*syntax.Run); ok && run.Stdout != nil {
			b.report(diag.New(diag.StdoutOutput, name.At))
		}
	}
	return typ
}

func (b *body) whyNotHere(ready string) string {
	switch {
	case (ready == "@args" || ready == pipe) && b.scope == "":
		return "it exists only inside a task or a function"
	case ready == "@output" && b.here.output == nil:
		return "it exists only inside the { } of a command"
	case ready == "@output" && b.project.CallOf(commandOf(b.here.output)) != nil:
		return "this command is a function, and only a program has output"
	case ready == "@exit_code" && !b.here.exitCode:
		return "it exists only inside on exit and on error"
	}
	return ""
}

func commandOf(step syntax.Step) *syntax.Command {
	switch s := step.(type) {
	case *syntax.Run:
		return &s.Command
	case *syntax.Check:
		return &s.Command
	}
	return nil
}

func (b *body) reportNoValue(name *syntax.Name, st state, bare bool) {
	if b.unknowns[name.Name] {
		return
	}
	b.unknowns[name.Name] = true
	if place, below := b.declared[name.Name]; below {
		b.used[name.Name] = true
		b.report(diag.New(diag.NotYet, name.At, name.Name).Because(fmt.Sprintf("line %d creates it", place.Line)))
		return
	}
	place, later := b.first[name.Name]
	if later && b.inNeeds {
		b.used[name.Name] = true
		b.report(diag.New(diag.NotYet, name.At, name.Name))
		return
	}
	if later && place.Line >= name.At.Line {
		b.used[name.Name] = true
		b.report(diag.New(diag.NotYet, name.At, name.Name).Because(fmt.Sprintf("line %d gives it its first value", place.Line)))
		return
	}
	if later {
		b.used[name.Name] = true
		b.report(diag.New(diag.NoValue, name.At, name.Name, "").Because(fmt.Sprintf("it exists only inside the block of line %d", place.Line)))
		return
	}
	if calculation := calculationIn(name.Name, st); calculation != "" {
		d := diag.New(diag.NoValue, name.At, name.Name).Because("a calculation has a space on each side of its sign")
		if !lang.Arrived(lang.Math) {
			d = d.Because("a calculation comes in version " + lang.Since(lang.Math).String())
		} else if bare {
			d = d.Suggest(calculation)
		}
		b.report(d)
		return
	}
	if ready, since, found := readyFor(name.Name); found || strings.HasPrefix(name.Name, "@") {
		b.reportNoReady(name, ready, since)
		return
	}
	nearest := diag.Nearest(name.Name, append(slices.Sorted(maps.Keys(st)), lang.ReadyValues(lang.Current)...))
	if name.Name == "empty" && bare {
		b.report(diag.New(diag.TextNeedsQuotes, name.At, name.Name, `""`).Because("a text with nothing is \"\""))
		return
	}
	if nearest == "" && bare {
		b.report(diag.New(diag.TextNeedsQuotes, name.At, name.Name, `"`+name.Name+`"`))
		return
	}
	if h, ok := st[nearest]; ok {
		b.use(h)
	}
	b.report(diag.New(diag.NoValue, name.At, name.Name, nearest))
}

// readyFor gives the ready value that a person wanted with root or @roots.
func readyFor(name string) (ready string, since lang.Version, found bool) {
	ready = "@" + name
	if strings.HasPrefix(name, "@") {
		ready = diag.Nearest(name, lang.ReadyValues(lang.V04))
	}
	since, found = lang.ReadyValue(ready)
	return ready, since, found
}

func (b *body) reportNoReady(name *syntax.Name, ready string, since lang.Version) {
	d := diag.New(diag.NoValue, name.At, name.Name, ready)
	if since > lang.Current {
		d = d.Because(ready + " comes in version " + since.String()).Suggest("")
	} else if strings.HasPrefix(name.Name, "@") {
		d = d.Because("dale has no value with this name")
	} else {
		d = d.Because("the values that dale gives begin with @")
	}
	b.report(d)
}

// calculationIn gives "port - 1" for port-1, if port is a number, or "".
func calculationIn(name string, st state) string {
	for i := range name {
		if name[i] != '-' {
			continue
		}
		if h, ok := st[name[:i]]; ok && h.value.typ.Kind == syntax.NumberType {
			return name[:i] + " - " + name[i+1:]
		}
	}
	return ""
}

// reportNeverUsed looks at the names that the task or the function created.
func (b *body) reportNeverUsed() {
	for name, at := range b.created {
		if !b.used[name] && !strings.HasPrefix(name, "@") {
			b.report(diag.New(diag.NeverUsed, at, name, ""))
		}
	}
}
