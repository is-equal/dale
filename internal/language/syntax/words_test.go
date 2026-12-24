package syntax

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// pages has the forms and the ready values whose page does not have their name.
var pages = map[string]string{
	"a comparison with <, <=, > or >=": "compare",
	"env PATH prepend":                 "env-path",
	"env PATH append":                  "env-path",
	"text pad left":                    "text-pad",
	"text pad right":                   "text-pad",
	"json":                             "json-get",
	"json { }":                         "json-new",
	"json add":                         "json-set",
	"json remove":                      "json-set",
	"version major, minor, patch and prerelease": "version",
}

// partOfAPage has the forms that arrive in another version than the page that tells about them.
var partOfAPage = map[string]bool{
	"for with to": true, "math with % and ^": true, "program path": true,
	"env PATH remove": true, "env PATH contains": true,
}

func TestAWordArrivesInTheVersionThatTheWebsiteShows(t *testing.T) {
	website := versionsOfTheWebsite(t)
	shown := map[string]bool{}
	check := func(name string, got LanguageVersion) {
		page := strings.NewReplacer(" ", "-", "_", "-", "@", "").Replace(name)
		if special, ok := pages[name]; ok {
			page = special
		}
		shown[page] = true
		if want := website[page]; got.String() != want {
			t.Errorf("%s arrives in %s, and the page %s says %q", name, got, page, want)
		}
	}
	for form, since := range later {
		if !partOfAPage[string(form)] {
			check(string(form), since)
		}
	}
	for name, since := range ready {
		if since > V01 {
			check(name, since)
		}
	}
	notAForm := map[string]bool{"number-value": true, "json-where": true}
	for page, version := range website {
		if !shown[page] && !notAForm[page] {
			t.Errorf("no form has the page %s, which arrives in %s", page, version)
		}
	}
}

func TestAReservedWordHasAFreeNameReady(t *testing.T) {
	used := map[string]bool{"path": true, "items": true, "my_list": true}
	isTaken := func(name string) bool { return used[name] }
	for word, want := range map[string]string{
		"version": "app_version", "file": "my_file", "list": "", "spawn": "my_spawn", "size": "size",
	} {
		if got := FreeName(word, isTaken); got != want {
			t.Errorf("%s: got %q, want %q", word, got, want)
		}
	}
	for word := range starters {
		if free := FreeName(word, func(string) bool { return false }); !IsValueName(free) || IsReserved(free) {
			t.Errorf("%s has the name %q, which no value can take", word, free)
		}
	}
}

func TestTheFirstWordOfEachFormIsReserved(t *testing.T) {
	notAWord := map[string]bool{"a": true, "math": true}
	for form := range later {
		if first := strings.Fields(string(form))[0]; !notAWord[first] && !IsReserved(first) {
			t.Errorf("%s can be the name of a value", first)
		}
	}
}

// versionsOfTheWebsite gives the version of each page that does not belong to the first one.
func versionsOfTheWebsite(t *testing.T) map[string]string {
	t.Helper()
	plan, err := os.ReadFile("../../../website/src/versions.mjs")
	if err != nil {
		t.Fatal(err)
	}
	versions, current := map[string]string{}, ""
	for _, match := range regexp.MustCompile(`id: '([^']+)'|'reference/([^']+)',`).FindAllStringSubmatch(string(plan), -1) {
		if match[1] != "" {
			current = match[1]
			continue
		}
		versions[match[2]] = current
	}
	return versions
}
