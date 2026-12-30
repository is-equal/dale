package syntax

import "testing"

// TestTheErrorOfANameThatACallTakesSaysWhatIsWrong covers the names of a task, a function and a lock, which also take -.
func TestTheErrorOfANameThatACallTakesSaysWhatIsWrong(t *testing.T) {
	for line, want := range map[string]string{
		"task tâche {":         "a name has only the letters a to z, digits, - and _, without accents",
		"function tâche {":     "a name has only the letters a to z, digits, - and _, without accents",
		"task a lock tâche {":  "a name has only the letters a to z, digits, - and _, without accents",
		"task 1build {":        "a name starts with a letter",
		"function 1build {":    "a name starts with a letter",
		"task a lock 1build {": "a name starts with a letter",
		"task _build {":        "a name starts with a letter",
	} {
		source := line + "\n  run b\n}\n"
		_, found := Parse("tasks.dale", source)
		if len(found) != 1 || found[0].Cause != want {
			t.Errorf("%s\ngot  %s\nwant the cause %q", line, texts(found, source), want)
		}
	}
}
