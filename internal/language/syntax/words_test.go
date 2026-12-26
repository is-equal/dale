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

func TestAFormOfALaterVersionIsAnErrorWithItsVersion(t *testing.T) {
	inTask := func(step string) string { return "task t {\n  " + closedBlock(step) + "\n}\n" }
	tests := []struct {
		form   Form
		source string
	}{
		{FormInclude, `include "b.dale"`},
		{FormLock, "task t lock db {\n  run a\n}\n"},
		{FormNumber, inTask("x = 1")},
		{FormNumber, inTask(`x: number = "a"`)},
		{FormVersionType, inTask("x = 1.2.3")},
		{FormVersionType, inTask(`x: version = "a"`)},
		{FormVersionType, inTask("if a is 1.x {")},
		{FormJSONType, inTask(`x: json = "a"`)},
		{FormNil, inTask("x = nil")},
		{FormCompare, inTask("if a < b {")},
		{FormMath, inTask("x = a - b")},
		{FormMathRest, inTask("x = a % b")},
		{FormRange, inTask("for x in a to b {")},
		{FormSkip, inTask("skip")},
		{FormSpawn, inTask("spawn {\n    run a\n  }")},
		{FormWait, inTask("wait")},
		{FormStdoutFile, inTask("run a {\n    stdout file \"b\"\n  }")},
		{FormTemporaryFolder, inTask("x = folder temporary")},
		{FormNewJSON, inTask("x = json {\n    a = \"b\"\n  }")},
		{FormEnvPathPrepend, inTask(`env PATH prepend "a"`)},
		{FormEnvPathAppend, inTask(`env PATH append "a"`)},
		{FormEnvPathRemove, inTask(`env PATH remove "a"`)},
		{FormDownload, inTask("download url to a")},
		{FormRequest, inTask("request GET url")},
		{FormResponse, inTask("response a status")},
		{EnvExists, inTask("if env A exists {")},
		{EnvPathContains, inTask(`if env PATH contains "a" {`)},
		{ProgramPath, inTask("x = program a path")},
		{FileSize, inTask(`x = file "a" size`)},
		{FileSHA256, inTask(`x = file "a" sha256`)},
		{FileWrite, inTask(`file "a" write "b"`)},
		{FileAppend, inTask(`file "a" append "b"`)},
		{FileCopy, inTask(`file "a" copy to "b"`)},
		{FileMove, inTask(`file "a" move to "b"`)},
		{FileDelete, inTask(`file "a" delete`)},
		{FolderList, inTask(`x = folder "a" list`)},
		{FolderCreate, inTask(`folder "a" create`)},
		{FolderCopy, inTask(`folder "a" copy to "b"`)},
		{FolderMove, inTask(`folder "a" move to "b"`)},
		{FolderDelete, inTask(`folder "a" delete`)},
		{TextFind, inTask(`x = text a find "b"`)},
		{TextMatches, inTask("if text a matches /b/ {")},
		{TextReplace, inTask(`x = text a replace "b" with "c"`)},
		{TextSplit, inTask(`x = text a split ","`)},
		{TextUpper, inTask("x = text a upper")},
		{TextLower, inTask("x = text a lower")},
		{TextTrim, inTask("x = text a trim")},
		{TextFloor, inTask("x = text a floor")},
		{TextPadLeft, inTask(`x = text a pad left b with "0"`)},
		{TextPadRight, inTask(`x = text a pad right b with "0"`)},
		{ListContains, inTask(`if list a contains "b" {`)},
		{ListItem, inTask("x = list a item b")},
		{ListJoin, inTask(`x = list a join ","`)},
		{ListSort, inTask("x = list a sort")},
		{ListSize, inTask("x = list a size")},
		{JSONGet, inTask(`x = json a get "b"`)},
		{JSONKeys, inTask("x = json a keys")},
		{JSONSet, inTask(`json a set "b" to "c"`)},
		{JSONAdd, inTask(`json a add "b" to "c"`)},
		{JSONRemove, inTask(`json a remove "b"`)},
		{VersionBump, inTask("x = version a bump major")},
		{VersionLatest, inTask("x = version a latest")},
		{VersionPart, inTask("x = version a major")},
	}
	tested := map[Form]bool{}
	for _, test := range tests {
		tested[test.form] = true
		if Arrived(test.form) {
			continue
		}
		want := test.form.Name() + " comes in version " + Since(test.form).String()
		if _, found := Parse("tasks.dale", test.source); len(found) != 1 || found[0].Message != want {
			t.Errorf("want only %q\n%s", want, texts(found, test.source))
		}
	}
	for form := range later {
		if !tested[form] {
			t.Errorf("no row has %s", form)
		}
	}
}

func TestEachVerbHasAForm(t *testing.T) {
	code, err := os.ReadFile("form.go")
	if err != nil {
		t.Fatal(err)
	}
	forms := map[Form]bool{}
	for _, match := range regexp.MustCompile(`Form = "([^"]+)"`).FindAllStringSubmatch(string(code), -1) {
		forms[Form(match[1])] = true
	}
	for family, verbs := range starters {
		for _, verb := range verbs {
			if form := FormOf(family, verb); !forms[form] {
				t.Errorf("%s %s has no form, so dale takes it and does nothing", family, verb)
			}
		}
	}
}
