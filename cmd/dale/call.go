package main

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/is-equal/dale/internal/check"
	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/eval"
	"github.com/is-equal/dale/internal/lang"
	"github.com/is-equal/dale/internal/plan"
	"github.com/is-equal/dale/internal/syntax"
	"github.com/is-equal/dale/internal/value"
)

type mode int

const (
	showHelp mode = iota
	showVersion
	checkAll
	runTask
)

// call is the command line before dale reads the file.
type call struct {
	mode    mode
	task    string
	words   []string // after the task, without the options of dale
	args    []string // after --
	hasArgs bool
	dryRun  bool
	confirm bool
	plain   bool
}

var options = []string{"help", "version", "check", "fmt", "dry-run", "confirm", "env-file", "plain"}

func readCall(args []string) (call, error) {
	if len(args) == 0 {
		return call{mode: showHelp}, nil
	}
	if !strings.HasPrefix(args[0], "-") {
		return readTaskCall(args[0], args[1:])
	}
	alone := map[string]mode{"--help": showHelp, "--version": showVersion, "--check": checkAll}
	if slices.Contains(args, "--fmt") {
		return call{}, tooEarly("--fmt", lang.V04)
	}
	chosen, ok := alone[args[0]]
	if !ok {
		return call{}, wrongFirstOption(args)
	}
	if len(args) == 1 {
		return call{mode: chosen}, nil
	}
	if chosen == checkAll && isEnvFile(args[1]) {
		return call{}, tooEarly("--env-file", lang.V02)
	}
	return call{}, goesAlone(args[0])
}

func isEnvFile(word string) bool {
	return word == "--env-file" || strings.HasPrefix(word, "--env-file=")
}

func tooEarly(word string, since lang.Version) error {
	return diag.New(diag.TooEarly, diag.Place{}, word, since.String())
}

func goesAlone(option string) error {
	d := diag.New(diag.UnknownOption, diag.Place{})
	d.Message = option + " goes alone"
	return d.Because("it is about the whole file, as in dale " + option)
}

func wrongFirstOption(args []string) error {
	word := args[0]
	name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
	if slices.Contains(options, name) {
		d := diag.New(diag.UnknownOption, diag.Place{})
		d.Message = "--" + name + " needs a task"
		return d.Because("the name of the task comes first, as in dale TASK --" + name)
	}
	d := diag.New(diag.UnknownOption, diag.Place{}, name)
	d.Message = "dale has no option " + shown(strings.SplitN(word, "=", 2)[0])
	if slices.ContainsFunc(args[1:], func(w string) bool { return !strings.HasPrefix(w, "-") }) {
		return d.Because("the name of the task comes first, as in dale TASK --" + shown(name))
	}
	if near := diag.Nearest(name, options); near != "" {
		return d.Suggest("--" + near)
	}
	return d
}

func readTaskCall(task string, words []string) (call, error) {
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
		case word == "--help" || word == "--check" || word == "--fmt":
			return c, goesAlone(word)
		case isEnvFile(word):
			return c, tooEarly("--env-file", lang.V02)
		case strings.HasPrefix(word, "--confirm="):
			return c, diag.New(diag.ConfirmName, diag.Place{}, task)
		case strings.HasPrefix(word, "--dry-run=") || strings.HasPrefix(word, "--plain="):
			name, _, _ := strings.Cut(word, "=")
			d := diag.New(diag.UnknownOption, diag.Place{})
			d.Message = name + " takes no value"
			return c, d
		default:
			c.words = append(c.words, word)
		}
	}
	return c, nil
}

// goalOf reads the words of the call in the types of the params.
func goalOf(project *check.Project, c call) (plan.Goal, error) {
	task := project.Task(c.task)
	if task == nil {
		return plan.Goal{}, noTask(project, c.task)
	}
	given := map[string][]value.Value{}
	for i, word := range c.words {
		option, text, hasValue := strings.Cut(strings.TrimPrefix(word, "--"), "=")
		if !strings.HasPrefix(word, "--") {
			return plan.Goal{}, noArgument(task, c.words[:i], word)
		}
		param := paramOf(task, option)
		if param == nil {
			return plan.Goal{}, unknownParam(task, option)
		}
		if !hasValue || text == "" && (param.Type.List || param.Type.Kind != syntax.TextType) {
			return plan.Goal{}, paramEmpty(param, hasValue, c.words[i+1:])
		}
		if len(given[param.Name]) > 0 && !param.Type.List {
			return plan.Goal{}, diag.New(diag.ParamTwice, diag.Place{}, option)
		}
		given[param.Name] = append(given[param.Name], value.NewText(text))
	}
	if c.hasArgs && !task.UsesArgs {
		return plan.Goal{}, diag.New(diag.NoArgs, diag.Place{}, c.task)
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
			return nil, diag.New(diag.ParamMissing, diag.Place{}, task.Decl.Name.Name, lang.Option(param.Name), param.Name)
		}
		if !ok {
			continue
		}
		raw := items[0]
		if param.Type.List {
			raw = value.NewList(items...)
		}
		v, err := eval.Convert(param.Name, param.Type, raw)
		if err != nil {
			return nil, eval.NotAValueOf(err, param)
		}
		params[param.Name] = v
	}
	return params, nil
}

func noTask(project *check.Project, name string) error {
	if project.Function(name) != nil {
		return diag.New(diag.FunctionCalled, diag.Place{}, name)
	}
	var names []string
	for _, task := range project.Tasks {
		names = append(names, task.Decl.Name.Name)
	}
	return diag.New(diag.NoTask, diag.Place{}, shown(name)).Suggest(diag.Nearest(name, names))
}

// shown keeps a word of the person on one line, because a control code can hide the error.
func shown(word string) string {
	if strings.ContainsFunc(word, unicode.IsControl) {
		return strconv.Quote(word)
	}
	return word
}

func paramOf(task *check.Task, option string) *check.Variable {
	i := slices.IndexFunc(task.Params, func(p check.Variable) bool { return lang.Option(p.Name) == option })
	if i < 0 {
		return nil
	}
	return &task.Params[i]
}

func unknownParam(task *check.Task, option string) error {
	d := diag.New(diag.UnknownParam, diag.Place{}, task.Decl.Name.Name, shown(option))
	known := []string{"dry-run", "confirm", "plain"}
	for _, p := range task.Params {
		known = append(known, lang.Option(p.Name))
	}
	right := lang.Option(option)
	if slices.Contains(known, right) {
		return d.Suggest("--" + right)
	}
	if near := diag.Nearest(right, known); near != "" {
		return d.Suggest("--" + near)
	}
	if task.UsesArgs {
		return d.Because("words for a program come after --")
	}
	return d
}

func noArgument(task *check.Task, before []string, word string) error {
	problem := func(word string) diag.Diagnostic {
		return diag.New(diag.NoArgument, diag.Place{}, task.Decl.Name.Name, shown(word))
	}
	name, text, hasEquals := strings.Cut(word, "=")
	if option := lang.Option(name); hasEquals && paramOf(task, option) != nil {
		if hidesValue(task, option) {
			text = "***"
		}
		return problem(name + "=" + text).Suggest("--" + option + "=" + shown(text))
	}
	option := ""
	if len(before) > 0 {
		option, _, _ = strings.Cut(before[len(before)-1], "=")
	}
	if hidesValue(task, option) {
		return problem("***").Because("the space ended the value of " + option)
	}
	if param := choiceWith(task, word); param != nil {
		return problem(word).Suggest("--" + lang.Option(param.Name) + "=" + word)
	}
	if option != "" {
		return problem(word).Because("the space ended the value of " + option)
	}
	d := problem(word)
	if task.UsesArgs {
		return d.Because("words for a program come after --")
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

func paramEmpty(param *check.Variable, hasEquals bool, after []string) error {
	option := lang.Option(param.Name)
	d := diag.New(diag.ParamEmpty, diag.Place{}, option, param.Name, eval.Accepted(param.Type))
	if hasEquals || len(after) == 0 || strings.HasPrefix(after[0], "-") {
		return d
	}
	if param.Type.Secret {
		return d.Suggest("--" + option + "=***")
	}
	return d.Suggest("--" + option + "=" + shown(after[0]))
}
