package syntax

import (
	"slices"
	"strings"
	"unicode"

	"github.com/is-equal/dale/internal/diagnostic"
)

// facts has what the declarations of the whole file tell, so that a problem of a statement that the parser did not
// understand can still find the values of a secret in its words.
type facts struct {
	// scopes has the scope of each statement, in the order of the file, by the line where it starts.
	scopes      []lineScope
	secretNames map[int][]secretName
	items       map[int]map[string][]item
	params      map[string][]declared
	// secretVariables has the variables of the type secret and calls the callees, by the scope. definitions has the scope of
	// each task and function.
	secretVariables map[int][]string
	calls           map[int][]callee
	definitions     map[string]int
	// unknown tells whether the part of the file that the parser did not read can declare a secret, so that these facts
	// can miss one.
	unknown bool
}

type lineScope struct{ line, scope int }

func (p *parser) facts() *facts {
	return &facts{p.lineScopes, p.secretNames, p.items, p.declaredParams, p.secretVariables, p.calls, p.scopes, p.unreadSecret}
}

// hasSecretWord tells whether a text has the word secret, or a word that dale corrects to it, as the type of a declaration.
// Any other text declares no secret.
func hasSecretWord(text string) bool {
	return slices.ContainsFunc(rawWords(text), isSecretWord)
}

// rawWords gives the words of a raw text. A - inside a name is part of it, and one before it is a sign, as an accent
// without its letter.
func rawWords(text string) []string {
	words := strings.FieldsFunc(text, func(r rune) bool { return !isRawLetter(r) })
	for i, word := range words {
		words[i] = strings.TrimFunc(word, func(r rune) bool { return !isNamed(r) || r == '-' })
	}
	return words
}

// callsSecretVariable tells whether a function that the scope calls, or one that it calls in turn, declares the variable
// secret. dale passes the variables of a task to the functions that it calls. A variable of the top, scope 0, goes to each
// task and function, so any of them that declares it secret counts. seen has the scopes already looked at.
func (f *facts) callsSecretVariable(scope int, name string, seen map[int]bool) bool {
	if scope == 0 {
		for _, names := range f.secretVariables {
			if slices.Contains(names, name) {
				return true
			}
		}
		return false
	}
	for _, callee := range f.calls[scope] {
		called, isFunction := f.definitions["function "+callee.name]
		if !isFunction || seen[called] {
			continue
		}
		seen[called] = true
		if slices.Contains(f.secretVariables[called], name) || f.callsSecretVariable(called, name, seen) {
			return true
		}
	}
	return false
}

// declaresSecretVariable tells whether a task or a function, or one that it calls, declares the variable secret, which a
// caller can give it. An empty name stands for any variable.
func (f *facts) declaresSecretVariable(c callee, name string, seen map[int]bool) bool {
	for _, key := range c.keys() {
		scope, found := f.definitions[key]
		if !found || seen[scope] {
			continue
		}
		seen[scope] = true
		declares := name == "" && len(f.secretVariables[scope]) > 0 || slices.Contains(f.secretVariables[scope], name)
		if declares || slices.ContainsFunc(f.calls[scope], func(c callee) bool { return f.declaresSecretVariable(c, name, seen) }) {
			return true
		}
	}
	return false
}

func (f *facts) scopeOf(line int) int {
	i, _ := slices.BinarySearchFunc(f.scopes, line+1, func(s lineScope, line int) int { return s.line - line })
	if i == 0 {
		return 0
	}
	return f.scopes[i-1].scope
}

func (f *facts) isSecretName(scope int, name string, depth int) bool {
	has := func(names []secretName) bool {
		return slices.ContainsFunc(names, func(s secretName) bool { return s.name == name })
	}
	if has(f.secretNames[0]) || scope != 0 && has(f.secretNames[scope]) || f.callsSecretVariable(scope, name, map[int]bool{}) {
		return true
	}
	return depth < maxDepth && slices.ContainsFunc(f.items[scope][name], func(i item) bool { return f.isSecretName(scope, i.list, depth+1) })
}

// isSecretOfTheFile tells whether any scope declares a secret with the name, because the name of a param in a call belongs
// to the callee, whose own name can be wrong.
func (f *facts) isSecretOfTheFile(name string) bool {
	for _, names := range f.secretNames {
		if slices.ContainsFunc(names, func(s secretName) bool { return s.name == name }) {
			return true
		}
	}
	return false
}

// hasSecretParam tells whether a task or a function has a secret param, or declares a secret variable, which a caller can
// give it.
func (f *facts) hasSecretParam(name string) bool {
	params := slices.Concat(f.params["function "+name], f.params["task "+name])
	return slices.ContainsFunc(params, func(d declared) bool { return d.secret }) ||
		f.declaresSecretVariable(callee{name: name}, "", map[int]bool{})
}

// TakesSecret tells whether a caller of the task or the function can give it a secret.
func (f *File) TakesSecret(name string) bool { return f.facts != nil && f.facts.hasSecretParam(name) }

// rawToken is a piece of the raw text of a line: a word, a number, a text in quotes, a sign, or the name that a ${ } reads,
// whose kind is end.
type rawToken struct {
	kind     kind
	text     string
	line     int
	from, to int // columns of the line, from 0
}

// rawTokens reads a line as plain pieces. Each character that is not a letter, a digit or a printable sign separates them,
// also an invisible one. A text in three quotes can go on in the next line, so inLongText tells whether one is open at the
// start of the line and at its end. Each line of it is one piece. The comment at the end of the line is no piece.
func rawTokens(text string, line int, inLongText bool) (tokens []rawToken, comment string, stillInLongText bool) {
	runes := []rune(text)
	isLongQuote := func(i int) bool { return i+2 < len(runes) && runes[i] == '"' && runes[i+1] == '"' && runes[i+2] == '"' }
	isGap := func(i int) bool { return i < 0 || i >= len(runes) || runes[i] == ' ' || !unicode.IsPrint(runes[i]) }
	for i := 0; i < len(runes); {
		r, from := runes[i], i
		switch {
		case inLongText || isLongQuote(i):
			if !inLongText {
				i += 3
			}
			for i < len(runes) && !isLongQuote(i) {
				i++
			}
			inLongText = i >= len(runes)
			i = min(i+3, len(runes))
			if piece := strings.TrimLeft(string(runes[from:i]), " \t"); piece != "" {
				tokens = append(tokens, rawToken{quoted, piece, line, i - len([]rune(piece)), i})
			}
			continue
		case r == '$' && i+1 < len(runes) && runes[i+1] == '{' && slices.Contains(runes[i:], '}') && isAnyName(strings.TrimPrefix(readName(readDollar(runes[i:])), "@")):
			// A ${ } with a name reads a value. With anything else, as ${ "x" }, its pieces are read one by one.
			for i < len(runes) && runes[i] != '}' {
				i++
			}
			i = min(i+1, len(runes))
			tokens = append(tokens, rawToken{end, readName(string(runes[from:i])), line, from, i})
			continue
		case r == '"' || r == '\'':
			for i++; i < len(runes) && runes[i] != r; i++ {
				if r == '"' && runes[i] == '\\' {
					i++
				}
			}
			i = min(i+1, len(runes))
			tokens = append(tokens, rawToken{quoted, string(runes[from:i]), line, from, i})
			continue
		case r == '#' && isGap(i-1):
			return tokens, string(runes[i:]), false
		case isRawLetter(r) || r == '@':
			for i++; i < len(runes) && isRawLetter(runes[i]); i++ {
			}
			piece := word
			if isDigit(r) {
				piece = number
			}
			tokens = append(tokens, rawToken{piece, string(runes[from:i]), line, from, i})
			continue
		case unicode.IsPrint(r) && r != ' ':
			tokens = append(tokens, rawToken{sign, string(r), line, from, i + 1})
		}
		i++
	}
	return tokens, "", inLongText
}

func isRawLetter(r rune) bool {
	return isNamed(r) || r > unicode.MaxASCII && (isLetterOrDigit(r) || unicode.IsMark(r))
}

// readDollar gives the ${ } at the start of the pieces, up to its }.
func readDollar(runes []rune) string {
	if end := slices.Index(runes, '}'); end >= 0 {
		return string(runes[:end+1])
	}
	return string(runes)
}

// readName gives the name inside a ${ }, without the ... of a list.
func readName(dollar string) string {
	inside := strings.TrimSuffix(strings.TrimPrefix(dollar, "${"), "}")
	return strings.TrimSuffix(strings.TrimSpace(inside), "...")
}

// touchesSecretAt tells whether the statement of a problem touches a secret, from the raw text of its lines, because the
// parser can stop in the statement. If the part of the file that the parser did not read can declare a secret, each
// statement of the file can touch one, because dale cannot know.
func (f *File) touchesSecretAt(at diagnostic.Place) bool {
	if f.facts != nil && f.facts.unknown && at.File == f.Path && at.Line >= 1 && at.Column >= 1 {
		return true
	}
	tokens, scope := f.statementTokens(at)
	for i, t := range tokens {
		if !isOptionSecret(tokens, i) && f.touchesSecret(scope, t) {
			return true
		}
	}
	return false
}

// isOptionSecret tells whether the word secret is an option of a choice, as in secret or public. secret or nil and
// secret or text look like the type.
func isOptionSecret(tokens []rawToken, i int) bool {
	if tokens[i].text != "secret" {
		return false
	}
	other := ""
	switch {
	case i+2 < len(tokens) && tokens[i+1].text == "or":
		other = tokens[i+2].text
	case i > 1 && tokens[i-1].text == "or":
		other = tokens[i-2].text
	}
	return other != "" && other != "nil" && other != "text"
}

// touchesSecret tells whether a piece has the type secret, the name of a secret, or the name of a task or a function with a
// secret. The words of a text in quotes count too, because a quote too many turns the line inside out.
func (f *File) touchesSecret(scope int, t rawToken) bool {
	return slices.ContainsFunc(rawWords(t.text), func(name string) bool {
		return isSecretWord(name) || f.facts.isSecretName(scope, name, 0) || f.facts.isSecretOfTheFile(name) || f.facts.hasSecretParam(name)
	})
}

// statementTokens gives the plain pieces of the statement of a place, whose lines go up to the line before the next
// statement. So the lines that a \, a bracket or three quotes join are there, and a line that dale could not read too. A
// comment is a piece only on a line that the excerpt of the place shows, because the person would read it there.
func (f *File) statementTokens(at diagnostic.Place) ([]rawToken, int) {
	lines := strings.Split(f.Source, "\n")
	// A problem without a column shows no excerpt, as on a line that only carriage returns end, so it has nothing to hide.
	if f.facts == nil || at.File != f.Path || at.Line < 1 || at.Line > len(lines) || at.Column < 1 {
		return nil, 0
	}
	first, last := f.facts.linesOf(at.Line, lines)
	lastShown := diagnostic.LastLine(lines, at.Line)
	var tokens []rawToken
	inLongText := false
	for line := first; line <= last; line++ {
		var found []rawToken
		comment := ""
		found, comment, inLongText = rawTokens(strings.TrimSuffix(lines[line-1], "\r"), line, inLongText)
		tokens = append(tokens, found...)
		if comment != "" && at.Line <= line && line <= lastShown {
			tokens = append(tokens, rawToken{kind: quoted, text: comment, line: line})
		}
	}
	return tokens, f.facts.scopeOf(first)
}

// linesOf gives the first and the last line of the statement of a line. The parser can stop in a statement and read its
// next line as another one, so a line that no statement can start with belongs to the one above.
func (f *facts) linesOf(line int, lines []string) (first, last int) {
	i, _ := slices.BinarySearchFunc(f.scopes, line+1, func(s lineScope, line int) int { return s.line - line })
	first, last = 1, len(lines)
	for ; i > 0; i-- {
		if first = f.scopes[i-1].line; first == 1 || !goesOn(lines[first-2], lines[first-1]) {
			break
		}
	}
	for ; i < len(f.scopes); i++ {
		if next := f.scopes[i].line; next > line && !goesOn(lines[next-2], lines[next-1]) {
			last = next - 1
			break
		}
	}
	return first, last
}

// goesOn tells whether a line goes on with the statement of the line above: that one ends with a \, or this one starts with
// a sign, a quote, a digit or a word that joins two values, such as is.
func goesOn(above, line string) bool {
	if strings.HasSuffix(strings.TrimRight(above, " \t\r"), `\`) {
		return true
	}
	tokens, _, _ := rawTokens(strings.TrimSuffix(line, "\r"), 0, false)
	return len(tokens) > 0 && (tokens[0].kind != word || strings.ContainsRune("-@_", rune(tokens[0].text[0])) || slices.Contains([]string{"is", "not", "and", "or"}, tokens[0].text))
}
