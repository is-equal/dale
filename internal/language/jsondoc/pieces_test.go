package jsondoc_test

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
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

func TestASecretIsHiddenInEachFormThatAProgramWrites(t *testing.T) {
	const service = `{"type":"account","private_key":"-----BEGIN KEY-----\nMIIEvQ/+a\n-----END KEY-----\n","pin":42,"on":true}`
	for name, c := range map[string]struct {
		secret  string
		hidden  []string
		visible []string
	}{
		"one letter":      {"1", []string{"1", "MQ==", "MQ", "MQo=", "31"}, []string{"2", "Q", "M"}},
		"lines":           {"QQQQ\nXJ\n}\n\n  \n", []string{"QQQQ", "XJ", "}"}, []string{" ", "Q", "{"}},
		"a text of JSON":  {`{"user":"admin","list":["s3cret"]}`, []string{"admin", "s3cret"}, []string{"user", "list", `{"`, "true"}},
		"numbers of JSON": {`[1.0, 1e3, -5]`, []string{"1.0", "1", "1e3", "1000", "-5"}, []string{"5", "[", "0"}},
		"words of JSON":   {`{"a":true,"b":null,"c":"","d":" "}`, nil, []string{"true", "null", "a", " "}},
		"escapes of JSON": {`{"a":"a\"b\\c","b":"caf\u00e9","c":"x\/y&z"}`,
			[]string{`a\"b\\c`, `a"b\c`, `caf\u00e9`, "café", `x\/y&z`, "x/y&z", `x/y\u0026z`, "x/y&amp;z", `a&quot;b\c`}, []string{"a", `\`}},
		"an emoji in ASCII": {`["é😀"]`, []string{`\u00e9\ud83d\ude00`}, nil},
		"a key of several lines in JSON": {service,
			[]string{"-----BEGIN KEY-----", "MIIEvQ/+a", `-----BEGIN KEY-----\nMIIEvQ/+a\n-----END KEY-----\n`, "42"}, []string{"type", "true", "-----BEGIN"}},
		"JSON inside JSON":        {`{"env":"{\"key\":\"in\\\"side\"}"}`, []string{`in"side`, `in\"side`, `in\\\"side`}, []string{"key", "env"}},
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

func TestASecretInAnEncodingOfAUsualProgramHasAPiece(t *testing.T) {
	const key = "AAAA1\nBBBB2"
	long := strings.Repeat("k3y/", 30)
	whole := base64.StdEncoding.EncodeToString([]byte(long))
	for name, c := range map[string]struct{ secret, form string }{
		"base64 of a URL":         {"?>?>x", "Pz4_Png="},
		"base64 of several lines": {key, base64.StdEncoding.EncodeToString([]byte(key))},
		"a line of a MIME base64": {long, whole[76:152]},
		"the last line of a PEM":  {long, whole[128:]},
		"curl with small letters": {"a/b c", "a%2fb%20c"},
		"Python":                  {"a/b c", "a/b%20c"},
		"JavaScript":              {"a/b (c)!", "a%2Fb%20(c)!"},
		"PHP":                     {"a/b", `a\/b`},
		"HTML of Python":          {"it's <b>", "it&#x27;s &lt;b&gt;"},
	} {
		if !slices.Contains(jsondoc.Pieces(c.secret), c.form) {
			t.Errorf("%s: %q has no piece for %q", name, c.secret, c.form)
		}
	}
}

// forms has the standard encodings, written by the standard library and by hand for the others.
func forms(text string) map[string]string {
	raw, upper := []byte(text), strings.ToUpper(hex.EncodeToString([]byte(text)))
	percent := ""
	for i := range raw {
		percent += "%" + upper[2*i:2*i+2]
	}
	query := url.QueryEscape(text)
	quoted, _ := json.Marshal(text)
	return map[string]string{
		"base64": base64.StdEncoding.EncodeToString(raw), "base64 without =": base64.RawStdEncoding.EncodeToString(raw),
		"base64 of a URL": base64.URLEncoding.EncodeToString(raw), "base64 of a URL without =": base64.RawURLEncoding.EncodeToString(raw),
		"base64 of echo": base64.StdEncoding.EncodeToString([]byte(text + "\n")),
		"hex":            hex.EncodeToString(raw), "upper hex": upper, "query": query, "path": strings.ReplaceAll(query, "+", "%20"),
		"JSON of Go": string(quoted[1 : len(quoted)-1]),
	}
}

func FuzzEachFormOfASecretHasAPiece(f *testing.F) {
	for _, seed := range []string{"1", "s3cret", "a b&c/d+e", "ação", `q"\`, "}", "long " + strings.Repeat("0123456789", 20)} {
		f.Add(seed, "user:")
	}
	f.Fuzz(func(t *testing.T, text, before string) {
		text = strings.TrimSpace(strings.ToValidUTF8(text, ""))
		if _, err := jsondoc.ParseValue([]byte(text)); err == nil || text == "" || strings.ContainsAny(text, "\n") {
			return
		}
		inJSON, _ := json.Marshal([]string{text})
		for _, secret := range []string{text, string(inJSON)} {
			pieces := jsondoc.Pieces(secret)
			for name, form := range forms(text) {
				if !slices.Contains(pieces, form) && form != text {
					t.Fatalf("%q has no piece for its %s, %q", secret, name, form)
				}
			}
			if len(text) < 4 {
				continue
			}
			// At most one letter at each end has bits of the secret.
			whole := base64.StdEncoding.EncodeToString([]byte(before + text + "\x00\x00\x00"))
			inside := whole[(len(before)*8+5)/6 : (len(before)+len(text))*8/6]
			if !slices.Contains(pieces, inside) {
				t.Fatalf("%q is visible in the base64 of %q", text, before+text)
			}
		}
	})
}
