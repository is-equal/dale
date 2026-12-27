//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnOutputThatWasCutShowsNoStartOfASecret(t *testing.T) {
	half := token[:8]
	for name, one := range map[string]struct {
		script string
		code   int
	}{
		"by a timeout":                 {"printf 'it is " + half + "'\nexec /bin/sleep 60\n", 1},
		"by a timeout that it handles": {"trap 'exit 1' TERM\nprintf 'it is " + half + "'\n/bin/sleep 60 &\nwait\n", 1},
		"by a signal":                  {"printf 'it is " + half + "'\nkill -9 $$\n", 137},
		"by a signal inside a shell":   {"exec 2>/dev/null # the shell writes there the command that ended\n/bin/sh -c 'printf \"it is " + half + "\"; kill -9 $$'\nexit $?\n", 137},
		"by a child that holds it":     {"printf 'it is " + half + "'\n/bin/sleep 60 &\nexit 3\n", 3},
		"by a timeout, in the errors":  {"printf 'it is " + half + "' >&2\nexec /bin/sleep 60\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const run = "run /bin/sh cut.sh ${TOKEN} {\n    timeout 2s\n"
			steps := map[string]string{
				"quiet":  "quiet " + run + "  }\n",
				"plain":  run + "  }\n",
				"name":   "x = " + run + "  }\n  run /bin/echo ${x}\n",
				"output": run + "    print @output\n  }\n",
			}
			for _, call := range []string{"quiet", "with-plain", "name", "with-name", "output", "with-output"} {
				// Alone, the errors of these go directly to the terminal.
				if strings.Contains(one.script, ">&2") && (call == "name" || call == "output") {
					continue
				}
				step := strings.TrimPrefix(call, "with-")
				file := "task " + step + " {\n  env TOKEN: secret\n  " + steps[step] + "}\n\ntask other {\n  print \"other\"\n}\n"
				s := newStage(t, besides(file, step), "TOKEN="+token)
				if err := os.WriteFile(filepath.Join(s.folder, "cut.sh"), []byte(one.script), 0o600); err != nil {
					t.Fatal(err)
				}
				// expect fails if a half of the token is there.
				expectText(t, s.expect(s.start(call), one.code), "it is ***\n")
			}
		})
	}
}
