package syntax

import (
	"slices"
	"strings"
	"unicode"

	"github.com/is-equal/dale/internal/diagnostic"
)

// A statement that names something of the type secret, and has a written text, gives only the error of the secret
// (docs/language.md, section 2.5 item 9). The parser notes each such place in a context while it reads the
// statement, and the declarations of the whole file decide after the last line.

// target is what a statement names. Only the declarations of the whole file tell whether it takes a secret.
type target struct {
	// callee is the task or the function of a call. name is a name, a variable or a list in the scope.
	callee callee
	name   string
	scope  int
	// secret tells whether the line itself gives the type secret. variable tells whether name is a variable, which a called
	// function can declare secret.
	secret, variable bool
	isDefault        bool
}

// callee is the name of a call. Only a function answers a run or a check, because run NAME starts the program NAME and
// never the task NAME (docs/language.md, section 3.3). A needs or a spawn calls a task.
type callee struct {
	name         string
	onlyFunction bool
}

// keys gives the keys of the definitions that can answer the call, as in declaredParams.
func (c callee) keys() []string {
	if c.name == "" {
		return nil
	}
	if c.onlyFunction {
		return []string{"function " + c.name}
	}
	return []string{"function " + c.name, "task " + c.name}
}

// callWord is a value of a call after the name of the callee, which starts at from.
type callWord struct {
	from, to int
	// param is the name of name=value, also with spaces around the =, and empty for a word by its place.
	param           string
	written, broken bool
}

// context is a place of a statement that can take a secret, from the position from to the end of the statement.
type context struct {
	target
	from, end int
	// valueEnd is where the value of a name ended.
	valueEnd int
	// written tells whether the value has a written text. In a call, each word tells it.
	written bool
	// names has the names that the value reads.
	names     []string
	words     []callWord
	statement int
}

// opened is a value context that waits for the end of its value.
type opened int

// openValue opens a place for the value of the target, which starts at from.
func (p *parser) openValue(to target, from int) opened {
	p.contexts = append(p.contexts, context{target: to, from: from})
	return opened(len(p.contexts) - 1)
}

// closeValue ends the value of a place.
func (p *parser) closeValue(o opened, value Expr) {
	c := &p.contexts[o]
	c.valueEnd, c.written = p.pos, IsWritten(value)
	c.names = namesIn(value)
}

// namesIn gives the names that a value reads. A name that no line of the file gives a value is a word that the person wrote.
// A tree with an error can miss a piece.
func namesIn(e Expr) []string {
	//exhaustive:ignore
	switch e := e.(type) {
	case *Name:
		if e == nil {
			return nil
		}
		return []string{e.Name}
	case *List:
		if e == nil {
			return nil
		}
		var names []string
		for _, item := range e.Items {
			names = append(names, namesIn(item)...)
		}
		return names
	case *Conditional:
		if e != nil {
			return append(namesIn(e.Then), namesIn(e.Else)...)
		}
	case *Math:
		if e != nil {
			return append(namesIn(e.Left), namesIn(e.Right)...)
		}
	case *Action:
		if e != nil {
			return slices.Concat(namesIn(e.Subject), namesIn(e.Argument), namesIn(e.With))
		}
	}
	return nil
}

// isUnknown tells whether no line of the scope or of the top gives the name a value, and dale has no value with it.
func (p *parser) isUnknown(scope int, name string) bool {
	_, isReady := ReadyValue(name)
	known := isReady || name == "@args" || p.names[scope][name] != 0 || p.names[0][name] != 0
	return !known
}

// openCall notes the values of a call after the name of the callee. A block in the wrong place and the words after -- are
// not values of the callee.
func (p *parser) openCall(callee callee, words []Word, broken []bool) {
	p.calls[p.scope] = append(p.calls[p.scope], callee)
	if end := slices.IndexFunc(words, func(w Word) bool { return w.Raw == "--" }); end >= 0 {
		words = words[:end]
	}
	if n := len(words); n >= 2 && words[n-2].Raw == "on" && (words[n-1].Raw == "error" || words[n-1].Raw == "exit") {
		words = words[:n-2]
	}
	if len(words) == 0 {
		return
	}
	last := words[len(words)-1]
	c := context{target: target{callee: callee}, from: p.posOf(words[0].At)}
	c.end = p.statementEnd(p.posOf(last.At) + max(len([]rune(last.Raw)), 1) - 1)
	// The parser did not read a word with an error, so its raw text tells whether it is written.
	value := func(param string, w Word, i int) callWord {
		from := p.posOf(w.At)
		one := callWord{from: from, to: from + len([]rune(w.Raw)), param: param, written: w.IsWritten() || broken[i] && looksWritten(w.Raw), broken: broken[i]}
		return one
	}
	for i := 0; i < len(words); i++ {
		w, next := words[i], i+1
		argument, isArgument := w.Argument()
		switch {
		case isArgument && argument.Value.Raw == "" && next < len(words) && !isArgumentWord(words[next]):
			c.words, i = append(c.words, value(argument.Name.Name, words[next], next)), next
		case isArgument:
			c.words = append(c.words, value(argument.Name.Name, argument.Value, i))
		case isAnyName(w.Raw) && next+1 < len(words) && words[next].Raw == "=":
			c.words, i = append(c.words, value(w.Raw, words[next+1], next+1)), next+1
		case isAnyName(w.Raw) && next < len(words) && len(words[next].Raw) > 1 && words[next].Raw[0] == '=':
			c.words, i = append(c.words, value(w.Raw, words[next].Value(), next)), next
		default:
			c.words = append(c.words, value("", w, i))
		}
	}
	p.contexts = append(p.contexts, c)
}

func isArgumentWord(w Word) bool {
	_, ok := w.Argument()
	return ok
}

// openAssignInRun notes run NAME = value, which a person writes for a variable of the program. run NAME=value has its own
// error. Any other first word is a program, also one with the name of a secret in its path, as ./TOKEN/deploy.
func (p *parser) openAssignInRun(words []Word) {
	if len(words) < 2 || !isAnyName(words[0].Raw) || !strings.HasPrefix(words[1].Raw, "=") {
		return
	}
	value := words[1].Value()
	if words[1].Raw == "=" && len(words) > 2 {
		value = words[2]
	}
	// The value ends with its word, and the words after it go to the program.
	from := p.posOf(value.At)
	p.contexts = append(p.contexts, context{
		target: target{name: words[0].Raw, scope: p.scope}, from: from, end: from + max(len([]rune(value.Raw)), 1), written: value.IsWritten(),
	})
}

// looksWritten tells whether the raw text of a word that the parser did not read is written: it has a letter or a digit, and
// reads no name.
func looksWritten(raw string) bool {
	return strings.ContainsFunc(raw, isLetterOrDigit) && !strings.Contains(raw, "${")
}

// isLetterOrDigit is for any language, because a person can write a password in it.
func isLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// closeContexts ends the places of a statement, now that the parser read all of it. A value goes to where the parser
// stopped, because a list or a text can go over several lines.
// A statement with an error of its own has only that error, because dale did not read all of it. A call is the exception,
// because its words say which param each one goes to.
func (p *parser) closeContexts(mistakes, laterForms int) {
	hasError := p.mistakes != mistakes
	for _, c := range p.contexts {
		if c.callee.name == "" && c.name == "" && !c.secret {
			continue
		}
		if c.end == 0 {
			c.end = max(p.statementEnd(max(c.valueEnd, c.from+1)-1), p.lineEnd(max(p.pos-1, c.from)))
		}
		if hasError && c.words == nil {
			continue
		}
		if p.laterForms != laterForms {
			c.names = nil // a word that dale does not know can be one of the form, as read in json read "a.json"
		}
		c.statement = p.statement
		p.slots = append(p.slots, c)
	}
}

// isLanguageWord tells whether a word is a word of dale, which is no written value.
func isLanguageWord(text string) bool {
	if IsReserved(text) || slices.Contains(joints, text) {
		return true
	}
	for _, words := range starters {
		if slices.Contains(words, text) {
			return true
		}
	}
	return slices.Contains([]string{"to", "with", "default", "of", "yes", "no", "nil", "secret", "text", "list"}, text)
}

// writtenSecrets gives the contexts whose place takes a secret, now that the parser knows each declaration of the file.
func (p *parser) writtenSecrets() []WrittenSecret {
	var secrets []WrittenSecret
	for _, c := range p.slots {
		at, ok := p.writtenSecretAt(c)
		if !ok {
			continue
		}
		last := p.statementEnd(max(c.end-1, c.from))
		secrets = append(secrets, WrittenSecret{
			At: at, IsDefault: c.isDefault, IsLoose: c.hasLooseSecret(), Statement: Span{p.place(c.statement, c.statement+1), p.place(last, last+1)},
		})
	}
	return secrets
}

// hasLooseSecret tells whether the first written word of a call has no name.
func (c context) hasLooseSecret() bool {
	i := slices.IndexFunc(c.words, func(w callWord) bool { return w.written })
	return i >= 0 && c.words[i].param == ""
}

// writtenSecretAt gives the place of the first value that can be the secret, if the target of a context takes a secret and
// the context has a written text.
func (p *parser) writtenSecretAt(c context) (diagnostic.Place, bool) {
	if c.words == nil {
		named := c.secret || p.isSecretName(c.scope, c.name, c.from, 0) ||
			c.variable && p.callsSecretVariable(c.scope, c.name, map[int]bool{})
		written := c.written || slices.ContainsFunc(c.names, func(name string) bool { return p.isUnknown(c.scope, name) })
		if !named || !written {
			return diagnostic.Place{}, false
		}
		return p.valueAt(c.from, c.end), true
	}
	// A named word can also give a variable that the callee declares secret, as in run t TOKEN=x.
	facts := p.facts()
	isSecretVariable := func(w callWord) bool {
		isParam := slices.ContainsFunc(p.params(c.callee), func(d declared) bool { return d.name == w.param })
		return w.param != "" && !isParam && facts.declaresSecretVariable(c.callee, w.param, map[int]bool{})
	}
	if !p.hasSecretParam(c.callee) && !slices.ContainsFunc(c.words, isSecretVariable) {
		return diagnostic.Place{}, false
	}
	// A word by its place can go to any param.
	takes := func(w callWord) bool {
		return w.param == "" && p.hasSecretParam(c.callee) || w.broken || p.isSecretParam(c.callee, w.param) || isSecretVariable(w)
	}
	if !slices.ContainsFunc(c.words, func(w callWord) bool { return takes(w) && w.written }) {
		return diagnostic.Place{}, false
	}
	return p.valueAt(c.words[slices.IndexFunc(c.words, takes)].from, c.words[len(c.words)-1].to), true
}

// params gives the params of the definitions that can answer the call.
func (p *parser) params(c callee) []declared {
	var params []declared
	for _, key := range c.keys() {
		params = append(params, p.declaredParams[key]...)
	}
	return params
}

func (p *parser) hasSecretParam(c callee) bool {
	return slices.ContainsFunc(p.params(c), func(d declared) bool { return d.secret })
}

func (p *parser) isSecretParam(callee callee, name string) bool {
	return slices.Contains(p.params(callee), declared{name, true})
}

// declared is a param of a task or of a function.
type declared struct {
	name   string
	secret bool
}

// item is the list of a name of a for, and where its block starts and ends.
type item struct {
	list     string
	from, to int
}

// secretName is a name of the type secret or list of secret, with where its type starts to count and, for a name that the
// block of a for creates, where it ends.
type secretName struct {
	name    string
	at, end int
	// isNew tells whether no line above gives the name a value.
	isNew bool
}

// declare keeps the type of a param or a variable of the task or the function that the parser reads. Its type counts in the
// whole scope, also above a declaration in the wrong place.
func (p *parser) declare(name string, typ Type, isParam bool) {
	secret := typ.HoldsSecret()
	if isParam {
		p.declaredParams[p.definition] = append(p.declaredParams[p.definition], declared{name, secret})
	}
	if secret {
		p.secretNames[p.scope] = append(p.secretNames[p.scope], secretName{name: name}) // from the start of the scope
	}
	if secret && !isParam {
		p.secretVariables[p.scope] = append(p.secretVariables[p.scope], name)
	}
}

// declareName keeps the type of name: type = …, which counts from the position at on.
func (p *parser) declareName(name string, typ Type, at int, isNew bool) {
	if typ.HoldsSecret() {
		// The name of a block that ended is new again.
		for _, one := range p.secretNames[p.scope] {
			isNew = isNew || one.name == name && one.end > 0
		}
		p.secretNames[p.scope] = append(p.secretNames[p.scope], secretName{name: name, at: at, isNew: isNew})
	}
}

func (p *parser) callsSecretVariable(scope int, name string, seen map[int]bool) bool {
	return p.facts().callsSecretVariable(scope, name, seen)
}

// isSecretName tells whether a name of the scope has the type secret at the position at, or is the item of a for over a list
// of secret. A name of the top has it in each task, because the top comes before the tasks. depth stops a for over its own
// item.
func (p *parser) isSecretName(scope int, name string, at, depth int) bool {
	if name == "" {
		return false
	}
	isDeclared := func(names []secretName, everywhere bool) bool {
		return slices.ContainsFunc(names, func(s secretName) bool {
			return s.name == name && (everywhere || s.at <= at && (s.end == 0 || at < s.end))
		})
	}
	if isDeclared(p.secretNames[0], scope != 0) || scope != 0 && isDeclared(p.secretNames[scope], false) {
		return true
	}
	return depth < maxDepth && slices.ContainsFunc(p.items[scope][name], func(i item) bool {
		return i.from <= at && at < i.to && p.isSecretName(scope, i.list, at, depth+1)
	})
}

// keepItem notes that the name of a for gets each item of a list, which can hold the value of each name that the list
// reads.
func (p *parser) keepItem(name string, items Expr, from int) {
	if name == "" {
		return
	}
	if p.items[p.scope] == nil {
		p.items[p.scope] = map[string][]item{}
	}
	for _, list := range readNames(items) {
		p.items[p.scope][name] = append(p.items[p.scope][name], item{list, from, p.pos})
	}
}

// readNames gives each name that a value reads: in its items, its subject, its arguments and its pattern, and in the ${ }
// of its texts. A tree with an error can miss a piece.
func readNames(e Expr) []string {
	var names []string
	//exhaustive:ignore
	switch e := e.(type) {
	case *Text:
		if e != nil {
			names = partNames(e.Parts)
		}
	case *List:
		for i := 0; e != nil && i < len(e.Items); i++ {
			names = append(names, readNames(e.Items[i])...)
		}
	case *Conditional:
		if e != nil {
			names = append(readNames(e.Then), readNames(e.Else)...)
		}
	case *Math:
		if e != nil {
			names = append(readNames(e.Left), readNames(e.Right)...)
		}
	case *Action:
		if e != nil {
			names = slices.Concat(readNames(e.Subject), readNames(e.Argument), readNames(e.With))
			if e.Pattern != nil {
				names = append(names, partNames(e.Pattern.Parts)...)
			}
		}
	default:
		names = namesIn(e)
	}
	return names
}

// partNames gives the names of the ${ } of a text or a pattern.
func partNames(parts []Part) []string {
	var names []string
	for _, part := range parts {
		if part.Name != nil {
			names = append(names, part.Name.Name)
		}
	}
	return names
}

// valueAt gives the part of the first line of a value from from to end that is not empty, without the blanks that start
// a line.
func (p *parser) valueAt(from, end int) diagnostic.Place {
	for start := from; start < end; start = p.skipBlanks(p.nextLine(start)) {
		if to := min(p.lineEnd(start), end); to > start {
			return p.place(start, to)
		}
		if p.lineEnd(start) >= end {
			break
		}
	}
	return p.place(from, from+1)
}

// statementEnd gives the end of the line of pos, and of each next line that a \ at the end of one joins.
func (p *parser) statementEnd(pos int) int {
	end := p.lineEnd(pos)
	for {
		last := end - 1
		for last > pos && isBlank(p.at(last)) {
			last--
		}
		next := -1
		if p.at(last) == '\\' {
			next = p.joined(last)
		}
		if next < 0 || next >= len(p.text) {
			return end
		}
		pos, end = next, p.lineEnd(next)
	}
}
