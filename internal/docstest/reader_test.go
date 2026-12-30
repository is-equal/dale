//go:build darwin || linux

// Package docstest runs the examples of the docs website with the real dale binary and fake programs.
package docstest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/language/syntax"
)

type block struct {
	lang     string
	fragment bool
	code     string
	file     string // the file of examples/ with the code, as the page names it
	column   string
	section  int
	line     int
	note     string // the text after it, up to the next block
	above    string // the text before it in the same section, from the last block that the reader sees
	hidden   bool   // the file behind an example, in a comment that the reader of the page does not see
	answers  []rule // what the programs of a terminal block write, when its output does not show it
}

// shown is one command of a page with its output, or an output without a command.
type shown struct {
	line    int
	command string
	piped   bool // the command gives something to dale through a pipe
	output  []string
	note    string // the text of the page between this output and the next code
	answers []rule
	// The dale blocks that can be the source, the most likely first.
	sources []block
}

var (
	fenceStart = regexp.MustCompile("^( *)```([a-z]+)(.*)$")
	columnTag  = regexp.MustCompile(`<Column title="([^"]*)"`)
	answerMark = regexp.MustCompile(`^\{/\* answer: (.+) -> (.+) \*/\}$`)
	pipeCall   = regexp.MustCompile(`^(?:.+ \| (dale .+)|(dale .+) < \S+)$`)
	fileMeta   = regexp.MustCompile(`(?:^| )file="([^"]+)"`)
	// The same names as the plugin of the website accepts, website/src/plugins/example-files.mjs.
	exampleName = regexp.MustCompile(`^([\w-]+/)*[\w-]+\.dale$`)
)

const hiddenStart, hiddenEnd = "{/* dale", "*/}"

// readBlocks takes the code of a block that names a file from that file of examples.
func readBlocks(page, examples string) ([]block, error) {
	var blocks []block
	var answers []rule
	section, column, above := 0, "", ""
	lines := strings.Split(page, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "## ") {
			section++
			above = ""
		}
		if tag := columnTag.FindStringSubmatch(line); tag != nil {
			column = tag[1]
		}
		if strings.Contains(line, "</Column>") {
			column = ""
		}
		if mark := answerMark.FindStringSubmatch(line); mark != nil {
			call := shellWords(mark[1])
			answers = append(answers, rule{Program: call[0], Args: call[1:], Stdout: mark[2] + "\n"})
			continue
		}
		fence := fenceStart.FindStringSubmatch(line)
		closing, hidden := "", line == hiddenStart
		if hidden {
			fence, closing = []string{"", "", "dale", ""}, hiddenEnd
		}
		if fence == nil {
			above += line + "\n"
			if len(blocks) > 0 {
				blocks[len(blocks)-1].note += line + "\n"
			}
			continue
		}
		if !hidden {
			closing = fence[1] + "```"
		}
		start := i + 1
		var code []string
		for i++; i < len(lines) && lines[i] != closing; i++ {
			code = append(code, strings.TrimPrefix(lines[i], fence[1]))
		}
		next := block{
			lang:     fence[2],
			fragment: slices.Contains(strings.Fields(fence[3]), "fragment"),
			code:     strings.Join(code, "\n") + "\n",
			column:   column,
			section:  section,
			line:     start,
			hidden:   hidden,
			above:    above,
		}
		if named := fileMeta.FindStringSubmatch(fence[3]); named != nil {
			text, err := exampleFile(examples, named[1], code)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", start, err)
			}
			next.code, next.file = text, named[1]
		}
		if !hidden {
			above = ""
		}
		if next.lang == "terminal" {
			next.answers, answers = answers, nil
		}
		blocks = append(blocks, next)
	}
	return blocks, nil
}

// exampleFile reads the file that a block names. The block itself has no code, so the page and the file
// cannot say two things.
func exampleFile(examples, name string, code []string) (string, error) {
	if len(code) > 0 {
		return "", fmt.Errorf("the block names %s and has code too", name)
	}
	if !exampleName.MatchString(name) {
		return "", fmt.Errorf("%s is not a path of examples/ such as words/run/basic-example.dale", name)
	}
	text, err := os.ReadFile(filepath.Join(examples, filepath.FromSlash(name)))
	return strings.ReplaceAll(string(text), "\r\n", "\n"), err
}

func readShown(blocks []block) []shown {
	var all []shown
	for i, b := range blocks {
		if b.lang != "terminal" {
			continue
		}
		for _, one := range splitCommands(b) {
			if one.command == "" {
				one.command = wrongCall(blocks[:i])
			}
			one.sources = byExcerpt(sourcesFor(one.command, blocks[:i], blocks[i:], b.section), one.output)
			all = append(all, one)
		}
	}
	return all
}

// wrongCall gives the command of an error that has none, when the mistake of the page is a call.
func wrongCall(above []block) string {
	for _, b := range slices.Backward(above) {
		if b.lang == "terminal" {
			break
		}
		if call, isCall := strings.CutPrefix(b.code, "$ "); isCall && b.column == "This does not work" {
			return strings.TrimSpace(call)
		}
	}
	return ""
}

func splitCommands(terminal block) []shown {
	var all []shown
	for i, line := range strings.Split(strings.TrimRight(terminal.code, "\n"), "\n") {
		next := shown{line: terminal.line + i, note: terminal.note, answers: terminal.answers}
		if command, found := strings.CutPrefix(line, "$ "); found {
			next.command = command
			if call := pipeCall.FindStringSubmatch(command); call != nil {
				next.command, next.piped = call[1]+call[2], true
			}
			all = append(all, next)
			continue
		}
		if len(all) == 0 {
			all = append(all, next)
		}
		last := &all[len(all)-1]
		last.output = append(last.output, line)
	}
	return all
}

// sourcesFor takes the blocks that define the task of the command, the nearest above first, and then the
// ones below. Without one, it takes the blocks of the same section, or all the blocks above when the
// section has none.
func sourcesFor(command string, above, below []block, section int) []block {
	var all, near []block
	for _, b := range slices.Backward(above) {
		if b.lang != "dale" {
			continue
		}
		all = append(all, b)
		if b.section == section {
			near = append(near, b)
		}
	}
	if task := taskOf(command); task != "" {
		definesTask := regexp.MustCompile(`(?m)^(task|function) ` + regexp.QuoteMeta(task) + `( |$)`)
		for _, blocks := range [][]block{all, below} {
			defining := slices.DeleteFunc(slices.Clone(blocks), func(b block) bool { return b.lang != "dale" || !definesTask.MatchString(b.code) })
			if len(defining) > 0 {
				return defining
			}
		}
	}
	if len(near) > 0 {
		return near
	}
	return all
}

// shellWords splits a command of a page. The pages use only double quotes.
func shellWords(command string) []string {
	words := word.FindAllString(command, -1)
	for i, w := range words {
		words[i] = unquote.Replace(w)
	}
	return words
}

// taskOf gives "" for a command that names no task.
func taskOf(command string) string {
	words := shellWords(command)
	at := slices.Index(words, "dale")
	if at < 0 || at+1 >= len(words) || strings.HasPrefix(words[at+1], "-") {
		return ""
	}
	return words[at+1]
}

// otherForms has the form of each page whose name does not give it. A page of a later word that is not here
// runs, so a missing line fails the test and never skips a page.
var otherForms = map[string]syntax.Form{
	"compare":      syntax.FormCompare,
	"env-path":     syntax.FormEnvPathPrepend,
	"json-new":     syntax.FormNewJSON,
	"json-where":   syntax.JSONGet,
	"number-value": syntax.FormNumber,
	"text-pad":     syntax.TextPadLeft,
}

// versionOfPage gives the version in which the word of a page arrives, as the words of dale say it.
func versionOfPage(page string) syntax.LanguageVersion {
	name, isReference := strings.CutPrefix(page, "reference/")
	if !isReference {
		return syntax.V01
	}
	if since, isReady := syntax.ReadyValue("@" + strings.ReplaceAll(name, "-", "_")); isReady {
		return since
	}
	if form, isOther := otherForms[name]; isOther {
		return syntax.Since(form)
	}
	return syntax.Since(syntax.Form(strings.Replace(name, "-", " ", 1)))
}

// readPages gives the blocks of each page of the default language, by its path without the extension.
func readPages(docs, examples string) (map[string][]block, error) {
	pages := map[string][]block{}
	err := filepath.WalkDir(docs, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "pt-br" || entry.Name() == "es") {
			return filepath.SkipDir
		}
		ext := filepath.Ext(path)
		if entry.IsDir() || (ext != ".md" && ext != ".mdx") {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(docs, path)
		if err != nil {
			return err
		}
		blocks, err := readBlocks(strings.ReplaceAll(string(text), "\r\n", "\n"), examples)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		pages[filepath.ToSlash(strings.TrimSuffix(name, ext))] = blocks
		return nil
	})
	return pages, err
}
