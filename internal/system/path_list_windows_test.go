package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheAliasesOfTheStoreAreFound(t *testing.T) {
	folder := filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\WindowsApps`)
	aliases, _ := filepath.Glob(filepath.Join(folder, "*.exe"))
	if len(aliases) == 0 {
		t.Skip("this computer has no alias of the Microsoft Store")
	}
	e := NewEnv("windows", []string{"Path=" + folder})
	for _, alias := range aliases {
		name := strings.TrimSuffix(filepath.Base(alias), filepath.Ext(alias))
		if _, ok := e.LookPath(folder, name); !ok {
			t.Errorf("%s is not found", name)
		}
	}
}
