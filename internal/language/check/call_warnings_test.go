package check

import (
	"strings"
	"testing"
)

// calls has steps of a task with a param target that is staging, demo or production, and the start of each warning or error
// that they have, with its line. The functions and the task that they call are below them in the file.
var calls = []struct{ steps, want string }{
	// A param with a default that the call leaves out, while the caller has a value with its name.
	{"run f\n  print target", "3 a does not pass target to f | f uses its default, staging. If that is right, write run f target=staging | run f target=${target}"},
	{"run f more=\"x y\" -- -v\n  print target", "3 a does not pass target to f | f uses its default, staging. If that is right, write run f more=\"x y\" target=staging -- -v | run f more=\"x y\" target=${target} -- -v"},
	{"check f {\n    timeout 1s\n  }\n  print target", "3 a does not pass target to f | f uses its default, staging. If that is right, write check f target=staging | check f target=${target}"},
	{"needs build\n  print target", "3 a does not pass target to build | build uses its default, staging. If that is right, write needs build target=staging | needs build target=${target}"},
	{"more = \"x\"\n  run f target=staging\n  print more\n  print target", "4 a does not pass more to f | f uses its default, \"\". If that is right, write run f target=staging more=\"\" | run f target=staging more=${more}"},
	{"run f target=staging\n  more = \"x\"\n  print more\n  print target", ""},
	{"more = [target]\n  run f target=staging\n  run act ${more...}", ""},
	{"if target is demo {\n    more = \"x\"\n    print more\n  }\n  run f target=staging", ""},
	{"more = program node path default nil\n  run f target=staging\n  if more is not nil and target is demo {\n    run act\n  }", ""},
	{"run f tagret=staging\n  print target", "3 f has no param tagret |  | target"},

	// A word that is also the name of a value.
	{"image = \"x\"\n  run g image=image\n  print image\n  print target", "4 image is also the name of a value | here it is only text. If that is right, write it in quotes | ${image}"},
	{"web = \"x\"\n  run g image=web\n  run act ${web} ${target}", ""},
	{"image = \"image\"\n  run g image=image\n  run act ${image} ${target}", ""},
	{"image = file \"x\" exists\n  run g image=image\n  if image {\n    run act ${target}\n  }", ""},
	{"if target is demo {\n    image = \"x\"\n    print image\n  }\n  run g image=image", ""},
	{"image = program node path default nil\n  run g image=image\n  if image is not nil and target is demo {\n    run act\n  }", ""},
	{"images = [target]\n  run g images=images\n  run act ${images...}", "4 images is also the name of a value | here it is only text. If that is right, write it in quotes | ${images...}"},
	{"image = \"x\"\n  run g image=\"image\"\n  run g image=${image}\n  run g image=other\n  run act image=image\n  print target", ""},
	{"image = [\"x\"]\n  run g image=image\n  run act ${image...}\n  print target", ""},
	{"staging = \"x\"\n  run f target=staging\n  print staging\n  print target", ""},
	{"run f target=target", "2 target is never used |  |  / 3 target is not a value of param target | target accepts staging, production | "},
	{"tool = \"git\"\n  if program tool exists {\n    run ${tool} ${target}\n  }", ""},

	// A value that nothing else reads has one message, which says what to write.
	{"image = \"x\"\n  run g image=image\n  print target", "3 image is never used | line 4 does not pass its value. Write image=${image} | "},
	{"more = \"x\"\n  run f target=staging\n  print target", "3 more is never used | line 4 does not pass its value. Write run f target=staging more=${more} | "},
	{"for image in [\"x\"] {\n    run g image=image\n  }\n  print target", "4 image is also the name of a value | here it is only text. If that is right, write it in quotes | ${image}"},
	{"run f", "3 a does not pass target to f"},
	{"needs build\n  run act", "3 a does not pass target to build"},

	// A choice with options that the other side does not take.
	{"run f target=${target}", "3 target can be demo, which f does not accept | target accepts staging, production | "},
	{"needs build target=${target}", "3 target can be demo, which build does not accept | target accepts staging, production | "},
	{"run h port=${target}", "3 target can be staging, demo or production, which h does not accept | port accepts a whole number | "},
	{"run g image=${target}", ""},
	{"if target is demo {\n    fail \"x\"\n  }\n  run f target=${target}", ""},
	{"if target is demo {\n    run act\n  } else {\n    run f target=${target}\n  }", ""},
	{"if target is not demo {\n    run f target=${target}\n  }", ""},
	{"if target is staging or target is production {\n    run f target=${target}\n  }", ""},
	{"if not (target is demo) and file \"x\" exists {\n    run f target=${target}\n  }", ""},
	{"if target is demo or file \"x\" exists {\n    run act\n  } else {\n    run f target=${target}\n  }", ""},
	{"if target is demo {\n    fail \"x\"\n  }\n  same = target\n  run f target=${same}", ""},
	{"if target is demo or file \"x\" exists {\n    run f target=${target}\n  }", "4 target can be demo, which f does not accept"},
	{"if target is not production {\n    run f target=${target}\n  }", "4 target can be demo, which f does not accept"},
	{"if target is staging {\n    print \"x\"\n  }\n  run f target=${target}", "6 target can be demo, which f does not accept"},
	{"run os system=${@system}\n  print target", ""},
	{"system = @system\n  run os system=${system}\n  print target", ""},
}

func TestTheSlipsOfACallHaveOneWarning(t *testing.T) {
	for _, test := range calls {
		source := "task a {\n  param target: staging or demo or production\n  " + test.steps + "\n}\n" +
			"task build {\n  param target: staging or production = staging\n  print target\n}\n" +
			"function f {\n  param target: staging or production = staging\n  param more: text = \"\"\n  run act ${target} ${more} ${@args...}\n}\n" +
			"function g {\n  param image: text = \"\"\n  param images: list of text = []\n  run act ${image} ${images...}\n}\n" +
			"function h {\n  param port: number\n  print port\n}\n" +
			"function os {\n  param system: macos or linux\n  print system\n}\n"
		_, found := Check(parse(t, "tasks.dale", source))
		var got []string
		for _, d := range withoutTooEarly(found) {
			got = append(got, string(rune('0'+d.Place.Line))+" "+d.Message+" | "+d.Cause+" | "+d.Suggestion)
		}
		all := strings.Join(got, " / ")
		if isStart := strings.Count(test.want, "|") == 0; isStart && test.want != "" {
			all, _, _ = strings.Cut(all, " |")
		}
		if all != test.want {
			t.Errorf("%s\ngot  %s\nwant %s", test.steps, all, test.want)
		}
	}
}

func TestAVariableThatTheTopAlreadyReadsSaysHowATaskChangesIt(t *testing.T) {
	source := "env DB_URL: text\nenv FIXED = \"x\"\ntask a {\n  %s: text\n  run act\n}\n"
	for line, cause := range map[string]string{
		"env DB_URL": `each task already has it from there. To change it in one, write DB_URL = "…"`,
		"env FIXED":  "a task cannot change it",
	} {
		_, found := Check(parse(t, "tasks.dale", strings.Replace(source, "%s", line, 1)))
		if len(found) != 1 || found[0].Cause != cause {
			t.Errorf("%s\ngot %+v, want %s", line, found, cause)
		}
	}
}
