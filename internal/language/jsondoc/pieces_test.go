package jsondoc_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/language/jsondoc"
)

// hides tells whether each letter of a text goes away with the pieces, as on the screen.
func hides(pieces []string, text string) bool {
	hidden := make([]bool, len(text))
	for _, piece := range pieces {
		for from := 0; from < len(text); from++ {
			if strings.HasPrefix(text[from:], piece) {
				for i := range len(piece) {
					hidden[from+i] = true
				}
			}
		}
	}
	return !slices.Contains(hidden, false)
}

func TestEachTextAndNumberOfASecretHasAPiece(t *testing.T) {
	const service = `{"type":"account","private_key":"-----BEGIN KEY-----\nMIIEvQ/+a\n-----END KEY-----\n","pin":42,"on":true}`
	for name, c := range map[string]struct {
		secret  string
		hidden  []string
		visible []string
	}{
		"one letter":     {"1", []string{"1"}, []string{"2"}},
		"lines":          {"QQQQ\nXJ\n}\n\n  \n", []string{"QQQQ", "XJ", "}"}, []string{" ", "Q", "{"}},
		"a text of JSON": {`{"user":"admin","list":["s3cret"]}`, []string{"admin", "s3cret"}, []string{"user", "list", `{"`, "true"}},
		// The file of a service account has this form.
		"a JSON of several lines": {"{\n  \"user\": \"admin\",\n  \"keys\": [\n    \"s3cret\"\n  ]\n}\n", []string{"admin", "s3cret"}, []string{"user", "keys"}},
		"numbers of JSON":         {`[1.0, 1e3, -5]`, []string{"1.0", "1", "1e3", "1000", "-5"}, []string{"5", "[", "0"}},
		"words of JSON":           {`{"a":true,"b":null,"c":"","d":"x1"}`, []string{"x1"}, []string{"true", "null", "a", ""}},
		"only words":              {`{"sk-abc": true, "b": " "}`, []string{`{"sk-abc": true, "b": " "}`}, []string{"true", " "}},
		"words in lines":          {"{\n  \"sk-abc\": true\n}", []string{`"sk-abc": true`}, []string{"true"}},
		"a line of words":         {"{\"a\":\"one1\"}\n{\"sk-abc\":null}", []string{"one1", `{"sk-abc":null}`}, []string{"a", "null"}},
		"words in a text":         {`{"a":"[true]","b":"x"}`, []string{"[true]", "x"}, []string{"true"}},
		"escapes of JSON":         {`{"a":"a\"b\\c","b":"caf\u00e9","c":"x\/y&z"}`, []string{`a"b\c`, "café", "x/y&z"}, []string{"a", `\`}},
		"a key of several lines in JSON": {service,
			[]string{"-----BEGIN KEY-----", "MIIEvQ/+a", "42"}, []string{"type", "true", "-----BEGIN"}},
		"JSON inside JSON":        {`{"env":"{\"key\":\"in\\\"side\"}"}`, []string{`in"side`}, []string{"key", "env"}},
		"a line of JSON":          {"# keys\n{\"key\":\"value1\"}\n[7]", []string{"# keys", "value1", "7"}, []string{"key", "]"}},
		"a name that comes twice": {`{"a":"one1","a":"two2"}`, []string{"one1", "two2"}, []string{"a"}},
		"JSON with a BOM":         {"\uFEFF{\"key\":\"value1\"}", []string{"value1"}, []string{"key"}},
		"broken JSON":             {`{"key":"value1"`, []string{`{"key":"value1"`}, []string{"value1", "key"}},
		"JSON and more":           {`{"key":"value1"} x`, []string{`{"key":"value1"} x`}, []string{"value1"}},
	} {
		pieces := jsondoc.Pieces(c.secret)
		for _, text := range c.hidden {
			if !hides(pieces, text) {
				t.Errorf("%s: %q is visible", name, text)
			}
		}
		for _, text := range c.visible {
			if slices.Contains(pieces, text) {
				t.Errorf("%s: %q is hidden", name, text)
			}
		}
	}
}
