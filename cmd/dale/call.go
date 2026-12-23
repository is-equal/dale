package main

import (
	"slices"
	"strings"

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
		return call{}, wrongFirstOption(args[0])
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

func wrongFirstOption(word string) error {
	name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
	if slices.Contains(options, name) {
		d := diag.New(diag.UnknownOption, diag.Place{})
		d.Message = "--" + name + " needs a task"
		return d.Because("the name of the task comes first, as in dale TASK --" + name)
	}
	d := diag.New(diag.UnknownOption, diag.Place{}, name)
	d.Message = "dale has no option " + strings.SplitN(word, "=", 2)[0]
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
		name, text, hasValue := strings.Cut(strings.TrimPrefix(word, "--"), "=")
		if !strings.HasPrefix(word, "--") {
			return plan.Goal{}, noArgument(task, c.words[:i], word)
		}
		param := paramOf(task, name)
		if param == nil {
			return plan.Goal{}, unknownParam(task, name)
		}
		if !hasValue || text == "" && param.Type.Kind != syntax.TextType {
			return plan.Goal{}, paramEmpty(param, hasValue, c.words[i+1:])
		}
		if len(given[name]) > 0 && !param.Type.List {
			return plan.Goal{}, diag.New(diag.ParamTwice, diag.Place{}, name)
		}
		given[name] = append(given[name], value.NewText(text))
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
			return nil, diag.New(diag.ParamMissing, diag.Place{}, task.Decl.Name.Name, param.Name)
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
			return nil, eval.NotAValueOf(err, param.Name, param.Type)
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
	return diag.New(diag.NoTask, diag.Place{}, name).Suggest(diag.Nearest(name, names))
}

func paramOf(task *check.Task, name string) *check.Variable {
	i := slices.IndexFunc(task.Params, func(p check.Variable) bool { return p.Name == name })
	if i < 0 {
		return nil
	}
	return &task.Params[i]
}

func unknownParam(task *check.Task, name string) error {
	d := diag.New(diag.UnknownParam, diag.Place{}, task.Decl.Name.Name, name)
	var names []string
	for _, p := range task.Params {
		names = append(names, p.Name)
	}
	if near := diag.Nearest(name, names); near != "" {
		return d.Suggest("--" + near)
	}
	if task.UsesArgs {
		return d.Because("words for a program come after --")
	}
	return d
}

func noArgument(task *check.Task, before []string, word string) error {
	d := diag.New(diag.NoArgument, diag.Place{}, task.Decl.Name.Name, word)
	if name, _, ok := strings.Cut(word, "="); ok && paramOf(task, name) != nil {
		return d.Suggest("--" + word)
	}
	if len(before) > 0 {
		option, _, _ := strings.Cut(before[len(before)-1], "=")
		return d.Because("the space ended the value of " + option)
	}
	if task.UsesArgs {
		return d.Because("words for a program come after --")
	}
	return d
}

func paramEmpty(param *check.Variable, hasEquals bool, after []string) error {
	d := diag.New(diag.ParamEmpty, diag.Place{}, param.Name, eval.Accepted(param.Type))
	if !hasEquals && len(after) > 0 && !strings.HasPrefix(after[0], "-") {
		return d.Suggest("--" + param.Name + "=" + after[0])
	}
	return d
}
