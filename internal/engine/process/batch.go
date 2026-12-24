package process

import (
	"errors"
	"path/filepath"
	"strings"
)

// batchLimit is the longest line that cmd.exe takes.
const batchLimit = 8191

var (
	errBatchArgument = errors.New("an argument has a line break, and a .cmd or .bat file cannot get it")
	errBatchPath     = errors.New("the path has a sign that cmd.exe cannot read")
	errBatchLength   = errors.New("the command is longer than the 8191 signs that cmd.exe takes")
)

func isBatch(path string) bool {
	ext := filepath.Ext(path)
	return strings.EqualFold(ext, ".cmd") || strings.EqualFold(ext, ".bat")
}

// batchLine is the line that runs a .cmd or .bat file. cmd.exe reads the arguments with rules of its
// own, so an argument can run another command (CVE-2024-24576). The rules here are the ones of the
// standard library of Rust, library/std/src/sys/args/windows.rs. /v:off keeps "!" as text, and
// /s makes cmd.exe remove only the outer quotes.
func batchLine(cmdExe, path string, args []string) (string, error) {
	if strings.ContainsAny(path, "\"\r\n\x00") || strings.HasSuffix(path, `\`) {
		return "", errBatchPath
	}
	var b strings.Builder
	b.WriteString(`"` + cmdExe + `" /d /e:on /v:off /s /c ""`)
	b.WriteString(keepPercent(path) + `"`)
	for _, arg := range args {
		if strings.ContainsAny(arg, "\r\n\x00") {
			return "", errBatchArgument
		}
		b.WriteString(" " + quoteForBatch(arg))
	}
	b.WriteString(`"`)
	if b.Len() > batchLimit {
		return "", errBatchLength
	}
	return b.String(), nil
}

// keepPercent puts an empty value before each "%", because cmd.exe has no other way to keep the sign.
func keepPercent(s string) string { return strings.ReplaceAll(s, "%", "%%cd:~,%") }

func quoteForBatch(arg string) string {
	if arg != "" && !strings.HasSuffix(arg, `\`) && strings.IndexFunc(arg, needsQuote) < 0 {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, c := range arg {
		if c == '"' {
			b.WriteString(strings.Repeat(`\`, backslashes) + `"`)
		}
		b.WriteRune(c)
		if c == '\\' {
			backslashes++
			continue
		}
		backslashes = 0
	}
	b.WriteString(strings.Repeat(`\`, backslashes) + `"`)
	return keepPercent(b.String())
}

func needsQuote(c rune) bool {
	plain := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(`#$*+-./:?@\_`, c)
	return !plain
}
