// Package sitetest runs the examples of the docs site with the real dale binary and fake programs.
package sitetest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type block struct {
	lang     string
	fragment bool
	code     string
	column   string
	section  int
	line     int
	note     string // the text after it, up to the next block
}

// shown is one command of a page with its output, or an output without a command.
type shown struct {
	line    int
	command string
	output  []string
	note    string // the text of the page between this output and the next code
	// The dale blocks that can be the source, the most likely first.
	sources []block
}

var (
	fenceStart = regexp.MustCompile("^( *)```([a-z]+)(.*)$")
	columnTag  = regexp.MustCompile(`<Column title="([^"]*)"`)
)

func readBlocks(page string) []block {
	var blocks []block
	section, column := 0, ""
	lines := strings.Split(page, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "## ") {
			section++
		}
		if tag := columnTag.FindStringSubmatch(line); tag != nil {
			column = tag[1]
		}
		if strings.Contains(line, "</Column>") {
			column = ""
		}
		fence := fenceStart.FindStringSubmatch(line)
		if fence == nil {
			if len(blocks) > 0 {
				blocks[len(blocks)-1].note += line + "\n"
			}
			continue
		}
		start := i + 1
		var code []string
		for i++; i < len(lines) && lines[i] != fence[1]+"```"; i++ {
			code = append(code, strings.TrimPrefix(lines[i], fence[1]))
		}
		blocks = append(blocks, block{
			lang:     fence[2],
			fragment: slices.Contains(strings.Fields(fence[3]), "fragment"),
			code:     strings.Join(code, "\n") + "\n",
			column:   column,
			section:  section,
			line:     start,
		})
	}
	return blocks
}

func readShown(blocks []block) []shown {
	var all []shown
	for i, b := range blocks {
		if b.lang != "terminal" {
			continue
		}
		for _, one := range splitCommands(b) {
			one.sources = byExcerpt(sourcesFor(one.command, blocks[:i], b.section), one.output)
			all = append(all, one)
		}
	}
	return all
}

func splitCommands(terminal block) []shown {
	var all []shown
	for i, line := range strings.Split(strings.TrimRight(terminal.code, "\n"), "\n") {
		if command, found := strings.CutPrefix(line, "$ "); found {
			all = append(all, shown{line: terminal.line + i, command: command, note: terminal.note})
			continue
		}
		if len(all) == 0 {
			all = append(all, shown{line: terminal.line + i, note: terminal.note})
		}
		last := &all[len(all)-1]
		last.output = append(last.output, line)
	}
	return all
}

// sourcesFor takes the blocks that define the task of the command, the nearest first. Without one, it takes
// the blocks of the same section, or all the blocks above when the section has none.
func sourcesFor(command string, above []block, section int) []block {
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
		definesTask := regexp.MustCompile(`(?m)^task ` + regexp.QuoteMeta(task) + `( |$)`)
		defining := slices.DeleteFunc(slices.Clone(all), func(b block) bool { return !definesTask.MatchString(b.code) })
		if len(defining) > 0 {
			return defining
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

var (
	versionID    = regexp.MustCompile(`id: '([0-9.]+)'`)
	versionWords = regexp.MustCompile(`(?s)words: \[(.*?)\]`)
	pageSlug     = regexp.MustCompile(`'(reference/[\w-]+)'`)
)

// laterWords reads src/versions.mjs: the page of each word that comes after the first version.
func laterWords(versions string) map[string]string {
	words := map[string]string{}
	ids := versionID.FindAllStringSubmatchIndex(versions, -1)
	for i, id := range ids {
		if i == 0 {
			continue
		}
		end := len(versions)
		if i+1 < len(ids) {
			end = ids[i+1][0]
		}
		list := versionWords.FindString(versions[id[0]:end])
		for _, slug := range pageSlug.FindAllStringSubmatch(list, -1) {
			words[slug[1]] = versions[id[2]:id[3]]
		}
	}
	return words
}

// readPages gives the pages of the default language, by their path without the extension.
func readPages(docs string) (map[string]string, error) {
	pages := map[string]string{}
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
		pages[filepath.ToSlash(strings.TrimSuffix(name, ext))] = strings.ReplaceAll(string(text), "\r\n", "\n")
		return nil
	})
	return pages, err
}

func TestTheWordsOfLaterVersionsAreReadFromTheVersionPlan(t *testing.T) {
	words := laterWords("{ id: '0.1', words: [] }, { id: '0.2', words: [\n 'reference/include',\n ], features: ['reference/run'] }")

	if len(words) != 1 || words["reference/include"] != "0.2" {
		t.Fatalf("got %v", words)
	}
}
