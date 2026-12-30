package system

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
)

// A file of variables that is larger than this is another kind of file.
const maxEnvFile = 1 << 20

var envLine = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
})

func ReadEnvFile(path string) ([]Variable, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, failure(diagnostic.EnvFileMissing, path)
	}
	if err != nil {
		return nil, refused(read, path, err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxEnvFile+1))
	if err != nil {
		return nil, refused(read, path, err)
	}
	if len(data) > maxEnvFile {
		return nil, refused(read, path, errors.New("the file is larger than 1 MB"))
	}
	variables, err := ParseEnvFile(data)
	if e, ok := errors.AsType[*Error](err); ok {
		e.Path = path
	}
	return variables, err
}

// ParseEnvFile reads lines of NAME=value, empty lines and comments. A value can be in quotes,
// and ${ } in it is text. An error has the number of the line and never its content.
func ParseEnvFile(data []byte) ([]Variable, error) {
	var variables []Variable
	text := strings.TrimPrefix(string(data), "\uFEFF")
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		variable, ok := parseVariable(line)
		if !ok {
			return nil, &Error{ID: diagnostic.EnvFileLine, Line: i + 1}
		}
		variables = append(variables, variable)
	}
	return variables, nil
}

func parseVariable(line string) (Variable, bool) {
	match := envLine().FindStringSubmatch(line)
	if match == nil || !utf8.ValidString(line) || strings.ContainsRune(line, 0) {
		return Variable{}, false
	}
	value := strings.TrimSpace(match[2])
	if value == "" || (value[0] != '"' && value[0] != '\'') {
		return Variable{match[1], value}, true
	}
	if len(value) < 2 || strings.IndexByte(value[1:], value[0]) != len(value)-2 {
		return Variable{}, false
	}
	return Variable{match[1], value[1 : len(value)-1]}, true
}
