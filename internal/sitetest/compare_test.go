package sitetest

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// places are the folders of one run, which differ from the ones that a page shows.
type places struct{ root, home, temp, bin string }

var (
	resultTime  = regexp.MustCompile(`\b(done|failed)   [0-9][0-9.hms]*(, waited .*)?$`)
	timeStamp   = regexp.MustCompile(`\d{4}-\d\d-\d\d(-\d{6}|T\d\d:\d\d:\d\dZ)`)
	shownTemp   = regexp.MustCompile(`/tmp/dale-[\w-]+`)
	shownHome   = regexp.MustCompile(`/home/ana\b|/Users/you\b`)
	prefixed    = regexp.MustCompile(`^[\w./-]+ *\| `)
	filePlace   = regexp.MustCompile(`^(tasks\.dale):([0-9]+):`)
	ansiControl = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)
)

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
// that run at the same time.
func normal(text string) []string {
	lines := strings.Split(timeStamp.ReplaceAllString(text, "<stamp>"), "\n")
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

func TestProgramsThatRunTogetherMayPrintInAnyOrder(t *testing.T) {
	if !matches(normalPage([]string{"go  | ready", "npm | ready"}), normalRun("npm | ready\ngo  | ready\n", places{}), whole) {
		t.Fatal("the order of the programs changed the result")
	}
}

func TestAnErrorAloneMayStandInsideALargerOutput(t *testing.T) {
	got := []string{"File      1 problem", "tasks.dale:3:1  error: x", "more"}

	if !matches(unwrapped(got[1:2]), []string{"tasks.dale:2:1  error: x"}, whole) || !matches(got[1:2], got, inside) {
		t.Fatal("the error was not found")
	}
}
