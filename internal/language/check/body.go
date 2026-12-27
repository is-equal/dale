package check

import (
	"maps"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// body is the check of one task, of one function or of the top of the files.
type body struct {
	*checker
	// scope is empty for the top of the files.
	scope    string
	function *Function
	// first and nils come from assigned.
	first map[string]diagnostic.Place
	nils  map[string]string
	// declared has the place of each param and of each variable of the header, also before its line.
	declared map[string]diagnostic.Place
	// created has each name that must have a use.
	created map[string]*named
	used    map[string]bool
	// inBlock has the lines env NAME: type that are inside a block, by the name.
	inBlock map[string]*syntax.EnvDecl
	// unknowns has the names that do not exist and already have an error.
	unknowns map[string]bool
	// warned has the names whose words already gave a warning about a secret.
	warned map[string]bool
	// reads and changesTop have names of the top.
	reads      map[string]bool
	changesTop map[string]bool
	usesArgs   bool
	// takesPipe is the @pipe of a line that can read it, or nil.
	takesPipe syntax.Expr
	// asks tells whether the check is inside a question.
	asks bool
	// outputReads counts the uses of @output, so that a step knows whether its value has one.
	outputReads int
	here        surroundings
	inNeeds     bool
	spawned     bool
	returns     []returned
}

type returned struct {
	at diagnostic.Place
	// value and typ are nil for a return without a value.
	value syntax.Expr
	typ   *Type
}

// surroundings says what is around a step.
type surroundings struct {
	// nested is false in the body itself.
	nested bool
	// noConfirm names the block that takes no confirm. It is empty where confirm can go.
	noConfirm string
	// noExit names the block that takes no on exit. It is empty in the body, in an if and in an in.
	noExit string
	// goesOn tells whether a step of the task or of the function comes after the block.
	goesOn bool
	// inFolder tells whether an in is around.
	inFolder bool
	loop     bool
	exitCode bool
	output   outputSource
}

// outputSource is where @output comes from.
type outputSource struct {
	// step is the Run or the Check that gives it, or nil.
	step syntax.Step
	// failed tells whether the steps are the ones of its on error.
	failed bool
}

func (c *checker) newBody(scope string, steps []syntax.Step) *body {
	b := &body{
		checker: c, scope: scope,
		created: map[string]*named{}, used: map[string]bool{}, unknowns: map[string]bool{}, warned: map[string]bool{},
		inBlock: map[string]*syntax.EnvDecl{}, reads: map[string]bool{}, changesTop: map[string]bool{},
	}
	b.first, b.nils = assigned(steps)
	return b
}

// start gives the state before the first line of a task or of a function.
func (b *body) start(params []*syntax.Param, env []*syntax.EnvDecl) state {
	b.declared = map[string]diagnostic.Place{}
	for _, param := range params {
		b.declared[param.Name.Name] = param.Name.At
	}
	for _, decl := range env {
		b.declared[decl.Name.Name] = decl.Name.At
	}
	return state{own: map[string]holding{}, top: &topNames{holds: b.top.own, variables: map[string]*named{}, isSecret: func(name string) bool {
		return b.facts[fact{isSecret, b.scope, name}]
	}}}
}

func (c *checker) checkTop() {
	b := c.newBody("", c.project.Top)
	st := c.top
	for _, step := range c.project.Top {
		b.reads = map[string]bool{}
		// The parser refuses every other step at the top.
		//exhaustive:ignore
		switch s := step.(type) {
		case *syntax.EnvDecl:
			variable := b.declareEnv(s, st)
			variable.Reads = c.variablesIn(b.reads)
			c.topVariables = append(c.topVariables, variable)
		case *syntax.EnvSet:
			b.envSet(s, st)
			maps.Copy(c.topEnv, b.reads)
		case *syntax.EnvPath:
			b.envPath(s, st)
			maps.Copy(c.topEnv, b.reads)
		case *syntax.Assign:
			b.assign(s, st)
			c.topReads[s.Name.Name] = b.reads
		}
	}
}

func (c *checker) checkTopUse() {
	for name, h := range c.top.own {
		if _, ready := readyValues[name]; !ready && h.value.role == TopValue && !c.topUsed[name] {
			c.report(diagnostic.New(diagnostic.WarnUnused, h.value.at, name))
		}
	}
}

func (c *checker) checkTask(task *Task) *body {
	decl := task.Decl
	b := c.newBody(taskScope(decl.Name.Name), decl.Body.Steps)
	st := b.start(decl.Params, decl.Env)
	task.Params, task.Env = b.header(decl.Params, decl.Env, st)
	b.inNeeds = true
	for _, needs := range syntax.NeedsOf(decl.Body.Steps) {
		for _, call := range needs.Calls {
			b.needsCall(task, needs, call, st)
		}
	}
	b.inNeeds = false
	b.steps(decl.Body.Steps, st)
	b.reportNeverUsed()
	task.UsesArgs = b.usesArgs
	return b
}

func taskScope(name string) string { return "task " + name }

func functionScope(name string) string { return "function " + name }

func (c *checker) checkFunction(function *Function) *body {
	decl := function.Decl
	b := c.newBody(functionScope(decl.Name.Name), decl.Body.Steps)
	b.function = function
	b.here.noConfirm = "a function"
	st := b.start(decl.Params, decl.Env)
	function.Params, function.Env = b.header(decl.Params, decl.Env, st)
	_, ends := b.steps(decl.Body.Steps, st)
	b.reportNeverUsed()
	function.Returns = b.result(ends)
	function.startsInRoot = c.startsInRoot(decl.Body.Steps)
	return b
}

// result joins the types of all returns. It is nil if the function gives back no value.
func (b *body) result(ends bool) *Type {
	name := b.function.Decl.Name.Name
	var result *Type
	for _, r := range b.returns {
		if r.typ == nil {
			continue
		}
		if result == nil {
			result = new(*r.typ)
			continue
		}
		joined, same := unify(*result, *r.typ)
		if !same {
			b.reportTwoTypes(name, *result, r.value, *r.typ, "every return of a function gives back the same type")
			continue
		}
		*result = joined
	}
	if result == nil {
		return nil
	}
	for _, r := range b.returns {
		if r.typ == nil {
			b.report(diagnostic.New(diagnostic.NoReturn, r.at, name))
		}
	}
	if !ends {
		b.report(diagnostic.New(diagnostic.NoReturn, b.function.Decl.At, name))
	}
	return result
}

// header creates the params and the variables of a task, in the order of the text.
func (b *body) header(params []*syntax.Param, env []*syntax.EnvDecl, st state) (checked, variables []Variable) {
	checked = make([]Variable, len(params))
	for i, param := range params {
		checked[i].Place = param.Name.At
	}
	for _, line := range Header(checked, env) {
		if line.Env != nil {
			variables = append(variables, b.declareEnv(line.Env, st))
			continue
		}
		*line.Param = b.declareParam(params[0], st)
		params = params[1:]
	}
	return checked, variables
}

func (b *body) declareParam(param *syntax.Param, st state) Variable {
	name := param.Name.Name
	if option := syntax.Option(name); slices.Contains(optionNames, option) {
		b.report(diagnostic.New(diagnostic.OptionName, param.Name.At, name, option))
	}
	v := &named{role: ParamValue, typ: b.written(param.Type), fixed: "it is a param, so it keeps the value of the call"}
	return b.declare(&param.Name, v, param.Default, "param ", st)
}

func (b *body) declareEnv(decl *syntax.EnvDecl, st state) Variable {
	name := decl.Name.Name
	typ := b.written(decl.Type)
	if typ.List {
		b.reportEnvList(decl.Type.At)
	}
	if typ.Kind == syntax.JSONType && !typ.List {
		b.report(diagnostic.New(diagnostic.NotExpected, decl.Type.At, "json",
			"read a text, and then write "+strings.ToLower(name)+"_json: json = "+name))
	}
	return b.declare(&decl.Name, &named{role: EnvValue, typ: typ}, decl.Default, "env ", st)
}

// EnvInBlock is the error of env NAME: type inside a block. The task cannot run, but the other tasks of the file can.
func EnvInBlock(decl *syntax.EnvDecl) diagnostic.Problem {
	name := decl.Name.Name
	d := diagnostic.New(diagnostic.EnvPlace, decl.At, name)
	word := map[syntax.Kind]string{syntax.TextType: "text", syntax.SecretType: "secret"}[decl.Type.Kind]
	if word == "" || decl.Default != nil {
		return d
	}
	return d.WithNext(diagnostic.FromFile("write env " + name + ": " + word + ` = "" there. In this block, use fail if ` + name + ` is ""`))
}

// declare creates a param or a variable. line is the start of its line.
func (b *body) declare(name *syntax.Name, v *named, value syntax.Expr, line string, st state) Variable {
	if value != nil && !b.canBeDefault(value, v.typ, st) {
		b.report(wrongDefault(value.Place(), b.raw(value.Place()), name.Name, v))
	}
	v.name, v.at = name.Name, name.At
	b.warnSecretName(*name, v.typ, line+name.Name+": secret")
	if b.isFree(st, *name, roleName(v.role)) {
		b.create(st, v, holding{known: true})
	}
	b.mean(name, v.role, v.typ, true)
	return Variable{Name: name.Name, Type: v.typ, Default: value, Place: name.At}
}

func wrongDefault(at diagnostic.Place, value, name string, v *named) diagnostic.Problem {
	if v.role == ParamValue {
		return notAValueOf(at, value, name, v.typ)
	}
	return diagnostic.New(diagnostic.EnvValue, at, value, name).Because(v.typ.accepts(name)).Suggest(v.typ.nearest(value))
}

func notAValueOf(at diagnostic.Place, value, param string, typ Type) diagnostic.Problem {
	return diagnostic.New(diagnostic.NotAValueOf, at, value, param).Because(typ.accepts(param)).Suggest(typ.nearest(value))
}

// written gives the type that the file writes.
func (b *body) written(t syntax.Type) Type {
	typ := Type{Kind: t.Kind, List: t.List}
	switch t.Kind {
	case syntax.SecretType:
		typ.Kind, typ.Secret = syntax.TextType, true
	case syntax.ChoiceType:
		for _, option := range t.Options {
			typ.Options = append(typ.Options, option.Name)
		}
	case syntax.UnknownType:
		typ.List = false
		name := t.Options[0]
		near, form := nearestType(name.Name)
		types := strings.Join(syntax.WordsNow([]string{"text", "number", "version", "secret", "json"}), ", ")
		d := diagnostic.New(diagnostic.UnknownType, name.At, name.Name, types, near)
		if !syntax.Arrived(form) {
			d = d.Because(near + " comes in version " + syntax.Since(form).String() + ". Until then, a text holds it").Suggest("text")
		}
		b.report(d)
	}
	return typ
}

func nearestType(name string) (string, syntax.Form) {
	known := map[string]string{
		"string": "text", "str": "text", "int": "number", "integer": "number", "float": "number", "num": "number",
		"bool": "yes or no", "boolean": "yes or no", "password": "secret", "object": "json", "semver": "version",
	}[strings.ToLower(name)]
	if known == "" {
		known = diagnostic.Nearest(name, []string{"text", "number", "version", "secret", "json", "yes or no"})
	}
	return known, map[string]syntax.Form{"number": syntax.FormNumber, "version": syntax.FormVersionType, "json": syntax.FormJSONType}[known]
}

// canBeDefault tells whether a type takes the default. It is true too for a default that has another error.
func (b *body) canBeDefault(e syntax.Expr, typ Type, st state) bool {
	if typ.Secret && !isEmptyDefault(e) {
		b.report(diagnostic.New(diagnostic.BadDefault, e.Place()))
		return true
	}
	if typ.Kind == syntax.ChoiceType && !typ.List {
		return b.canBeOption(e, typ, st)
	}
	got := b.value(e, st, typ)
	// A top value or another variable can hold any text, and dale reads it before the task.
	if isName(e) && got.Kind == syntax.TextType && !got.List && !typ.List {
		return true
	}
	_, same := unify(typ, got)
	return same
}

func isEmptyDefault(e syntax.Expr) bool {
	if list, ok := e.(*syntax.List); ok {
		return len(list.Items) == 0
	}
	text, isText := constantText(e)
	return isText && text == ""
}

func (b *body) canBeOption(e syntax.Expr, typ Type, st state) bool {
	if text, ok := constantText(e); ok && slices.Contains(typ.Options, text) {
		b.report(diagnostic.New(diagnostic.ChoiceQuotes, e.Place(), text).Because("the options are " + typ.options()).Suggest(text))
		return true
	}
	if word, ok := optionWord(e); ok && slices.Contains(typ.Options, word) {
		b.value(e, st, typ)
		return true
	}
	name, ok := e.(*syntax.Name)
	if !ok {
		return false
	}
	if _, exists := st.get(name.Name); !exists {
		return false
	}
	got := b.read(name, st, reading{})
	return got.unknown() || !got.List && isWords(got.Kind)
}

// constantText gives a text that has no ${ }.
func constantText(e syntax.Expr) (string, bool) {
	text, ok := e.(*syntax.Text)
	if !ok {
		return "", false
	}
	return joinParts(text.Parts)
}

func joinParts(parts []syntax.Part) (string, bool) {
	var joined strings.Builder
	for _, part := range parts {
		if part.Name != nil {
			return "", false
		}
		joined.WriteString(part.Text)
	}
	return joined.String(), true
}
