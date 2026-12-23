package check

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/syntax"
)

// body is the check of one task, of one function or of the top of the files.
type body struct {
	*checker
	// scope is empty for the top of the files.
	scope    string
	function *Function
	// first and nils come from assigned.
	first map[string]diag.Place
	nils  map[string]string
	// declared has the place of each param and of each variable of the header, also before its line.
	declared map[string]diag.Place
	// created has the place of each name that must have a use.
	created map[string]diag.Place
	used    map[string]bool
	// unknowns has the names that do not exist and already have an error.
	unknowns map[string]bool
	// reads and changesTop have names of the top.
	reads      map[string]bool
	changesTop map[string]bool
	usesArgs   bool
	// takesPipe is the @pipe of a line that can read it, or nil.
	takesPipe syntax.Expr
	here      surroundings
	inNeeds   bool
	// acted tells whether a step that no confirm can follow came before.
	acted   bool
	spawned bool
	returns []returned
}

type returned struct {
	at diag.Place
	// typ is nil for a return without a value.
	typ *Type
}

// surroundings says what is around a step.
type surroundings struct {
	// block names the block that is not the body, such as if or for. It is empty in the body.
	block string
	// noConfirm names the block that takes no confirm. It is empty where confirm can go.
	noConfirm string
	loop      bool
	exitCode  bool
	// output is the Run or the Check that gives output, or nil.
	output syntax.Step
}

func (c *checker) newBody(scope string, steps []syntax.Step) *body {
	b := &body{
		checker: c, scope: scope,
		created: map[string]diag.Place{}, used: map[string]bool{}, unknowns: map[string]bool{},
		reads: map[string]bool{}, changesTop: map[string]bool{},
	}
	b.first, b.nils = assigned(steps)
	return b
}

// start gives the state before the first line of a task or of a function.
func (b *body) start() state {
	st := b.top.copy()
	for name, h := range st {
		if h.value.role != EnvValue {
			continue
		}
		// A task changes its own copy of a variable of the environment.
		own := *h.value
		own.typ.Secret = own.typ.Secret || b.facts[fact{isSecret, b.scope, name}]
		h.value = &own
		st[name] = h
	}
	return st
}

func (c *checker) checkTop() {
	b := c.newBody("", c.project.Top)
	st := c.top
	for _, step := range c.project.Top {
		b.reads = map[string]bool{}
		switch s := step.(type) {
		case *syntax.EnvDecl:
			c.topVariables = append(c.topVariables, b.declareEnv(s, st))
		case *syntax.EnvSet:
			b.envSet(s, st)
			c.addTopEnv(b.reads)
		case *syntax.EnvPath:
			b.envPath(s, st)
			c.addTopEnv(b.reads)
		case *syntax.Assign:
			b.assign(s, st)
			c.topReads[s.Name.Name] = b.reads
		}
	}
}

func (c *checker) addTopEnv(reads map[string]bool) {
	for name := range reads {
		c.topEnv[name] = true
	}
}

func (c *checker) checkTopUse() {
	for name, h := range c.top {
		if _, ready := readyValues[name]; !ready && h.value.role == TopValue && !c.topUsed[name] {
			c.report(diag.New(diag.NeverUsed, h.value.at, name, ""))
		}
	}
}

func (c *checker) checkTask(task *Task) *body {
	decl := task.Decl
	b := c.newBody(taskScope(decl.Name.Name), decl.Body.Steps)
	st := b.start()
	b.declare(decl.Params, decl.Env)
	task.Params, task.Env = b.header(decl.Params, decl.Env, st)
	b.inNeeds = true
	for _, needs := range decl.Needs {
		for _, call := range needs.Calls {
			b.needsCall(task, call, st)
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
	b.here.noConfirm = "function"
	st := b.start()
	b.declare(decl.Params, decl.Env)
	function.Params, function.Env = b.header(decl.Params, decl.Env, st)
	_, ends := b.steps(decl.Body.Steps, st)
	b.reportNeverUsed()
	function.UsesArgs = b.usesArgs
	function.Returns = b.result(ends)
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
			first := *r.typ
			result = &first
			continue
		}
		joined, same := unify(*result, *r.typ)
		if !same {
			b.report(diag.New(diag.TwoTypes, r.at, name, result.String(), b.raw(r.at), r.typ.String()).
				Because("every return of a function gives back the same type"))
			continue
		}
		*result = joined
	}
	if result == nil {
		return nil
	}
	for _, r := range b.returns {
		if r.typ == nil {
			b.report(diag.New(diag.NoReturn, r.at, name))
		}
	}
	if !ends {
		b.report(diag.New(diag.NoReturn, b.function.Decl.At, name))
	}
	return result
}

func (b *body) declare(params []*syntax.Param, env []*syntax.EnvDecl) {
	b.declared = map[string]diag.Place{}
	for _, param := range params {
		b.declared[param.Name.Name] = param.Name.At
	}
	for _, decl := range env {
		b.declared[decl.Name.Name] = decl.Name.At
	}
}

// header creates the params and the variables of a task, in the order of the text.
func (b *body) header(params []*syntax.Param, env []*syntax.EnvDecl, st state) (checked, variables []Variable) {
	nextEnv := 0
	for _, param := range params {
		for ; nextEnv < len(env) && env[nextEnv].At.Line < param.At.Line; nextEnv++ {
			variables = append(variables, b.declareEnv(env[nextEnv], st))
		}
		checked = append(checked, b.declareParam(param, st))
	}
	for _, decl := range env[nextEnv:] {
		variables = append(variables, b.declareEnv(decl, st))
	}
	return checked, variables
}

func (b *body) declareParam(param *syntax.Param, st state) Variable {
	name := param.Name.Name
	if option := lang.Option(name); slices.Contains(optionNames, option) {
		b.report(diag.New(diag.OptionName, param.Name.At, name, option))
	}
	typ := b.written(param.Type)
	b.checkDefault(param.Default, typ, st, func(value string) diag.Diagnostic {
		return notAValueOf(param.Default.Place(), value, name, typ)
	})
	guessed := b.warnSecret(param.Name, typ, "param ")
	typ.Secret = typ.Secret || guessed
	if b.isFree(st, param.Name, "param") {
		b.create(st, &value{name: name, role: ParamValue, typ: typ, at: param.Name.At, fixed: "it is a param", guessed: guessed}, holding{known: true})
		typ = st[name].value.typ
	}
	b.mean(&param.Name, ParamValue, typ, true)
	return Variable{Name: name, Type: typ, Default: param.Default, Place: param.Name.At}
}

// notAValueOf writes the param without --, because a file has no options of the command line.
func notAValueOf(at diag.Place, value, param string, typ Type) diag.Diagnostic {
	d := diag.New(diag.NotAValueOf, at)
	d.Message = value + " is not a value of param " + param
	return d.Because(typ.accepts(param)).Suggest(typ.nearest(value))
}

func (b *body) declareEnv(decl *syntax.EnvDecl, st state) Variable {
	name := decl.Name.Name
	typ := b.written(decl.Type)
	if typ.List {
		b.report(diag.New(diag.EnvList, decl.Type.At))
	}
	if typ.Kind == syntax.JSONType && !typ.List {
		b.report(diag.New(diag.NotExpected, decl.Type.At, "json",
			"read a text, and then write "+strings.ToLower(name)+"_json: json = "+name))
	}
	b.checkDefault(decl.Default, typ, st, func(value string) diag.Diagnostic {
		return diag.New(diag.EnvValue, decl.Default.Place(), value, name).Because(typ.accepts(name)).Suggest(typ.nearest(value))
	})
	guessed := b.warnSecret(decl.Name, typ, "env ")
	typ.Secret = typ.Secret || guessed
	if b.isFree(st, decl.Name, "variable") {
		b.create(st, &value{name: name, role: EnvValue, typ: typ, at: decl.Name.At, guessed: guessed}, holding{known: true})
		typ = st[name].value.typ
	}
	b.mean(&decl.Name, EnvValue, typ, true)
	return Variable{Name: name, Type: typ, Default: decl.Default, Place: decl.Name.At}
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
		d := diag.New(diag.UnknownType, name.At, name.Name, near)
		if !lang.Arrived(form) {
			d = d.Because(near + " comes in version " + lang.Since(form).String() + ". Until then, a text holds it").Suggest("text")
		}
		b.report(d)
	}
	return typ
}

func nearestType(name string) (string, lang.Form) {
	known := map[string]string{
		"string": "text", "str": "text", "int": "number", "integer": "number", "float": "number", "num": "number",
		"bool": "yes or no", "boolean": "yes or no", "password": "secret", "object": "json", "semver": "version",
	}[strings.ToLower(name)]
	if known == "" {
		known = diag.Nearest(name, []string{"text", "number", "version", "secret", "json", "yes or no"})
	}
	return known, map[string]lang.Form{"number": lang.Number, "version": lang.VersionType, "json": lang.JSONType}[known]
}

func (b *body) checkDefault(e syntax.Expr, typ Type, st state, wrong func(value string) diag.Diagnostic) {
	if e == nil {
		return
	}
	text, isText := constantText(e)
	if typ.Secret && !typ.List && (!isText || text != "") {
		b.report(diag.New(diag.BadDefault, e.Place()))
		return
	}
	if typ.Kind == syntax.ChoiceType && !typ.List {
		b.checkOption(e, typ, st, wrong)
		return
	}
	got := b.value(e, st, typ)
	// A top value or another variable can hold any text, and dale reads it before the task.
	if isName(e) && got.Kind == syntax.TextType && !got.List && !typ.List {
		return
	}
	if _, same := unify(typ, got); !same {
		b.report(wrong(b.raw(e.Place())))
	}
}

func (b *body) checkOption(e syntax.Expr, typ Type, st state, wrong func(value string) diag.Diagnostic) {
	if text, ok := constantText(e); ok && slices.Contains(typ.Options, text) {
		b.report(diag.New(diag.ChoiceQuotes, e.Place(), text).Because("the options are " + typ.options()).Suggest(text))
		return
	}
	name, ok := e.(*syntax.Name)
	if !ok {
		b.report(wrong(b.raw(e.Place())))
		return
	}
	if slices.Contains(typ.Options, name.Name) {
		b.mean(name, Option, typ, true)
		return
	}
	if _, exists := st[name.Name]; !exists {
		b.report(wrong(name.Name))
		return
	}
	if got := b.read(name, st, reading{}); got.List || !isWords(got.Kind) && !got.unknown() {
		b.report(wrong(name.Name))
	}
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
	joined := ""
	for _, part := range parts {
		if part.Name != nil {
			return "", false
		}
		joined += part.Text
	}
	return joined, true
}
