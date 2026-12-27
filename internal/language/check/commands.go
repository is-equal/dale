package check

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

func (b *body) run(s *syntax.Run, st state) (after state, ends bool) {
	call := b.command(&s.Command, st)
	b.stdin(s.Stdin, call, st)
	b.stdout(s, call, st)
	command := s.Command.Written()
	works := path{state: st.copy(), when: "if " + command + " works"}
	if s.Then != nil {
		works.state, works.ends = b.block(s.Then, works.state, surroundings{noExit: "run", output: outputSource{step: s}})
	}
	if s.OnError == nil {
		return st.merge(false, works)
	}
	return st.merge(false, works, b.onError(s.OnError, st, command, s))
}

func (b *body) onError(block *syntax.Block, st state, command string, step syntax.Step) path {
	if onlyPrints(block.Steps) {
		b.report(diagnostic.New(diagnostic.WarnOnlyPrints, b.wordIn(block.At, "on error")))
	}
	around := surroundings{noConfirm: "on error", noExit: "on error", exitCode: true, output: outputSource{step, true}}
	after, ends := b.block(block, st.copy(), around)
	return path{after, ends, "if " + command + " fails"}
}

// DoesWork tells whether a block starts a program or changes a file, and then lets the task go on.
func DoesWork(block *syntax.Block) bool {
	if len(block.Steps) == 0 {
		return false
	}
	if syntax.Ends(block.Steps[len(block.Steps)-1]) != syntax.NoEnding {
		return false
	}
	works := false
	walk(block.Steps, func(step syntax.Step) {
		// The other steps only keep a value, show or decide, and walk looks inside their blocks.
		//exhaustive:ignore
		switch s := step.(type) {
		case *syntax.Run, *syntax.Check, *syntax.Spawn:
			works = true
		case *syntax.Action:
			works = works || syntax.Changes(s.Form) && syntax.Changed(s) == nil
		}
	})
	return works
}

// IgnoresFailure tells whether an on error only prints, or ends with a return without a value. Any other step, such as
// fail, a new value or another command, handles the failure.
func IgnoresFailure(onError *syntax.Block) bool {
	last := len(onError.Steps) - 1
	if last < 0 {
		return false
	}
	if back, ok := onError.Steps[last].(*syntax.Return); ok && back.Value == nil {
		return last == 0 || onlyPrints(onError.Steps[:last])
	}
	return onlyPrints(onError.Steps)
}

func onlyPrints(steps []syntax.Step) bool {
	return len(steps) > 0 && !slices.ContainsFunc(steps, func(step syntax.Step) bool {
		_, isPrint := step.(*syntax.Print)
		return !isPrint
	})
}

func (b *body) reportNotForFunction(at diagnostic.Place, part string, call *Call) {
	b.report(diagnostic.New(diagnostic.NoStdinHere, at, part, call.Function.Decl.Name.Name+" is a function, and only a program takes it"))
}

func (b *body) stdout(s *syntax.Run, call *Call, st state) {
	if s.Stdout == nil {
		return
	}
	at := b.wordIn(s.Stdout.Place(), "stdout")
	if call != nil {
		b.reportNotForFunction(at, "stdout", call)
	} else if s.Quiet {
		b.report(diagnostic.New(diagnostic.NoStdinHere, at, "stdout", "quiet already hides the output"))
	}
	b.path(s.Stdout, st, "stdout file")
}

func (b *body) stdin(s *syntax.Stdin, call *Call, st state) {
	if s == nil {
		return
	}
	if call != nil {
		b.reportNotForFunction(s.At, "stdin", call)
	}
	if s.File {
		b.path(s.Value, st, "stdin file")
		return
	}
	b.takesPipe = s.Value
	b.value(s.Value, st, textType)
}

func (b *body) check(s *syntax.Check, st state) state {
	name := plainWord(s.Words[0])
	var call *Call
	if h, isValue := st.get(name); isValue && b.project.Function(name) == nil {
		b.use(h)
		b.report(diagnostic.New(diagnostic.CheckValue, s.Words[0].At, name))
	} else {
		call = b.command(&s.Command, st)
	}
	b.stdin(s.Stdin, call, st)
	if s.OnError == nil {
		return st
	}
	command := s.Command.Written()
	works := path{state: st, when: "if " + command + " works"}
	after, _ := st.merge(false, works, b.onError(s.OnError, st, command, s))
	return after
}

// command checks the words of a command. It gives nil if the command starts a program.
func (b *body) command(command *syntax.Command, st state) *Call {
	first := command.Words[0]
	name := plainWord(first)
	if command.Folder != nil {
		b.path(command.Folder, st, "in")
	}
	if function := b.project.Function(name); function != nil {
		if command.Folder != nil {
			b.report(diagnostic.New(diagnostic.FunctionNotProgram, first.At, name, "in", "the steps of a function choose their folder").
				WithNext(folderAsParam(name)))
		} else if b.here.inFolder && function.startsInRoot {
			b.report(diagnostic.New(diagnostic.WarnInFunction, first.At, name).WithNext(folderAsParam(name)))
		}
		call := &Call{Function: function}
		b.project.calls[command] = call
		b.callFunction(call, command.Words, st)
		return call
	}
	if b.project.LooksLikeATask(command, strings.TrimPrefix(b.scope, taskScope(""))) {
		b.report(diagnostic.New(diagnostic.WarnTask, first.At, name))
	}
	b.warnQuotedFunction(first)
	b.reportNotProgram(name, command.Words)
	b.reportShell(command.Words)
	for i, word := range command.Words {
		b.warnReady(word)
		typ := b.programWord(word, st, i == 0)
		if i == 0 && typ.List {
			b.report(diagnostic.New(diagnostic.WrongType, word.At, word.Raw, typ.String(), "the first word of a command is one program"))
		}
	}
	return nil
}

// folderAsParam says how a function works in a folder that the caller chooses.
func folderAsParam(function string) diagnostic.Text {
	return diagnostic.Say("give <function> a param for the folder, as in run <function> dir=web, and write in dir run … inside it", diagnostic.FromFile(function))
}

// startsInRoot is for the steps of a function. The check already looked at the functions that it calls, see functionOrder.
func (c *checker) startsInRoot(steps []syntax.Step) bool {
	return slices.ContainsFunc(steps, func(step syntax.Step) bool {
		if _, isIn := step.(*syntax.In); isIn {
			return false
		}
		inside := func(block *syntax.Block) bool { return c.startsInRoot(block.Steps) }
		inRoot := func(command *syntax.Command) bool {
			if called := c.project.Function(plainWord(command.Words[0])); called != nil {
				return called.startsInRoot
			}
			return command.Folder == nil
		}
		return slices.ContainsFunc(CommandsOf(step), inRoot) || slices.ContainsFunc(syntax.Blocks(step), inside)
	})
}

func (b *body) warnQuotedFunction(word syntax.Word) {
	name, constant := joinParts(word.Parts)
	if word.Spread != nil || !constant || b.project.Function(name) == nil {
		return
	}
	d := diagnostic.New(diagnostic.WarnFunction, word.At, name).
		Because("a name in quotes is always a program. Without quotes, run calls the function").Suggest(name)
	d.Message = name + " is also the name of a function"
	b.report(d)
}

// plainWord gives a word that has no quotes and no ${ }, or an empty text.
func plainWord(word syntax.Word) string {
	if word.Spread != nil || len(word.Parts) != 1 || word.Parts[0].Name != nil || word.Parts[0].Quoted {
		return ""
	}
	return word.Parts[0].Text
}

// warnReady looks at a whole word such as @root, because @ is common text in a word, as in user@host.
func (b *body) warnReady(word syntax.Word) {
	name := plainWord(word)
	since, ready := syntax.ReadyValue(name)
	if !ready {
		return
	}
	d := diagnostic.New(diagnostic.WarnReady, word.At, name)
	if name == pipe {
		d = d.Because("a program reads it from its input").Suggest("stdin @pipe")
	}
	if since > syntax.CurrentVersion {
		d = d.Because("the value " + name + " comes in version " + since.String()).Suggest("")
	}
	b.report(d)
}

// reportNotProgram finds the words of a shell and of dale that a person can take for a program.
func (b *body) reportNotProgram(name string, words []syntax.Word) {
	first := words[0].At
	switch {
	case name == "cd" && len(words) == 1:
		b.report(diagnostic.New(diagnostic.CdNoEffect, first))
	case name == "cd":
		b.report(diagnostic.New(diagnostic.CdNoEffect, through(first, words[1].At), strings.Trim(words[1].Raw, `"`)))
	case name == "quiet" && len(words) > 1:
		b.report(diagnostic.New(diagnostic.QuietOrder, first, words[1].Raw))
	}
}

// programWord checks an argument of a program. Only a call of a function or of a task takes name=${list...}.
func (b *body) programWord(word syntax.Word, st state, first bool) Type {
	if word.Spread != nil && len(word.Parts) > 0 {
		b.report(diagnostic.New(diagnostic.WholeArgument, word.Spread.At, word.Spread.Name))
	}
	return b.word(word, st, first)
}

// word checks an argument. The type is a list if the word is ${list...}, or a first word that is a list.
func (b *body) word(word syntax.Word, st state, first bool) Type {
	typ := textType
	if word.Spread != nil {
		typ = b.read(word.Spread, st, reading{})
		if !typ.List && !typ.unknown() {
			b.reportWrong(word.Spread, typ, "... opens a list")
		}
	}
	for _, part := range word.Parts {
		if part.Name == nil {
			continue
		}
		got := b.read(part.Name, st, reading{})
		typ = typ.hiddenLike(got)
		if got.List && first {
			return got
		}
		if got.List {
			b.report(diagnostic.New(diagnostic.ListAsOne, part.Name.At, part.Name.Name))
		}
	}
	if len(word.Parts) > 0 && word.Parts[0].Name == nil {
		if rest, found := afterTilde(word.Parts[0].Text, strings.Trim(word.Raw, `"`)); found {
			b.report(homeAdvice(diagnostic.New(diagnostic.WarnTilde, word.At, rest), rest))
		}
	}
	return typ
}

func (b *body) callFunction(call *Call, words []syntax.Word, st state) {
	name := call.Function.Decl.Name.Name
	var args []syntax.Argument
	var loose []syntax.Word
	for i, word := range words[1:] {
		if plainWord(word) == "--" {
			call.Rest = words[i+2:]
			break
		}
		arg, ok := argumentOf(word)
		if !ok {
			b.word(word, st, false)
			loose = append(loose, word)
			continue
		}
		args = append(args, arg)
	}
	for _, word := range call.Rest {
		b.programWord(word, st, false)
	}
	to := callee{name, functionScope(name), words[0].At, call.Function.Decl.Params}
	if len(loose) > 0 {
		b.reportLoose(to, loose)
		to.params = nil
		args = nil
	}
	call.Args = b.arguments(to, args, st)
}

// reportLoose gives one error for all the words of a call that are not name=value, because "x = a" has three.
func (b *body) reportLoose(to callee, loose []syntax.Word) {
	first := loose[0]
	d := diagnostic.New(diagnostic.CallParam, first.At, to.name, first.Raw).Because("a function takes name=value, and other words after --")
	if len(loose) == 1 && len(to.params) == 1 && !strings.HasPrefix(first.Raw, "-") {
		d = d.Suggest(to.params[0].Name.Name + "=" + first.Raw)
	}
	b.report(d)
}

// argumentOf cuts a word such as env=staging.
func argumentOf(word syntax.Word) (syntax.Argument, bool) {
	if len(word.Parts) == 0 || word.Parts[0].Name != nil || word.Parts[0].Quoted {
		return syntax.Argument{}, false
	}
	name, rest, found := strings.Cut(word.Parts[0].Text, "=")
	if !found || name == "" {
		return syntax.Argument{}, false
	}
	skip := len([]rune(name)) + 1
	value := word
	value.At.Column += skip
	value.At.Width = max(word.At.Width-skip, 0)
	value.Raw = strings.TrimPrefix(word.Raw, name+"=")
	value.Parts = slices.Clone(word.Parts[1:])
	if rest != "" {
		first := word.Parts[0]
		first.Text = rest
		first.At.Column += skip
		first.At.Width -= skip
		value.Parts = slices.Insert(value.Parts, 0, first)
	}
	at := word.At
	at.Width = skip - 1
	return syntax.Argument{Node: word.Node, Name: syntax.Name{Node: syntax.Node{At: at}, Name: name}, Value: value}, true
}

// callee is the task or the function that a line calls.
type callee struct {
	name   string
	scope  string
	at     diagnostic.Place
	params []*syntax.Param
}

// arguments checks the name=value of a call, and gives the value of each param that the call has.
func (b *body) arguments(to callee, args []syntax.Argument, st state) map[string]syntax.Word {
	values := map[string]syntax.Word{}
	var wrong []syntax.Argument
	for _, arg := range args {
		reads := b.outputReads
		typ := b.word(arg.Value, st, false)
		name := arg.Name.Name
		i := slices.IndexFunc(to.params, func(p *syntax.Param) bool { return p.Name.Name == name })
		if i < 0 {
			wrong = append(wrong, arg)
			continue
		}
		if _, twice := values[name]; twice {
			d := diagnostic.New(diagnostic.CallParam, arg.At, to.name, name)
			d.Message = name + " appears twice"
			b.report(d.Because("a call gives one value to each param"))
			continue
		}
		values[name] = arg.Value
		if typ.Secret {
			b.facts[fact{isSecret, to.scope, name}] = true
		}
		b.noteSecretOutput(reads, b.facts[fact{isSecret, to.scope, name}])
		b.warnLateSecret(onlyPart(arg.Value.Parts), st, b.facts[fact{isSecret, to.scope, name}])
		b.checkArgument(name, arg.Value, b.written(to.params[i].Type), typ)
	}
	b.reportParams(to, wrong, values)
	return values
}

// reportParams reports the names that the call has too many, or the ones that it needs. With both, the wrong name
// is the likely mistake, and it gives one error.
func (b *body) reportParams(to callee, wrong []syntax.Argument, values map[string]syntax.Word) {
	var free, needed []string
	for _, param := range to.params {
		if _, given := values[param.Name.Name]; given {
			continue
		}
		free = append(free, param.Name.Name)
		if param.Default == nil {
			needed = append(needed, param.Name.Name)
		}
	}
	for _, arg := range wrong {
		near := diagnostic.Nearest(arg.Name.Name, free)
		if near == "" && len(needed) == 1 && len(wrong) == 1 {
			near = needed[0]
		}
		b.report(diagnostic.New(diagnostic.CallParam, arg.Name.At, to.name, arg.Name.Name, near))
	}
	if len(wrong) > 0 {
		return
	}
	for _, name := range needed {
		d := diagnostic.New(diagnostic.CallParam, to.at, to.name, name)
		d.Message = to.name + " needs the param " + name
		b.report(d.Because(name + " has no default"))
	}
}

func (b *body) checkArgument(name string, word syntax.Word, param, got Type) {
	if word.Spread != nil && !param.List && !param.unknown() {
		b.report(diagnostic.New(diagnostic.WrongType, word.At, word.Spread.Name, got.String(), name+" takes one value"))
		return
	}
	if !param.takes(word) {
		b.report(notAValueOf(word.At, word.Raw, name, param))
	}
}

// takes tells whether a param of this type can get a word. Only the plan or the run knows the value of a name.
func (t Type) takes(word syntax.Word) bool {
	if word.Spread != nil {
		return t.List || t.unknown()
	}
	text, constant := joinParts(word.Parts)
	return !constant || itemOf(t).reads(text)
}

func (b *body) needsCall(task *Task, needs *syntax.Needs, call *syntax.Call, st state) {
	name := call.Task.Name
	target := b.project.Task(name)
	if target == nil {
		for _, arg := range call.Args {
			b.word(arg.Value, st, false)
		}
		b.reportNoTask(call, task)
		return
	}
	if !slices.Contains(task.Needs, target) {
		task.Needs = append(task.Needs, target)
	}
	given := b.arguments(callee{name, taskScope(name), call.Task.At, target.Decl.Params}, call.Args, st)
	b.warnDefault(task, needs, call, target, given)
}

// warnDefault looks at a param that both tasks have and the call leaves out, because the person can think that
// dale passes it.
func (b *body) warnDefault(task *Task, needs *syntax.Needs, call *syntax.Call, target *Task, given map[string]syntax.Word) {
	for _, param := range target.Decl.Params {
		name := param.Name.Name
		same := slices.IndexFunc(task.Params, func(v Variable) bool { return v.Name == name })
		if _, passed := given[name]; passed || same < 0 || param.Default == nil {
			continue
		}
		value, line := b.raw(param.Default.Place()), callText(needs, call)+" "+name+"="
		pass := line + "${" + name + "}"
		if task.Params[same].Type.List {
			pass = line + "${" + name + "...}"
		}
		d := diagnostic.New(diagnostic.WarnDefault, call.Task.At, task.Decl.Name.Name, name, call.Task.Name, value, line+value, pass)
		if !fitsInCall(param) {
			d = d.Because(call.Task.Name + " uses its default, " + value)
		}
		b.report(d)
	}
}

func callText(needs *syntax.Needs, call *syntax.Call) string {
	text := call.Task.Name
	if !needs.Parallel {
		text = "needs " + text
	}
	for _, arg := range call.Args {
		text += " " + arg.Name.Name + "=" + arg.Value.Raw
	}
	return text
}

// fitsInCall tells whether a default means the same after name= in a call. A name in it can be a param of the
// other task.
func fitsInCall(param *syntax.Param) bool {
	// A list and nil, the other defaults, have no form after name= in a call.
	//exhaustive:ignore
	switch value := param.Default.(type) {
	case *syntax.Number, *syntax.Version, *syntax.YesNo:
		return true
	case *syntax.Name:
		return slices.ContainsFunc(param.Type.Options, func(option syntax.Name) bool { return option.Name == value.Name })
	case *syntax.Text:
		_, constant := joinParts(value.Parts)
		return constant && !value.Long
	}
	return false
}

func (b *body) reportNoTask(call *syntax.Call, from *Task) {
	name := call.Task.Name
	var names []string
	for _, task := range b.project.Tasks {
		names = append(names, task.Decl.Name.Name)
	}
	others := slices.DeleteFunc(slices.Clone(names), func(other string) bool { return other == from.Decl.Name.Name })
	d := diagnostic.New(diagnostic.NoTask, call.Task.At, name, diagnostic.Nearest(name, others))
	if b.project.Function(name) != nil {
		d = d.Because(name + " is a function, and run calls it").Suggest("")
	} else if d.Suggestion == "" && len(names) == 1 {
		d = d.Because("this file has only the task " + names[0])
	}
	b.report(d)
}
