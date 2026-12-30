package check

import (
	"slices"
	"strings"
	"unicode"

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
	if h, isValue := st.get(name); isValue && asksValue(s.Words) && b.project.Function(name) == nil {
		b.use(h)
		b.report(diagnostic.New(diagnostic.CheckValue, s.Words[0].At, name))
	} else {
		call = b.command(&s.Command, st)
	}
	if call != nil && call.Function.asks {
		b.reportAsks(s.Words[0].At, name, "check")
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

// asksValue tells whether the words of a check are a value alone or a question about one, such as ready is yes. With other
// words, a value can have the name of the program.
func asksValue(words []syntax.Word) bool {
	return len(words) == 1 || slices.Contains([]string{"is", "and", "or", "=", "==", "!="}, words[1].Raw)
}

// command checks the words of a command. It gives nil if the command starts a program.
func (b *body) command(command *syntax.Command, st state) *Call {
	first := command.Words[0]
	name := plainWord(first)
	if command.Folder != nil {
		b.path(command.Folder, st, "in")
	}
	if function := b.project.Function(name); function != nil {
		if function.asks && b.here.noConfirm != "" {
			b.reportAsks(first.At, name, b.here.noConfirm)
		}
		call := &Call{Function: function}
		b.project.calls[command] = call
		b.callFunction(call, command.Words, st)
		b.passVariables(function, st)
		return call
	}
	if b.project.LooksLikeATask(command, strings.TrimPrefix(b.scope, taskScope(""))) {
		b.report(diagnostic.New(diagnostic.WarnTask, first.At, name))
	}
	b.reportCallInOneWord(first)
	b.warnQuotedFunction(first)
	b.reportNotProgram(name, command.Words)
	b.reportShell(command.Words)
	for i, word := range command.Words {
		b.warnReady(word, i == 0)
		typ := b.programWord(word, st, i == 0)
		if i == 0 && typ.List {
			b.report(diagnostic.New(diagnostic.WrongType, word.At, word.Raw, typ.String(), "the first word of a command is one program"))
		}
	}
	return nil
}

// asks is for the steps of a function. The check already looked at the functions that it calls, see functionOrder.
func (c *checker) asks(steps []syntax.Step) bool {
	asks := slices.ContainsFunc(c.callsOf(steps), func(call edge[*Function]) bool { return call.to.asks })
	walk(steps, func(step syntax.Step) {
		_, isConfirm := step.(*syntax.Confirm)
		asks = asks || isConfirm
	})
	return asks
}

// reportAsks refuses the call of a function that asks a person, in a block that takes no confirm.
func (b *body) reportAsks(at diagnostic.Place, function, block string) {
	d := diagnostic.New(diagnostic.ConfirmPlace, at, block).
		WithMessage(diagnostic.Say("<name> asks with confirm, and confirm does not go inside <block>", diagnostic.FromFile(function), diagnostic.FromFile(block)))
	if block == "check" {
		d = d.Because("check repeats its command, so the same question could come many times")
	}
	b.report(d)
}

// reportCallInOneWord reports run login(token="x") and run login:x, where the name of a task or a function goes on in the
// same word. Without this error, the whole word is the name of a program, and dale shows the value wherever it names the
// program: in the plan, in an error and in the result. Without a secret, only a ( is an error, because a program can have
// a name such as build:all. The word is read as its parts, so an escape is the sign that it stands for, and a ${ } is a $.
// With a secret, the error shows no part of the line, because the raw word of the file can go on after the name, as with
// a letter of another alphabet: docs/language.md, section 2.5.
func (b *body) reportCallInOneWord(word syntax.Word) {
	written := leadingText(word)
	end := strings.IndexFunc(written, func(r rune) bool { return !syntax.IsWord("a"+string(r)) && !strings.ContainsRune("./", r) })
	if end < 0 {
		return
	}
	name, sign := written[:end], []rune(written[end:])[0]
	if b.project.Function(name) == nil && b.project.Task(name) == nil || sign != '(' && !b.project.takesSecret(name) {
		return
	}
	piece := string(sign)
	if unicode.IsSpace(sign) || !unicode.IsPrint(sign) {
		piece = "a call in quotes"
	}
	d := diagnostic.New(diagnostic.NotExpected, word.At, piece).Because("each value goes after the name of a call, as in run NAME param=value")
	if sign == '(' {
		d = d.Because("a call has no ( ). Each value goes after the name, as in run NAME param=value")
	}
	if b.project.takesSecret(name) {
		d = d.WithoutLine()
	}
	b.report(d)
}

// leadingText gives the text of a word up to its first ${ }, which becomes a $.
func leadingText(word syntax.Word) string {
	var text strings.Builder
	for _, part := range word.Parts {
		if part.Name != nil {
			text.WriteString("$")
			break
		}
		text.WriteString(part.Text)
	}
	if word.Spread != nil {
		text.WriteString("$")
	}
	return text.String()
}

func (b *body) warnQuotedFunction(word syntax.Word) {
	name, constant := joinParts(word.Parts)
	if word.Spread != nil || !constant || b.project.Function(name) == nil || b.scope == functionScope(name) {
		return // in the function itself, only the program makes sense
	}
	d := diagnostic.New(diagnostic.WarnFunction, word.At, name).
		Because("a name in quotes is always a program. Without quotes, run calls the function").Suggest(name)
	b.report(d.WithMessage(diagnostic.Say("<name> is also the name of a function", diagnostic.FromFile(name))))
}

// plainWord gives a word that has no quotes and no ${ }, or an empty text.
func plainWord(word syntax.Word) string {
	if word.Spread != nil || len(word.Parts) != 1 || word.Parts[0].Name != nil || word.Parts[0].Quoted {
		return ""
	}
	return word.Parts[0].Text
}

// warnReady looks at a whole word such as @root, because @ is common text in a word, as in user@host.
func (b *body) warnReady(word syntax.Word, first bool) {
	name := plainWord(word)
	since, ready := syntax.ReadyValue(name)
	if !ready {
		return
	}
	d := diagnostic.New(diagnostic.WarnReady, word.At, name)
	if readyValues[name].typ.List && first {
		d = d.WithCause(diagnostic.Concat(diagnostic.Outside(name), diagnostic.Say(" is a list, and the first word of a command is one program"))).Suggest("")
	} else if readyValues[name].typ.List {
		d = d.WithCause(diagnostic.Concat(diagnostic.Say("in a command, a list of dale is ${"), diagnostic.Outside(name), diagnostic.Say("...}"))).Suggest("${" + name + "...}")
	}
	if name == pipe {
		d = d.Because("a program reads it from its input").Suggest("stdin @pipe")
	}
	if since > syntax.CurrentVersion {
		d = d.WithCause(diagnostic.Concat(diagnostic.Say("the value "), diagnostic.Outside(name), diagnostic.Say(" comes in version "), diagnostic.Outside(since.String()))).Suggest("")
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
	case name == "run" && len(words) > 1:
		b.report(diagnostic.Unexpected(first, "run").Because("the program comes right here, as in run npm test or check npm test"))
	case name == "quiet" && len(words) > 1:
		b.report(diagnostic.New(diagnostic.QuietOrder, first))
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
	how := reading{}
	if isWhole := word.Spread != nil && len(word.Parts) == 0 || word.Spread == nil && onlyPart(word.Parts) != nil; isWhole && !first {
		how.word = word.At
	}
	if word.Spread != nil {
		typ = b.read(word.Spread, st, how)
		if !typ.List && !typ.unknown() {
			b.reportWrong(word.Spread, typ, "... opens a list")
		}
	}
	for _, part := range word.Parts {
		if part.Name == nil {
			continue
		}
		got := b.read(part.Name, st, how)
		typ = typ.hiddenLike(got)
		if got.List && first {
			return got
		}
		if got.List {
			d := diagnostic.New(diagnostic.ListAsOne, part.Name.At, part.Name.Name)
			if d.Place = how.word; how.word == (diagnostic.Place{}) { // a list goes only in the place of a whole word
				d.Place = part.Name.At
				d = d.Suggest("")
			}
			b.report(d)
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
			b.reportNoArgs(call.Function, word)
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
	to := callee{name: name, scope: functionScope(name), at: words[0].At, params: call.Function.Decl.Params}
	to.call = callText(b.wordBefore(words[0].At, "run")+" "+name, args)
	if len(call.Rest) > 0 {
		to.rest = " --"
	}
	for _, word := range call.Rest {
		to.rest += " " + word.Raw
	}
	if len(loose) > 0 {
		b.reportLoose(to, words, loose)
		to.params = nil
		args = nil
	}
	call.Args = b.arguments(to, args, st)
}

// reportNoArgs looks at the -- of a call, because a function that does not read @args would drop the words after it.
func (b *body) reportNoArgs(function *Function, dashes syntax.Word) {
	// A function in a cycle has an error already, and its steps can come after the call.
	if function.usesArgs || b.inCycle[function] {
		return
	}
	b.report(diagnostic.New(diagnostic.NoArgs, dashes.At, function.Decl.Name.Name).
		Because("no step of this function reads the words after --"))
}

// reportLoose gives one error for all the words of a call that are not name=value, because "x = a" has three.
func (b *body) reportLoose(to callee, words, loose []syntax.Word) {
	first := loose[0]
	// A param goes only once, so one that has a value already is in no suggestion. A lone "t=" still waits for its value.
	open := slices.DeleteFunc(slices.Clone(to.params), func(param *syntax.Param) bool {
		return slices.ContainsFunc(words, func(word syntax.Word) bool {
			value, found := strings.CutPrefix(word.Raw, param.Name.Name+"=")
			return found && value != ""
		})
	})
	d := diagnostic.New(diagnostic.CallParam, first.At, to.name, first.Raw).
		Because("a function takes name=value without spaces, and other words after --")
	d = d.WithMessage(diagnostic.Say("<word> is not name=value", diagnostic.FromFile(first.Raw)))
	// A written secret in these words gives only the error of the parser, see syntax.File.WithSecrets.
	if at, joined := withoutGaps(words, first, open); joined != "" {
		d = d.Suggest(joined)
		d.Place = at
	} else if len(loose) == 1 && len(to.params) == 1 && len(open) == 1 && !strings.HasPrefix(first.Raw, "-") {
		d = d.Suggest(open[0].Name.Name + "=" + first.Raw)
	}
	b.report(d)
}

// withoutGaps gives name=value and its place, if the loose word is a part of a name = value of a param, with spaces.
func withoutGaps(words []syntax.Word, loose syntax.Word, params []*syntax.Param) (at diagnostic.Place, joined string) {
	i := slices.IndexFunc(words, func(word syntax.Word) bool { return word.At == loose.At })
	if strings.HasSuffix(words[i-1].Raw, "=") {
		i-- // the name and its = are one word
	}
	for last := i; last < min(i+3, len(words)) && words[last].At.Line == loose.At.Line; last++ {
		joined += words[last].Raw
		name, given, _ := strings.Cut(joined, "=")
		if given != "" && slices.ContainsFunc(params, func(p *syntax.Param) bool { return p.Name.Name == name }) {
			return through(words[i].At, words[last].At), joined
		}
	}
	return diagnostic.Place{}, ""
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
	// call is the line of the call up to its last name=value, and rest has the words after it.
	call, rest string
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
			b.report(d.WithMessage(diagnostic.Say("<name> appears twice", diagnostic.FromFile(name))).Because("a call gives one value to each param"))
			continue
		}
		values[name] = arg.Value
		if typ.Secret {
			b.facts[fact{isSecret, to.scope, name}] = true
		}
		b.noteSecretOutput(reads, b.facts[fact{isSecret, to.scope, name}])
		b.warnLateSecret(onlyPart(arg.Value.Parts), st, b.facts[fact{isSecret, to.scope, name}])
		param := b.written(to.params[i].Type)
		b.checkArgument(name, arg.Value, param, typ)
		b.warnWord(name, arg.Value, param, st)
		b.warnOptions(to, name, arg.Value, param, st)
	}
	b.reportParams(to, wrong, values)
	if len(wrong) == 0 {
		b.warnDefault(to, values, st)
	}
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
		d = d.WithMessage(diagnostic.Say("<name> needs the param <param>", diagnostic.FromFile(to.name), diagnostic.FromFile(name)))
		b.report(d.WithCause(diagnostic.Concat(diagnostic.Outside(name), diagnostic.Say(" has no default"))))
	}
}

func (b *body) checkArgument(name string, word syntax.Word, param, got Type) {
	if word.Spread != nil && !param.List && !param.unknown() {
		b.report(diagnostic.New(diagnostic.WrongType, word.At, word.Spread.Name, got.String(), name+" takes one value"))
		return
	}
	if !param.takes(word) {
		b.report(notAValueOf(word.At, param.asWritten(word.Raw), name, param))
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
	line := name
	if !needs.Parallel {
		line = "needs " + name
	}
	b.arguments(callee{name: name, scope: taskScope(name), at: call.Task.At, params: target.Decl.Params, call: callText(line, call.Args)}, call.Args, st)
}

func callText(line string, args []syntax.Argument) string {
	for _, arg := range args {
		line += " " + arg.Name.Name + "=" + arg.Value.Raw
	}
	return line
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
		d = d.WithCause(diagnostic.Concat(diagnostic.Outside(name), diagnostic.Say(" is a function, and run calls it"))).Suggest("")
	} else if d.Suggestion == "" && len(names) == 1 {
		d = d.WithCause(diagnostic.Concat(diagnostic.Say("this file has only the task "), diagnostic.Outside(names[0])))
	}
	b.report(d)
}
