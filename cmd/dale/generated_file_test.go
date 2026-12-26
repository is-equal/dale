package main

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
)

// outcome is how a step leaves the line after it.
type outcome int

const (
	goesOn outcome = iota
	returns
	fails
)

// model is what a task has to do. It leaves out the programs that only carry a secret.
type model struct {
	order []string // the ids of the programs
	code  int
	exits []func() int // the on exit of the body that runs, each with its code
}

func (m *model) fail(code int) outcome {
	m.code = code
	return fails
}

// body plays a task or a function. A failure of an on exit counts only if nothing failed before.
func (m *model) body(steps part) outcome {
	outside := m.exits
	m.exits = nil
	how := steps.play(m)
	for _, exit := range slices.Backward(m.exits) {
		if code := exit(); code != 0 && how != fails {
			how = m.fail(code)
		}
	}
	m.exits = outside
	return how
}

// part is some lines of the file and what they do in the model. The two are written together, so nothing here reads a file.
type part struct {
	lines []string
	play  func(*model) outcome
}

// harmless is a part that changes nothing in the model.
func harmless(lines ...string) part {
	return part{lines, func(*model) outcome { return goesOn }}
}

func inOrder(parts ...part) part {
	var all part
	for _, one := range parts {
		all.lines = append(all.lines, one.lines...)
	}
	all.play = func(m *model) outcome {
		for _, one := range parts {
			if how := one.play(m); how != goesOn {
				return how
			}
		}
		return goesOn
	}
	return all
}

// inside gives the lines of a block. The other part plays it.
func inside(head string, body part) []string {
	lines := []string{head + " {"}
	for _, line := range body.lines {
		lines = append(lines, "  "+line)
	}
	return append(lines, "}")
}

// writer makes one file. The same seed always gives the same file, the same call and the same secrets.
type writer struct {
	random *rand.Rand
	tasks  []string // the text of the file
	models map[string]*model
	names  []string // of the tasks, in the order of the plan
	env    []string
	args   []string
	pipe   string
	mints  map[string]string // the secret that each program mint gives, by its id. The one of the source has none
	count  int               // of the names and the ids

	task       string
	base       secretName // what the leaks of this body show
	isFunction bool
	depth      int
	noExit     bool // a block around takes no on exit
}

type secretName struct{ name, text string }

func writeFile(seed uint64) *writer {
	w := &writer{random: rand.New(rand.NewPCG(seed, 1)), models: map[string]*model{}, mints: map[string]string{}, args: []string{"a"}}
	source := secretSources[w.random.IntN(len(secretSources))]
	secret := w.secret()
	prefix := ""
	if strings.HasSuffix(source.env, " ") { // the task takes the secret out of one line
		secret, prefix = strings.ReplaceAll(secret, "\n", ""), " "
	}
	switch {
	case source.env != "":
		w.env = append(w.env, strings.TrimSuffix(source.env, prefix)+prefix+secret)
	case source.word != "":
		w.args = append(w.args, source.word+secret)
	case source.pipe != "":
		w.pipe = secret + source.pipe
	}
	w.mints[""] = secret
	header := []string{source.header}
	if w.chance(3) {
		other := w.secret()
		w.env = append(w.env, "OTHER="+other)
		for _, name := range []string{"b", "c"} {
			w.writeTask(name, secretName{"OTHER", other}, "env OTHER: secret")
		}
		header = append(header, inside("needs parallel", harmless("b", "c"))...)
	}
	w.writeTask("a", secretName{source.value, strings.TrimSpace(secret)}, append(header, source.line)...)
	w.tasks = append([]string{source.top}, w.tasks...)
	return w
}

func (w *writer) file() string { return strings.Join(w.tasks, "\n") }

func (w *writer) chance(of int) bool { return w.random.IntN(of) == 0 }

func (w *writer) fresh(prefix string) string {
	w.count++
	return fmt.Sprint(prefix, w.count)
}

// id is in the words of a program and in no other text, also not as a part of a longer id.
func (w *writer) id() string { return w.fresh(w.task) + "_" }

func (w *writer) writeTask(name string, base secretName, header ...string) {
	w.task, w.isFunction, w.names, w.models[name] = name, false, append(w.names, name), &model{}
	steps := w.body(base)
	header = slices.DeleteFunc(header, func(line string) bool { return line == "" })
	w.tasks = append(w.tasks, strings.Join(inside("task "+name, inOrder(harmless(header...), steps)), "\n")+"\n")
	if m := w.models[name]; m.body(steps) != fails {
		m.code = 0
	}
}

// body uses the secret in its first line, because a name without use is an error. It ends with a program, because an on
// exit cannot be the last step.
func (w *writer) body(base secretName) part {
	outside, depth, noExit := w.base, w.depth, w.noExit
	w.base, w.depth, w.noExit = base, 0, false
	parts := []part{harmless(fmt.Sprintf(`print "given ${%s}"`, base.name))}
	for range 2 + w.random.IntN(3) {
		if w.chance(5) {
			parts = append(parts, w.onExit())
		}
		parts = append(parts, w.step())
	}
	w.base, w.depth, w.noExit = outside, depth, noExit
	return inOrder(append(parts, w.works())...)
}

func (w *writer) block() part {
	w.depth++
	defer func() { w.depth-- }()
	parts := []part{w.step()}
	if !w.noExit && w.chance(4) {
		parts = append(parts, w.onExit())
	}
	if w.chance(2) {
		parts = append(parts, w.step())
	}
	return inOrder(append(parts, w.works())...)
}

// blockWithoutExit is for a for and an on error, which take no on exit at any depth.
func (w *writer) blockWithoutExit() part {
	before := w.noExit
	w.noExit = true
	defer func() { w.noExit = before }()
	return w.block()
}

// step chooses a leak half of the times. Deep in the file it writes only steps without a block.
func (w *writer) step() part {
	if w.chance(2) {
		return w.leak()
	}
	simple := []func() part{w.works, w.works, w.handled, w.breaks, w.leaves}
	if w.depth > 2 {
		return simple[w.random.IntN(len(simple))]()
	}
	kinds := append(simple, w.question, w.question, w.loop, w.folder, w.call, w.call)
	return kinds[w.random.IntN(len(kinds))]()
}

func (w *writer) works() part {
	id := w.id()
	return part{[]string{"run act works " + id}, func(m *model) outcome {
		m.order = append(m.order, id)
		return goesOn
	}}
}

func (w *writer) breaks() part {
	if !w.chance(4) { // most of the files go on
		return w.works()
	}
	id := w.id()
	return part{[]string{"quiet run act breaks " + id}, func(m *model) outcome {
		m.order = append(m.order, id)
		return m.fail(breaksCode)
	}}
}

func (w *writer) handled() part {
	id, block := w.id(), w.blockWithoutExit()
	return part{inside("quiet run act breaks "+id, part{lines: inside("on error", block)}), func(m *model) outcome {
		m.order = append(m.order, id)
		return block.play(m)
	}}
}

func (w *writer) onExit() part {
	id, words, code := w.id(), "works", 0
	if w.chance(4) {
		words, code = "breaks", breaksCode
	}
	return part{inside("on exit", harmless("quiet run act "+words+" "+id)), func(m *model) outcome {
		m.exits = append(m.exits, func() int {
			m.order = append(m.order, id)
			return code
		})
		return goesOn
	}}
}

// leaves starts a program that goes on after its parent ended.
func (w *writer) leaves() part {
	if runtime.GOOS == "windows" {
		return w.works()
	}
	id := w.id()
	return part{[]string{"run ./leave " + id}, func(m *model) outcome {
		m.order = append(m.order, id)
		return goesOn
	}}
}

// question writes an if. One of its sides can end the function or the task.
func (w *writer) question() part {
	questions := map[string]bool{
		`file "there" exists`: true, `file "missing" exists`: false, `not file "missing" exists`: true,
		`text ` + w.base.name + ` contains ":"`: strings.Contains(w.base.text, ":"),
	}
	texts := slices.Sorted(maps.Keys(questions))
	text := texts[w.random.IntN(len(texts))]
	yes, no := w.block(), harmless()
	switch {
	case w.isFunction && w.chance(3):
		yes = inOrder(yes, part{[]string{"return"}, func(*model) outcome { return returns }})
	case w.chance(6):
		yes = inOrder(yes, part{[]string{`fail "stops"`}, func(m *model) outcome { return m.fail(1) }})
	}
	lines := inside("if "+text, yes)
	if w.chance(2) {
		no = w.block()
		lines = append(lines[:len(lines)-1], inside("} else", no)...)
	}
	return part{lines, func(m *model) outcome {
		if questions[text] {
			return yes.play(m)
		}
		return no.play(m)
	}}
}

func (w *writer) loop() part {
	name, block := w.fresh("i"), w.blockWithoutExit()
	lines := inside("for "+name+` in ["one", "two"]`, inOrder(harmless("print "+name), block))
	return part{lines, inOrder(block, block).play}
}

func (w *writer) folder() part {
	block := w.block()
	return part{inside(`in "."`, block), block.play}
}

func (w *writer) call() part {
	if w.isFunction {
		return w.works()
	}
	name := w.fresh("f")
	w.isFunction = true
	steps := w.body(secretName{"given", w.base.text})
	w.isFunction = false
	function := inside("function "+name, inOrder(harmless("param given: secret"), steps))
	w.tasks = append(w.tasks, strings.Join(function, "\n")+"\n")
	lines, handled := []string{fmt.Sprintf("run %s given=${%s}", name, w.base.name)}, func(*model) outcome { return fails }
	if w.chance(2) {
		block := w.blockWithoutExit()
		lines, handled = inside(lines[0], part{lines: append([]string{"timeout 5m"}, inside("on error", block)...)}), block.play
	}
	return part{lines, func(m *model) outcome {
		if m.body(steps) == fails {
			return handled(m)
		}
		return goesOn
	}}
}

// The letters of the secrets are in no text of dale and of the file, so one of them in the output is a leak. The names
// of the tests are in the folder of the project, so they do not have them too.
const secretLetters = "QXZJжщ"

func (w *writer) secret() string {
	word := func(size int) string {
		letters := []rune(secretLetters)
		text := make([]rune, size)
		for i := range text {
			text[i] = letters[w.random.IntN(len(letters))]
		}
		return string(text)
	}
	shapes := []string{
		word(1), word(3), word(4), word(12), " " + word(3), word(2) + ":" + word(5) + ":" + word(4), word(5) + "\n" + word(3) + "\n" + word(6),
		word(3) + `"` + word(4), word(4) + `\` + word(3), word(4) + "\t" + word(2), word(6) + "/+&" + word(3),
		`{"key": "` + word(8) + `", "list": ["` + word(2) + `", 80]}`,
	}
	return shapes[w.random.IntN(len(shapes))]
}

// mark tells whether the file itself knows that a value is a secret. dale hides the text of an unmarked one too, but not a
// part of it, and not an answer about it.
type mark bool

const (
	unmarked mark = false
	marked   mark = true
)

// ways give the secret of the name FROM to the name TO.
var ways = []struct {
	lines string
	isFor bool
	needs mark
}{
	{lines: `TO = "` + around + `${FROM} w"`},
	{lines: "env TO = FROM"},
	{lines: "TO: secret = run act mint ID ${FROM}"},
	{lines: "LIST: list of secret = []\nMADE = run act mint ID ${FROM}\nlist LIST add MADE\nfor TO in LIST", isFor: true},
	{lines: "for TO in text FROM lines", isFor: true, needs: marked},
	{lines: "for TO in text FROM extract /[^: ]+/g", isFor: true, needs: marked},
	{lines: byProgram},
}

const (
	// around marks a text that is more than the secret, because dale does not promise to hide each encoding of it.
	around = "u "
	// byProgram loses the mark of a secret, because the file does not say that the output is one.
	byProgram = "TO = run act echo ID ${FROM}"
)

// leaks let the secret of the name FROM leave dale. The ones with a code end the task.
var leaks = []struct {
	lines string
	code  int
	needs mark
}{
	{"print FROM", 0, unmarked},
	{`print "p ${FROM}"`, 0, unmarked},
	{"TO = run act say ID ${FROM}\nprint TO", 0, unmarked},
	{"run act say ID ${FROM} {\n  print \"o ${@output}\"\n}", 0, unmarked},
	{"quiet run act cries ID ${FROM} {\n  on error {\n    print \"o ${@output}\"\n  }\n}", 0, unmarked},
	{"run act breaks ID ${FROM} {\n  on error {\n    print \"goes on\"\n  }\n}", 0, unmarked},
	{"check act say ID ${FROM} {\n  timeout 5m\n}", 0, unmarked},
	{"TO = text FROM contains \"zz\"\nprint \"" + answerOf + "${TO}\"", 0, marked},
	{`fail "no ${FROM}"`, 1, unmarked},
	{"quiet run act cries ID ${FROM}", breaksCode, unmarked},
	{"run act breaks ID ${FROM}", breaksCode, unmarked},
	{`in "${FROM}" run act never ID`, 2, unmarked},
	{"TO = file FROM read\nprint TO", 2, unmarked},
}

// answerOf comes before an answer about a secret, which is a secret too.
const answerOf = "answer="

func (w *writer) leak() part { return w.leakOf(w.base.name, w.random.IntN(3), marked) }

func (w *writer) leakOf(from string, more int, is mark) part {
	to := w.fresh("v")
	fill := func(lines string) []string {
		id := w.id()
		w.mints[id] = w.secret()
		text := strings.NewReplacer("FROM", from, "TO", to, "LIST", w.fresh("l"), "MADE", w.fresh("m"), "ID", id).Replace(lines)
		return strings.Split(text, "\n")
	}
	if more == 0 {
		one := leaks[w.random.IntN(len(leaks))]
		if one.needs == marked && is != marked {
			one = leaks[0]
		}
		if one.code == 0 {
			return harmless(fill(one.lines)...)
		}
		if !w.chance(3) { // most of the files go on
			return harmless("print " + from)
		}
		end := func(m *model) outcome { return m.fail(one.code) }
		return part{inside(`if not file "missing" exists`, part{lines: fill(one.lines)}), end}
	}
	way := ways[w.random.IntN(len(ways))]
	if way.needs == marked && is != marked {
		way = ways[0]
	}
	if way.lines == byProgram {
		is = unmarked
	}
	lines, next := fill(way.lines), w.leakOf(to, more-1, is)
	if !way.isFor {
		return inOrder(harmless(lines...), next)
	}
	last := len(lines) - 1
	return part{append(lines[:last:last], inside(lines[last], next)...), next.play}
}
