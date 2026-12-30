package main

import (
	"regexp"
	"strings"
	"testing"
)

// Each program of these files fails as many times as its last word says, and then works.
const checkFunctions = `
function one {
  for s in ["db"] {
    run act ${s} 2
  }
}

function two {
  for s in ["db", "api"] {
    run act ${s} 1
  }
}

function nested {
  check one {
    interval 1ms
    timeout 1m
  }
  run act outer 2
}

function never {
  for s in ["db"] {
    run act ${s} always
  }
}

function silent {
  if @system is windows or @system is not windows {
    fail "not yet"
  }
}
`

// ofTask finds what the parallel task t wrote.
var ofTask = regexp.MustCompile(`(?m)^t +\| (.*\n)`)

// readyTime is the time of a check that worked. It is the real time of the tries, and a slow machine needs seconds.
var readyTime = regexp.MustCompile(`Ready after [^,]*, `)

func withoutReadyTime(output string) string {
	return readyTime.ReplaceAllString(output, "Ready after <time>, ")
}

// A for and a check inside a check change nothing that the person sees. The item around it has one line, before all that
// the check says.
func TestACheckIsOneStepOfItsItem(t *testing.T) {
	const until, short = " {\n interval 1ms\n timeout 1m\n}\n", " {\n interval 1ms\n timeout 1s\n}\n"
	for name, one := range map[string]struct {
		steps string
		want  string // all the lines above the result
	}{
		"one item":                {"check one" + until, "Ready after 0s, 2 tries failed before: one (exit code 1)\n"},
		"two items":               {"check two" + until, "Ready after 0s, 2 tries failed before: two (exit code 1)\n"},
		"twice":                   {"check one" + until + "print \"x\"\ncheck one" + until, "Ready after 0s, 2 tries failed before: one (exit code 1)\nx\n"},
		"after a for":             {"for s in [\"db\"] {\nprint s\n}\ncheck one" + until, "> db  1 of 1\ndb\nReady after 0s, 2 tries failed before: one (exit code 1)\n"},
		"in a check":              {"check nested" + until, "Ready after 0s, 2 tries failed before: nested (exit code 1)\n"},
		"a program":               {"check act a 1" + until, "Ready after 0s, 1 try failed before: act a 1 (exit code 1)\n"},
		"in a for":                {"for target in [\"dev\", \"prod\"] {\nprint target\ncheck two" + until + "print \"x\"\n}\n", "> dev  1 of 2\ndev\nReady after 0s, 2 tries failed before: two (exit code 1)\nx\n> prod  2 of 2\nprod\nx\n"},
		"alone in one":            {"for target in [\"dev\"] {\ncheck nested" + until + "}\n", "> dev  1 of 1\nReady after 0s, 2 tries failed before: nested (exit code 1)\n"},
		"in two":                  {"for a in [\"a\"] {\nfor b in [\"b\", \"c\"] {\ncheck one" + until + "}\nprint a\n}\n", "> a  1 of 1\n> b  1 of 2\nReady after 0s, 2 tries failed before: one (exit code 1)\n> c  2 of 2\n> a  1 of 1\na\n"},
		"in an on error":          {"run act a always {\non error {\nfor target in [\"dev\"] {\ncheck one" + until + "}\n}\n}\n", "act a always\n> dev  1 of 1\nReady after 0s, 2 tries failed before: one (exit code 1)\n"},
		"in an on exit":           {"on exit {\nfor target in [\"dev\"] {\ncheck two" + until + "}\n}\nprint \"x\"\n", "x\n> dev  1 of 1\nReady after 0s, 2 tries failed before: two (exit code 1)\n"},
		"no program, out of time": {"for target in [\"dev\", \"prod\"] {\ncheck silent" + short + "}\n", "> dev  1 of 2\n\ntasks.dale:3:1  error: check ran out of time after 1s\n  Cause: not yet\n"},
		"out of time":             {"for target in [\"dev\"] {\ncheck never" + short + "}\n", "> dev  1 of 1\nact db always\n\ntasks.dale:3:1  error: check ran out of time after 1s\n  Cause: act failed with exit code 1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, besides("task t {\n"+one.steps+"}\n"+checkFunctions+"\ntask other {\n  run act other 0\n}\n", "t"))
			s.joined = true
			if got, _, _ := strings.Cut(s.playTries("t"), "t   done"); withoutReadyTime(strings.TrimSpace(got)) != withoutReadyTime(strings.TrimSpace(one.want)) {
				t.Errorf("there is:\n%s\nwant:\n%s", got, one.want)
			}
			// The failure of a parallel task comes at the end, below the line of its item.
			want := one.want
			if _, _, fails := strings.Cut(want, "\n\n"); fails {
				want = want[:strings.Index(want, "\n")+1]
			}
			got := ""
			for _, line := range ofTask.FindAllStringSubmatch(s.playTries("with-t"), -1) {
				got += line[1]
			}
			if withoutReadyTime(got) != withoutReadyTime(want) {
				t.Errorf("in parallel, there is:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// playTries runs dale to its end, without the line about the warnings. Each program says its words when it fails.
func (s *stage) playTries(call string) string {
	s.t.Helper()
	tries := map[string]int{}
	c := s.start(call)
	for {
		select {
		case r := <-s.began:
			tries[r.words]++
			if times := r.words[strings.LastIndex(r.words, " ")+1:]; times == "always" || tries[r.words] <= int(times[0]-'0') {
				r.end(1, "act "+r.words+"\n")
				continue
			}
			r.end(0, "")
		case <-c.ended:
			output := strings.ReplaceAll(c.out.String(), "▸", ">")
			if first, rest, _ := strings.Cut(output, "\n"); strings.Contains(first, "warning") {
				return rest
			}
			return output
		}
	}
}
