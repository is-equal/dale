//go:build darwin || linux

package docstest

import (
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const othersContinue = " failed, the other tasks continue"

// places are the folders of one run, which differ from the ones that a page shows.
type places struct{ root, home, temp, bin string }

var (
	resultTime  = regexp.MustCompile(`\b(done(?:, \d+ failures? ignored: .*\))?(?:, \d+ steps? skipped.*")?|failed) {3,}[0-9][0-9.hms]*(, waited .*)?$`)
	timeStamp   = regexp.MustCompile(`\d{4}-\d\d-\d\d(-\d{6}|T\d\d:\d\d:\d\dZ)`)
	shownTemp   = regexp.MustCompile(`/tmp/dale-[\w-]+`)
	shownHome   = regexp.MustCompile(`/home/ana\b|/Users/you\b`)
	prefixed    = regexp.MustCompile(`^[\w./-]+ *\| `)
	filePlace   = regexp.MustCompile(`^(tasks\.dale):([0-9]+):`)
	ansiControl = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)
)

// onThisComputer puts the system and the processor of this computer in each text of the code
// that shows them, because a page can only show one computer.
func onThisComputer(code string, output []string) []string {
	here := map[string]string{"@system": runtime.GOOS, "@system_arch": runtime.GOARCH}
	if runtime.GOOS == "darwin" {
		here["@system"] = "macos"
	}
	lines := slices.Clone(output)
	for _, template := range printed.FindAllStringSubmatch(code, -1) {
		quoted := regexp.QuoteMeta(template[1])
		names := hole.FindAllStringSubmatch(quoted, -1)
		pattern := regexp.MustCompile("^" + hole.ReplaceAllString(quoted, "(.*?)") + "$")
		for i, line := range lines {
			found := pattern.FindStringSubmatchIndex(line)
			if found == nil {
				continue
			}
			// From the last to the first, so that the places of the earlier ones stay right.
			for j, name := range slices.Backward(names) {
				if value, isOfComputer := here[name[1]]; isOfComputer {
					line = line[:found[2*j+2]] + value + line[found[2*j+3]:]
				}
			}
			lines[i] = line
		}
	}
	return lines
}

// normalPage makes the text of a page comparable with the text of a run.
func normalPage(lines []string) []string {
	text := strings.Join(lines, "\n")
	text = strings.ReplaceAll(text, "/home/ana/my-app", "<root>")
	text = shownHome.ReplaceAllString(text, "<home>")
	text = shownTemp.ReplaceAllString(text, "<temp>")
	text = strings.ReplaceAll(text, "/usr/local/bin/", "<bin>/")
	return normal(text)
}

func normalRun(output string, at places) []string {
	text := ansiControl.ReplaceAllString(strings.ReplaceAll(output, "\r\n", "\n"), "")
	text = strings.ReplaceAll(text, `\`, "/")
	if at.temp != "" {
		text = regexp.MustCompile(regexp.QuoteMeta(at.temp)+`/[^"\s/]+`).ReplaceAllString(text, "<temp>")
	}
	for _, pair := range [][2]string{{at.root, "<root>"}, {at.home, "<home>"}, {at.bin, "<bin>"}} {
		if pair[0] != "" {
			text = strings.ReplaceAll(text, pair[0], pair[1])
		}
	}
	return normal(text)
}

// normal drops the times and the blank lines around the text, and sorts the lines of programs
// that run at the same time. It drops the line of a task that failed while others run, because the
// fake programs end so fast that no other one may run.
func normal(text string) []string {
	lines := strings.Split(timeStamp.ReplaceAllString(text, "<stamp>"), "\n")
	lines = slices.DeleteFunc(lines, func(line string) bool {
		return strings.HasSuffix(strings.TrimRight(line, "\r"), othersContinue)
	})
	for i, line := range lines {
		lines[i] = resultTime.ReplaceAllString(strings.TrimRight(line, " \t"), "$1")
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for start := 0; start < len(lines); start++ {
		end := start
		for end < len(lines) && prefixed.MatchString(lines[end]) {
			end++
		}
		slices.Sort(lines[start:end])
		start = end
	}
	return lines
}

// withoutCounters drops the line `▸ task  1 of 4` of each task, because the pages leave it out:
// reference/command.mdx says so. The lines of a `for` stay.
func withoutCounters(lines []string, code string) []string {
	tasks := definitions(code)
	var kept []string
	for _, line := range lines {
		item := itemLine.FindStringSubmatch(line + " ")
		isCounter := item != nil && strings.HasPrefix(tasks[item[1]], "task")
		isSecondBlank := line == "" && (len(kept) == 0 || kept[len(kept)-1] == "")
		if !isCounter && !isSecondBlank {
			kept = append(kept, line)
		}
	}
	return kept
}

// difference names a difference that many examples share.
func difference(want, got []string) string {
	plain := func(lines []string) string {
		return strings.Join(slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return l == "" }), "\n")
	}
	page, dale := plain(want), plain(got)
	if page == dale {
		return "ONLY blank lines differ\n"
	}
	if rest, found := strings.CutPrefix(dale, page+"\n"); found && strings.HasSuffix(rest, "failed") && !strings.Contains(rest, "\n") {
		return "ONLY the page has no result line of the failed task\n"
	}
	return ""
}

type match int

const (
	whole  match = iota // the page shows all the output
	start               // the program still runs or waits for an answer
	inside              // the page shows only an error or a warning
)

func matches(want, got []string, how match) bool {
	switch how {
	case start:
		return len(got) >= len(want) && slices.Equal(want, got[:len(want)])
	case inside:
		return strings.Contains("\n"+strings.Join(got, "\n")+"\n", "\n"+strings.Join(want, "\n")+"\n")
	}
	return slices.Equal(want, got)
}

// unwrapped moves the places of an error back by the line that the wrap adds above the piece.
func unwrapped(lines []string) []string {
	moved := slices.Clone(lines)
	for i, line := range moved {
		if place := filePlace.FindStringSubmatch(line); place != nil {
			number, _ := strconv.Atoi(place[2])
			moved[i] = place[1] + ":" + strconv.Itoa(number-1) + ":" + line[len(place[0]):]
		}
	}
	return moved
}

func TestTimesAndMachinePathsDoNotMakeARunDifferent(t *testing.T) {
	want := normalPage([]string{"", "Delete /home/ana/.x, in /tmp/dale-a-1", "test   done   9.4s"})
	got := normalRun("Delete /t/home/.x, in /t/tmp/dale-a-77\r\ntest   done   0.1s\r\n", places{home: "/t/home", temp: "/t/tmp"})

	if !matches(want, got, whole) {
		t.Fatalf("want %q, got %q", want, got)
	}
}

func TestAnyOtherDifferenceMakesARunDifferent(t *testing.T) {
	want := normalPage([]string{"error: npm is not installed", "  Cause: test uses it"})

	if matches(want, normalRun("error: npm is not installed\n Cause: test uses it\n", places{}), whole) {
		t.Fatal("the indent of a line is part of the output")
	}
}
