package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
)

// firstHelp is the help of a folder without a file, for a person who just installed dale.
const firstHelp = `Usage
  dale TASK [--name=value]... [OPTIONS] [-- WORDS]

Options after a task
  --dry-run   Shows what the task would do, and runs nothing
  --confirm   Approves every question of the call when there is no person
  --plain     Writes only plain text, without color or animation
  --help      Shows the params of the task, and runs nothing
  -- WORDS    Passes the words after -- on to a program

Options that go alone
  --help      Lists the tasks
  --check     Checks the file and the computer, and runs nothing
  --version   Shows the version of dale

There is no tasks.dale in this folder or in the ones above.
To start, create the file tasks.dale with this task, and run "dale hello":

  task hello {
    help "Says hello"
    print "Hello"
  }`

func (p *project) help() []string {
	if len(p.check.Tasks) == 0 {
		return []string{fileName + " has no task"}
	}
	return slices.Concat([]string{"Tasks"}, taskList(p.check.Tasks), []string{
		"",
		"To see the params of a task: dale TASK --help",
		"To see what a task does without running it: dale TASK --dry-run",
		"To check the file and the computer: dale --check",
	})
}

// taskHelp is the help of one task. It reads no variable of the environment, so it cannot show a secret of one.
func taskHelp(task *check.Task) []string {
	name := task.Decl.Name.Name
	lines := []string{name}
	if text := helpText(task); text != "" {
		lines[0] += "   " + text
	}
	call := "dale " + name
	var params [][2]string
	for _, param := range task.Params {
		option := "--" + syntax.Option(param.Name)
		params = append(params, [2]string{option, paramText(param)})
		if param.Default == nil {
			call += " " + option + "=value"
		}
	}
	if len(params) > 0 {
		lines = append(append(lines, "", "Params"), columns(params)...)
	}
	if len(task.Needs) > 0 {
		lines = append(append(lines, "", "Needs"), taskList(task.Needs)...)
	}
	if task.UsesArgs {
		call += " [-- args]"
	}
	return append(lines, "", "To run it: "+call, "To see what it does without running it, add --dry-run")
}

func taskList(tasks []*check.Task) []string {
	var rows [][2]string
	for _, task := range tasks {
		name := task.Decl.Name.Name
		if task.UsesArgs {
			name += " [-- args]"
		}
		rows = append(rows, [2]string{name, helpText(task)})
	}
	return columns(rows)
}

func columns(rows [][2]string) []string {
	width := 0
	for _, row := range rows {
		width = max(width, len(row[0]))
	}
	var lines []string
	for _, row := range rows {
		lines = append(lines, strings.TrimRight(fmt.Sprintf("  %-*s   %s", width, row[0], row[1]), " "))
	}
	return lines
}

func helpText(task *check.Task) string {
	if task.Decl.Help == nil {
		return ""
	}
	// A line break would start a line at the left of the list, so it shows as \n.
	return diagnostic.FromFile(joined(task.Decl.Help)).OneLine().String()
}

// joined gives a text with each of its values as ${name}.
func joined(text *syntax.Text) string {
	var all strings.Builder
	for _, part := range text.Parts {
		if part.Name != nil {
			all.WriteString("${" + part.Name.Name + "}")
			continue
		}
		all.WriteString(part.Text)
	}
	return all.String()
}

// paramText says what a param takes, as in "staging, production (default: staging)".
func paramText(param check.Variable) string {
	accepted := eval.Accepted(param.Type)
	if param.Type.List {
		accepted += ", can repeat"
	}
	switch {
	case param.Default == nil:
		return accepted + " (required)"
	case param.Type.Secret:
		return accepted + " (has a default)"
	}
	return accepted + " (default: " + written(param.Default) + ")"
}

// written gives a default as the file writes it: a written value or the name of one.
func written(e syntax.Expr) string {
	// Of the other values, the parser takes only nil as a default.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.Text:
		return diagnostic.Quoted(joined(e))
	case *syntax.Number:
		return e.Raw
	case *syntax.Version:
		return e.Raw
	case *syntax.OptionWord:
		return e.Raw
	case *syntax.YesNo:
		if e.Value {
			return "yes"
		}
		return "no"
	case *syntax.Name:
		return e.Name
	case *syntax.List:
		items := make([]string, len(e.Items))
		for i, item := range e.Items {
			items[i] = written(item)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return "nil"
}
