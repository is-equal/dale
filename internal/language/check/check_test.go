package check

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

var mark = regexp.MustCompile(`<<([a-z0-9-]+)>>`)

// marked takes the marks out of a text. A mark such as <<no-value>> is before the piece that has the error.
func marked(text string) (source string, want []string) {
	var lines []string
	for i, line := range strings.Split(text, "\n") {
		for {
			at := mark.FindStringSubmatchIndex(line)
			if at == nil {
				break
			}
			want = append(want, fmt.Sprintf("%s %d:%d", line[at[2]:at[3]], i+1, len([]rune(line[:at[0]]))+1))
			line = line[:at[0]] + line[at[1]:]
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), want
}

// parse accepts the forms of a later version, because the tree has them too.
func parse(t *testing.T, path, source string) *syntax.File {
	t.Helper()
	file, found := syntax.Parse(path, source)
	for _, d := range found {
		if d.ID != diagnostic.TooEarly {
			t.Fatalf("%s:%d:%d %s: %s\n%s", path, d.Place.Line, d.Place.Column, d.ID, d.Message, source)
		}
	}
	return file
}

func withoutTooEarly(found []diagnostic.Problem) []diagnostic.Problem {
	return slices.DeleteFunc(found, func(d diagnostic.Problem) bool { return d.ID == diagnostic.TooEarly })
}

// markedFiles has a mark before each piece that has an error. A text without the word task or function is the steps of a
// task.
var markedFiles = []string{
	// A choice with numbers and dots.
	"task a {\n  param node: 18 or 3.10 or 20.x = 3.10\n  if node is 18 or node is 3.10 or node is not 20.x {\n    run ls\n  }\n}",
	"task a {\n  env SIZE: t3.micro or 2xlarge or 10m\n  env SIZE = 2xlarge\n  SIZE = t3.micro if @system is macos else 10m\n  if SIZE is t3.micro {\n    run ls\n  }\n}",
	"env SIZE: t3.micro or t3.large\ntask a {\n  SIZE = t3.large\n  run ls ${SIZE}\n}",
	"task a {\n  param node: 18 or 3.10 = <<not-a-value-of>>3.1\n  run ls ${node}\n}",
	"task a {\n  param node: 18 or 3.10\n  if node is <<never-choice>>3.1 {\n    run ls\n  }\n}",
	"task a {\n  env SIZE: t3.micro or t3.large\n  SIZE = <<never-choice>>t3.nano\n  run ls\n}",
	"task a {\n  param name: text\n  if name is <<not-a-value>>notes.txt {\n    run ls\n  }\n}",
	"task a {\n  param size: text\n  if size is <<not-a-number-here>>10MB {\n    run ls\n  }\n}",
	"task a {\n  run f node=<<not-a-value-of>>18.0\n}\nfunction f {\n  param node: 18 or 20\n  run ls ${node}\n}",
	"task a {\n  run f node=18\n}\nfunction f {\n  param node: 18 or 20\n  run ls ${node}\n}",
	"task a {\n  param size: 1.2 or run or t3.micro = run\n  if size is run or size is 1.2 {\n    run ls\n  }\n}",

	"task a {\n  param node: 18 or 20 or 22\n  if node is 18 {\n    run ls\n  } else {\n    run f node=${node}\n  }\n}\nfunction f {\n  param node: 20 or 22\n  run ls ${node}\n}",
	"task a {\n  param size: t3.micro or t3.large\n  if size is not t3.micro {\n    run f size=${size}\n  }\n}\nfunction f {\n  param size: t3.large or t3.xlarge\n  run ls ${size}\n}",
	// A default that is a name reads the text that the file writes for that name.
	"env CI: text = \"\"\ntask a {\n  param ci: yes or no = <<warn-fit>>CI\n  if ci {\n    run ls\n  }\n}",
	"env A: text = \"main\"\nenv B: staging or prod = <<warn-fit>>A\ntask a {\n  run ls ${B}\n}",
	"task a {\n  param a: text = \"x\"\n  param n: yes or no = <<warn-fit>>a\n  run ls ${a} ${n}\n}",
	"x = \"maybe\"\ntask a {\n  param ci: yes or no = <<not-a-value-of>>x\n  if ci {\n    run ls\n  }\n}",
	"env CI: text = \"true\"\ntask a {\n  param ci: yes or no = CI\n  if ci {\n    run ls\n  }\n}",
	"env CI: yes or no = no\ntask a {\n  param ci: yes or no = CI\n  if ci {\n    run ls\n  }\n}",
	"x = \"maybe\"\ntask a {\n  param ci: x or y = x\n  run ls ${ci} ${x}\n}",
	// The words after -- go only to a function that reads @args, as for a task.
	"function f {\n  run ls\n}\ntask a {\n  run f <<no-args>>-- --force\n}",
	"function f {\n  run ls ${@args...}\n}\ntask a {\n  run f -- --force\n}",
	// A choice gives its default, and each option that the environment can choose.
	"env X: staging or demo = demo\ntask a {\n  param target: staging or production = <<warn-fit>>X\n  run ls ${target}\n}",
	"env X: staging or demo = staging\ntask a {\n  param target: staging or production = <<warn-fit>>X\n  run ls ${target}\n}",
	"env X: staging or demo = demo\nfunction f {\n  env Y: staging or production = <<warn-fit>>X\n  run ls ${Y}\n}\ntask a {\n  run f\n}",
	"env X: staging or production = staging\ntask a {\n  param target: staging or production = X\n  run ls ${target}\n}",
	"env X: a or b = a\ntask a {\n  param target: c or d = <<not-a-value-of>>X\n  run ls ${target}\n}",

	"task a {\n  param node: 18 or 20 or 22\n  if node is 20 {\n    run ls\n  } else {\n    run f node=<<warn-options>>${node}\n  }\n}\nfunction f {\n  param node: 20 or 22\n  run ls ${node}\n}",

	// The quotes of an option with digits or dots change nothing.
	"task a {\n  param node: \"18\" or \"3.10\" = \"3.10\"\n  if node is 3.10 or node is \"18\" {\n    run f node=\"18\"\n  }\n  run f node=18\n}\nfunction f {\n  param node: 18 or 20\n  run ls ${node}\n}",
	"task a {\n  param node: \"18\" or 20\n  if node is <<never-choice>>\"19\" {\n    run ls\n  }\n}",

	"task a {\n  param go: 1.21 or 1.22\n  xs = [go]\n  list xs add \"other\"\n  for x in xs {\n    if x is 1.22 {\n      run ls\n    }\n  }\n}",

	// The on error of name = run.
	"tag = run git {\n  on error {\n    tag = \"dev\"\n  }\n}\nprint tag",
	"tag = run git {\n  timeout 1m\n  on error {\n    if @output is \"\" {\n      fail \"slow\"\n    } else {\n      tag = @output\n    }\n  }\n}\nprint tag",
	"tag = run git {\n  <<maybe-no-value>>on error {\n    if @output is \"\" {\n      tag = \"a\"\n    }\n  }\n}\nprint tag",
	"tag = \"old\"\ntag = run git {\n  <<maybe-no-value>>on error {\n    print \"${tag} stays\"\n    run ls\n  }\n}\nprint tag",
	"tag = \"old\"\ntag = run git {\n  on error {\n    tag = \"${tag}-dev\"\n  }\n}\nprint tag",
	"tag = run git {\n  on error {\n    print <<maybe-no-value>>tag\n    tag = \"dev\"\n  }\n}\nprint tag",
	"tag = run git {\n  <<maybe-no-value>>on error {\n    for x in [\"a\"] {\n      tag = x\n    }\n  }\n}\nprint tag",
	"tag = run git {\n  <<maybe-no-value>>on error {\n    run ls {\n      on error {\n        print \"no\"\n        run ls\n      }\n      tag = @output\n    }\n  }\n}\nprint tag",
	"tag = run git {\n  on error {\n    tag = run git log {\n      on error {\n        tag = \"dev\"\n      }\n    }\n  }\n}\nprint tag",
	"tag = run git {\n  on error {\n    in \"web\" {\n      tag = \"a\"\n    }\n  }\n}\nprint tag",
	"tags = run git {\n  on error {\n    tags = <<two-types>>[\"none\"]\n  }\n}\nprint tags",
	"tag = run git {\n  on error {\n    fail \"no\"\n  }\n}\nprint tag",
	"task a {\n  all = run f {\n    on error {\n      print <<not-here>>@output\n      all = []\n    }\n  }\n  print all\n}\nfunction f {\n  return [\"a\"]\n}",
	"env TAG = run git {\n  on error {\n    env TAG = \"dev\"\n  }\n}\nrun ls ${TAG}",
	"env TAG = run git {\n  <<maybe-no-value>>on error {\n    run ls\n  }\n}\nrun ls",
	"env TAG: text\ntask a {\n  TAG = run git {\n    on error {\n      TAG = \"dev\"\n    }\n  }\n  run ls ${TAG}\n}",
	"key: secret = run git {\n  on error {\n    part = @output\n    confirmed = \"${part}\"\n    run ls ${confirmed}\n    fail \"no\"\n  }\n}\nconfirm \"Go <<wrong-type>>${key}?\"",
	"task a {\n  tag = run git {\n    on error {\n      tag = \"dev\"\n    }\n  }\n  needs b\n  print tag\n}\ntask b {\n  run ls\n}",
	"tag = run git {\n  on error {\n    <<confirm-place>>confirm \"Go?\"\n    tag = \"dev\"\n  }\n}\nprint tag",
	"<<warn-late-secret>>b = run act {\n  on error {\n    b = \"none\"\n  }\n}\na: secret = b\nrun act ${a}",
	"tag = run git {\n  on error {\n    <<never-used>>tga = \"dev\"\n    tag = \"dev\"\n  }\n}\nprint tag",

	// A variable of an if.
	"task a {\n  param to: dev or prod\n  if to is prod {\n    env TOKEN: secret\n    run ls ${TOKEN}\n  }\n  run ls <<maybe-no-value>>${TOKEN}\n}",
	"task a {\n  param to: dev or prod\n  if to is prod {\n    env TOKEN: secret\n  } else {\n    env TOKEN = \"\"\n  }\n  run ls ${TOKEN}\n}",
	"task a {\n  param to: dev or prod\n  if to is prod {\n    env MODE: text\n  } else {\n    fail \"no\"\n  }\n  run ls ${MODE}\n}",
	"task a {\n  env TOKEN: secret\n  if TOKEN is \"\" {\n    env <<name-taken>>TOKEN: text\n    run ls\n  }\n}",
	"env TOKEN: secret\ntask a {\n  if TOKEN is \"\" {\n    env <<at-top>>TOKEN: secret\n    run ls\n  }\n}",
	"task a {\n  if file \"x\" exists {\n    env TOKEN: secret = <<bad-default>>\"abc\"\n    env <<warn-secret>>API_KEY: text\n    run ls\n  }\n}",
	"task a {\n  in \"web\" {\n    if file \"x\" exists {\n      <<env-place>>env TOKEN: secret\n      run ls ${TOKEN}\n    }\n  }\n}",
	"task a {\n  run ls {\n    if file \"x\" exists {\n      <<env-place>>env TOKEN: secret\n      run ls ${TOKEN}\n    }\n  }\n}",
	"task a {\n  on exit {\n    if file \"x\" exists {\n      <<env-place>>env TOKEN: secret\n      run ls ${TOKEN}\n    }\n  }\n  run ls\n}",
	"task a {\n  if @system is macos {\n    env MODE: text\n    print MODE\n  }\n  needs b\n}\ntask b {\n  run ls\n}",
	"task a {\n  if @system is macos {\n    env TOKEN: secret\n    confirm \"Go <<wrong-type>>${TOKEN}?\"\n  }\n}",
	"task a {\n  if @system is macos {\n    env MODE: text\n    run ls ${MODE}\n  } else {\n    env MODE: text\n    run ls ${MODE}\n  }\n}",
	"task a {\n  if @system is macos {\n    run ls <<not-yet>>${MODE}\n    env MODE: text\n  }\n}",

	// The pipe.
	"content = @pipe\nif content is \"\" {\n  fail \"nothing\"\n}\nrun act ${content}",
	"param from: file or pipe\nif from is pipe {\n  run act {\n    stdin @pipe\n  }\n} else {\n  content = @pipe\n  run act ${content}\n}",
	`run act <<pipe-needs-name>>${@pipe}`,
	"if <<pipe-needs-name>>@pipe is \"\" {\n  run act\n}",
	"kept = <<not-here>>@pipe\ntask a {\n  run act ${kept}\n}",
	"run act {\n  stdin @pipe\n}\ncopy = <<pipe-twice>>@pipe\nrun act ${copy}",
	"run act {\n  stdin @pipe\n  on error {\n    run act {\n      stdin <<pipe-twice>>@pipe\n    }\n  }\n}",
	"for x in [\"a\"] {\n  run act ${x} {\n    stdin <<pipe-repeats>>@pipe\n  }\n}",
	"check act {\n  stdin <<pipe-repeats>>@pipe\n  timeout 1m\n}",
	"check act {\n  timeout 1m\n  on error {\n    a = @pipe\n    b = <<pipe-twice>>@pipe\n    run act ${a} ${b}\n  }\n}",
	"if file \"x\" exists {\n  check act {\n    timeout 1m\n    on error {\n      fail \"no\"\n    }\n  }\n  run act {\n    stdin @pipe\n  }\n}\n" +
		"run act {\n  stdin <<pipe-twice>>@pipe\n}",
	"function send {\n  run act {\n    stdin @pipe\n  }\n}\ntask a {\n  run send\n  run <<pipe-twice>>send\n}",
	"<<ready-value>>@pipe = \"a\"\nrun act",

	// Names.
	"name = \"a\"\nprint \"${name}\"\nrun echo <<no-value>>${nam}",
	`run echo <<no-value>>${nme} ${nme}`,
	`print <<text-needs-quotes>>elephant`,
	`print <<text-needs-quotes>>file`,
	"task a {\n  param format: text or json = text\n  if format is json {\n    run ls\n  }\n}",
	"env version: text\ntask check lock file {\n  run ls ${version}\n}",
	"run echo <<not-yet>>${tag}\ntag = \"v1\"\nrun echo ${tag}",
	"task a {\n  needs b x=<<not-yet>>${tag}\n  tag = \"v1\"\n  run echo ${tag}\n}\ntask b {\n  param x: text\n  run echo ${x}\n}",
	"if @system is macos {\n  tag = \"v1\"\n}\nrun echo <<maybe-no-value>>${tag} ${tag}",
	"if @system is macos {\n  tag = \"v1\"\n} else {\n  fail \"no\"\n}\nrun echo ${tag}",
	`print <<not-here>>@output`,
	"in \"web\" {\n  print <<not-here>>@output\n}",
	"run ls {\n  on error {\n    in \"web\" {\n      print @output\n    }\n    fail \"no\"\n  }\n  in \"web\" {\n    run act ${@output}\n  }\n}",
	"for x in [\"b\"] {\n  print x\n}\nprint <<no-value>>x",
	"task a {\n  param x: text = <<not-yet>>y\n  param y: text\n  run echo ${x} ${y}\n}",
	"check ls {\n  timeout 1s\n  on error {\n    print @output\n    fail \"no\"\n  }\n}",
	`<<never-used>>tag = "v1"`,
	"<<warn-unused>>tag = \"v1\"\ntask a {\n  run ls\n}",
	"for <<warn-unused>>i in [\"1\", \"2\"] {\n  run ls\n}",
	"task a {\n  run f x=1\n}\nfunction f {\n  param <<warn-unused>>x: text\n  <<never-used>>y = \"a\"\n  run ls\n}",
	"names = []\nlist names add \"a\"\nfor name in names {\n  run echo ${name}\n}",
	"<<never-used>>names = []\nlist names add \"a\"",
	`<<result-unused>>file "a" read`,
	"task a {\n  <<never-used>>x = run f\n}\nfunction f {\n  return \"a\"\n}",
	"task a {\n  run ls\n}\ntask <<name-taken>>a {\n  run ls\n}",
	"task a {\n  param x: text\n  param <<name-taken>>x: text\n  run echo ${x}\n}",
	"tag = \"a\"\ntask a {\n  for <<at-top>>tag in [\"b\"] {\n    run echo ${tag}\n  }\n}",
	"task a {\n  param <<warn-unused>>x: text\n  run ls\n}",
	"task a_b {\n  run ls\n}\nfunction <<too-similar>>a-b {\n  run ls\n}",
	"task a lock db_x {\n  run ls\n}\ntask b lock <<too-similar>>db-x {\n  run ls\n}\ntask c lock db_x {\n  run ls\n}",
	"task a {\n  param port: text\n  env TF_VAR_region: text\n  env PORT = \"${port}\"\n  run ls\n}",
	"task a {\n  param http_proxy: text\n  env <<name-taken>>http_proxy = http_proxy\n  run ls\n}",
	"port: number = \"1\"\nx = <<no-value>>port-1\nprint x\nprint port",
	`<<ready-value>>@root = "a"`,
	"task a {\n  param <<ready-value>>@x: text\n  run ls\n}",
	"for <<ready-value>>@item in [\"b\"] {\n  run ls\n}",
	"task a {\n  param root: text\n  output = run ls ${root} ${@root}\n  print output\n}",
	`run ls <<warn-ready>>@root @scope/pkg user@host @- @roots "@root"`,
	"tag = \"a\"\ntask a {\n  <<at-top>>tag = \"b\"\n  run echo ${tag}\n}",
	"task a {\n  param x: text\n  <<cannot-change>>x = \"b\"\n  run echo ${x}\n}",
	"task a {\n  param <<option-name>>dry_run: text\n  run echo ${dry_run}\n}",

	// Tasks and functions.
	"task a {\n  needs <<no-task>>b\n  run ls\n}",
	"task a {\n  needs b\n}\ntask b {\n  needs <<needs-cycle>>a\n}",
	"task a {\n  run f\n}\nfunction f {\n  run <<calls-itself>>f\n}",
	"task a {\n  run f\n}\nfunction f {\n  x = run g\n  print x\n}\nfunction g {\n  y = run <<calls-itself>>f\n  return y\n}",
	"task a {\n  run <<call-param>>f\n}\nfunction f {\n  param x: text\n  run echo ${x}\n}",
	"task a {\n  run f <<call-param>>nome=\"b\"\n}\nfunction f {\n  param x: text\n  run echo ${x}\n}",
	"task a {\n  run <<warn-function>>\"f\"\n}\nfunction f {\n  run ls\n}",
	"task a {\n  spawn {\n    run <<function-not-program>>f\n  }\n  wait\n}\nfunction f {\n  run ls\n}",
	"task a {\n  run f x=1 <<call-param>>y=2\n}\nfunction f {\n  param x: text\n  run echo ${x}\n}",
	"task a {\n  run f x=1 <<call-param>>x=2\n}\nfunction f {\n  param x: text\n  run echo ${x}\n}",
	"task a {\n  l = [\"b\"]\n  run f x=<<wrong-type>>${l...}\n}\nfunction f {\n  param x: text\n  run echo ${x}\n}",
	"task a {\n  run f x=<<not-a-value-of>>dev\n}\nfunction f {\n  param x: staging or production\n  run echo ${x}\n}",
	"task a {\n  x = run f\n  print x\n}\n<<no-return>>function f {\n  if @system is macos {\n    return \"a\"\n  }\n}",
	"task a {\n  x = run f\n  print x\n}\nfunction f {\n  if @system is macos {\n    return \"a\"\n  }\n  return <<two-types>>1\n}",

	// A question takes an item of a list that began with [] if the list gets only yes and no, also in a line below.
	"l = []\nlist l add yes\nfor x in l {\n  if x {\n    run ls\n  }\n  if x is yes {\n    run ls\n  }\n  if x is \"yes\" {\n    run ls\n  }\n}",
	"l = []\nfor i in [yes, no] {\n  for x in l {\n    if x {\n      run ls\n    }\n  }\n  list l add i\n}",
	"l = []\non exit {\n  for x in l {\n    if x {\n      run ls\n    }\n  }\n}\nlist l add yes\nrun ls",
	// Another name or another list that gets the item can get a text too, so there the item is a text.
	"l = []\nlist l add yes\nfor x in l {\n  y = x\n  for word in [\"a\"] {\n    if <<wrong-type>>y {\n      run ls\n    }\n    y = word\n  }\n}",
	"y = yes\nl = []\nlist l add yes\nfor x in l {\n  if y {\n    run ls\n  }\n  y = <<two-types>>x\n}",
	"l = []\nlist l add yes\nm = [yes]\nfor x in l {\n  list m add <<two-types>>x\n}\nprint m",
	"l = []\nlist l add yes\nm = [<<wrong-type>>l]\nprint m",
	"l = []\nlist l add yes\nm = l\nfor x in m {\n  if <<wrong-type>>x {\n    run ls\n  }\n}\nlist m add \"a\"",
	"l = []\nm = []\nfor i in [yes, no] {\n  for x in l {\n    list m add x\n  }\n  list l add i\n}\nfor x in m {\n  if <<wrong-type>>x {\n    run ls\n  }\n}",
	"if @system is macos {\n  l = []\n  on exit {\n    for x in l {\n      if <<wrong-type>>x {\n        run ls\n      }\n    }\n  }\n} else {\n  l = []\n}\nlist l add \"a\"\nrun ls",
	"l = []\nif @system is macos {\n  l = [yes]\n}\nfor x in l {\n  if x {\n    run ls\n  }\n}",
	"l = []\nfor i in [\"a\", \"b\"] {\n  for x in l {\n    if <<wrong-type>>x {\n      run ls\n    }\n  }\n  list l add yes\n  list l add i\n}",
	"l = []\nm = []\nfor i in [\"a\", \"b\"] {\n  for x in l {\n    list m add x\n  }\n  for x in m {\n    if <<wrong-type>>x {\n      run ls\n    }\n  }\n  list l add i\n}",
	"l = []\nfor i in [\"a\", \"b\"] {\n  for x in l {\n    if <<wrong-type>>x {\n      print i\n    }\n  }\n  l = [\"a\"]\n}",
	"m = []\nlist m add \"a\"\nl = []\nfor i in [\"a\", \"b\"] {\n  for x in l {\n    if <<wrong-type>>x {\n      print i\n    }\n  }\n  l = m\n}",
	"if @system is macos {\n  l = []\n} else {\n  l = [\"a\"]\n}\nfor x in l {\n  if <<wrong-type>>x {\n    run ls\n  }\n}",
	"l = []\nlist l add yes\nif <<wrong-type>>l {\n  run ls\n}",

	// The place of a step.
	"run ls\nconfirm \"Go?\"\nfor a in [\"b\"] {\n  confirm \"${a}?\"\n}\nin \"web\" {\n  confirm \"Go?\"\n}\nrun ls {\n  confirm \"Go?\"\n}",
	"env TOKEN: secret\nconfirm \"Go <<wrong-type>>${TOKEN}?\"",
	"task a {\n  run f\n}\nfunction f {\n  for a in [\"b\"] {\n    confirm \"${a}?\"\n  }\n}",
	"task a {\n  run ls {\n    on error {\n      run <<confirm-place>>g\n    }\n  }\n}\nfunction g {\n  run f\n}\nfunction f {\n  confirm \"Go?\"\n}",
	"task a {\n  on exit {\n    x = run <<confirm-place>>f\n    print x\n  }\n  run ls\n}\nfunction f {\n  confirm \"Go?\"\n  return \"a\"\n}",
	"task a {\n  x = run ls {\n    on error {\n      x = run <<confirm-place>>f\n    }\n  }\n  print x\n}\nfunction f {\n  confirm \"Go?\"\n  return \"a\"\n}",
	"task a {\n  check <<confirm-place>>f {\n    timeout 1m\n  }\n}\nfunction f {\n  confirm \"Go?\"\n}",
	"function f {\n  on exit {\n    <<confirm-place>>confirm \"Go?\"\n  }\n  run ls\n}\ntask a {\n  run f\n}",
	"task a {\n  env TOKEN: secret\n  run f to=${TOKEN}\n}\nfunction f {\n  param to: text\n  confirm \"Go <<wrong-type>>${to}?\"\n}",
	"on exit {\n  in \"web\" {\n    <<confirm-place>>confirm \"Go?\"\n  }\n}\nrun ls",
	"run ls {\n  on error {\n    <<confirm-place>>confirm \"Go?\"\n  }\n}",
	"task a {\n  needs b\n  param x: text\n  needs b\n  env Y: text\n  if x is \"\" {\n    print Y\n    confirm \"Go?\"\n    return\n  }\n  needs b\n}\ntask b {\n  run ls\n}",
	"if @system is macos {\n  return\n  <<never-runs>>run ls\n}\nrun ls",
	"fail \"no\"\n<<never-runs>>run ls",
	// The error that stops each call wins over the one that stops only its task.
	"<<bad-name>>webPort = \"1\"\nrun ls",
	"run ls\n<<on-exit-last>>on exit {\n  run ls\n}",
	"if @system is macos {\n  on exit {\n    run ls\n  }\n} else {\n  in \"web\" {\n    on exit {\n      run ls\n    }\n  }\n}\nrun ls",
	"in \"web\" {\n  run ls\n  if @system is macos {\n    <<on-exit-last>>on exit {\n      run ls\n    }\n  }\n}",
	"in \"web\" {\n  for a in [\"b\"] {\n    if @system is macos {\n      <<on-exit-place>>on exit {\n        run ls ${a}\n      }\n    }\n  }\n}\nrun ls",
	"run ls {\n  <<on-exit-place>>on exit {\n    run ls\n  }\n  run ls\n}\nrun ls",
	"run ls {\n  on error {\n    <<on-exit-place>>on exit {\n      run ls\n    }\n    run ls\n  }\n}\nrun ls",
	"on exit {\n  if @system is macos {\n    <<on-exit-place>>on exit {\n      run ls\n    }\n  }\n  run ls\n}\nrun ls",
	`<<skip-outside>>skip`,
	`<<wait-no-spawn>>wait`,
	"if @system is macos {\n  <<spawn-place>>spawn {\n    run ls\n  }\n}",
	"a = \"b\"\ncheck <<check-value>>a {\n  timeout 1m\n}",
	"param act: text\ncheck act ${act} {\n  timeout 1m\n}",
	"ready = yes\ncheck <<check-value>>ready is yes {\n  timeout 1m\n}",
	"ready = yes\ncheck <<check-value>>ready = yes {\n  timeout 1m\n}",
	"ready = yes\ncheck <<check-value>>ready == yes {\n  timeout 1m\n}",
	"ready = yes\ncheck <<check-value>>ready != yes {\n  timeout 1m\n}",
	"ready = yes\nother = no\ncheck <<check-value>>ready or other {\n  timeout 1m\n}\nif other {\n  run ls\n}",
	"task a {\n  run f {\n    <<no-stdin-here>>stdin \"a\"\n  }\n}\nfunction f {\n  run cat\n}",
	`run <<cd-no-effect>>cd app`,
	"l = [\"a\"]\nrun echo x=<<whole-argument>>${l...}",
	"task a {\n  l = [\"a\"]\n  run f l=${l...} -- x=<<whole-argument>>${l...}\n}\nfunction f {\n  param l: list of text\n  run echo ${l...} ${@args...}\n}",
	`run <<quiet-order>>quiet ls`,

	// Types.
	"v = <<no-type>>1.2.3\nif v > 1.0 {\n  run ls\n}",
	"task a {\n  param x: <<unknown-type>>string\n  run echo ${x}\n}",
	"tag = \"a\"\ntag = <<two-types>>yes\nprint tag",
	"param x: auto or yes or no = no\nparam y: yes or no = no\nif x is no or x is auto {\n  run ls\n}\nif y {\n  run ls\n}",
	"param x: auto or no\nif x is <<two-types>>yes {\n  run ls\n}",
	"param x: run or b\nparam y: c or d\nif y is <<never-choice>>run {\n  run ls ${x}\n}",
	"param x: run or b\ny = <<text-needs-quotes>>run\nrun ls ${x} ${y}",
	"env ON: yes or no = no\nenv ON = <<env-value>>\"maybe\"\nenv ON = \"\"\nif ON {\n  run ls\n}",
	"env ON: yes or no = no\nenv ON = \"true\"\nenv ON = \"yes\"\nenv ON = no\nenv ON = run act\nif ON {\n  run ls\n}",
	"env MODE: dev or prod\nenv MODE = <<env-value>>\"prodd\"\nenv MODE = <<never-choice>>prodd\nenv MODE = <<env-value>>yes\nrun ls ${MODE}",
	"env MODE: dev or prod\nenv MODE = \"prod\"\nenv MODE = prod if MODE is dev else dev\nenv MODE = run act\nrun ls ${MODE}",
	"env MODE: dev or prod\nenv MODE = \"dev\" if MODE is prod else <<env-value>>\"none\"\nrun ls ${MODE}",
	"env MODE: dev or prod\nparam kind: a or b\nparam some: a or dev\nenv MODE = <<env-value>>kind\nenv MODE = some\nrun ls ${MODE}",
	"env MODE: dev or prod\nenv TEXT: text\nenv TEXT = MODE\nenv OTHER = yes\nenv OTHER = \"a\"\nrun ls ${MODE} ${TEXT}",
	"env MODE: dev or prod\nparam kind: a or b\nMODE = <<two-types>>kind\nrun ls ${MODE}",
	"env MODE: dev or prod\nparam kind: a or dev\nMODE = prod if kind is a else kind\nrun ls ${MODE}",
	"env MODE: dev or prod or test\nparam same: test or prod or dev\nparam fewer: dev or test\nMODE = same\nMODE = fewer\nMODE = prod\nrun ls ${MODE}",
	"param a: b or c\nparam d: e or f\nx = a\nif a is c {\n  x = d\n}\nif x is f or x is c {\n  run ls\n}",
	"a = \"b\"\nfor x in <<wrong-type>>a {\n  run echo ${x}\n}",
	"l = [\"ls\"]\nrun <<wrong-type>>${l...}",
	"l = [@system]\nlist l add \"b\"\nlist l add \"c\"\nfor x in l {\n  if x is \"b\" or x is macos {\n    run ls\n  }\n}",
	// A written item makes a list of a choice a list of text, so that another text can come after it.
	"param a: b or c\nl = [a]\nlist l add \"b\"\nlist l add \"other\"\nfor x in l {\n  if x is \"other\" or x is b {\n    run ls\n  }\n}",
	"param a: b or c\nl = [a]\nlist l add \"b\"\nl = [\"other\"]\nrun ls ${l...}",
	"param a: b or c\nl = [a]\nlist l add \"b\"\nother = \"d\"\nfor x in l {\n  other = x\n  other = \"e\"\n}\nrun ls ${other}",
	"param a: b or c\nparam d: e or f\nl = [a]\nlist l add d\nfor x in l {\n  if x is f or x is <<never-choice>>g {\n    run ls\n  }\n}",
	"a = \"b\"\nb = yes\nif a is <<two-types>>b {\n  run ls\n}",
	"if @system is macos {\n  v = \"a\"\n} else {\n  v = yes\n}\nrun echo <<maybe-no-value>>${v}",
	"a = \"b\"\nc = <<wrong-type>>a + 1\nprint c",
	"a = [\"b\", <<two-types>>1]\nfor x in a {\n  run echo ${x}\n}",
	"a = \"10\"\nif <<order-type>>a > \"9\" {\n  run ls\n}",
	`run echo <<list-as-one>>${@args}`,
	`print "<<list-as-one>>${@args}"`,
	"if @system is <<never-choice>>mac {\n  run ls\n}",
	// Quotes change nothing in an option, in a yes or no, in a version and in the name of a program.
	"if @system is \"macos\" or @system is not \"linux\" {\n  run ls\n}",
	"if @system is <<never-choice>>\"mac\" {\n  run ls\n}",
	"macos = \"a\"\nif @system is \"macos\" {\n  run echo ${macos}\n}",
	"if @system_name is \"ubuntu\" or @system_name is <<warn-system>>\"ubunto\" {\n  run ls\n}",
	"param x: \"a\" or b or \"c-d\" = \"c-d\"\nenv Y: a or b = \"b\"\ny = \"a\" if x is \"c-d\" else x\nrun ls ${y} ${Y}",
	"param x: a or b = <<not-a-value-of>>\"bb\"\nenv Y: a or b = <<env-value>>\"c\"\nparam z: a or b = <<not-a-value-of>>\" a\"\nrun ls ${x} ${Y} ${z}",
	"param x: a or b\ny = x\ny = \"b\"\ny = <<never-choice>>\"c\"\ny = <<never-choice>>d\ny = <<two-types>>\"\"\nrun ls ${y}",
	"param x: a or b\nif x is \"a\" {\n  v = \"1\"\n} else if x is \"b\" {\n  v = \"2\"\n} else {\n  fail \"no\"\n}\nrun echo ${v}",
	"param x: auto or yes or no = \"yes\"\nparam y: \"yes\" or \"no\" = \"no\"\nif x is \"no\" or y is \"yes\" {\n  run ls\n}\ny2 = y\ny2 = \"yes\"\nif y2 {\n  run ls\n}",
	"param y: yes or no\nif y is <<two-types>>\"maybe\" {\n  run ls\n}",
	"task a {\n  needs b x=\"c\"\n  needs b x=<<not-a-value-of>>\"e\"\n}\ntask b {\n  param x: c or d\n  run echo ${x}\n}",
	"if program \"git\" exists and program \"my tool\" exists {\n  run git status\n}",
	"tool = \"git\"\nif program \"${tool}\" exists or program <<empty-path>>\"\" exists {\n  run git status\n}",
	"if @system is linux or <<not-a-question>>macos {\n  run ls\n}",
	"param x: a or b or c\nif x is a or <<not-a-question>>b or <<not-a-question>>c {\n  run ls\n}",
	"param x: macos or linux or windows = @system\nenv Y: macos or other = @system\nenv Z: a or b = @root\nrun ls ${x} ${Y} ${Z}",
	"param x: a or b = <<not-a-value-of>>@system\nenv Y: a or b = <<env-value>>@args\nparam z: a or b = <<not-a-value-of>>@exit_code\nrun ls ${x} ${Y} ${z}",
	"param x: a or b = <<pipe-needs-name>>@pipe\nparam y: a or b = <<not-here>>@output\nrun ls ${x} ${y}",
	"if program 7z exists {\n  run 7z x a.7z\n}\na = program 2to3.1 path\nrun act ${a}",
	"v: version = \"1.2\"\nif v > \"1.0\" or v is \"1.2\" {\n  run ls\n}\nv = \"1.3\"\nrun ls ${v}",
	"param v: version = \"1.2\"\nparam w: version = <<not-a-value-of>>\"new\"\nif v is <<two-types>>\"new\" {\n  run ls ${w}\n}",
	"n: number = <<not-number>>\"a\"\nprint n",
	"v: version = <<not-version>>\"a\"\nprint \"${v}\"",
	"a: yes or no = <<not-a-value-of>>\"maybe\"\nprint a",
	"a = [\"b\", \"c\"]\nrun cat {\n  stdin a\n}",
	"env <<warn-secret>>API_TOKEN: text = \"a\"\nrun echo ${API_TOKEN}",
	"<<warn-secret>>api_key = run cat\nrun act ${api_key}",
	"<<warn-secret>>api_key = @pipe\nrun act ${api_key}",
	"api_key: secret = run cat\nrun act ${api_key}",
	"env <<warn-secret>>CLIENT_SECRET = run cat\nrun act",

	// Only the exact name of a known secret has a warning.
	"env <<warn-secret>>GITHUB_TOKEN: text\nenv <<warn-secret>>PGPASSWORD: text\nparam <<warn-secret>>npm_token: text\nparam <<warn-secret>>password: text\nrun act ${npm_token} ${password}",
	"env GITHUB_TOKEN: secret\nparam npm_token: secret\nrun act ${npm_token}",
	"env CACHE_KEY: text\nenv SORT_KEY: text\nenv PUBLIC_KEY: text\nenv AWS_ACCESS_KEY_ID: text\nrun act",
	"env DEPLOY_TOKEN: text\nenv TOKEN_FILE: text\nenv API_KEY_ID: text\nenv OLD_API_KEY: text\nrun act",
	"cache_key = run act\nenv DEPLOY_TOKEN = run act\nrun act ${cache_key}",

	"env A: number = <<env-value>>\"a\"\nrun echo ${A}",
	"env A: secret = <<bad-default>>\"a\"\nrun echo ${A}",
	"param a: list of secret = <<bad-default>>[\"a\"]\nrun act ${a...}",
	"param a: list of secret = []\nrun act ${a...}",
	"a: secret = <<bad-default>>\"x\"\nrun act ${a}",
	"a: secret = <<bad-default>>1234\nrun act ${a}",
	"a: secret = <<bad-default>>[\"x\"]\nrun act ${a}",
	"<<warn-late-secret>>b = run act\na: list of secret = <<bad-default>>[b, \"x\"]\nrun act ${a...}",
	"a: secret = <<bad-default>>\"x\"\ntask t {\n  run act ${a}\n}",
	// A new written value of a secret gives only its error, and not the one of a name that cannot change, which would show the line.
	"function f {\n  param s: secret\n  s = <<bad-default>>\"x\"\n  run act ${s}\n}\ntask t {\n  run f s=\"\"\n}",
	"a: secret = \"\"\na = <<bad-default>>\"x\"\ntask t {\n  run act ${a}\n}",
	"env A: secret\nenv A = <<bad-default>>\"x\"\ntask t {\n  run act\n}",
	"a: secret = \"\"\nrun act ${a}",
	"a: list of secret = []\nrun act ${a...}",
	"<<warn-late-secret>>b = run act\na: secret = \"Bearer ${b}\"\nc: list of secret = [b, \"x-${b}\", \"\"]\nd: secret = b\nrun act ${a} ${c...} ${d}",
	"env A: <<env-list>>list of text\nrun echo ${A...}",
	`env PATH <<path-equals>>= "bin"`,
	"env PATH <<path-equals>>= \"bin:${PATH}\"\nrun echo ${PATH}\nenv PATH <<path-equals>>= \"b\"",
	"env PATH <<path-equals>>= \"bin\"\ntask a {\n  run echo ${PATH}\n}",
	`env PATH prepend <<path-separator>>"bin:b"`,

	// A secret that a person marks after the program.
	"<<warn-late-secret>>b = run act\na: secret = b\nrun act ${a}",
	"env API: secret\n<<warn-late-secret>>b = run act\nAPI = b\nrun act ${b}",
	"<<warn-late-secret>>b = run act\na: secret = \"${b}\"\nrun act ${a}",
	"b = run act\nenv <<warn-secret>>API_TOKEN = b\nrun act",
	"b = run act\nenv <<warn-secret>>API_TOKEN = \"${b}\"\nrun act",
	"b = run act\n<<warn-secret>>api_key = b\nrun act ${api_key}",
	"<<warn-secret>>api_key: text = run act\nenv API_TOKEN = api_key\nrun act",
	"run act {\n  <<warn-secret>>api_key = @output\n  run act ${api_key}\n}",
	"api_key = \"\"\n<<warn-secret>>api_key = run act\napi_key = run act b\nrun act ${api_key}",
	"env API_TOKEN = \"\"\nenv <<warn-secret>>API_TOKEN = run act\nenv API_TOKEN = run act b\nrun act",
	"b = run act\napi_key = \"\"\n<<warn-secret>>api_key = b\nrun act ${api_key}",
	"env <<warn-secret>>API_TOKEN: text = \"\"\nAPI_TOKEN = run act\nrun act ${API_TOKEN}",
	"env <<warn-secret>>API_TOKEN: text = \"\"\ntask a {\n  API_TOKEN = run act\n  run act ${API_TOKEN}\n}",
	"env TOKEN: secret\napi_key = TOKEN\napi_key = run act\nrun act ${api_key}",
	"api_key = \"\"\napi_key: secret = run act\nrun act ${api_key}",
	"b: secret = run act\nenv API_TOKEN = b\nrun act",
	"api_key = \"a\"\nenv SORT_KEY = \"${api_key}b\"\nrun act",
	"env API_KEY: staging or production\nparam password: yes or no\nrun act ${API_KEY} ${password}",
	"run act {\n  <<warn-late-secret>>b = @output\n  a: secret = b\n  run act ${a}\n}",
	"a: list of secret = []\n<<warn-late-secret>>b = run act\nlist a add b\nrun act ${a...}",
	"<<warn-late-secret>>b = run act\na: list of secret = [b]\nrun act ${a...}",
	"<<warn-late-secret>>b = run act\na: list of secret = [\"${b}\"]\nrun act ${a...}",
	"b: secret = run act\na: list of secret = [b]\nrun act ${a...}",
	"b = run act\na = [b]\nrun act ${a...}",
	"task t {\n  <<warn-late-secret>>b = run act\n  run f x=${b}\n}\nfunction f {\n  param x: secret\n  run act ${x}\n}",
	"b: secret = run act\na: secret = b\nenv API_TOKEN = b\nrun act ${a}",
	"b = run act\nb: secret = b\nrun act ${b}",
	"<<warn-secret>>api_key = run act\na: secret = api_key\nrun act ${a}",
	"b = run act\nb = \"\"\na: secret = b\nrun act ${a}",
	"b = run act\nif b is \"\" {\n  b = \"none\"\n}\na: secret = b\nrun act ${a}",
	"b = \"none\"\nif @system is macos {\n  b = run act\n}\na: secret = b\nrun act ${a}",
	"run act {\n  on error {\n    b = @output\n    a: secret = b\n    run act ${a}\n  }\n}",
	"b = run act\na = b\nrun act ${a} ${b}",

	// nil.
	"a = program node path default nil\nrun echo <<can-be-nil>>${a} ${a}",
	"a = program node path default nil\nif a is nil {\n  fail \"no\"\n}\nrun echo ${a}",
	"a = program node path default nil\nif a is not nil and a is \"b\" {\n  run echo ${a}\n}",
	"a = \"b\"\nif <<never-nil>>a is nil {\n  run ls\n}",
	"a = <<nil-value>>nil\nprint a",

	// Actions.
	"a = file <<tilde>>\"~/a\" read\nprint a",
	"a = file <<empty-path>>\"\" read\nprint a",
	`file "a" copy to <<is-folder>>"b/"`,
	`file "a" write <<write-list>>@args`,
	"if file <<warn-pattern>>\"dist/*.js\" exists {\n  run ls\n}",
	"if folder <<warn-pattern>>\"*\" exists {\n  run ls\n}",
	"star = \"*\"\nif file \"dist/${star}\" exists {\n  run ls\n}",
	"a = folder \".\" glob <<empty-path>>\"\"\nfor x in a {\n  run echo ${x}\n}",
	"a = folder \".\" glob <<warn-glob-start>>\"/dist/*\"\nfor x in a {\n  run echo ${x}\n}",
	"a = folder \"/dist\" glob \"${@root}/*\"\nfor x in a {\n  run echo ${x}\n}",
	"a = folder \".\" glob <<glob-sign>>\"*.{js,ts}\"\nfor x in a {\n  run echo ${x}\n}",
	"a = \"b\"\nc = text a split <<empty-search>>\"\"\nfor x in c {\n  run echo ${x}\n}",
	"a = \"b\"\nc = text a pad left 3 with <<one-character>>\"00\"\nprint c",
	"a = \"b\"\nc = text a extract <<bad-pattern>>/(/\nprint c",
	"a = \"b\"\nc = text a extract <<two-groups>>/(a)(b)/\nprint c",
	"a = \"b\"\nc = text a find <<warn-g>>/a/g\nfor x in c {\n  run echo ${x}\n}",
	"a = \"b\"\nif text a matches <<warn-g>>/a/g {\n  run ls\n}",
	"a = [yes, no]\nb = list <<no-sort>>a sort\nfor x in b {\n  run echo ${x}\n}",
	"a: json = \"{}\"\nb = json a get <<path-dot>>\".x\"\nprint b",
	"a: json = \"{}\"\nb = json a get <<bad-path>>\"x[\"\nprint b",
	"a: json = \"{}\"\nb = json a get \"x\" <<where-list>>where \"n\" is \"a\"\nprint b",
	"a: json = \"{}\"\njson a set <<no-brackets>>\"x[]\" to 1\nprint a",
	"v: version = \"1.2\"\nw = version v <<bump-three>>bump patch\nprint \"${w}\"",
	"a = now <<unknown-form>>\"iso\"\nprint a",

	// Warnings.
	"run ls {\n  <<warn-only-prints>>on error {\n    print \"a\"\n  }\n}",
	"macos = \"a\"\nif @system is <<warn-choice>>macos {\n  run echo ${macos}\n}",
	"if @system_name is <<warn-system>>ubunto {\n  run ls\n}",
	"<<warn-condition>>if file \"a\" exists and file \"b\" exists and file \"c\" exists {\n  run ls\n}",
	// With the two spaces of the task, 81 columns and 80.
	"<<warn-condition>>if file \"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\" exists and file \"b\" exists {\n  run ls\n}",
	"if file \"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\" exists and file \"b\" exists {\n  run ls\n}",
	"if file \"a\" exists { run echo aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa }",
	`run ls <<warn-tilde>>~/a`,
	"task a {\n  param x: text\n  param y: text\n  needs parallel {\n    <<warn-default>>b\n    b x=${x}\n    b x=\"c\"\n    b x=${y}\n  }\n  run echo ${x} ${y}\n}\ntask b {\n  param x: text = \"c\"\n  run echo ${x}\n}",
	"task a {\n  needs b\n}\ntask b {\n  param x: text = \"c\"\n  run echo ${x}\n}",
	"env <<warn-env-place>>A: text\ntask a {\n  run echo ${A}\n}\ntask b {\n  run ls\n}",
	// A default also goes to the programs of the other tasks, so the line cannot move.
	"env A: text\nenv B: text = A\ntask a {\n  run echo ${A} ${B}\n}\ntask b {\n  run ls\n}",
	"task a {\n  run ls\n  run <<warn-task>>test\n  run \"test\"\n  run test -d x\n}\ntask test {\n  run test\n}",
	"task a {\n  in \"web\" {\n    run f\n  }\n  in \"web\" run f\n  x = in \"web\" run g\n  print x\n}\nfunction f {\n  run ls\n}\nfunction g {\n  return \"a\"\n}",
	// The first word of a run goes on after the name of a function with a secret. An escape is the sign that it stands for.
	"task a {\n  run <<not-expected>>\"f\\tabc\"\n  run <<not-expected>>\"f abc\"\n  run <<not-expected>>f:abc\n  run <<not-expected>>f${@system}\n  run f.sh\n  run f-b\n  run f/b\n}\nfunction f {\n  param s: secret\n  run echo ${s}\n}",
}

func wholeFile(text string) string {
	if regexp.MustCompile(`(?m)^(task|function) `).MatchString(mark.ReplaceAllString(text, "")) {
		return text
	}
	return "task a {\n  " + strings.ReplaceAll(text, "\n", "\n  ") + "\n}"
}

func TestEachMistakeHasItsErrorInItsPlace(t *testing.T) {
	for _, text := range markedFiles {
		source, want := marked(wholeFile(text))
		t.Run(strings.Join(want, ", "), func(t *testing.T) {
			file := parse(t, "tasks.dale", source+"\n")
			_, found := Check(file)
			var got []string
			for _, d := range withoutTooEarly(file.WithSecrets(found)) { // the parser decides a written secret
				got = append(got, fmt.Sprintf("%s %d:%d", d.ID, d.Place.Line, d.Place.Column))
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s\ngot  %v\nwant %v", source, got, want)
			}
		})
	}
}

func TestAWrongNameHasTheRightNameReady(t *testing.T) {
	tests := []struct{ source, right string }{
		{"task a {\n  param webPort: text\n  run echo ${webPort}\n}", "web_port"},
		{"task a {\n  web-port = \"1\"\n  run echo ${web-port}\n}", "web_port"},
		{"API_URL = \"a\"\ntask a {\n  run echo ${API_URL}\n}", "api_url"},
		{"task a {\n  for appName in [\"b\"] {\n    run echo ${appName}\n  }\n}", "app_name"},
		{"task a {\n  HTTPPort2 = \"1\"\n  run echo ${HTTPPort2}\n}", "http_port2"},
		{"task a {\n  _x = \"1\"\n  run echo ${_x}\n}", "x"},
		{"task a {\n  If = \"1\"\n  run echo ${If}\n}", "my_if"},
		{"task a {\n  param Version: text\n  run echo ${Version}\n}", "app_version"},
		{"task a {\n  param Version: text\n  app_version = \"1\"\n  run echo ${Version} ${app_version}\n}", "my_version"},
		{"task buildAndroid {\n  run ls\n}", "build-android"},
		{"function Build_All {\n  run ls\n}", "build_all"},
		{"task a lock DB {\n  run ls\n}", "db"},
	}
	for _, test := range tests {
		_, found := Check(parse(t, "tasks.dale", test.source+"\n"))
		found = withoutTooEarly(found)
		if len(found) != 1 || found[0].ID != diagnostic.BadName || found[0].Suggestion != test.right {
			t.Errorf("%s\ngot %+v, want %q", test.source, found, test.right)
		}
	}
}

func TestAReadyValueWithAWrongNameHasTheRightNameReady(t *testing.T) {
	tests := []struct{ step, right, cause string }{
		{`print root`, "@root", "the values that dale gives begin with @"},
		{`print "${root}"`, "${@root}", "the values that dale gives begin with @"},
		{`print @roots`, "@root", "dale has no value with this name"},
		{`print @nothing`, "", "dale has no value with this name"},
		{`print home`, "", "@home comes in version 0.2"},
		{`print @hom`, "", "@home comes in version 0.2"},
	}
	for _, test := range tests {
		_, found := Check(parse(t, "tasks.dale", "task a {\n  "+test.step+"\n}\n"))
		if len(found) != 1 || found[0].ID != diagnostic.NoValue || found[0].Suggestion != test.right || found[0].Cause != test.cause {
			t.Errorf("%s\ngot %+v, want %q because %q", test.step, found, test.right, test.cause)
		}
	}
}

func TestTheLineForASecretHasNoBraceOfABlockOnOneLine(t *testing.T) {
	for step, want := range map[string]string{
		"if @system is macos { env API_KEY = run act \"}\" ${@root} }":   "api_key: secret = run act \"}\" ${@root}\n",
		"for x in [\"a\"] { env API_KEY = run act ${x} { timeout 1m } }": "api_key: secret = run act ${x} { timeout 1m }\n",
	} {
		_, found := Check(parse(t, "tasks.dale", "task a {\n  "+step+"\n}\n"))
		if i := slices.IndexFunc(found, func(d diagnostic.Problem) bool { return d.ID == diagnostic.WarnSecret }); i < 0 || !strings.Contains(found[i].Next, want) {
			t.Errorf("%s\ngot %+v", step, found)
		}
	}
}

func TestANameOfABlockSaysWhichLineOpensTheBlock(t *testing.T) {
	tests := map[string]string{
		"for b in [\"a\"] {\n    print b\n  }\n  print b":                                                                                        "line 2",
		"if @system is macos {\n    for b in [\"a\"] {\n      print b\n    }\n    print b\n  }":                                                  "line 3",
		"if @system is macos {\n    b = \"x\"\n    print b\n  } else if b is \"x\" {\n    run act\n  }":                                          "line 2",
		"for x in [\"a\"] {\n    print x\n    b = x\n    print b\n  }\n  print b":                                                                "line 2",
		"for x in [\"a\"] {\n    if x is \"a\" {\n      print x\n    } else {\n      print x\n      b = x\n      print b\n    }\n  }\n  print b": "line 5",
	}
	for steps, line := range tests {
		_, found := Check(parse(t, "tasks.dale", "task a {\n  "+steps+"\n}\n"))
		if len(found) != 1 || found[0].ID != diagnostic.NoValue || found[0].Cause != "it exists only inside the block of "+line {
			t.Errorf("%s\ngot %+v, want %s", steps, found, line)
		}
	}
}

func TestANameInTheLinesOfItsOwnFirstValueDoesNotExistYet(t *testing.T) {
	for _, steps := range []string{
		"b = run act \\\n    ${b}\n  run act ${b}",
		"b = \"\"\"\n    ${b}\n    \"\"\"\n  run act ${b}",
		"for b in [\"a\", \\\n    b] {\n    run act ${b}\n  }",
		"for x in [\"a\"] {\n    b = run act \\\n      ${b} ${x}\n    run act ${b}\n  }",
	} {
		_, found := Check(parse(t, "tasks.dale", "task a {\n  "+steps+"\n}\n"))
		if len(found) != 1 || found[0].ID != diagnostic.NotYet || found[0].Cause != "no line above gives it a value" {
			t.Errorf("%s\ngot %+v", steps, found)
		}
	}
}

func TestANameThatALaterFileCreatesSaysWhichFile(t *testing.T) {
	main := parse(t, "tasks.dale", "include \"b.dale\"\nb = \"x\"\ntask t {\n  run act ${a} ${b}\n}\n")
	_, found := Check(main, parse(t, "b.dale", "\n\n\na = \"${b}\"\n"))
	if len(found) != 1 || found[0].ID != diagnostic.NotYet || found[0].Cause != "tasks.dale:2 gives it its first value" {
		t.Errorf("got %+v", found)
	}
}

func TestAnAdviceNamesTheVersionOfAWordThatIsNotHereYet(t *testing.T) {
	tests := map[string]string{
		`env PATH = "bin"`:                                 "env PATH prepend",
		"env A: list of text\n  run act ${A...}":           "text … split",
		"l = [\"a\"]\n  print \"${l}\"":                    "list l join",
		"l = [\"a\"]\n  if l is \"a\" {\n    run act\n  }": "list … contains",
		`run echo @home`:                                   "@home",
	}
	for steps, word := range tests {
		_, found := Check(parse(t, "tasks.dale", "task a {\n  "+steps+"\n}\n"))
		found = withoutTooEarly(found)
		if len(found) != 1 || found[0].Suggestion != "" || !strings.Contains(found[0].Cause, word) || !strings.Contains(found[0].Cause, "in version 0.2") {
			t.Errorf("%s\ngot %+v, want a cause with %s and its version, and no suggestion", steps, found, word)
		}
	}
}

func TestTheNameThatUnameGivesToAnArchitectureHasTheRightNameReady(t *testing.T) {
	_, found := Check(parse(t, "tasks.dale", "task a {\n  if @system_arch is x86_64 {\n    run ls\n  }\n}\n"))
	found = withoutTooEarly(found)
	if len(found) != 1 || found[0].ID != diagnostic.NeverChoice || found[0].Suggestion != "amd64" {
		t.Errorf("got %+v", found)
	}
}

func TestBumpSaysWhichNumberStartsWithAZero(t *testing.T) {
	source := "task a {\n  v: version = \"24.04.1\"\n  w = version v bump patch\n  print \"${w}\"\n}\n"
	_, found := Check(parse(t, "tasks.dale", source))
	found = withoutTooEarly(found)
	if len(found) != 1 || found[0].Cause != "04 starts with a zero" {
		t.Errorf("got %+v", found)
	}
}

func TestFormOfALaterVersionIsRefused(t *testing.T) {
	tests := map[string]string{
		`now "seconds"`: "0.2",
		`@home`:         "0.2",
		`@status`:       "0.2",
	}
	for form, version := range tests {
		_, found := Check(parse(t, "tasks.dale", "task a {\n  x = "+form+"\n  print x\n}\n"))
		if len(found) != 1 || found[0].ID != diagnostic.TooEarly || !strings.Contains(found[0].Message, version) {
			t.Errorf("%s: got %v, want the error of version %s", form, found, version)
		}
	}
}

// isUnread tells that the tree of the text has no step for a download, a request or a response.
// A name of such a step then looks unknown.
func isUnread(path, source string) bool {
	_, found := syntax.Parse(path, source)
	return slices.ContainsFunc(found, func(d diagnostic.Problem) bool {
		word, _, _ := strings.Cut(d.Message, " ")
		return d.ID == diagnostic.TooEarly && slices.Contains([]string{"download", "request", "response"}, word)
	})
}

func TestExamplesHaveNoError(t *testing.T) {
	root := filepath.Join("..", "..", "..", "examples")
	read := func(path string) string {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(source)
	}
	projects := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		// examples/README.md: these folders have pieces, mistakes on purpose and command lines, and internal/docstest tests them.
		if err == nil && entry.IsDir() && filepath.Dir(path) == root && slices.Contains([]string{"pieces", "wrong", "calls"}, entry.Name()) {
			return filepath.SkipDir
		}
		if err != nil || filepath.Ext(path) != ".dale" || isUnread(path, read(path)) {
			return err
		}
		projects[path] = []string{path}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path := range projects {
		for _, include := range parse(t, path, read(path)).Includes {
			included := filepath.Join(filepath.Dir(path), include.Path.Parts[0].Text)
			projects[path] = append(projects[path], included)
			defer delete(projects, included)
		}
	}
	for path, all := range projects {
		isIncluded := false
		for other, files := range projects {
			isIncluded = isIncluded || other != path && slices.Contains(files, path)
		}
		if isIncluded {
			continue
		}
		var files []*syntax.File
		for _, file := range all {
			files = append(files, parse(t, file, read(file)))
		}
		_, found := Check(files...)
		for _, d := range withoutTooEarly(found) {
			if d.Severity == diagnostic.Error {
				t.Errorf("%s:%d:%d %s: %s (%s)", d.Place.File, d.Place.Line, d.Place.Column, d.ID, d.Message, d.Cause)
			}
		}
	}
}

func TestTaskNeedsTheVariablesThatItReads(t *testing.T) {
	project, found := Check(parse(t, "tasks.dale", `env A: text
env B: text
env C: text
env D: text
url = "https://${A}"

task a {
  env E: text
  D = "mine"
  run f
  run echo ${url} ${E} ${D}
}

task b {
  run echo ${C} ${D}
}

function f {
  env F: text
  run echo ${B} ${F}
}
`))
	for _, d := range withoutTooEarly(found) {
		if d.Severity == diagnostic.Error {
			t.Fatal(d)
		}
	}
	var names []string
	for _, variable := range project.Task("a").Env {
		names = append(names, variable.Name)
	}
	slices.Sort(names)
	if want := []string{"A", "B", "E"}; !slices.Equal(names, want) {
		t.Errorf("got %v, want %v", names, want)
	}
	if mayNeed := project.Task("a").MayNeed; len(mayNeed) != 1 || mayNeed[0].Name != "F" {
		t.Errorf("got %v, want only the variable F of the function", mayNeed)
	}
}

func TestSecretStaysSecretThroughAFunction(t *testing.T) {
	project, _ := Check(parse(t, "tasks.dale", `task a {
  env PASS: secret
  login = run basic pass=${PASS}
  parts = text login split " "
  for part in parts {
    run echo ${part}
  }
}

function basic {
  param pass: text
  return "Basic ${pass}"
}
`))
	if !project.Function("basic").Params[0].Type.Secret {
		t.Error("the param of the function is not secret")
	}
	items := project.Task("a").Decl.Body.Steps[2].(*syntax.For)
	if !project.MeaningOf(&items.Name).Type.Secret {
		t.Error("the item of the list is not secret")
	}
}

func TestPlanKnowsWhatDependsOnlyOnTheFile(t *testing.T) {
	project, _ := Check(parse(t, "tasks.dale", `task a {
  param target: staging or production
  tag = "latest" if target is production else target
  commit = run git rev-parse HEAD
  run echo ${tag}
  run echo ${commit}
}
`))
	steps := project.Task("a").Decl.Body.Steps
	if !project.KnownWord(steps[2].(*syntax.Run).Words[1]) {
		t.Error("tag comes only from a param, and is not known")
	}
	if project.KnownWord(steps[3].(*syntax.Run).Words[1]) {
		t.Error("commit comes from a program, and is known")
	}
}

func FuzzCheckNeverPanics(f *testing.F) {
	f.Add("env A: text\ntask a {\n  needs b\n  x = \"a\" if A is \"b\" else A\n  run f y=${x}\n}\nfunction f {\n  param y: text\n  return y\n}\n")
	f.Add("task a {\n  x = []\n  for i in 1 to 3 {\n    list x add i\n  }\n  run echo ${x...}\n}\n")
	f.Add("task a {\n  if b {\n  }\n  run c {\n    on error { }\n  }\n  d = run e\n  print d\n}\nfunction e { }\ntask f { }\n")
	f.Fuzz(func(t *testing.T, source string) {
		file, found := syntax.Parse("tasks.dale", source)
		if slices.ContainsFunc(withoutTooEarly(found), func(d diagnostic.Problem) bool { return !d.StopsOnlyItsTask() }) {
			return
		}
		project, _ := Check(file)
		for _, d := range found {
			if at := d.Place; d.StopsOnlyItsTask() && !project.isInDefinition(at) {
				t.Errorf("%s at %v is in no task", d.ID, at)
			}
		}
	})
}

func TestAtOnePlaceTheErrorThatStopsEachCallWins(t *testing.T) {
	at := diagnostic.Place{File: "tasks.dale", Line: 2, Column: 3, Width: 1}
	every, one, warning := diagnostic.New(diagnostic.BadName, at), diagnostic.New(diagnostic.NeverUsed, at), diagnostic.New(diagnostic.WarnUnused, at)
	for _, found := range [][]diagnostic.Problem{{one, every, warning}, {warning, one, every}, {every, warning, one}} {
		if kept := inOrder([]*syntax.File{{Path: "tasks.dale"}}, found); len(kept) != 1 || kept[0].ID != diagnostic.BadName {
			t.Errorf("got %+v, want only bad-name", kept)
		}
	}
}
