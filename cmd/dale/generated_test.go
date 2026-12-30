package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	// generatedFiles is how many files a normal run of the tests makes. The task fuzz makes more, for as long as it runs.
	generatedFiles = 200
	breaksCode     = 3
	leaveScript    = "#!/bin/sh\nact server >/dev/null 2>&1 &\nact leaves \"$1\"\n"
)

// FuzzARandomFileKeepsTheLawsOfDale makes a file from a number, and compares dale with a small model of the same file.
func FuzzARandomFileKeepsTheLawsOfDale(f *testing.F) {
	for seed := range uint64(generatedFiles) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed uint64) {
		t.Parallel()
		w := writeFile(seed)
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("dale %q with the environment %q, the pipe %q and the file\n%s", w.args, w.env, w.pipe, w.file())
			}
		})
		s := newStage(t, w.file(), w.env...)
		for name, text := range map[string]string{"there": "", "leave": leaveScript} {
			if err := os.WriteFile(filepath.Join(s.folder, name), []byte(text), 0o700); err != nil {
				t.Fatal(err)
			}
		}

		plan := s.play(w, append(slices.Clone(w.args), "--dry-run")...)
		plan.expectNoSecret(t)
		if plan.code != 0 || len(plan.ids) > 0 {
			t.Errorf("--dry-run ends with %d and starts %q:\n%s", plan.code, plan.ids, plan.output)
		}
		ran := s.play(w, w.args...)
		ran.expectNoSecret(t)
		ran.expectModel(t, w)
		for _, id := range ran.ids {
			if !strings.Contains(plan.output, id) {
				t.Errorf("%s ran, and the plan does not show it:\n%s", id, plan.output)
			}
		}
	})
}

// performance is what a call did.
type performance struct {
	code   int
	output string
	ids    []string // of the programs that began
	order  []string // the ids that the model knows
	said   []string // the secrets in another form, as the programs wrote them
}

// play answers the programs of a generated file. A program that ./leave left behind has to end with dale.
func (s *stage) play(w *writer, args ...string) performance {
	s.t.Helper()
	var input io.Reader
	if w.pipe != "" {
		input = strings.NewReader(w.pipe)
	}
	var p performance
	var left, leaving []*running
	c := s.startWith(input, args...)
	for ended := false; !ended; {
		select {
		case r := <-s.began:
			words := strings.SplitN(r.words+"  ", " ", 3)
			if words[1] != "" {
				p.ids = append(p.ids, words[1])
			}
			switch text := strings.TrimSpace(words[2]); words[0] {
			case "works":
				p.order = append(p.order, words[1])
				r.end(0, "")
			case "breaks":
				if text == "" {
					p.order = append(p.order, words[1])
				}
				r.end(breaksCode, "")
			case "leaves":
				p.order = append(p.order, words[1])
				leaving = append(leaving, r)
			case "server":
				left = append(left, r)
			case "mint":
				r.end(0, w.mints[words[1]])
			case "echo":
				r.end(0, text)
			case "say":
				r.end(0, p.say(words[1], text))
			case "cries":
				r.end(breaksCode, p.say(words[1], text))
			default:
				s.t.Errorf("a program that never runs began: %q", r.words)
				r.end(0, "")
			}
			if len(left) == len(leaving) { // each program that stays behind is alive when its parent ends
				for _, r := range leaving {
					r.end(0, "")
				}
			}
		case <-c.ended:
			ended = true
		}
	}
	p.code, p.output = codeOf(c.cmd.ProcessState), c.out.String()+c.errs.String()
	for _, r := range left {
		_ = r.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		if _, err := r.conn.Read(make([]byte, 1)); os.IsTimeout(err) {
			s.t.Errorf("a program is alive after dale:\n%s", p.output)
		}
	}
	return p
}

// forms are some of the ways to write a secret that section 2.5 of docs/language.md promises to hide.
var forms = []func(string) string{
	strings.TrimSpace,
	url.QueryEscape,
	func(text string) string { return hex.EncodeToString([]byte(text)) },
	func(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) },
	func(text string) string { return base64.RawURLEncoding.EncodeToString([]byte(text)) },
	func(text string) string {
		quoted, _ := json.Marshal(text)
		return string(quoted)
	},
}

// say gives the text in a form that the id chooses.
func (p *performance) say(id, text string) string {
	if strings.HasPrefix(text, around) || !strings.ContainsAny(text, secretLetters) {
		return text
	}
	form := forms[int(id[len(id)-2])%len(forms)](text)
	p.said = append(p.said, strings.Trim(form, `"`))
	return "<" + form + ">"
}

var shownAnswer = regexp.MustCompile(answerOf + "(yes|no)")

func (p performance) expectNoSecret(t *testing.T) {
	t.Helper()
	if i := strings.IndexAny(p.output, secretLetters); i >= 0 {
		t.Errorf("a part of a secret is in the output, at %.20q:\n%s", p.output[i:], p.output)
	}
	for _, form := range p.said {
		// A shorter one can be a part of another word.
		if len(form) >= 8 && strings.Contains(p.output, form) {
			t.Errorf("a secret is in the output as %q:\n%s", form, p.output)
		}
	}
	if shown := shownAnswer.FindString(p.output); shown != "" {
		t.Errorf("the output has the answer about a secret, %s:\n%s", shown, p.output)
	}
}

func (p performance) expectModel(t *testing.T, w *writer) {
	t.Helper()
	code, single := 0, len(w.names) == 1
	orders, states := map[string][]string{}, map[string]string{}
	for _, name := range w.names {
		m := w.models[name]
		switch {
		case name == "a" && code != 0: // a needs the others, and fails with the one that failed (docs/language.md 3.4)
			states[name] = "failed"
			continue
		case m.code == 0:
			states[name] = "done"
		case single: // its error is its result
			states[name] = ""
		default:
			states[name] = "failed"
		}
		orders[name] = m.order
		if code == 0 {
			code = m.code
		}
	}
	if p.code != code {
		t.Errorf("the exit code is %d, and the model says %d:\n%s", p.code, code, p.output)
	}
	for _, name := range w.names {
		mine := slices.DeleteFunc(slices.Clone(p.order), func(id string) bool { return !strings.HasPrefix(id, name) })
		if !slices.Equal(mine, orders[name]) {
			t.Errorf("%s runs %q, and the model says %q:\n%s", name, mine, orders[name], p.output)
		}
		if state := stateOf(name, p.output); state != states[name] {
			t.Errorf("the result of %s is %q, and the model says %q:\n%s", name, state, states[name], p.output)
		}
	}
}

// stateOf gives the results of a task, which are more than one word if they are not the same. A failure beside another
// task comes twice, at once and in the final list.
func stateOf(name, output string) string {
	var states []string
	for _, line := range regexp.MustCompile(`(?m)^`+name+`( \w+=\S+)* +(done|failed|skipped|stopped|waiting|running)\b`).FindAllStringSubmatch(output, -1) {
		if !slices.Contains(states, line[2]) {
			states = append(states, line[2])
		}
	}
	return strings.Join(states, " and ")
}
