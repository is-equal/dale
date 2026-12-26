package jsondoc

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"io"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Pieces answers which texts of a secret dale hides wherever they appear. A JSON object or list gives its texts and
// its numbers. Another secret gives each line, and a line that is a JSON object or list gives what is in it. Each text
// also comes in the forms that programs write: with the escapes of JSON and XML, and in URL, hex and base64.
// Only an empty line, or one with only spaces, has no piece. A piece can come twice.
func Pieces(secret string) []string {
	if strings.TrimSpace(secret) == "" {
		return nil
	}
	return append(plainPieces(secret), encoded(secret)...)
}

func plainPieces(secret string) []string {
	if pieces, ok := inDocument(secret); ok {
		return pieces
	}
	var pieces []string
	for line := range strings.SplitSeq(secret, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if inside, ok := inDocument(line); ok {
			pieces = append(pieces, inside...)
			continue
		}
		pieces = append(append(append(pieces, line), escaped(line)...), encoded(line)...)
	}
	return pieces
}

// inDocument gives the pieces of the texts and the numbers of a JSON object or list. ok is false for another text.
// A name that comes twice is accepted, because its two values are secret.
func inDocument(text string) (pieces []string, ok bool) {
	text = strings.TrimSpace(strings.TrimPrefix(text, string(bom)))
	if text == "" || text[0] != '{' && text[0] != '[' {
		return nil, false
	}
	decoder := jsontext.NewDecoder(strings.NewReader(text), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	for first := true; first || decoder.StackDepth() > 0; first = false {
		container, read := decoder.StackIndex(decoder.StackDepth())
		isName := container == '{' && read%2 == 0
		kind := decoder.PeekKind()
		if kind != '"' && kind != '0' {
			if _, err := decoder.ReadToken(); err != nil {
				return nil, false
			}
			continue
		}
		raw, err := decoder.ReadValue()
		if err != nil {
			return nil, false
		}
		if isName {
			continue
		}
		if kind == '0' {
			pieces = append(pieces, numberPieces(string(raw))...)
		} else {
			pieces = append(pieces, stringPieces(string(raw))...)
		}
	}
	_, err := decoder.ReadToken()
	return pieces, err == io.EOF
}

// numberPieces has the number as written and in its shortest decimal form, because a program reads 1e3 and writes 1000.
func numberPieces(raw string) []string {
	pieces := append(encoded(raw), raw)
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsInf(number, 0) {
		return pieces
	}
	if short := strconv.FormatFloat(number, 'f', -1, 64); short != raw {
		pieces = append(append(pieces, short), encoded(short)...)
	}
	return pieces
}

func stringPieces(raw string) []string {
	text := unquote([]byte(raw))
	if strings.TrimSpace(text) == "" {
		return nil
	}
	pieces := Pieces(text)
	if _, isDocument := inDocument(text); isDocument {
		// The texts inside have the escapes of the two documents.
		for _, piece := range pieces {
			pieces = append(pieces, escaped(piece)...)
		}
		return pieces
	}
	pieces = append(pieces, escaped(text)...)
	return append(pieces, strings.TrimSpace(raw[1:len(raw)-1]))
}

// jsonSigns has the signs that some programs also escape in JSON: none, the ones of HTML (Go), and / (PHP).
var jsonSigns = []*strings.Replacer{
	strings.NewReplacer(), strings.NewReplacer("&", `\u0026`, "<", `\u003c`, ">", `\u003e`), strings.NewReplacer("/", `\/`),
}

// markup has the ways to write the two quotes in XML and HTML.
var markup = []*strings.Replacer{
	entities(`"`, "'"), entities("&quot;", "'"), entities("&quot;", "&apos;"), entities("&quot;", "&#39;"),
	entities("&quot;", "&#x27;"), entities("&#34;", "&#39;"),
}

func entities(double, single string) *strings.Replacer {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, double, "'", single)
}

// escaped gives a text with the escapes of JSON, for the programs that keep the other letters and for the ones that
// write only ASCII, and with the ones of XML and HTML.
func escaped(text string) []string {
	var forms []string
	if quoted, err := jsontext.AppendQuote(nil, text); err == nil {
		inside := string(quoted[1 : len(quoted)-1])
		for _, more := range jsonSigns {
			forms = append(forms, more.Replace(inside), more.Replace(inASCII(inside)))
		}
	}
	for _, quotes := range markup {
		forms = append(forms, quotes.Replace(text))
	}
	return others(text, forms)
}

func inASCII(text string) string {
	if !strings.ContainsFunc(text, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return text
	}
	var out strings.Builder
	for _, r := range text {
		if r < utf8.RuneSelf {
			out.WriteRune(r)
			continue
		}
		for _, unit := range utf16.Encode([]rune{r}) {
			out.WriteString(`\u` + hex.EncodeToString([]byte{byte(unit >> 8), byte(unit)}))
		}
	}
	return out.String()
}

func encoded(text string) []string {
	lower := hex.EncodeToString([]byte(text))
	forms := others(text, slices.Concat(inURL(text), []string{lower, strings.ToUpper(lower)}, inBase64(text)))
	return append(forms, linesOfBase64(text)...)
}

// urlSigns has the signs that some programs keep in a URL: none (curl, Go), / (Python), and others (JavaScript).
var urlSigns = []*strings.Replacer{
	strings.NewReplacer(), strings.NewReplacer("%2F", "/"),
	strings.NewReplacer("%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*"),
}

// inURL has the forms of the usual programs. All of them write a letter outside ASCII, and a sign that is special in a
// URL, as %XX. They do not agree on the case of the hex, on + for a space, and on the signs that stay.
func inURL(text string) []string {
	strict := url.QueryEscape(text)
	if strict == text {
		return nil
	}
	var forms []string
	for _, kept := range urlSigns {
		plus := kept.Replace(strict)
		percent := strings.ReplaceAll(plus, "+", "%20")
		forms = append(forms, plus, percent, lowerHex(plus), lowerHex(percent))
	}
	return forms
}

func lowerHex(inURL string) string {
	letters := []byte(inURL)
	for i := 0; i < len(letters); i++ {
		if letters[i] == '%' {
			copy(letters[i:], strings.ToLower(inURL[i:i+3]))
			i += 2
		}
	}
	return string(letters)
}

var base64URL = strings.NewReplacer("+", "-", "/", "_")

// smallestInside is the size of a secret whose part inside a larger base64, such as user:password, has at least 4
// letters in each of its 3 places. A shorter part, such as MQ, is common in other texts.
const smallestInside = 4

func inBase64(text string) []string {
	forms := wholeBase64(text)
	for _, padded := range forms {
		forms = append(forms, strings.TrimRight(padded, "="))
	}
	if len(text) >= smallestInside {
		for before := range 3 {
			all := base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat(" ", before) + text))
			// The first and the last letter can also have bits of the other texts.
			forms = append(forms, all[(before*8+5)/6:(before+len(text))*8/6])
		}
	}
	return inBothAlphabets(forms)
}

// wholeBase64 is also for echo, which puts a line break after the secret.
func wholeBase64(text string) []string {
	return []string{base64.StdEncoding.EncodeToString([]byte(text)), base64.StdEncoding.EncodeToString([]byte(text + "\n"))}
}

// linesOfBase64 is for a base64 that is too long for one line of PEM, 64 letters, or of MIME, 76.
func linesOfBase64(text string) []string {
	var lines []string
	for _, whole := range wholeBase64(text) {
		for _, size := range []int{64, 76} {
			for rest := whole; len(whole) > size && len(rest) > 0; rest = rest[min(size, len(rest)):] {
				lines = append(lines, rest[:min(size, len(rest))])
			}
		}
	}
	return inBothAlphabets(lines)
}

func inBothAlphabets(forms []string) []string {
	for _, form := range forms {
		if strings.ContainsAny(form, "+/") {
			forms = append(forms, base64URL.Replace(form))
		}
	}
	return forms
}

// others leaves out the forms that are the text itself, and the ones that come twice.
func others(text string, forms []string) []string {
	var different []string
	for _, form := range forms {
		if form != text && !slices.Contains(different, form) {
			different = append(different, form)
		}
	}
	return different
}
