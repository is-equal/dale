package main

import (
	"strings"
	"testing"
)

func TestTheOutputOfACommandThatGaveNoneIsAnEmptyText(t *testing.T) {
	const block = " {\n    LIMIT\n    on error {\n      print @output\n      if @output is \"\" {\n        fail \"no output\"\n      }\n      fail \"some output\"\n    }\n  }\n}\n"
	for name, one := range map[string]struct{ command, limit, output string }{
		"out of time":     {"run act waits", "timeout 1s", "a line\n"},
		"missing program": {"run missing-program", "", ""},
		"too big":         {"run act", "", strings.Repeat("x", 16<<20+1)},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task a {\n  "+one.command+strings.Replace(block, "LIMIT", one.limit, 1))
			c := s.start("a")
			if one.output != "" {
				s.next().end(0, one.output)
			}
			output := s.expect(c, 1)
			expectText(t, output, "error: no output\n")
			if strings.Contains(output, "nil") {
				t.Errorf("the output has a nil:\n%s", output)
			}
		})
	}
}
