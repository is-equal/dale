package main

import (
	"strings"
	"testing"
)

// asked puts lines in a task that then asks about a text with their value. name has the value.
func asked(lines, name string) string {
	return "task a {\n" + lines + "  label = \"by ${" + name + "}\"\n  print label\n  confirm \"Sort ${label}?\"\n  quiet run act ${label}\n}\n"
}

func TestANameNeverMakesASecret(t *testing.T) {
	for name, one := range map[string]struct {
		file, given string
		programs    int
	}{
		"a text of the file":   {asked("  sort_key = \"name\"\n", "sort_key"), "", 0},
		"a param":              {asked("  param api_key: text\n", "api_key"), "--api-key=name", 0},
		"a variable":           {asked("  env API_TOKEN: text\n", "API_TOKEN"), "", 0},
		"an output":            {asked("  api_key = run act\n", "api_key"), "", 1},
		"an output, with type": {asked("  api_key: text = run act\n", "api_key"), "", 1},
		"an output, variable":  {asked("  env API_KEY = run act\n", "API_KEY"), "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, one.file, "API_TOKEN=name")
			c := s.start(strings.Fields("a --confirm " + one.given)...)
			for range one.programs {
				s.next().end(0, "name\n")
			}
			s.next().end(1, "the program says name\n")
			output := s.expect(c, 1)
			for _, want := range []string{"by name\n", "Sort by name?", "the program says name\n", `label is "by name"`} {
				expectText(t, output, want)
			}
		})
	}
}
