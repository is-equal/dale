package terminal

import (
	"encoding/hex"
	"encoding/json/jsontext"
	"html"
	"regexp"
	"strings"
	"sync"
)

// escapes is one way to write a sign with other letters. dale reads the escapes of a line and does not write the ones
// of a secret, because each program chooses which signs it escapes, and with small or capital letters. The pattern also
// finds an escape that the end of the line cuts, because the line can go on.
type escapes struct {
	start   string // what each escape begins with
	pattern func() *regexp.Regexp
	text    func(escape string) string
}

var escapesOf = []escapes{
	{"%", compiled(`%[0-9A-Fa-f]{2}|%[0-9A-Fa-f]?$`), percent},
	{"+", compiled(`\+|%[0-9A-Fa-f]{2}|%[0-9A-Fa-f]?$`), percent}, // of a form, where + is a space
	{`\`, compiled(`\\u[Dd][89ABab][0-9A-Fa-f]{2}\\u[Dd][C-Fc-f][0-9A-Fa-f]{2}|\\u[0-9A-Fa-f]{4}|\\["\\/bfnrt]|\\(u[0-9A-Fa-f]{0,3})?$`), inJSON},
	{"&", compiled(`&(#[0-9]{1,7}|#[Xx][0-9A-Fa-f]{1,6}|[A-Za-z][0-9A-Za-z]{1,31});|&#?[0-9A-Za-z]{0,31}$`), inMarkup},
}

func compiled(pattern string) func() *regexp.Regexp {
	return sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(pattern) })
}

func percent(escape string) string {
	if escape == "+" {
		return " "
	}
	letter, _ := hex.DecodeString(escape[1:]) // without the two digits, the line cuts it
	return string(letter)
}

func inJSON(escape string) string {
	if escape == `\` || escape[1] == 'u' && len(escape) < len(`\u0000`) {
		return "" // the line cuts it
	}
	text, _ := jsontext.AppendUnquote(nil, `"`+escape+`"`) // half of a pair gives the text and an error
	return string(text)
}

func inMarkup(escape string) string {
	if !strings.HasSuffix(escape, ";") {
		return ""
	}
	return html.UnescapeString(escape)
}

// unescaped gives one reading for each way that the text uses.
func unescaped(line reading) []reading {
	var all []reading
	for _, way := range escapesOf {
		if !strings.Contains(line.text, way.start) {
			continue
		}
		if places := matches(line.text, way.pattern()); len(places) > 0 {
			next := replaced(line.text, places, way.text)
			next.of = &line
			all = append(all, next)
		}
	}
	return all
}
