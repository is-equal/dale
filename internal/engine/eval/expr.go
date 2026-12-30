package eval

import (
	"errors"
	"fmt"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// NeverOver is for the work before the first task, where a signal ends dale at once.
func NeverOver() error { return nil }

// Expr gives the value of an expression that is not a run. A search can take long, so it asks over again and again and
// ends at its first error.
func (f *Frame) Expr(e syntax.Expr, over func() error) (value.Value, error) {
	if option, ok := f.world.Project.OptionIn(e); ok {
		return value.NewOption(option), nil
	}
	// A forgotten value gives the error below.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.Text:
		return f.text(e)
	case *syntax.YesNo:
		answer := value.NewBool(e.Value)
		if f.world.Project.KindOf(e) == syntax.ChoiceType {
			return value.NewOption(answer.Reveal()), nil
		}
		return answer, nil
	case *syntax.Name:
		return f.Name(e)
	case *syntax.List:
		return f.list(e, over)
	case *syntax.Conditional:
		yes, err := f.Question(e.Question, over)
		if err != nil {
			return value.Value{}, err
		}
		if yes {
			return f.Expr(e.Then, over)
		}
		return f.Expr(e.Else, over)
	case *syntax.Action:
		return f.action(e, over)
	}
	return value.Value{}, fmt.Errorf("dale %s has no value for %T", syntax.CurrentVersion, e)
}

// text gives the option or the yes or no that a written text is in its place.
func (f *Frame) text(e *syntax.Text) (value.Value, error) {
	v, err := f.Join(e.Parts)
	if err != nil {
		return value.Value{}, err
	}
	// Every other text stays a text.
	//exhaustive:ignore
	switch f.world.Project.KindOf(e) {
	case syntax.ChoiceType:
		return value.NewOption(v.Reveal()), nil
	case syntax.YesNoType:
		return value.NewBool(v.Reveal() == "yes"), nil
	}
	return v, nil
}

func (f *Frame) list(e *syntax.List, over func() error) (value.Value, error) {
	items := make([]value.Value, len(e.Items))
	for i, item := range e.Items {
		v, err := f.Expr(item, over)
		if err != nil {
			return value.Value{}, err
		}
		items[i] = v
	}
	return value.NewList(items...), nil
}

func (f *Frame) Name(n *syntax.Name) (value.Value, error) {
	var names map[string]kept
	switch f.world.Project.MeaningOf(n).Role {
	case check.Option:
		return value.NewOption(n.Name), nil
	case check.ReadyValue:
		return f.ready(n.Name)
	case check.TopValue:
		names = f.top
	case check.EnvValue:
		names = f.vars
	default:
		names = f.locals
	}
	v, ok := names[n.Name]
	if !ok {
		return value.Value{}, &MissingError{Name: n.Name}
	}
	return v.Value, nil
}

func (f *Frame) ready(name string) (value.Value, error) {
	switch name {
	case "@root":
		return value.NewText(f.world.Root), nil
	case "@system":
		return value.NewOption(f.world.System.Name), nil
	case "@args":
		if f.args.Kind() == value.List {
			return f.args.Value, nil
		}
	case "@output":
		if f.output != nil {
			return f.output.Value, nil
		}
	}
	return value.Value{}, &MissingError{Name: name}
}

// maxText stops lines such as b = "${a}${a}", where each one doubles the memory.
const maxText = 16 << 20

// Join gives the text of the pieces of a text or of a word.
func (f *Frame) Join(parts []syntax.Part) (value.Value, error) {
	return f.join(parts, func(v value.Value) value.Value { return v })
}

func (f *Frame) join(parts []syntax.Part, change func(value.Value) value.Value) (value.Value, error) {
	pieces, size := make([]value.Value, len(parts)), 0
	for i, part := range parts {
		if part.Name == nil {
			pieces[i] = value.NewWritten(part.Text)
			continue
		}
		v, err := f.Name(part.Name)
		if err != nil {
			return value.Value{}, err
		}
		pieces[i] = change(v)
		if size += len(v.Reveal()); size > maxText {
			return value.Value{}, diagnostic.Make(diagnostic.TooBig, part.Name.At).
				WithMessage(diagnostic.Say("the text is too big")).WithCause(diagnostic.Say("a text with ${ } goes up to 16 MB"))
		}
	}
	return value.Concat(pieces...), nil
}

// Preview gives a text where a name without a value stays as ${name}.
func (f *Frame) Preview(t *syntax.Text) diagnostic.Text {
	texts := make([]diagnostic.Text, len(t.Parts))
	for i, part := range t.Parts {
		piece, err := f.Join([]syntax.Part{part})
		if err != nil {
			texts[i] = value.Mark(part.Name.Name)
			continue
		}
		texts[i] = piece.Text()
	}
	return diagnostic.Concat(texts...)
}

// OneLine gives a text for a question. A line break inside a value stays visible, because a value
// could add a line that looks like the text of the author or of dale.
func (f *Frame) OneLine(t *syntax.Text) (diagnostic.Text, error) {
	texts := make([]diagnostic.Text, len(t.Parts))
	for i, part := range t.Parts {
		piece, err := f.Join([]syntax.Part{part})
		if err != nil {
			return diagnostic.Text{}, err
		}
		texts[i] = piece.Text()
		if part.Name != nil {
			texts[i] = texts[i].OneLine()
		}
	}
	return diagnostic.Concat(texts...), nil
}

// Words gives the arguments of a command. ${list...} gives one for each item.
func (f *Frame) Words(words []syntax.Word) ([]value.Value, error) {
	var arguments []value.Value
	for _, word := range words {
		if word.Spread != nil {
			list, err := f.Name(word.Spread)
			if err != nil {
				return nil, err
			}
			arguments = append(arguments, list.Items()...)
			continue
		}
		v, err := f.Join(word.Parts)
		if err != nil {
			return nil, err
		}
		arguments = append(arguments, v)
	}
	return arguments, nil
}

// Arguments reads what a call gives to the params, each one in the type of its param.
func (f *Frame) Arguments(params []check.Variable, given map[string]syntax.Word) (map[string]value.Value, error) {
	values := map[string]value.Value{}
	for _, p := range params {
		word, ok := given[p.Name]
		if !ok {
			continue
		}
		v, err := f.argument(p, word)
		if err != nil {
			return nil, err
		}
		values[p.Name] = v
	}
	return values, nil
}

func (f *Frame) argument(p check.Variable, word syntax.Word) (value.Value, error) {
	v, err := f.word(p, word)
	if err != nil {
		return value.Value{}, err
	}
	read, err := ReadGiven(p.Name, p.Type, v)
	if err != nil {
		return value.Value{}, NotAValueOf(err, word.At, p, p.Name, AcceptedOutside(p.Type))
	}
	return read, nil
}

func (f *Frame) word(p check.Variable, word syntax.Word) (value.Value, error) {
	if word.Spread != nil {
		return f.Name(word.Spread)
	}
	v, err := f.Join(word.Parts)
	if err != nil || !p.Type.List {
		return v, err
	}
	return value.NewList(v), nil
}

// Question answers a condition, and stops as soon as it knows the answer.
func (f *Frame) Question(q syntax.Question, over func() error) (bool, error) {
	switch q := q.(type) {
	case *syntax.Logic:
		decisive := q.Op == "or"
		for _, part := range q.Parts {
			yes, err := f.Question(part, over)
			if err != nil || yes == decisive {
				return yes, err
			}
		}
		return !decisive, nil
	case *syntax.Not:
		yes, err := f.Question(q.Question, over)
		return !yes, err
	case *syntax.Asked:
		return f.asked(q.Value, over)
	case *syntax.Comparison:
		return f.comparison(q, over)
	}
	return false, fmt.Errorf("dale %s has no answer for %T", syntax.CurrentVersion, q)
}

// asked refuses a value that is neither yes nor no, because a "no" in its place runs the wrong side in silence. An empty
// value is a no, because a line can make a variable of the environment empty.
func (f *Frame) asked(e syntax.Expr, over func() error) (bool, error) {
	v, err := f.Expr(e, over)
	if err != nil {
		return false, err
	}
	text := v.Reveal()
	if v.Kind() != value.List && v.Kind() != value.Nil && (text == "yes" || text == "no" || text == "") {
		return text == "yes", nil
	}
	written := diagnostic.FromFile(f.world.Project.Written(e))
	return false, diagnostic.Make(diagnostic.WrongType, e.Place()).WithMessage(diagnostic.Say("<name> is <value>", written, Shown(v))).
		WithCause(diagnostic.Say("a question needs a yes or no"))
}

func (f *Frame) comparison(q *syntax.Comparison, over func() error) (bool, error) {
	left, err := f.Expr(q.Left, over)
	if err != nil {
		return false, err
	}
	right, err := f.Expr(q.Right, over)
	if err != nil {
		return false, err
	}
	switch q.Op {
	case "is":
		return value.Equal(left, right), nil
	case "is not":
		return !value.Equal(left, right), nil
	}
	return false, fmt.Errorf("dale %s does not compare with %s", syntax.CurrentVersion, q.Op)
}

func (f *Frame) action(a *syntax.Action, over func() error) (value.Value, error) {
	if a.Form == syntax.Now {
		form, err := f.Expr(a.Argument, over)
		if err != nil {
			return value.Value{}, err
		}
		return value.Now(form.Reveal(), f.world.Now())
	}
	subject, err := f.Expr(a.Subject, over)
	if err != nil {
		return value.Value{}, err
	}
	v, err := f.answer(a, subject, over)
	if err != nil {
		return value.Value{}, f.explain(err, shownSubject(a, subject), a.At)
	}
	return v, nil
}

func (f *Frame) answer(a *syntax.Action, subject value.Value, over func() error) (value.Value, error) {
	switch a.Form {
	case syntax.FileExists, syntax.FolderExists, syntax.FileRead:
		return f.disk(a.Form, subject)
	case syntax.FolderGlob:
		return f.glob(a, subject, over)
	case syntax.ProgramExists:
		start, err := f.Start()
		if err != nil {
			return value.Value{}, err
		}
		_, found := f.Env.LookPath(start, subject.Reveal())
		return value.NewBool(found), nil
	case syntax.TextLines:
		return value.Lines(subject), nil
	case syntax.TextContains:
		search, err := f.Expr(a.Argument, over)
		if err != nil {
			return value.Value{}, err
		}
		return value.Contains(subject, search)
	case syntax.TextExtract:
		pattern, err := f.pattern(a.Pattern)
		if err != nil {
			return value.Value{}, f.explain(err, shownSubject(a, subject), a.Pattern.At)
		}
		return f.world.apart(over, func() (value.Value, error) { return value.Extract(subject, pattern) })
	}
	return value.Value{}, fmt.Errorf("dale %s does not run %s", syntax.CurrentVersion, a.Form)
}

func (f *Frame) disk(form syntax.Form, subject value.Value) (value.Value, error) {
	path, err := f.Path(subject)
	if err != nil {
		return value.Value{}, err
	}
	switch form {
	case syntax.FileExists:
		return exists(system.FileExists(path))
	case syntax.FolderExists:
		return exists(system.FolderExists(path))
	}
	text, err := system.ReadText(path)
	return value.NewText(text), err
}

// exists is no for a loop of links, as for a broken link. A step that needs the path still shows the reason of the system.
func exists(found bool, err error) (value.Value, error) {
	if system.IsLinkLoop(err) {
		return value.NewBool(false), nil
	}
	return value.NewBool(found), err
}

func (f *Frame) glob(a *syntax.Action, folder value.Value, over func() error) (value.Value, error) {
	pattern, err := f.Expr(a.Argument, over)
	if err != nil {
		return value.Value{}, err
	}
	if pattern.Reveal() == "" {
		return value.Value{}, diagnostic.Make(diagnostic.EmptyPath, a.Argument.Place()).
			WithMessage(diagnostic.Say("the pattern is empty")).WithCause(diagnostic.Say("a value in the pattern is empty"))
	}
	start, err := f.Start()
	if err != nil {
		return value.Value{}, err
	}
	search := f.joinPath(folder.Text(), pattern.Text())
	found, err := system.Glob(start, folder.Reveal(), pattern.Reveal(), over)
	refused, ok := errors.AsType[*system.Error](err)
	if ok && refused.ID == diagnostic.GlobSign {
		return value.Value{}, diagnostic.Make(refused.ID, a.Argument.Place(), pattern.Text())
	}
	if ok && refused.Folder != "" && (pattern.HasSecret() || f.world.hides(diagnostic.Say("<folder>/<name>", folder.Text(), pattern.Text()))) {
		unnamed := *refused
		unnamed.Folder = "" // a name of the disk can be the secret
		return value.Value{}, f.ExplainPath(&unnamed, search, a.At)
	}
	if err != nil {
		return value.Value{}, err
	}
	return value.NewFound(search, found, folder, pattern), nil
}

func (f *Frame) pattern(p *syntax.Pattern) (*value.Pattern, error) {
	source, err := f.join(p.Parts, value.Quote)
	if err != nil {
		return nil, err
	}
	return value.CompilePattern(source, p.Letters)
}

// Add runs the step "list NAME add item".
func (f *Frame) Add(a *syntax.Action, over func() error) error {
	name := a.Subject.(*syntax.Name)
	list, ok := f.locals[name.Name]
	if !ok {
		return &MissingError{Name: name.Name}
	}
	item, err := f.Expr(a.Argument, over)
	if err != nil {
		return err
	}
	f.locals[name.Name] = list.with(f.keep(f.marked(name, a.Argument, item)))
	return nil
}
