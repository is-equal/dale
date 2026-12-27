package check

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// optionNames has the names that dale uses after -- in the command line, without the reserved words, because no param
// can have one of those.
var optionNames = []string{"fmt", "dry-run", "env-file", "plain"}

// readyValue is what a name such as @root gives.
type readyValue struct {
	typ Type
	// holds says what it is, for the error of a line that creates it.
	holds string
}

var readyValues = map[string]readyValue{
	"@root":        {textType, "the project folder"},
	"@home":        {textType, "your home folder"},
	"@system":      {choiceOf("macos", "linux", "windows"), "the system of the computer"},
	"@system_arch": {architecture, "the processor of the computer"},
	// The list of names is open, because new systems appear.
	"@system_name":    {choiceOf(), "the name of the system"},
	"@system_version": {versionType, "the version of the system"},
	"@system_temp":    {textType, "the temporary folder of the system"},
	"@system_cache":   {textType, "the cache folder of this user"},
	"@args":           {listOf(textType), "the words after --"},
	"@output":         {textType, "the output of a command"},
	"@pipe":           {textType, "what comes through a pipe"},
	"@exit_code":      {numberType, "the exit code of a command"},
	"@status":         {numberType, "the code of the last answer of a server"},
}

var architecture = choiceOf(
	"amd64", "arm64", "x86", "armv5", "armv6", "armv7", "riscv64", "loong64", "ppc64", "ppc64le", "s390x",
	"mips", "mipsle", "mips64", "mips64le",
)

// collect puts the tasks and the functions of all files in the project.
func (c *checker) collect(files []*syntax.File) {
	type definition struct {
		kind string
		at   diagnostic.Place
	}
	taken, defined, locks := map[string]definition{}, map[string]string{}, map[string]string{}
	add := func(kind string, name syntax.Name) {
		if first, exists := taken[name.Name]; exists {
			c.report(diagnostic.New(diagnostic.NameTaken, name.At, kind, name.Name, fmt.Sprintf("%s:%d", first.at.File, first.at.Line), first.kind))
			return
		}
		taken[name.Name] = definition{kind, name.At}
		c.checkName(defined, kind, name)
	}
	for i, file := range files {
		if i > 0 && len(file.Includes) > 0 {
			c.report(diagnostic.New(diagnostic.IncludeInside, file.Includes[0].At))
		}
		for _, task := range file.Tasks {
			add("task", task.Name)
			if task.Lock != nil {
				c.checkName(locks, "lock", *task.Lock)
			}
			c.project.Tasks = append(c.project.Tasks, &Task{Decl: task})
		}
		for _, function := range file.Functions {
			add("function", function.Name)
			c.project.Functions = append(c.project.Functions, &Function{Decl: function})
		}
		includedFirst := files[(i+1)%len(files)]
		c.project.Top = append(c.project.Top, includedFirst.Top...)
	}
	for _, task := range slices.Backward(c.project.Tasks) {
		c.project.taskNamed[task.Decl.Name.Name] = task
	}
	for _, function := range slices.Backward(c.project.Functions) {
		c.project.functionNamed[function.Decl.Name.Name] = function
	}
}

// checkName finds a wrong name, and one that a person can take for another. seen has the first name of each group
// that is equal with - for _.
func (c *checker) checkName(seen map[string]string, kind string, name syntax.Name) {
	if !syntax.IsTaskName(name.Name) {
		c.report(diagnostic.New(diagnostic.BadName, name.At, name.Name, kind, syntax.TaskName(name.Name)).
			Because("use only lower-case letters, digits, - and _"))
		return
	}
	fold := strings.ReplaceAll(name.Name, "_", "-")
	if other, taken := seen[fold]; taken && other != name.Name {
		c.report(diagnostic.New(diagnostic.TooSimilar, name.At, name.Name, other))
		return
	}
	seen[fold] = name.Name
}

// create gives a name its first value in this place. It reports a name that nobody can create here.
func (b *body) create(st state, v *named, h holding) {
	v.scope = b.scope
	if b.facts[fact{isSecret, b.scope, v.name}] {
		v.typ.Secret = true
	}
	if strings.HasPrefix(v.name, "@") {
		b.reportReady(v, st)
	} else if v.role != EnvValue && !syntax.IsValueName(v.name) {
		// A program chooses the names of its variables, such as TF_VAR_region.
		b.report(diagnostic.New(diagnostic.BadName, v.at, v.name, roleName(v.role), b.rightName(v.name, st)))
	}
	if v.typ.Secret {
		b.hide(v)
	}
	h.value = v
	b.put(st, v.name, h)
	if _, seen := b.created[v.name]; !seen && v.role != EnvValue {
		b.created[v.name] = v
	}
}

// rightName gives a name that a value can have, such as web_port for webPort and app_version for Version.
func (b *body) rightName(name string, st state) string {
	return syntax.FreeName(syntax.ValueName(name), func(free string) bool { return b.isTaken(free, st) })
}

func (b *body) isTaken(name string, st state) bool {
	_, exists := st.get(name)
	_, isBelow := b.first[name]
	_, isDeclared := b.declared[name]
	return exists || isBelow || isDeclared
}

// holderOf gives a new name for the value that a variable gets, such as api_token for API_TOKEN.
func (b *body) holderOf(variable string, st state) string {
	name := cmp.Or(b.rightName(variable, st), "my_"+strings.ToLower(variable))
	for b.isTaken(name, st) {
		name = "my_" + name
	}
	return name
}

// reportReady refuses the name of a ready value, also of one that dale does not have.
func (b *body) reportReady(v *named, st state) {
	d := diagnostic.New(diagnostic.ReadyValue, v.at, v.name, roleName(v.role), b.rightName(v.name, st))
	if ready, exists := readyValues[v.name]; exists {
		d = d.Because("dale gives " + v.name + " " + ready.holds)
	}
	b.report(d)
}

// isFree reports a name that already exists where a param, a variable or the name of a for needs a new one.
func (b *body) isFree(st state, name syntax.Name, kind string) bool {
	h, taken := st.get(name.Name)
	if !taken {
		return true
	}
	if h.value.scope == "" && b.scope != "" {
		b.report(diagnostic.New(diagnostic.AtTop, name.At, name.Name))
		return false
	}
	at := h.value.at
	b.report(diagnostic.New(diagnostic.NameTaken, name.At, kind, name.Name, fmt.Sprintf("%s:%d", at.File, at.Line), roleName(h.value.role)))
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
	h, exists := st.get(name.Name)
	if !exists {
		if _, ready := syntax.ReadyValue(name.Name); ready {
			return b.readReady(name)
		}
		b.reportNoValue(name, st, how.bare)
		return b.mean(name, UnknownRole, unknownType, false)
	}
	b.use(h)
	if h.missing != "" {
		b.report(diagnostic.New(diagnostic.MaybeNoValue, name.At, name.Name).Because(h.missing))
		h.missing = ""
		st.set(name.Name, h)
	}
	typ := h.value.typ
	typ.CanBeNil = h.nilBecause != ""
	if typ.CanBeNil && !how.nilIsFine {
		b.report(diagnostic.New(diagnostic.CanBeNil, name.At, name.Name).Because(h.nilBecause + ". Ask first with if " + name.Name + " is nil"))
		h.nilBecause = ""
		st.set(name.Name, h)
	}
	return b.mean(name, h.value.role, typ, h.known)
}

// use counts a value as used, so that nothing reports it as never used.
func (b *body) use(h holding) {
	b.used[h.value.name] = true
	if h.value.scope == "" && !h.own {
		b.topUsed[h.value.name] = true
		b.reads[h.value.name] = true
	}
}

// hide makes a value secret in the whole task or function.
func (b *body) hide(v *named) {
	v.typ.Secret = true
	b.facts[fact{isSecret, b.scope, v.name}] = true
}

// mean records what a name stands for.
func (b *body) mean(name *syntax.Name, role Role, typ Type, known bool) Type {
	b.project.names[name] = Meaning{Role: role, Type: typ}
	return b.record(name, typ, known)
}

func (b *body) readReady(name *syntax.Name) Type {
	typ := b.mean(name, ReadyValue, readyValues[name.Name].typ, name.Name != "@output" && name.Name != "@exit_code" && name.Name != "@status" && name.Name != pipe)
	if since, _ := syntax.ReadyValue(name.Name); since > syntax.CurrentVersion {
		b.report(diagnostic.New(diagnostic.TooEarly, name.At, name.Name, since.String()))
	}
	if cause := b.whyNotHere(name.Name); cause != "" {
		b.report(diagnostic.New(diagnostic.NotHere, name.At, name.Name, cause))
		return typ
	}
	switch name.Name {
	case "@args":
		b.usesArgs = true
	case pipe:
		if b.takesPipe != name {
			b.report(diagnostic.New(diagnostic.PipeNeedsName, name.At))
		}
	case "@output":
		b.useOutput()
		if run, ok := b.here.output.step.(*syntax.Run); ok && run.Stdout != nil {
			b.report(diagnostic.New(diagnostic.StdoutOutput, name.At))
		}
	}
	return typ
}

func (b *body) useOutput() {
	b.outputReads++
	from := b.here.output
	use := b.project.outputs[from.step]
	use.Kept = true
	use.Handled = use.Handled || from.failed && !b.asks
	b.project.outputs[from.step] = use
}

// noteSecretOutput looks at a name that got a value. before is outputReads before that value.
func (b *body) noteSecretOutput(before int, isSecret bool) {
	if !isSecret || b.outputReads == before {
		return
	}
	use := b.project.outputs[b.here.output.step]
	use.Secret = true
	b.project.outputs[b.here.output.step] = use
}

func (b *body) whyNotHere(ready string) string {
	switch {
	case (ready == "@args" || ready == pipe) && b.scope == "":
		return "it exists only inside a task or a function"
	case ready == "@output" && b.here.output.step == nil:
		return "it exists only inside the { } of a command"
	case ready == "@output" && b.project.CallOf(CommandsOf(b.here.output.step)[0]) != nil:
		return "this command is a function, and only a program has output"
	case ready == "@exit_code" && !b.here.exitCode:
		return "it exists only inside on exit and on error"
	}
	return ""
}

func (b *body) reportNoValue(name *syntax.Name, st state, bare bool) {
	if b.unknowns[name.Name] {
		return
	}
	b.unknowns[name.Name] = true
	if decl := b.inBlock[name.Name]; decl != nil {
		b.report(EnvInBlock(decl))
		return
	}
	if d, elsewhere := b.valueElsewhere(name); elsewhere {
		b.used[name.Name] = true
		b.report(d)
		return
	}
	if calculation := calculationIn(name.Name, st); calculation != "" {
		d := diagnostic.New(diagnostic.NoValue, name.At, name.Name).Because("a calculation has a space on each side of its sign")
		if !syntax.Arrived(syntax.FormMath) {
			d = d.Because("a calculation comes in version " + syntax.Since(syntax.FormMath).String())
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
	if name.Name == "empty" && bare {
		b.report(diagnostic.New(diagnostic.TextNeedsQuotes, name.At, name.Name, `""`).Because("a text with nothing is \"\""))
		return
	}
	nearest := diagnostic.Nearest(name.Name, append(st.names(), syntax.ReadyValues(syntax.CurrentVersion)...))
	if nearest == "" && bare {
		d := diagnostic.New(diagnostic.TextNeedsQuotes, name.At, name.Name, `"`+name.Name+`"`)
		if syntax.IsReserved(name.Name) {
			d = d.Because("without quotes, " + name.Name + " is a word of dale")
		}
		b.report(d)
		return
	}
	if h, ok := st.get(nearest); ok {
		b.use(h)
	}
	b.report(diagnostic.New(diagnostic.NoValue, name.At, name.Name, nearest))
}

// valueElsewhere is the error of a name that gets a value, but in a line that this one cannot use.
func (b *body) valueElsewhere(name *syntax.Name) (d diagnostic.Problem, found bool) {
	d = diagnostic.New(diagnostic.NotYet, name.At, name.Name)
	if place, below := b.declared[name.Name]; below {
		return d.Because(fmt.Sprintf("line %d creates it", place.Line)), true
	}
	place, found := b.first[name.Name]
	if !found || b.inNeeds {
		return d, found
	}
	if place.Line >= name.At.Line {
		return d.Because(fmt.Sprintf("line %d gives it its first value", place.Line)), true
	}
	return diagnostic.New(diagnostic.NoValue, name.At, name.Name, "").
		Because(fmt.Sprintf("it exists only inside the block of line %d", place.Line)), true
}

// readyFor gives the ready value that a person wanted with root or @roots.
func readyFor(name string) (ready string, since syntax.LanguageVersion, found bool) {
	ready = "@" + name
	if strings.HasPrefix(name, "@") {
		ready = diagnostic.Nearest(name, syntax.ReadyValues(syntax.V04))
	}
	since, found = syntax.ReadyValue(ready)
	return ready, since, found
}

func (b *body) reportNoReady(name *syntax.Name, ready string, since syntax.LanguageVersion) {
	d := diagnostic.New(diagnostic.NoValue, name.At, name.Name, ready)
	if since > syntax.CurrentVersion {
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
		if h, ok := st.get(name[:i]); ok && h.value.typ.Kind == syntax.NumberType {
			return name[:i] + " - " + name[i+1:]
		}
	}
	return ""
}

// reportNeverUsed looks at the names that the task or the function created. Only a value that a step makes is an error,
// because it is almost always a wrong name, as in flgas = "--minify". A param or the name of a for that is left over
// changes nothing in what runs.
func (b *body) reportNeverUsed() {
	for name, v := range b.created {
		if b.used[name] || strings.HasPrefix(name, "@") {
			continue
		}
		switch {
		case v.role == ParamValue:
			b.report(diagnostic.New(diagnostic.WarnUnused, v.at, name))
		case v.fixed == nameOfFor:
			b.report(diagnostic.New(diagnostic.WarnUnused, v.at, name).
				Because("a step inside the for takes each item, as in print \"${" + name + "}\""))
		default:
			b.report(diagnostic.New(diagnostic.NeverUsed, v.at, name))
		}
	}
}
