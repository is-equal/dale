package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

var timeAtTheEnd = regexp.MustCompile(` +[0-9.]+m?s`)

// withoutTime also leaves out the quotes, because a plan shows a question as the file writes it.
func withoutTime(output string) string {
	return strings.ReplaceAll(timeAtTheEnd.ReplaceAllString(output, ""), `"`, "")
}

// expectSame runs two forms of the same file and wants the same output and the same programs.
func expectSame(t *testing.T, first, second string, calls ...[]string) {
	t.Helper()
	for _, args := range calls {
		want, wantOrder := newStage(t, first).perform(0, nil, args...)
		got, order := newStage(t, second).perform(0, nil, args...)
		if withoutTime(got) != withoutTime(want) || !slices.Equal(order, wantOrder) {
			t.Errorf("%v\n%s\ngot  %v\n%s\nwant %v\n%s", args, second, order, got, wantOrder, want)
		}
	}
}

func TestTheQuotesOfAnOptionOfAYesOrNoAndOfAProgramChangeNothing(t *testing.T) {
	file := func(quote string) string {
		q := func(word string) string { return quote + word + quote }
		return `
task release {
  needs ship to=` + q("production") + `
}

task ship {
  param to: ` + q("staging") + ` or ` + q("production") + ` = ` + q("staging") + `
  param loud: yes or no = ` + q("yes") + `
  env MODE: fast or slow = ` + q("slow") + `
  place = to
  if to is not ` + q("production") + ` and loud is ` + q("yes") + ` {
    place = ` + q("production") + `
  }
  talk = loud
  talk = ` + q("no") + `
  if talk {
    run act talk
  }
  talk = ` + q("yes") + `
  if talk {
    run act loud
  }
  if program ` + q("act") + ` exists {
    run act ${to} ${place} ${MODE} ${loud}
  }
}
`
	}
	expectSame(t, file(""), file(`"`), []string{"release"}, []string{"ship"}, []string{"ship", "--to=production", "--loud=no"}, []string{"ship", "--dry-run"}, []string{"--check"})
}

func TestAnOptionInQuotesHasNoQuotesInAnErrorEither(t *testing.T) {
	const file = "task a {\n  run ship to=\"b\"\n}\nfunction ship {\n  param to: b or c\n  place = to\n  place = \"c\"\n  loud = yes\n  loud = \"no\"\n  run act ${place} ${loud}\n}\n"
	output, _ := newStage(t, file).perform(1, []string{"c no"}, "a")
	expectText(t, output, "place is c\n")
	expectText(t, output, "loud is no\n")
}
