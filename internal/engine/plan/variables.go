package plan

import (
	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/system"
)

func checkVariables(project *check.Project, env system.Env, tasks []*check.Task) (required map[string]bool, err error) {
	required = map[string]bool{}
	for _, task := range tasks {
		for _, variable := range task.Env {
			required[variable.Name] = true
			if IsMissing(env, variable) {
				d := diagnostic.New(diagnostic.EnvMissing, diagnostic.Place{}, task.Decl.Name.Name, variable.Name)
				d.Next = NextForMissing(project, env, variable)
				return nil, d
			}
			if d := WrongName(project, env, variable, task.Decl.Name.Name); d != nil {
				return nil, *d
			}
			if err := eval.CheckVariable(env, variable); err != nil {
				return nil, err
			}
		}
	}
	return required, nil
}

// IsMissing tells whether a variable has no value and no default.
func IsMissing(env system.Env, variable check.Variable) bool {
	text, _ := env.Lookup(variable.Name)
	return text == "" && variable.Default == nil
}

// NextForMissing gives nothing if the environment has no name that is almost the same.
func NextForMissing(project *check.Project, env system.Env, variable check.Variable) string {
	near := env.Near(variable.Name, project.Variables())
	if near == "" {
		return ""
	}
	return "the environment has " + near + ". If it is this variable, rename it to " + variable.Name
}

// WrongName finds a variable that would silently get its default because the environment has its name with a
// typing mistake. An empty variable has the right name, so a person who needs both names can set it to anything.
func WrongName(project *check.Project, env system.Env, variable check.Variable, task string) *diagnostic.Problem {
	if _, isSet := env.Lookup(variable.Name); isSet || variable.Default == nil {
		return nil
	}
	near := env.Near(variable.Name, project.Variables())
	if near == "" {
		return nil
	}
	d := diagnostic.New(diagnostic.EnvNear, diagnostic.Place{}, variable.Name, near, task)
	d.Next = "rename " + near + " to " + variable.Name +
		".\nIf both names are right, set " + variable.Name + " too, also when you want its default"
	return &d
}
