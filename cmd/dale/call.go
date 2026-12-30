package main

import (
	"cmp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

type mode int

const (
	showHelp mode = iota
	listOnly      // no task in the call
	showVersion
	checkAll
	showTaskHelp
	runTask
)

// call is the command line before dale reads the file.
type call struct {
	mode    mode
	task    string
	words   []string // after the task, without the options of dale. After withEquals, a param and its value are one word
	places  []int    // the place of each of the words after the task, from 1
	args    []string // after --
	hasArgs bool
	dryRun  bool
	confirm bool
	plain   bool
	// beforeHelp has the word right before each --help.
	beforeHelp []string
	// byCtrlC gets whether a Ctrl-C stopped the task, for the end of dale.
	byCtrlC *bool
}

var (
	aloneOptions = []string{"help", "version", "check"}
	taskOptions  = []string{"dry-run", "confirm", "plain", "help"}
	// shortOptions has the short forms of other programs. dale has none, so each one gives the option to write.
	shortOptions = map[string]string{"-h": "help", "-v": "version", "-V": "version"}
)

func readCall(args []string) (call, error) {
	if len(args) == 0 {
		return call{mode: listOnly}, nil
	}
	if !strings.HasPrefix(args[0], "-") {
		return readTaskCall(args[0], args[1:])
	}
	if args[0] == "--help" && len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		return helpCall(args[1], args[2:]), nil
	}
	alone := map[string]mode{"--help": showHelp, "--version": showVersion, "--check": checkAll}
	if slices.Contains(args, "--fmt") {
		return call{}, tooEarly("--fmt", syntax.V04)
	}
	if isEnvFile(args[0]) {
		return call{}, tooEarly("--env-file", syntax.V02)
	}
	chosen, ok := alone[args[0]]
	if !ok {
		return call{}, wrongFirstOption(args)
	}
	if len(args) == 1 {
		return call{mode: chosen}, nil
	}
	if chosen == checkAll && isEnvFile(args[1]) {
		return call{}, tooEarly("--env-file", syntax.V02)
	}
	return call{}, goesAlone(args[0])
}

func isEnvFile(word string) bool {
	return word == "--env-file" || strings.HasPrefix(word, "--env-file=")
}

func tooEarly(word string, since syntax.LanguageVersion) error {
	return diagnostic.New(diagnostic.TooEarly, diagnostic.Place{}, word, since.String())
}

func goesAlone(option string) error {
	d := diagnostic.New(diagnostic.UnknownOption, diagnostic.Place{})
	if option == "--help" {
		return d.WithMessage(diagnostic.Say("--help goes alone or with a task")).
			WithCause(diagnostic.Say("it is about the whole file or one task, as in dale --help or dale TASK --help"))
	}
	if option == "--version" {
		return d.WithMessage(diagnostic.Say("--version goes alone")).WithCause(diagnostic.Say("it is about dale itself"))
	}
	name := diagnostic.FromFile(option)
	return d.WithMessage(diagnostic.Say("<option> goes alone", name)).
		WithCause(diagnostic.Say("it is about the whole file, as in dale <option>", name))
}

func wrongFirstOption(args []string) error {
	word := args[0]
	name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
	near := cmp.Or(shortOptions[word], diagnostic.Nearest(name, slices.Concat(aloneOptions, taskOptions)))
	if slices.Contains(aloneOptions, name) {
		return goesAlone("--" + name)
	}
	if slices.Contains(taskOptions, name) {
		option := diagnostic.FromFile(name)
		return diagnostic.New(diagnostic.UnknownOption, diagnostic.Place{}).WithMessage(diagnostic.Say("--<option> needs a task", option)).
			WithCause(diagnostic.Say("the name of the task comes first, as in dale TASK --<option>", option))
	}
	d := diagnostic.New(diagnostic.UnknownOption, diagnostic.Place{}, name).
		WithMessage(diagnostic.Say("dale has no option <word>", shown(strings.SplitN(word, "=", 2)[0])))
	hasTask := slices.ContainsFunc(args[1:], func(w string) bool { return !strings.HasPrefix(w, "-") })
	if near != "" && (!hasTask || slices.Contains(aloneOptions, near)) {
		return d.WithSuggestion(optionText(near))
	}
	if !hasTask {
		return d
	}
	switch {
	case slices.Contains(taskOptions, near):
		name = near
	case !isParam(name):
		return d.WithCause(diagnostic.Say("the options of a task come after its name, as in dale TASK --dry-run"))
	}
	return d.WithCause(diagnostic.Say("the name of the task comes first, as in dale TASK --<option>", shown(name)))
}

// isParam tells whether a task of the project has a param with this option. It is false also if dale cannot read the
// files, or if the file has an error that keeps the check from running, because the cause without the name is still right.
func isParam(option string) bool {
	p, err := load()
	return err == nil && p.check != nil && slices.ContainsFunc(p.check.Tasks, func(task *check.Task) bool { return paramOf(task, option) != nil })
}

// optionText is an option of dale or of a param, and never a word that a person wrote.
func optionText(name string) diagnostic.Text { return diagnostic.FromFile("--" + name) }

// helpCall leaves the rest of the call out of the way, because who asks for help can have it wrong.
func helpCall(task string, words []string) call {
	c := call{mode: showTaskHelp, task: task}
	for i, word := range beforeArgs(words) {
		if word != "--help" {
			c.words, c.places = append(c.words, word), append(c.places, i+1)
		} else if i > 0 {
			c.beforeHelp = append(c.beforeHelp, words[i-1])
		}
	}
	return c
}

func beforeArgs(words []string) []string {
	if i := slices.Index(words, "--"); i >= 0 {
		return words[:i]
	}
	return words
}

// helpedTask gives the task of a call with --help. Of the other words, only a second task is an error, and a param whose
// value is missing right before --help. That --help can be a value from outside, as in --title "$TITLE", and with the code
// 0 a script would believe that the task ran.
func helpedTask(project *check.Project, c call, isHidden hides) (*check.Task, error) {
	task := project.Task(c.task)
	if task == nil {
		return nil, noTask(project, c.task)
	}
	for _, word := range c.beforeHelp {
		if param := givenAlone(task, word); param != nil && !isYesOrNo(param) {
			return nil, paramEmpty(task, param, false, nil, isHidden)
		}
	}
	i := slices.IndexFunc(c.words, func(word string) bool { return project.Task(word) != nil })
	if i >= 0 {
		return nil, noArgument(project, task, c, i, isHidden)
	}
	return task, nil
}

func readTaskCall(task string, words []string) (call, error) {
	if slices.Contains(beforeArgs(words), "--help") {
		return helpCall(task, words), nil
	}
	c := call{mode: runTask, task: task}
	for i, word := range words {
		if word == "--" {
			c.args, c.hasArgs = words[i+1:], true
			return c, nil
		}
		switch {
		case word == "--dry-run":
			c.dryRun = true
		case word == "--confirm":
			c.confirm = true
		case word == "--plain":
			c.plain = true
		case word == "--check" || word == "--fmt":
			return c, goesAlone(word)
		case isEnvFile(word):
			return c, tooEarly("--env-file", syntax.V02)
		case strings.HasPrefix(word, "--confirm="):
			return c, diagnostic.New(diagnostic.ConfirmName, diagnostic.Place{}, task)
		case strings.HasPrefix(word, "--dry-run=") || strings.HasPrefix(word, "--plain="):
			name, _, _ := strings.Cut(word, "=")
			message := diagnostic.Say("<option> takes no value", diagnostic.FromFile(name))
			return c, diagnostic.New(diagnostic.UnknownOption, diagnostic.Place{}).WithMessage(message)
		default:
			c.words, c.places = append(c.words, word), append(c.places, i+1)
		}
	}
	return c, nil
}

// withEquals writes each param of the call in the form --name=value, so that only this function knows the others:
// --name value, and --name alone for a yes or no. A word that starts with - is never the value of the one before, because
// it can be an option that comes after a forgotten value.
func (c call) withEquals(task *check.Task) call {
	var words []string
	var places []int
	for i := 0; i < len(c.words); i++ {
		word, place := c.words[i], c.places[i]
		if param := givenAlone(task, word); param != nil && isYesOrNo(param) {
			word += "=yes"
		} else if next := i + 1; param != nil && next < len(c.words) && c.places[next] == place+1 && !strings.HasPrefix(c.words[next], "-") {
			word += "=" + c.words[next]
			i = next
		}
		words, places = append(words, word), append(places, place)
	}
	c.words, c.places = words, places
	return c
}

// givenAlone gives the param of a word such as --name, which has no =.
func givenAlone(task *check.Task, word string) *check.Variable {
	option, isOption := strings.CutPrefix(word, "--")
	if !isOption {
		return nil
	}
	return paramOf(task, option)
}

func isYesOrNo(param *check.Variable) bool {
	return param != nil && param.Type.Kind == syntax.YesNoType && !param.Type.List
}

// hides tells whether the screen hides a part of a text.
type hides func(diagnostic.Text) bool

// takesEmpty is false for a secret without a default, because a pipeline gives an empty text for one that nobody
// created. With a default, which can only be empty, the file says that the secret can be missing.
func takesEmpty(param *check.Variable) bool {
	return param.Type.Kind == syntax.TextType && !param.Type.List && (!param.Type.Secret || param.Default != nil)
}

// goalOf reads the words of the call in the types of the params.
func goalOf(project *check.Project, c call, isHidden hides) (plan.Goal, error) {
	task := project.Task(c.task)
	if task == nil {
		return plan.Goal{}, noTask(project, c.task)
	}
	given := map[string][]value.Value{}
	for i, word := range c.words {
		option, text, hasValue := strings.Cut(strings.TrimPrefix(word, "--"), "=")
		if !strings.HasPrefix(word, "--") {
			return plan.Goal{}, noArgument(project, task, c, i, isHidden)
		}
		param := paramOf(task, option)
		if param == nil {
			return plan.Goal{}, unknownParam(task, word, c.places[i], isHidden)
		}
		if !hasValue || text == "" && !takesEmpty(param) {
			return plan.Goal{}, paramEmpty(task, param, hasValue, c.words[i+1:], isHidden)
		}
		if len(given[param.Name]) > 0 && !param.Type.List {
			return plan.Goal{}, diagnostic.New(diagnostic.ParamTwice, diagnostic.Place{}, option)
		}
		given[param.Name] = append(given[param.Name], value.NewText(text))
	}
	if c.hasArgs && !task.UsesArgs {
		return plan.Goal{}, diagnostic.New(diagnostic.NoArgs, diagnostic.Place{}, c.task)
	}
	params, err := readParams(task, given)
	if err != nil {
		return plan.Goal{}, err
	}
	goal := plan.Goal{Task: task, Params: params}
	for _, word := range c.args {
		goal.Args = append(goal.Args, value.NewText(word))
	}
	return goal, nil
}

func readParams(task *check.Task, given map[string][]value.Value) (map[string]value.Value, error) {
	params := map[string]value.Value{}
	for _, param := range task.Params {
		items, ok := given[param.Name]
		if !ok && param.Default == nil {
			return nil, diagnostic.Make(diagnostic.ParamMissing, diagnostic.Place{}, taskText(task),
				diagnostic.FromFile(syntax.Option(param.Name)), diagnostic.FromFile(param.Name))
		}
		if !ok {
			continue
		}
		v, err := readParam(&param, items)
		if err != nil {
			option := "--" + syntax.Option(param.Name)
			d := eval.NotAValueOf(err, diagnostic.Place{}, param, option, eval.AcceptedOutside(param.Type))
			if hasSecret(task) {
				d = d.WithMessage(diagnostic.Say("<option> does not take this value", diagnostic.FromFile(option))).WithSuggestion(diagnostic.Text{})
			}
			return nil, d
		}
		params[param.Name] = v
	}
	return params, nil
}

func readParam(param *check.Variable, items []value.Value) (value.Value, error) {
	raw := items[0]
	if param.Type.List {
		raw = value.NewList(items...)
	}
	return eval.ReadGiven(param.Name, param.Type, raw)
}

func noTask(project *check.Project, name string) error {
	if project.Function(name) != nil {
		return diagnostic.New(diagnostic.FunctionCalled, diagnostic.Place{}, name)
	}
	d := diagnostic.Make(diagnostic.NoTask, diagnostic.Place{}, shown(name))
	if slices.Contains(aloneOptions, name) {
		return d.WithSuggestion(diagnostic.Say("dale <option>", optionText(name)))
	}
	var names []string
	for _, task := range project.Tasks {
		names = append(names, task.Decl.Name.Name)
	}
	if near := diagnostic.Nearest(name, names); near != "" {
		return d.WithSuggestion(diagnostic.FromFile(near))
	}
	return d.WithNext(diagnostic.Say(`to see the tasks, run "dale --help"`))
}

func taskText(task *check.Task) diagnostic.Text { return diagnostic.FromFile(task.Decl.Name.Name) }

// shown keeps a word of the person on one line, because a control code can hide the error.
func shown(word string) diagnostic.Text {
	if strings.ContainsFunc(word, unicode.IsControl) {
		word = strconv.Quote(word)
	}
	return diagnostic.Outside(word)
}

func paramOf(task *check.Task, option string) *check.Variable {
	i := slices.IndexFunc(task.Params, func(p check.Variable) bool { return syntax.Option(p.Name) == option })
	if i < 0 {
		return nil
	}
	return &task.Params[i]
}

func unknownParam(task *check.Task, word string, place int, isHidden hides) error {
	option, text, hasValue := strings.Cut(strings.TrimPrefix(word, "--"), "=")
	d := diagnostic.Make(diagnostic.UnknownParam, diagnostic.Place{}, taskText(task), shown(option))
	known := slices.Clone(taskOptions)
	for _, p := range task.Params {
		known = append(known, syntax.Option(p.Name))
	}
	right := syntax.Option(option)
	if slices.Contains(taskOptions, option) {
		return d.WithMessage(diagnostic.Say("<option> takes no value", optionText(option)))
	}
	// The suggestion stands for the whole word. So it keeps the value, because --push alone says yes in the place of --psh=no.
	suggest := func(near string) error {
		if hasValue && paramOf(task, near) != nil {
			return withForm(d, task, near, text, isHidden)
		}
		if hasValue { // an option of dale takes no value, and --confirm alone is no --confrim=no
			return d
		}
		return d.WithSuggestion(optionText(near))
	}
	if slices.Contains(known, right) {
		return suggest(right)
	}
	// --no-push asks for the opposite of --push, so the near name would do what the person does not want.
	for _, no := range []string{"no-", "no"} {
		if yes, ok := strings.CutPrefix(right, no); ok {
			if p := paramOf(task, yes); p != nil && p.Type.Kind == syntax.YesNoType {
				if hasValue { // --no-push=no can mean both
					return d
				}
				return d.WithSuggestion(diagnostic.Say("<option>=no", optionText(yes)))
			}
		}
	}
	if near := diagnostic.Nearest(right, known); near != "" {
		return suggest(near)
	}
	if hasSecret(task) {
		return d.WithMessage(diagnostic.Say("<task> has no param --***", taskText(task))).WithCause(hiddenWord(task, place))
	}
	if task.UsesArgs {
		return d.WithCause(diagnostic.Say("words for a program come after --"))
	}
	return d
}

// hiddenWord names a word by its place, because in a task with a secret any word can be the secret.
func hiddenWord(task *check.Task, place int) diagnostic.Text {
	return diagnostic.Say("it is word <place> after <task>, and dale does not show it, because this task takes a secret",
		diagnostic.Count(place), taskText(task))
}

// withForm suggests --name=value for a value that the person wrote in another way. *** in its place would be a value that
// dale accepts, so a value that is or can be a secret stays out. The person copies the word to a shell, so it has the
// quotes of the shell.
func withForm(d diagnostic.Problem, task *check.Task, option, value string, isHidden hides) diagnostic.Problem {
	word := "--" + option + "="
	// --token= alone is another error without a reason, so an empty secret has no suggestion.
	if value == "" && hidesValue(task, option) {
		return d.WithNext(diagnostic.Say("write your value right after the =, as in <option>=VALUE", optionText(option)))
	}
	_, isSafe := system.ShellWord(runtime.GOOS, word+value)
	if !isSafe || hasSecret(task) || isHidden(shown(value)) {
		return d.WithNext(diagnostic.Say("write your value right after the =")).WithSuggestion(diagnostic.Say("<option>=", optionText(option)))
	}
	return d.WithSuggestion(shellWord(runtime.GOOS, word, value))
}

func noArgument(project *check.Project, task *check.Task, c call, i int, isHidden hides) error {
	word := c.words[i]
	problem := func(word diagnostic.Text) diagnostic.Problem {
		return diagnostic.Make(diagnostic.NoArgument, diagnostic.Place{}, taskText(task), word)
	}
	name, text, hasEquals := strings.Cut(word, "=")
	if option := syntax.Option(strings.TrimPrefix(name, "-")); hasEquals && paramOf(task, option) != nil {
		written := shown(word)
		if hasSecret(task) {
			written = shown(name + "=***")
		}
		return withForm(problem(written), task, option, text, isHidden)
	}
	option := ""
	if i > 0 {
		option, _, _ = strings.Cut(c.words[i-1], "=")
	}
	if hidesValue(task, option) {
		return problem(diagnostic.Say("***")).WithCause(diagnostic.Say("the space ended the value of <option>", diagnostic.FromFile(option)))
	}
	if hasSecret(task) {
		return problem(diagnostic.Say("***")).WithCause(hiddenWord(task, c.places[i]))
	}
	d := problem(shown(word))
	if word == "-h" {
		return d.WithSuggestion(optionText(shortOptions[word]))
	}
	if param := choiceWith(task, word); param != nil {
		return d.WithSuggestion(diagnostic.Say("<option>=<value>", optionText(syntax.Option(param.Name)), diagnostic.FromFile(word)))
	}
	if project.Task(word) != nil {
		return d.WithCause(diagnostic.Say("<task> is a task, and a call runs one task", diagnostic.FromFile(word))).
			WithNext(diagnostic.Say("to run several tasks, write a task with a needs for each one"))
	}
	if isYesOrNo(paramOf(task, strings.TrimPrefix(option, "--"))) {
		if answer := value.YesOrNo(word); answer == "yes" || answer == "no" {
			return d.WithCause(diagnostic.Say("<option> alone already says yes, and its value comes after the =", diagnostic.FromFile(option))).
				WithSuggestion(diagnostic.Say("<option>=<value>", diagnostic.FromFile(option), diagnostic.FromFile(answer)))
		}
	} else if option != "" {
		return d.WithCause(diagnostic.Say("the space ended the value of <option>", diagnostic.Outside(option)))
	}
	if task.UsesArgs {
		return d.WithCause(diagnostic.Say("words for a program come after --"))
	}
	return d
}

// choiceWith gives the param that has the word as one of its options.
func choiceWith(task *check.Task, word string) *check.Variable {
	i := slices.IndexFunc(task.Params, func(p check.Variable) bool { return slices.Contains(p.Type.Options, word) })
	if i < 0 {
		return nil
	}
	return &task.Params[i]
}

func paramEmpty(task *check.Task, param *check.Variable, hasEquals bool, after []string, isHidden hides) error {
	option := syntax.Option(param.Name)
	d := diagnostic.Make(diagnostic.ParamEmpty, diagnostic.Place{}, diagnostic.FromFile(option), diagnostic.FromFile(param.Name),
		diagnostic.FromFile(eval.AcceptedOutside(param.Type)))
	if hasEquals || len(after) == 0 {
		return d
	}
	if _, err := readParam(param, []value.Value{value.NewText(after[0])}); err != nil {
		return d
	}
	if strings.HasPrefix(after[0], "-") {
		if name, _, _ := strings.Cut(strings.TrimPrefix(after[0], "--"), "="); paramOf(task, name) != nil {
			return d
		}
		d = d.WithCause(diagnostic.Say("a value that starts with - needs the ="))
	}
	return withForm(d, task, option, after[0], isHidden)
}
