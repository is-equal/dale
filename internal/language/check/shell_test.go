package check

import (
	"slices"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

func TestAShellWithACommandInsideIsRefusedAndAnyOtherUseOfAShellIsNot(t *testing.T) {
	refused := []string{
		`run sh -c "ls"`,
		`run bash -c "a | b"`,
		`run dash -c ls`,
		`run zsh -c ls`,
		`run ksh -c ls`,
		`run fish --command=ls`,
		`run bash -lc ls`,
		`run bash -ec ls`,
		`run bash -euo pipefail -c ls`,
		`run bash --rcfile a.sh -c ls`,
		`run "bash" "-c" "ls"`,
		`run bash -c ${place}`,
		`run bash -c ${words...}`,
		`run /bin/sh -c ls`,
		`run ${place}/sh -c ls`,
		`run /usr/bin/env bash -c ls`,
		`run env -i -u A B=c bash -c ls`,
		`run "C:\\Git\\bin\\BASH.EXE" -c ls`,
		`run pwsh -c ls`,
		`run pwsh -NoProfile -Command ls`,
		`run PowerShell.exe -ExecutionPolicy Bypass -EncodedCommand bABzAA==`,
		`run cmd /c "a | b"`,
		`run CMD.EXE /d /C "dir > a.txt"`,
		`run cmd /k a "&" b`,
		"check sh -c ls {\n    timeout 1m\n  }",
		"spawn {\n    run sh -c ls\n  }",
		"a = run sh -c ls\n  print a",
	}
	allowed := []string{
		`run ./deploy.sh -c ls`,
		`run bash ./deploy.sh`,
		`run bash ./deploy.sh -c ls`,
		`run bash -eo pipefail ./deploy.sh -c ls`,
		`run bash -- ./deploy.sh -c ls`,
		`run env A=b bash ./deploy.sh`,
		`run pwsh ./build.ps1 -c Release`,
		`run pwsh -NoProfile -File build.ps1 -c Release`,
		`run cmd /c start http://localhost:8080`,
		`run cmd /c build.bat`,
		`run docker compose exec db sh -c "pg_dump | gzip"`,
		`run ssh host "a | b"`,
	}
	for _, test := range []struct {
		steps  []string
		errors int
	}{{refused, 1}, {allowed, 0}} {
		for _, step := range test.steps {
			source := "task t {\n  param place: text = \"x\"\n  param words: list of text = []\n  " + step + "\n  run echo ${place} ${words...}\n}\n"
			_, found := Check(parse(t, "tasks.dale", source))
			found = slices.DeleteFunc(found, func(d diagnostic.Problem) bool { return d.ID != diagnostic.ShellCommand })
			if len(found) != test.errors {
				t.Errorf("%s: %d errors, want %d", step, len(found), test.errors)
			}
		}
	}
}
