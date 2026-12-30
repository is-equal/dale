//go:build unix

package run_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
)

// naming is a system that can stop no program, and its error has the name that it got.
type naming struct{ refusing }

func (n naming) Start(p process.Command, _ process.UnitID) (process.Running, error) {
	return refusing{exit: process.Exit{Err: fmt.Errorf("%w %s", process.ErrCannotStop, p.Name)}}, nil
}

func TestAProgramThatCannotBeStoppedHasItsWholeNameIfASecretIsInIt(t *testing.T) {
	for want, hasSecret := range map[string]bool{"cannot stop s3cr/t0k": true, "cannot stop t0k": false} {
		code, text := runWith(t, "task goal {\n  run s3cr/t0k\n}\n", func(o *run.Options) {
			o.Programs = naming{}
			o.Plan.World.HasSecret = func(diagnostic.Text) bool { return hasSecret }
			program := filepath.Join(o.Plan.World.Root, "s3cr", "t0k")
			if err := os.MkdirAll(filepath.Dir(program), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o700); err != nil {
				t.Fatal(err)
			}
		})
		if code == 0 || !strings.Contains(text, want) {
			t.Errorf("the code is %d, and the output has no %q:\n%s", code, want, text)
		}
	}
}
