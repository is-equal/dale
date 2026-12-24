package system

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

func TestTheIDAndTheVersionOfALinux(t *testing.T) {
	for file, want := range map[string][2]string{
		"ID=ubuntu\nVERSION_ID=\"24.04\"\n": {"ubuntu", "24.04"},
		"ID=alpine\nVERSION_ID=3.22.1":      {"alpine", "3.22.1"},
		"NAME=x\nID='arch'\n":               {"arch", ""},
		"ID=x\nVERSION_ID=12-rc.1":          {"x", "12"},
		"ID=x\nVERSION_ID=rolling":          {"x", ""},
		"":                                  {"linux", ""},
		"VERSION_ID=\"\n# ID=no":            {"linux", ""},
	} {
		if distro, version := parseOSRelease(file); distro != want[0] || version != want[1] {
			t.Errorf("%q = %q %q", file, distro, version)
		}
	}
}

// The log shows what this computer says, to compare with the computer by hand.
func TestThisComputer(t *testing.T) {
	system := Detect()
	t.Logf("%+v, dale built for %s", system, runtime.GOARCH)
	names := map[string]string{"darwin": "macos", "linux": "linux", "windows": "windows"}
	if system.Name != names[runtime.GOOS] || system.Arch == "" || system.Distro == "" {
		t.Errorf("%+v", system)
	}
	if strings.TrimLeft(system.Version, "0123456789.") != "" {
		t.Errorf("version %q", system.Version)
	}
}

func TestTheFoldersOfTheUser(t *testing.T) {
	base := temporary(t)
	home, temp, cache := base+"/home", base+"/tmp", base+"/cache"
	for _, c := range []struct {
		goos  string
		lines []string
		want  []string
	}{
		{"linux", []string{"HOME=" + home, "TMPDIR=" + temp + "/", "XDG_CACHE_HOME=" + cache}, []string{home, temp, cache}},
		{"linux", []string{"HOME=" + home, "XDG_CACHE_HOME=relative"}, []string{home, "/tmp", home + "/.cache"}},
		{"darwin", []string{"HOME=" + home}, []string{home, "/tmp", home + "/Library/Caches"}},
		{"windows", []string{"USERPROFILE=" + home, "TEMP=" + temp, "LOCALAPPDATA=" + cache}, []string{home, temp, cache}},
	} {
		e := NewEnv(c.goos, c.lines)
		var got []string
		for _, folder := range []func(Env) (string, error){HomeFolder, TempFolder, CacheFolder} {
			path, err := folder(e)
			if err != nil {
				t.Fatal(c.goos, err)
			}
			got = append(got, path)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s %q = %q", c.goos, c.lines, got)
		}
	}
}

func TestAFolderThatIsNotAbsoluteIsNoFolder(t *testing.T) {
	if _, err := HomeFolder(NewEnv(runtime.GOOS, []string{"HOME=relative", "USERPROFILE=relative"})); errorID(err) != diagnostic.NoHome {
		t.Error(err)
	}
	if _, err := CacheFolder(NewEnv("windows", nil)); errorID(err) != diagnostic.NoHome {
		t.Error(err)
	}
}
