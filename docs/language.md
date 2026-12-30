# The dale language

The exact rule of the language: the grammar, the types, the order of execution and the `dale` command. This page is for who builds dale. If the website or the code disagrees with it, this page is right.

It does not teach the words. For that, open the [page of each word](../website/src/content/docs/reference/index.mdx) on the website.

| Question | Section |
|---|---|
| What is a valid text? | [1](#1-the-text-of-the-file) |
| Which values exist, and what does each action answer? | [2](#2-names-values-and-types) |
| What runs, in which order, and with which code does it end? | [3](#3-execution) |
| Which options, outputs and variables does the command have? | [4](#4-the-dale-command) |
| Which error appears, and when? | [5](#5-errors-and-warnings) |
| What happens with a word of another version? | [6](#6-a-word-used-before-its-version) |
| What does not exist, and why? | [7](#7-what-the-language-does-not-have) |

- "Error" means: dale stops. The name in square brackets, such as [no-timeout], is the `id` of the error in [5.2](#52-table).
- "Before running" means: no program started and no file changed.
- **dale refuses only what changes the result or hides a mistake.** Style is no error: how to indent, or an order of lines that changes nothing.

## 1. The text of the file

### 1.1 Lines

1. The file is UTF-8. dale accepts `\r\n` when it reads, and treats it as `\n`. A BOM at the start is an error.
2. Each step takes one line, or more with a `\` or a `"""`. The indentation does not change the meaning. Outside quotes, a tab is the same as a space. The task reads like a script, because each line does one thing.
3. An empty line does not count. A `#` at the start of the line, or after a space and outside quotes and a pattern, starts a comment. The comment goes to the end of the line. This is also true in a command. A `#` with no space before it is text: `https://a.com/#b`. To pass a `#` alone, use quotes.
4. A `\` at the end of the line joins the next line, with one space in the place of the two indentations. It works in any line. `--fmt` writes this form only in commands and lists.
5. The line after the `\` cannot be empty or a comment. A `\` inside a text does not join lines. Nothing comes after the `\`, not even a comment.
6. `{` opens a block. If it is the last sign of the line, without counting the comment, each step below has its own line, and `}` is the first sign of its line. After `}`, only `else` can come. An `else` can also be in a line below the `}`, after empty lines and comments, because it belongs only to that `if`.
   - **A block with only one step can stay on one line:** `if watch { print "on" }`. Inside a block that opened on the same line, a `}` that is a word of its own ends the step and closes the block. This is true in a command too, so `if x { run ls }` starts `ls` without an argument. Without such a block, `run echo }` is still an error, and `"}"` is always text.
   - Its `}` goes on the same line. If not, a forgotten `}` would take the steps below into the block, so it is an error [missing-part] at that line. A second step is an error [not-expected], because dale has no separator: each step has its own line.
   - A block on one line can have another one inside it, as in `run a { on error { fail "no" } }`.
   - The `{` of a block appears once: a second one, alone in the line below, is an error [not-expected].
7. Between a `[` and its `]`, and between a `(` of a question and its `)`, a line can end where a piece ends, because nothing else can come before the sign that closes. Empty lines and comments can be there too.
   - In a list, the pieces are the items and the commas. A comma can follow the last item.
   - In a question, they are the questions, `and` and `or`. Without `( )`, a question stays on one line, because a `{` that is missing would look like a longer question.
   - A line that starts a step, or a `}`, says that the `]` or the `)` is missing [missing-part].
8. An empty block is an error. The exception is `json { }`, which gives `{}`.

### 1.2 Signs

```ebnf
letter   = "A"…"Z" | "a"…"z" ;
digit    = "0"…"9" ;
NAME     = letter { letter | digit | "-" | "_" } ;   (* section 2.1 says which names are valid *)
READY    = "@" NAME ;   (* only a value that dale gives, section 2.1 *)
ENV      = ( letter | "_" ) { letter | digit | "_" } ;
NUMBER   = digit { digit } ;
VERSION  = [ "v" ] NUMBER "." NUMBER [ "." NUMBER [ "." NUMBER ] ] [ PRE ] [ BUILD ]
         | [ "v" ] NUMBER ( PRE [ BUILD ] | BUILD ) ;
PRE      = "-" ident { "." ident } ;
BUILD    = "+" ident { "." ident } ;
ident    = ( letter | digit | "-" ) { letter | digit | "-" } ;
WILD     = NUMBER [ "." NUMBER [ "." NUMBER ] ] ".x" ;
OPTION   = optchar { [ "." ] ( optchar | "-" ) } ;   (* only in "choice" and where a value of a choice goes *)
optchar  = letter | digit | "_" ;
DURATION = NUMBER ( "ms" | "s" | "m" | "h" ) ;
TEXT     = SHORT | LONG ;
SHORT    = '"' { char | escape | value } '"' ;
LONG     = '"""' { char | '"' | line_break | escape | value } '"""' ;
PATTERN  = "/" { patchar | "\" patchar | "\/" | "\\" | value } "/" { "g" | "i" | "m" | "s" } ;
char     = any character except '"', "\" and line break ;   (* "$" follows the rule below *)
patchar  = any character except "/", "\" and line break ;
line_break = any character that ends a line ;
escape   = '\"' | '\\' | '\$' | '\n' | '\t' ;
value    = "${" ( ref | ENV ) "}" ;
spread   = "${" ref "...}" ;
ref      = NAME | READY ;
METHOD   = "GET" | "HEAD" | "OPTIONS" | "TRACE" | "QUERY" | "POST" | "PUT" | "PATCH" | "DELETE" ;
HEADER   = headchar { headchar } ;   (* only in the block of "header" *)
headchar = letter | digit | "!" | "$" | "%" | "&" | "*" | "+" | "-" | "." | "^" | "_" | "`" | "|" | "~" ;
```

- dale always reads the longest sign. A number, a version or a duration ends before a letter: `10MB` is an error.
- A `\` followed by a sign that is not in `escape` is an error [bad-escape].
- A text and a pattern cannot have the character U+0000 [hidden-sign], because no system can give it to a program.
- **Only double quotes exist.** A `'` outside a text, a pattern and a comment is an error [single-quote], also inside a word of a command. The reason: two kinds of quotes with different meanings are a classic mistake of Bash.
- **`SHORT`** stays on one line. **`LONG`** can have several lines, and accepts `"` without an escape. Both replace `${ }` and have the same escapes.
- **End of `LONG`:** if there are more than three quotes in a row, the last three close the text, and the others are text: `"""say "hi""""` gives `say "hi"`.
- **Spaces of `LONG`**, in this order, before dale replaces the values: the line break right after the opening quotes does not count; the line break before the closing quotes does not count, if they are alone on the line; dale removes the common indentation of the lines that are not empty, and the line of the closing quotes counts for it.
  - **Tabs:** a tab and a space are never the same for the common indentation. If a tab in one line and a space in another one end the common part, and no line has only that part, nobody can tell what to remove. This is an error [mixed-indent] if the line of the opening quotes starts with a tab. If not, dale removes only the common part, because 0.1.0 accepted this text in a file with spaces.
- **`PATTERN`** exists only after `text NAME` and `find`, `extract`, `replace` or `matches`. In another place, `/` is the calculation or part of a word. A `/` inside it is always `\/`, also in `[ ]`. Each letter appears once. An empty pattern is an error. It goes between slashes, as in JavaScript, because then nobody confuses a pattern with a text.
- **`$` in double quotes or in a command:** followed by a letter, a number, `_`, `(`, `{` or one of the signs `? @ $ ! # *`, it is an error, except in `value` and `spread`. In the other cases it is text: `"^a$"`. Inside the quotes, `\$` writes the sign. Each error about a `$` says so, because a script in a long text needs it.
- Inside `${ }` only a name fits, without a space. The `@` of a built-in value goes inside: `${@root}`.
- In a `PATTERN`, `$` is the end of the text or of the line. dale replaces only `${name}`, and the value goes in as plain text, with the signs of a pattern protected.
- A version without a type beside it, such as `min = 22.4`, is an error. With a dot, the number can only be a version.

### 1.3 Words of a command

After `run`, `check` and `needs`, dale reads words, and not signs.

```ebnf
words  = word { " " word } ;
word   = part { part } | [ NAME "=" ] spread ;
part   = TEXT | value | plain ;
plain  = any character except space, '"', "'", "$", "\" and  | & ; < > * ? ` { }  ;
```

1. The words end at the end of the line, at a `{` that is a word of its own, which opens the block, or at the `}` of a block on one line ([1.1](#11-lines)).
2. Parts with no space between them form one argument: `--name="Ana Lima"`, `${registry}/app:"x y"`.
3. `value` never splits. The argument stays whole, even with a space, quotes or `;` in the value.
4. `${list...}` takes the whole argument and becomes one argument for each item. An empty list becomes no argument. `name=${list...}` is valid only in the call of a function or of a `needs`. In a program, it is an error [whole-argument].
5. `| & ; < > * ?`, a backtick, `{` and `}` without quotes are an error [shell-sign]. `?` is an error in a URL too: use quotes.
6. `\` in the middle of a word is an error.
7. `--` is a common word. In the call of a function, it separates the parameters from its `@args`. In a program, dale passes it on.
8. The first word cannot have the form `NAME=value` [assign-in-run].
9. An `@` without `${ }` is plain text, because it appears in many commands: `npm install @scope/pkg`, `user@host`, `curl --data @-`. Only a whole word equal to a built-in value, as in `run echo @root`, gives a warning [warn-ready] that suggests `"${@root}"`.
   - In the same way, a word without quotes after `param=` in a call is only text. `--check` gives a warning [warn-word] only for `image=image`, if the line has a value `image` that the `param` can take. The reason: another word, as in `app=web` beside a value `web`, is almost always right.
10. A shell with a command inside is an error [shell-command] in `run`, `check`, `spawn` and `name = run`:
    - **The shells:** `sh`, `bash`, `dash`, `zsh`, `ksh` and `fish` with `-c`, also in `-lc` and `-ec`, or with `--command`; `pwsh` and `powershell` with `-Command`, `-CommandWithArgs` or `-EncodedCommand`, also in a short form such as `-c`, `-cwa` or `-enc`; and `cmd /c` or `cmd /k` with `|`, `&`, `>` or `<`. A path in front, `.exe`, capital letters and `/usr/bin/env` do not change the rule.
    - **The reasons:** A shell hides failures, such as the one of the first program of a pipe. A value inside the text becomes code. The same text does not work on the three systems.
    - **What is allowed:** a script file (`run ./deploy.sh`, `run bash ./deploy.sh`), a shell inside another program (`docker compose exec db sh -c "…"`, `ssh host …`) and `cmd /c start URL`, because `start` exists only in `cmd`.
    - **The limit:** the rule helps the person who writes, and does not protect the computer. A shell outside the list passes, because no list has all of them.
    - **The caution:** dale gives each value as text, and it never becomes a command. This is not true inside the text that another shell reads: in `docker exec web sh -c "echo ${name}"`, the value becomes code.
    - **When:** before running, also if the program comes from a known value. If only a program gives the value, the task stops at that line, even with `on error`.

### 1.4 Grammar

Each production in capital letters is one line. `{` and `}` in quotes are the signs of the block, and [1.1](#11-lines) says where their lines end.

```ebnf
file       = { INCLUDE } { TOP } { TASK | FUNCTION } ;
INCLUDE    = "include" TEXT ;
TOP        = env_decl | env_set | env_path | assign ;

TASK       = "task" NAME [ "lock" NAME ] "{" { HELP | param | env_decl | needs } { step | needs } "}" ;
FUNCTION   = "function" NAME "{" { param | env_decl } { step } "}" ;
HELP       = "help" text ;
param      = "param" NAME ":" param_type [ "=" atom ] ;
env_decl   = "env" ENV ":" env_type [ "=" atom ] ;
needs      = "needs" call | "needs" "parallel" "{" call { call } "}" ;
call       = NAME { NAME "=" word } ;

base       = "text" | "number" | "version" | "secret" | "json" | "yes" "or" "no" ;
choice     = option "or" option { "or" option } ;
option     = OPTION | '"' OPTION '"' ;
value_type = base | "list" "of" base ;
param_type = value_type | choice ;
env_type   = "text" | "number" | "version" | "secret" | "yes" "or" "no" | choice ;

step       = assign | env_decl | env_set | env_path | command | in_block | check | spawn | "wait"
           | if | for | on_exit | "print" ( atom | "list" ref "join" operand )
           | "confirm" text | "fail" text
           | "skip" | "return" [ atom ] | change | download | request ;

assign     = NAME "=" ( value_expr | math | answer )
           | NAME ":" value_type "=" value_expr ;
env_set    = "env" ENV "=" value_expr ;
env_path   = "env" "PATH" ( "prepend" | "append" | "remove" ) operand ;
value_expr = capture | action | "folder" "temporary" | json_new
           | atom [ "if" question "else" atom ] ;
capture    = [ "in" operand ] "run" words [ "{" { timeout | on_error } "}" ] ;
math       = term ( "+" | "-" | "*" | "/" | "%" | "^" ) term ;
term       = NUMBER | ref ;

text       = TEXT ;
operand    = text | ref ;
atom       = text | NUMBER | VERSION | "yes" | "no" | list | ref ;
list       = "[" [ atom { "," atom } [ "," ] ] "]" ;

command    = [ "in" operand ] [ "quiet" ] "run" words [ run_block ] ;
run_block  = "{" { stdin | stdout | timeout | on_error } { step } "}" ;
in_block   = "in" operand "{" step { step } "}" ;
check      = "check" words "{" { stdin | "interval" DURATION | timeout | on_error } "}"
           | "check" ask "{" { query | header | body | "interval" DURATION | timeout | on_error } "}" ;
spawn      = "spawn" "{" spawned { spawned } "}" ;
spawned    = [ "in" operand ] "run" words [ "{" "name" text "}" ] ;
stdin      = "stdin" ( "file" operand | atom ) ;
stdout     = "stdout" "file" operand ;
timeout    = "timeout" DURATION ;
on_error   = "on" "error" "{" step { step } "}" ;
on_exit    = "on" "exit" "{" step { step } "}" ;

download   = "download" operand "to" operand [ "{" { "method" METHOD | query | header | body
             | "sha256" operand | "executable" | retry | timeout | on_error } "}" ] ;
request    = ask [ "{" { query | header | body | retry | timeout | on_error } "}" ] ;
answer     = ask [ "{" { query | header | body | retry | timeout } "}" ] ;
ask        = "request" METHOD operand ;
query      = "query" "{" form_field { form_field } "}" ;
header     = "header" "{" HEADER "=" atom { HEADER "=" atom } "}" ;
body       = "body" ( json_new | form | "file" operand | atom ) ;
form       = "form" "{" form_field { form_field } "}" ;
form_field = ( NAME | TEXT ) "=" atom ;
retry      = "retry" NUMBER ;

if         = "if" question block { "}" "else" "if" question block } [ "}" "else" block ] "}" ;
block      = "{" step { step } ;
for        = "for" NAME "in" ( list | action | ref | term "to" term ) "{" step { step } "}" ;

question   = part_q { "and" part_q } | part_q { "or" part_q } ;
part_q     = [ "not" ] ( "(" question ")" | asked ) | comparison ;
asked      = ref | plain_act ;
comparison = left ( "is" [ "not" ] ( WILD | "nil" | atom ) | ( "<" | "<=" | ">" | ">=" ) atom ) ;
left       = ref | NUMBER | math | plain_act ;

action     = plain_act | json_read | "response" ref "header" TEXT "default" ( atom | "nil" )
           | "version" ref "latest" [ "with" "prerelease" ] "default" ( atom | "nil" )
           | "program" program "path" "default" "nil" ;
plain_act  = "file" operand ( "exists" | "size" | "sha256" | "read" )
           | "folder" operand ( "exists" | "list" | "glob" operand )
           | "text" ref text_act
           | "list" ref ( "size" | "item" term | "join" operand | "contains" atom | "sort" )
           | "json" json_from ( "get" TEXT | "keys" [ TEXT ] )
           | "version" ref version_act
           | "program" program ( "exists" | "path" )
           | "env" ENV "exists" | "env" "PATH" "contains" operand
           | "response" ref ( "status" | "json" | "text" | "header" TEXT )
           | "now" TEXT ;
text_act   = "contains" operand | "lines" | "split" operand | "find" ( operand | PATTERN )
           | "extract" PATTERN | "matches" PATTERN
           | "replace" ( operand | PATTERN ) "with" operand | "upper" | "lower" | "trim" | "floor"
           | "pad" ( "left" | "right" ) term "with" TEXT ;
version_act = "bump" ( "major" | "minor" | "patch" | "prerelease" | "release" ) [ "with" TEXT ]
           | "latest" [ "with" "prerelease" ]
           | "major" | "minor" | "patch" | "prerelease" ;
program    = part { part } ;
json_from  = "file" operand | ref ;
json_read  = "json" json_from ( "get" TEXT | "keys" [ TEXT ] ) [ "where" where ] [ "default" ( atom | "nil" ) ] ;
where      = where_part { "and" where_part } | where_part { "or" where_part } ;
where_part = [ "not" ] "(" where ")" | TEXT ( "is" [ "not" ] | "<" | "<=" | ">" | ">=" ) ( WILD | "nil" | atom ) ;

json_new   = "json" "{" { field } "}" ;
field      = ( NAME | TEXT ) ( "=" ( atom | "nil" ) | "{" { field } "}" ) ;

change     = "file" operand ( ( "write" | "append" ) atom | "delete" | ( "copy" | "move" ) "to" operand )
           | "folder" operand ( "create" | "delete" | ( "copy" | "move" ) "to" operand )
           | "list" NAME "add" atom
           | "json" json_from ( "set" TEXT "to" ( atom | "nil" ) | "add" ( atom | "nil" ) "to" TEXT | "remove" TEXT ) ;
```

**A command with `on error` or `on exit` as its last words before the `{`,** such as `run a on error { … }`, is an error, because the program would get the words and the block would run also after a success. In quotes, the words are common arguments.

**The settings of a block** are the lines such as `stdin`, `timeout` and `on error`, in the block of a command, a `check`, a `download` or a `request`. They go in any order, and each one at most once. A `check` needs its `timeout`. In a `run`, they come before the steps: a setting after a step is an error [param-late], because an `on error` below a step looks as if it also covers that step.

### 1.5 Place of each step

The grammar accepts a `step` in every block. These rules say where it is valid. dale checks all of them before running.

| Step | Valid in | Cannot |
|---|---|---|
| `needs` | the body of the task | come after a step, except a line that prepares |
| `confirm` | the body of the task or of a function, and there also inside an `if`, a `for`, an `in` and the block of a command, at any depth | be in an `on error` or in an `on exit`, because nobody may be there to answer [confirm-place]. A function that has a `confirm`, itself or through another function, cannot be called there either. It cannot be called in a `check`, because the same question could come many times |
| `on exit` | the body of the task or of the function, and there also inside an `if` and an `in`, at any depth | come where no step follows it, also after its `if` or `in`; be in a `for`, because it runs only at the end, when each value has what the last item gave it; be in the block of a command, in an `on error` or in another `on exit` |
| `env NAME: type` | the top, the start of a task or of a function, and an `if` of its body, at any depth of `if` | be in another block [env-place] |
| `spawn` | the body of the task | be in an `if`, a `for`, a function or the block of a command |
| `wait` | the body of the task, as the last step, with a `spawn` before it | be in another block |
| `skip` | inside a `for`, at any depth | have a step after it in the same block |
| `return` | a function or a task, in any block of it. In a task it has no value [return-in-task] | have a step after it in the same block |
| `fail` | any block | have a step after it in the same block |
| `run`, `file`, `folder`, `now`, `program`, `json file`, `download`, `request`, `response` | a task or a function | be at the top of the file. |

At the top, these are valid: written values, lists, calculations, built-in values, `env`, `value if … else`, `env NAME exists`, `json { }` and the actions of `text`, `list`, `json` and `version` on a value.

**A line that prepares** can come above a `needs`. It keeps a value, checks, prints or asks: `name = …`, `print`, `confirm`, `fail`, `return` and an `if` with only these lines and `env NAME: type`. Every other line above a `needs` is an error [needs-late]. The reason: a person counts on the needed tasks before the work of a task, so work above them hides a mistake. `env NAME = …` is an error there too, because the other task does not receive the variable.

`help`, `param`, `env NAME: type` and `needs` go in any order at the start of the task, and a task has at most one `help`. After another line, a `param` and an `env NAME: type` are an error [param-late], and a `help` too [help-late], because the start of a task shows what it is and what it asks for.

No command goes at the top, because `--help` and `--check` never run anything.

A `task` or a `function` goes only at the top. Inside a block, a line `task NAME` with more indentation than the line that opens the block is an error of that line [not-expected]. With the same indentation or less, the `}` of the block is missing [open-block], because a person indents what is inside.

**`env NAME: type` in an `if`** asks for the variable only if that side runs, as for the token of production:

1. If the line surely runs, a variable that is missing or has a wrong value is an error before the first step. "Surely" is the rule of a sure question ([3.2](#32-the-question)), and it is the same for the header of a function ([3.9](#39-environment-and-path)).
2. If only the run knows it, the task stops at the line, with exit code 2. `--check` and `--dry-run` say it before. No `on error` of a call catches this error, because the environment of the whole call is wrong, as with a variable at the start of a task.
3. The name is valid inside the `if`. After it, the rule of [2.2](#22-scope) applies. Another `if` can have the same line again. With another type or another default, the line is an error [name-taken].
4. A `secret` is hidden from the start of the call, also if that side never runs, because another value can have the same text.

In another block, such as a `for` or the block of a command, the line is an error [env-place]. The error stops the task that has it, and not the others.

### 1.6 Points with two readings

| Text | Possible readings | Rule |
|---|---|---|
| `file = …`, `check = …` | start of a step, or name of a value | always the start of a step. As a name it is an error [reserved]: see [2.1](#21-names) |
| `if format is text {`, `if format is text x lower {` | an option called `text`, or an action | it is the option if no operand comes after it |
| `x = folder temporary` | the value `temporary` without a verb, or a new folder | at the end of the line it is the new folder. With a verb after it, it is the value |
| `param x: text or html` | the type `text`, or an option | a type word followed by `or` is an option. A `yes` right after the `:` always starts the type `yes or no`, so a choice with it starts with another option: `auto or yes or no` |
| `param x: production` | an unknown type, or only one option | error. A choice has two options or more |
| `param x: 18 or 20`, `if x is 18` | a number, or an option | an option, because the param is a choice. With `param x: number`, it is a number |
| `if mode is run {`, `env MODE = run` | the option `run`, or the start of a command | the option, if a choice above has it and nothing but an `if` comes after it in `MODE = run`. If not, a command |
| `if env is a or b` | the option `b`, or another question | `or` always separates questions. The error suggests `env is b` |
| `if env is prod` | the option `prod`, or the value `prod` | the left side decides. If it has options, `prod` is an option |
| `if not env is prod` | `not (env is prod)`, or `(not env) is prod` | an error that suggests `is not`. With parentheses, it is valid |
| `if json d get "a" default 1 is 1` | the value `1`, or the question `1 is 1`, after the `default` | error. An action with `default` or `where` needs a name before |
| `run a {`, `run a { timeout 5m }` | the argument `{`, or a block | a `{` that is a word of its own opens the block. As an argument, it needs quotes |
| `if x { run echo } }` | the argument `}`, or the end of the block | the first `}` closes the block. As an argument, it needs quotes |
| `run a # b` | a comment, or arguments | a comment. `run a#b` is one argument |
| `text x find /a/`, `y = a / b`, `run /usr/bin/a` | a pattern, a calculation or a path | it is a pattern only after `text NAME VERB` |
| `text x find /a "b" # c/` | quotes and a comment, or a pattern | everything between the slashes is the pattern |
| `"""a""""` | extra quotes, or a text that ends in `"` | the last three close the text |
| `for x in a to b` | the list `a`, or a count | with a `to` after the first value, it is the count |
| `for x in to` | a value called `to`, or a count | with nothing after it, it is the value |
| `needs parallel` | the task `parallel`, or a block | always the block. A task cannot be called `parallel` |
| `port-1` | a name, or a calculation | never a calculation, because a calculation has a space on both sides. It is an error, and suggests `port - 1` if `port` is a number (0.2) |
| `v1`, `v1.0` | a name, or a version | `v1` is a name; `v1.0` is a version |
| `in web run x` | the folder `web`, or the value `web` | always a value. A folder goes in quotes |
| `x = run f` before a `needs` | a step, or a line that keeps a value | a line that keeps a value, also if `f` is a function that changes something. dale does not know what a program does |
| `check request GET x {` | the program or function `request`, or a request | always the request. A program with this name goes in quotes: `check "request"` (0.3) |
| `body form {`, `body form` | a form, or a value called `form` | with the `{` it is the form. Without it, it is the value |
| `body json {`, `body data` | a new JSON, or a value | `json` needs the `{`. A value is never called `json`, because the word is reserved |

## 2. Names, values and types

### 2.1 Names

1. The form of the name says what it is. Every name that the person creates starts with a letter. The exception is an environment variable, which follows `ENV`. A capital letter or a `-` in the wrong place is an error [bad-name], with the right name ready: `webPort` suggests `web_port`.

   | Name of | Form | Reason |
   |---|---|---|
   | value, parameter, `for` | lower-case letters, numbers and `_`: `web_port` | it never looks like an environment variable, and `web-port` looks like a calculation |
   | task, function, `lock` | lower-case letters, numbers, `-` and `_`: `build-android` | the person calls them like a command |
   | environment variable | any that follows `ENV`, almost always in capital letters | the program chooses the name, such as `TF_VAR_region` and `http_proxy` |

   The rule does not apply to an option of `choice`, a field of `json { }` and the `name` of a `spawn`, because they are texts and not names of values.
2. **Reserved:** every word that starts a step, a value, an action, a type or a line of a block, and the words that join values and questions: `is`, `not`, `and`, `or`, `else` and `default`. This way a word of the language always has only one reading. A value, a `param` or a `for` with this name is an error [reserved], with a free name ready: `version` suggests `app_version`. The table is in [names.go](../internal/language/syntax/names.go).
   - Examples are `run`, `check`, `lock`, `stdin`, `timeout`, `env`, `file`, `folder`, `text`, `list`, `json`, `version`, `program`, `number`, `secret`, `now` and `is`. `null`, `true` and `false` are reserved too, because they are the `nil`, the `yes` and the `no` of other languages.
   - The words of all versions are already reserved, because then a new version never breaks a file. `download`, `request`, `response`, `retry`, `query`, `header`, `body`, `method`, `sha256` and `executable` belong to the steps `download` (0.2) and `request` (0.3). Their rules are in [3.13](#313-network-requests).
   - A word that only comes after another one is free, such as `path`, `size` and `lines`, because its place is always clear. `name` is free too: it starts a line of a `spawn`, but `name =` is always a value.
   - A task, a function, a `lock`, an option of `choice`, an environment variable and a field of `json { }` can have any of these names: `task check` is right. The exception is a task called `parallel`.
   - Where a value goes, a word of dale is an option if a `param` or an `env` above, in the same task or at the top, has it: `param mode: run or debug = run` and `if mode is run`. `yes` and `no` are an option only if the place takes one. The file cannot write the option `nil`, or the option `not` right after `is`, because there each word has its own meaning. A call can give both, as in `--mode=nil`.
3. **Built-in values:** `@root`, `@home`, `@system`, `@system_arch`, `@system_name`, `@system_version`, `@system_temp`, `@system_cache`, `@args`, `@output`, `@pipe`, `@exit_code`, `@status`. What starts with `@` comes from dale. The `@` has two reasons:
   - the reader knows, without colors, what comes from dale and what the person created;
   - a new built-in value of a future version never breaks a file.

   To create a name with `@`, as in `@x = 1` or `param @x: text`, is an error [ready-value]. The same name without `@` is free: `root = "x"` and `output = run …` are right. An unknown name with `@` is an error [no-value], with the closest name. One that comes later is [too-early], with the version. `root` without a value with this name suggests `@root`.

   These do not have an `@`: the words of a step, such as `run` and `stdin`; `yes`, `no` and `nil`; the options, such as `macos` and `amd64`; and `now`.
4. No `param` can be called `fmt`, `dry_run`, `env_file` or `plain`, because its option would be one of dale. The other options of dale are already reserved words.
5. Two tasks or functions that differ only in `-` and `_` are an error, and two `lock` names too. Almost always one of them is a typing mistake. An environment variable and a value give an error only with exactly the same name, so `param port` with `env PORT = "${port}"` is right.
6. A name repeated between files is an error, for a task, a function and a value of the top.
7. A task and a function cannot have the same name. Both can have the name of a program.

### 2.2 Scope

| Where the name is created | Where it is valid | Can change |
|---|---|---|
| top of the file, also of an included one | all the files, from that line on | no. The exception is `env NAME: type`, which a task or function changes with `NAME = value` |
| `param` | the task or function | no |
| `NAME = …` in a task or function | that task or function, from that line on | yes, with the same type |
| `for NAME in` | the block | no |
| `if`, `on error` or block of a command | the block. It is valid after it if all the sides that go on create it with the same type | yes |

- A task or function cannot create a name that already exists at the top.
- A side that ends in `fail`, `skip` or `return` does not count in the last row of the table.
- A function sees its own parameters and values and the ones of the top. It does not see the names of who called it.
- A name created inside a `for` does not exist after it. A change to a name from outside stays.
- **Without use:** a value that a task or a function creates and nothing reads is an error [never-used], because it is almost always a wrong name, as in `flgas = "--minify"`. It stops only the calls that reach the task or the function ([5.1](#51-form)). A `param`, a value of the top and the name of a `for` give only a warning [warn-unused], because they often stay while a person tries something, and they change nothing in what runs. A variable of `env` counts as used, because the programs receive it.
- **An answer without use is an error** [result-unused]: an action that gives a value needs `name =`, because the line does nothing without it. The call of a function that returns a value does not need it, because its steps still do their work.

### 2.3 Types

| Type | Value | How to write it |
|---|---|---|
| `text` | any UTF-8 text | `"…"`, `"""…"""` |
| `number` | whole number from 0 to 9223372036854775807 | `42` |
| `version` | 1 to 4 numbers, with optional `v`, `-pre` and `+build` | `22.4`, `1.3.0-rc.1` |
| `yes or no` | two values | `yes`, `no` |
| choice | one of the options | the option. Quotes change nothing. An option can have digits and dots, as in `18`, `3.10` or `t3.micro`. It is a word and keeps its exact text, so `3.10` is not `3.1` |
| `secret` | a text that dale does not show | nobody writes it in the file, not even as an item of a list or on one side of a `value if … else`. This also goes for a new value of a name of this type, for a `list … add` and for the value of a call, as in `run f token="abc"`, and each is an error [bad-default]. The only default that dale accepts is `""`, or `[]` in a `list of secret`. In `name: secret = …`, the value comes from a program or from another name, such as `"Bearer ${TOKEN}"`. The statement then gives only that error ([2.5](#25-secret)) |
| `json` | a JSON value that dale already checked | `json { }`, or `name: json = …` |
| `list of T` | items of the same type | `["a", "b"]` |

1. The type of `name = …` comes from the right side. `run`, `file … read` and `json … get` give text.
2. The name of a `for … in 1 to 5` is a `number`. `[]` gets the type of the first `add`. Without any `add`, it is a list of text. If it gets only written or typed `yes` and `no`, also in a line below, a question takes the name of a `for` over it alone, as in `if item`. Another name that gets the item is a text. In the run, a question about an empty value answers no, and one about any other value that is neither `yes` nor `no` is an error. A list of a choice that gets a text, as `xs` in `xs = [@system]` and `list xs add "other"`, becomes a list of text. A question about its items then takes a text or one of the options. `name = request` does not give any of these types, but a response, which only `response` reads ([3.15](#315-request-and-response)).
3. A list does not contain a list. A written list does not accept `nil`.
4. `name: type = …` reads a text in that type. Spaces and line breaks around it do not count. With `list of`, it converts each item.
5. How each type is read: `number` accepts only digits, with zeros on the left. `version` refuses anything left over. `yes or no` accepts `yes` and `no`, and also `true` and `false` if it comes from JSON. `json` checks the whole text.
6. `env NAME: yes or no` and a `param` of this type in the call also accept `true`, `false`, `1` and `0`. In the file, only `yes` and `no` exist. A default that is a name, as in `env TARGET: staging or production = BRANCH`, is read in the type of the variable or of the `param`, as a value of the call is: with `param ci: yes or no = CI`, the text `true` of `CI` is a `yes`. If the file writes a text for that name that does not fit, `--check` gives a warning [warn-fit], and an error if nobody can give the name another value. The options of a name with a choice type are texts that the file writes too: with `env X: staging or demo = staging`, `= X` in a `param` that does not accept `demo` gives the warning. If no option of the name fits, it is an error. A value that does not fit is an error before the first step. For an `env` of a function, this is so only if the call surely runs and dale knows the value there. If not, it is an error at the call, because a step above it can change the value.
   - `env NAME = …` reads the new value in the type that the task or the function declares for `NAME`, as the environment does. So the text `"true"` is a `yes`, and an option goes with or without quotes. Without quotes, a value with the name of the option comes first, because the line also takes the name of a value.
   - An empty text fits each type. It gives the programs an empty variable, and in the file the value is empty.
   - Another written value that does not fit is an error [env-value] of the check, and so is a value of which no option fits. A known value is an error before the first step. Any other one, such as the output of a program, is an error at that line.
   - The programs get the text as it is, for a default and for a new value.
7. A text that goes to a `param` through `run` or `needs` is read in the type of the `param`. A value such as `${CI}` is read as in the command line, so the text `true` is a `yes`. Written in the file, as in `run f ci=true`, only `yes` and `no` are right. A text that does not fit is an error, before running if it is already known.
8. In `NAME = value`, a variable that is a choice takes another choice if they have an option in common, and dale reads the value at that line. Without one, it is an error [two-types] of the check.
9. **Quotes that say the same change nothing.** Where the place has a type, a written text without `${ }` that is one of its options, `yes`, `no` or a version is that value. The place is the default of a `param` or an `env`, the other side of a comparison, a new value of a name, an argument of a call or an item of a list. So `= "staging"` is `= staging`, and `"production"` is `production` after `target is`. A wrong option in quotes gives the same error as without them. In quotes it is never the name of a value. The item of `list … add` is the exception: in quotes it makes a list of a choice a list of text, so that any other text can come after it. The options of a `param` and the name after `program` can have quotes too. A number in quotes stays a text.
10. `${name}` becomes text: a version comes out as it was written, `yes` comes out as `yes`, and a list is an error.

### 2.4 `nil`

1. `nil` comes from `default nil`, because then only who asks for a value that can be missing has to deal with it. There are two other origins: `@system_version` and `version … prerelease`.
2. A name that came from `default nil` needs the question `is nil` before its use. Without it, it is an error before running.
3. The question is valid: after an `if x is nil` that ends in `fail`, `skip` or `return`, or that gives a value to `x`; inside `if x is not nil`; in the `else` of `if x is nil`; and on the right of `x is not nil and`.
4. `x is VALUE` is valid without the question, and is "no" for `nil`.
5. To ask for `nil` in a name that is never `nil` is an error.
6. `nil` writes `null` in `json { }`, `set` and `add`. `null` in the file is an error that suggests `nil`.
7. `@system_version` does not require the question. To use its `nil` is an error at that moment.

### 2.5 `secret`

**dale hides a value that is marked `secret` in all that dale writes, from the mark on, and helps to hide it in each output that goes through dale.** dale does not find secrets: what a program shows, saves or changes on its own, and what nobody marked, belongs to the person who writes the file.

1. After the mark, dale shows `${NAME}` in the place of the value in its own texts: errors, plan, `print`, `fail`, result, effects and MCP. Inside another text, only the secret disappears.
2. **A secret never stops being a secret.** What comes from it is a secret too: the actions of `text`, `list`, `json` and `version`, the calculations, `${ }`, a `param`, a variable and what a function returns, also a number or a `yes`. In a list, only the secret item disappears. A new value in a name of the type `secret` is a secret. A name without that type, such as `key` in `key = TOKEN`, only has a secret: the output of a program that it gets with `key = run …` is a secret too, but any other new value is one only by itself. A `param` that gets a secret in one call hides its value in all the calls of that task or function, because it is safer to hide too much. A variable that a called function declares `secret` is a secret in the caller too, from its first line on, the secret of the function wins over a type of the caller, as `text` in `env TOKEN: text = "${v}"`. A value that the file writes there is an error, as item 9 says. The mark does not go back: after `t: secret = x`, the name `x` is still a common text.
3. **In the output that passes through dale,** the value of a secret becomes `***`: `quiet`, a parallel task, `spawn`, the output repeated after a failure and the kept output that appears in an error. This is a help and not a guarantee, because who writes the program is responsible for what it shows. dale guarantees only the text that it writes itself. One case that it does not find: both outputs go to the same place, so they share one pipe ([architecture.md](architecture.md)), and the error output comes in the middle of the secret.
   - It also becomes `***` when it falls between two pieces of the reading, or has a color or an invisible sign inside.
   - If a `timeout`, a signal, a crash on Windows or a child that holds the output cut the last line, its end becomes `***` when it can be the start of a secret. After a normal end, the last line stays as the program wrote it.
   - An output that dale did not show yet when the task marks the secret hides it too, such as the one of a `quiet run` that fails later. The limit: dale keeps only the hidden form of a line. So if an earlier secret already hid a part of the new one, the rest of it can stay: with `abc` and later `abcdef`, the line shows `***def`.
   - What the task keeps in `name =` and in `@output` does not change, so a `print @output` of a cut output can show the start of a secret, because the person asks for it.
   - The limit: dale does not see a cut if a wrapper turns the signal of its child into a common code, such as 1.
   - The pieces that dale looks for are in [What dale hides of a secret](#what-dale-hides-of-a-secret).
4. **In a common `run`, the program writes directly to the terminal or to the log, and dale hides nothing there.** This is also true without a terminal, as in a pipeline. Who writes the program takes care of its output. Other processes can see an argument of `run`; they cannot see `stdin`.
5. Only the user can read a file that `file … write` or `append` creates with a secret: mode `0600` on macOS and Linux, and on Windows only the user in the access list. In a file that already exists, dale removes the read permission of the others.
6. **Only the type `secret` makes a secret, and never a name or a value.** The reason: a list of names is never complete, as `DATABASE_URL` shows, and a rule that works for some names makes a person trust it for all. A name only brings a warning of `--check` [warn-secret], if the whole name is in the table `secretNames` of `internal/language/check/secret_warnings.go`.
   - The table has names that known tools document for a secret, such as `GITHUB_TOKEN`, and a few that everybody uses for one, such as `API_KEY`. Capital letters do not matter.
   - `secret or nil` and `secret or text` are an error, because they would be a choice of two words and not a secret. `secret or public` is a choice.
   - dale never looks for a part of a name, because `CACHE_KEY` is an identifier. So `DEPLOY_TOKEN` has no warning either, and the person writes `secret`.
   - The warning is for a `text` in `env` or `param`, and for a name or a variable that gets an output: `name = run …`, `env NAME = run …`, `name = @pipe`, `name = @output`, the text of a `response`, or another name with an output. It gives the line that hides the value.
   - `env NAME: secret` takes no program. So the line for `env API_TOKEN = run …` is `api_token: secret = run …`, and after it `env API_TOKEN = api_token`.
7. `confirm` does not accept a `secret` in the text, and also not an answer or another value that comes from one.
8. **Mark the output of a program in the line of its `run`,** as in `x: secret = run …`, because dale shows a kept output if the program fails. `--check` gives a warning [warn-late-secret] if `x` gets an output and a later line gives that `x`, or `"${x}"`, to a secret: a name, a variable, a `param` of a function or a list. The warning sees only this direct case, and not a way through another name. If [warn-secret] already gives a line for `x`, it does not come. No warning changes an exit code.
9. **A written value of a secret in a statement that dale reads fully gives only the error [bad-default].** The statement names a secret, or calls a task or a function that has a `param` of type `secret`. A statement with another error keeps that one, as `t: secret = fetch RAW` without its `run`, or `f token=x`, because the error of the secret says nothing about it. Item 10 then shows no part of its line. A `needs` of a task and a `run` of a function are the exception: their words say which `param` each one goes to, so a written secret there gives the error [bad-default] also beside another mistake, if dale read the words up to it. A `run` of a task gives the error that a task is not a program, because `run` takes only a program or a function, and item 10 shows no part of its line. A written value is a text without `${ }`, a number, or a word that no line of the file gives a value, as `hunter2x` in `t: secret = hunter2x`. A statement with only names and `${ }` has no written value. The first word of a `run` is always a program or a function, so `run TOKEN"x"` gives no value to `TOKEN`, and `run TOKEN = x` does. An argument of an action that reads or computes the value, such as a path or a search word, is not the value. A variable that a called function declares `secret` is a secret in the task too. So is a named word of a `run` or a `needs` that gives a variable that the task or function declares `secret`, as in `run t TOKEN=x`. The error shows its own message and its cause, and no part of the line, as item 10 says. Its other errors and warnings come after the person removes the value, because each one could show it. If the plan or the run finds an error in that statement, dale shows the error of the written secret in its place.
10. **In a statement with an error that touches a secret, dale shows no part of the line.** A statement goes from its first line to the line before the next statement. So it has the lines that a `\`, a bracket or three quotes join. A line belongs to the statement above if that one ends with a `\`, or if the line starts with a quote, a digit, a sign or one of the words `is`, `not`, `and` and `or`, because no statement starts so. It touches a secret if it has one of these, also inside a quoted text, because one quote too many turns a line inside out. A comment on the line counts too, because dale would show it with the line:
    - the type `secret`, or a form that dale corrects to it, such as `SECRET` or `secrets`. In a choice such as `secret or public` it is only an option;
    - the name of a secret of the file, also of a `param` of another task, because the name of the callee can be the mistake;
    - the name of a task or a function that has a `param` or an `env` of type `secret`, which a caller can give.

    The error keeps its place and its message, because the person needs them to find and correct the line. In the message, only the words of dale stay: each piece that came from the file or from outside becomes `***`. A `Question` line follows the same rule. The cause stays only if all of it is words of dale. The code of an invisible character, as `U+00A0`, counts as a word of dale, because it names one character that nobody can see and holds no text of the line. The error has no excerpt, no suggestion and no next step, because each one copies a part of the line. One fixed line ends it: `Note: the line is not shown, because it names a secret`. The error of a written secret of item 9 has the same form.

    | The line | What dale shows, before the `Note` |
    |---|---|
    | `rn f token="hunter2x"`, where `f` has a `param` of type `secret` | `tasks.dale:7:3  error: *** is not a step` and `Cause: a program needs run before its name` |
    | `if T is hunter2x { print "a" }`, where `T` is a secret | `tasks.dale:3:11  error: a text needs quotes` |
    | `token: secret = "abc"` | `tasks.dale:2:19  error: a secret has no written value` and `Cause: it would keep the secret in the file` |
    | `rn echo "hello"`, which touches no secret | the usual form of [5.1](#51-form), with the line |

    dale does not decide which word of such a line is a value, because a broken line can have any shape, and a rule for it misses a shape. To show no part of the line needs no such decision. An error that only the plan or the run finds is in a statement that dale reads, so it keeps its line. The exception is a `run` of a task that no program answers, because dale then reads it as a call of the task, and its error and its suggestion would show the values. No value is in the name of a program: a first word that goes on after the name of a task or a function with a secret, as in `run login:abc`, `run "login abc"` or `run login(abc)`, is an error of the check, so it never reaches the plan or the run. A `.`, a `-` or a `/` after the name makes another name, as in `login.sh`. dale reads the word as its parts, so an escape is the sign that it stands for, as the tab of `run "login\tabc"`.

    dale can stop before the end of the file, as after a `"""` that is never closed, and then it does not know the declarations of the rest. A part that dale skips after an error, such as the block of `tsk`, is the same. If such a part has the word `secret`, or a word that dale corrects to it, no error of the file shows its line, because dale cannot know which statement touches a secret. A part without such a word can declare no secret, so the errors keep their lines.

#### What dale hides of a secret

| The secret is | What becomes `***` |
|---|---|
| a JSON object or list | each text and each number inside it. The names of the fields, `true`, `false`, `null` and the signs stay |
| any other text, or a JSON without any text or number, such as `{"sk-abc": true}` | each line. A line that is a JSON object or list follows the same rows |

1. **The size does not matter.** A secret of one letter is hidden too, because a rule about size would show a part of a key. Only an empty line, or one with only spaces, has nothing to hide. The spaces at the ends of a line do not count.
2. **The price of this rule:** a short secret, or a short value inside a JSON, becomes `***` everywhere in the output. With the secret `3`, a program that writes `at 13:03` shows `at 1***:0***`.
3. A text of a JSON that is also a JSON object or list follows the same rules. A text of several lines gives each line.
4. A number of a JSON is hidden as it is written and in its shortest decimal form, because a program reads `1e3` and writes `1000`. Another form, such as `1000.00`, shows a part.
5. A field name of a JSON is not a secret. A secret that is also the name of a field appears there.
6. **Each piece is hidden in these forms too,** because programs often write them:
   - with the escapes of a URL, of JSON, of XML and of HTML. Each program chooses which signs it escapes, and dale reads all of them back. It also reads an escape inside another one, as in a URL inside a JSON;
   - in base64, with the common alphabet and the one of a URL, and in hexadecimal without separators between the bytes, as `xxd -p` writes it. Both also inside a longer text such as `user:password`, and in lines of 8 characters or more;
   - with an apostrophe as `'\''`, because dale writes it so in a command to copy.
7. **In hexadecimal and base64, dale looks for parts of 4 bytes or more.** So a line break inside the secret can leave up to 3 of its bytes on one side. A secret with fewer than 4 bytes is hidden there only if it is the whole word, because a part so small is in many words by chance.
8. **The limit:** dale does not recognize a secret that a program changes in another way. Examples are to encrypt, compress, reverse, change the capital letters, write the bytes in hexadecimal with a space between them, as `xxd` and `od` do, or write a part of it. The same goes for a value without the mark that has the text of a secret: a part of it, as `text … extract` gives, appears.
9. **dale never changes its own words or the words of `tasks.dale`.** It hides a secret only in a value from another place: a parameter, a variable, a path or the output of a program. If `PIN` is `3`, the text `step 3 of 9` of the file stays. The reason: a missing word would say what the secret is.
10. **A yes or no about a secret is a secret,** as in `text TOKEN contains "-"`, and appears as `${NAME}`. The answer of `file PATH exists`, and of a folder or a program, is none, because it says what is on the disk and not what the value is. But dale does not hide the words `yes` and `no` in the output of a program, because every program writes them.

### 2.6 What is known before the start

These are known: parameters, environment variables, values of the top, built-in values (except `@output`, `@pipe`, `@exit_code` and `@status`) and texts, calculations and actions of `text` and `list` that use only these. The following use only known values: the values of a `needs`, the default of a `param` and the top of the file. `--check` has no call, so a `param` without a value there decides no `if`. A name that a side of such an `if` changes is unknown below it, except by a side that ends the task or the function. The same goes for a `for` over unknown items and for an `on error`, and for a variable that a function then reads. In an `on exit`, what a line below it changes is unknown, also in a later `on exit`. `--dry-run` shows such a value as `${name}`. The text of a `confirm`, and the `if` around it, use any value of the lines above it. If only known values decide them, the question comes before the first task ([3.2](#32-the-question)).

### 2.7 Conditions

1. `and` and `or` at the same level need parentheses. dale evaluates from left to right and stops when it knows the answer. With parentheses, nobody has to remember which one comes first.
2. `<`, `<=`, `>` and `>=` compare two numbers or two versions. Another type is an error before running. This is also true for a choice such as `18 or 20`, because words have no order.
3. `is` compares values of the same type. `22` is a number or a version, as the other side says. `22.x` is valid only with `is` and `is not`, against a version. With a choice that has the option `20.x`, the word `20.x` is this option, and matches only the same text.
4. With a value that has a choice, `@system` or `@system_arch` on the left, a word on the right is an option. An option wins over a value with the same name, with a warning. In quotes it is the same option, without the warning ([2.3](#23-types)).
5. `@system_name` accepts any name. An unknown one is only a warning.
6. An action or a calculation goes only on the left. `run` and an action that changes something are errors. `run` does not go in an `if`, because a program that fails and an answer "no" would look the same.
7. A condition with more than 80 columns or more than two actions gives a warning.
8. `value if question else value`: both sides have the same type.

### 2.8 Actions that give a value

| Action | Answer | Rules |
|---|---|---|
| [calculation](../website/src/content/docs/reference/math.mdx) | `number` | `/` gives the whole part. To divide by zero, to go below zero and to pass the limit stop the task. One calculation per line |
| [`text … contains X`](../website/src/content/docs/reference/contains.mdx) | yes or no | exact part. An empty `X` is an error. A pattern is an error that points to `matches`, or to `extract` in 0.1 |
| [`text … matches P`](../website/src/content/docs/reference/text-matches.mdx) | yes or no | the pattern finds a part of the text. For the whole text, `^` and `$` |
| [`text … lines`](../website/src/content/docs/reference/text-lines.mdx) | list | splits at `\n` and `\r\n`. The line break at the end does not create an item. An empty text gives an empty list |
| [`text … split X`](../website/src/content/docs/reference/text-split.mdx) | list | `X` cannot be empty. An empty piece stays. An empty text gives an empty list |
| [`text … find X`](../website/src/content/docs/reference/text-find.mdx) | list of the lines | a text is an exact part. The pattern looks at each line alone, so `^` and `$` do not need `m`. Nothing found gives an empty list |
| [`text … extract P`](../website/src/content/docs/reference/text-extract.mdx) | text; list with `g` | without `( )`, the part found; with one `( )`, only its piece. Two are an error: `(?: )` groups without counting. Without `g`, to find nothing stops the task. With `g`, it gives `[]`. A Ctrl-C and the `timeout` end a long search ([3.6](#36-a-command)) |
| [`text … replace X with Y`](../website/src/content/docs/reference/text-replace.mdx) | text | a text replaces every time. A pattern replaces the first and, with `g`, all. `Y` is plain text: `$1` is not valid. To find nothing is an error |
| [`text … upper`](../website/src/content/docs/reference/text-upper.mdx), [`lower`](../website/src/content/docs/reference/text-lower.mdx), [`trim`](../website/src/content/docs/reference/text-trim.mdx) | text | `trim` removes spaces, tabs and line breaks from the two ends |
| [`text … floor`](../website/src/content/docs/reference/text-floor.mdx) | `number` | drops the decimals. The separator is `.` |
| [`text … pad left N with "0"`](../website/src/content/docs/reference/text-pad.mdx) | text | accepts `number`. The filler has one character. A longer text stays the same. `N` goes up to 1048576, because a longer text only fills the memory |
| [`list … size`](../website/src/content/docs/reference/list-size.mdx), [`item N`](../website/src/content/docs/reference/list-item.mdx), [`join X`](../website/src/content/docs/reference/list-join.mdx) | `number`, item, text | the position starts at 0, as in JSON and in most languages. One that does not exist stops the task. `join` always needs the separator |
| [`list … contains X`](../website/src/content/docs/reference/list-contains.mdx) | yes or no | compares whole items, of the same type |
| [`list … sort`](../website/src/content/docs/reference/list-sort.mdx) | list | from the smallest to the largest: text by the code of each letter, with the capital letters first; number by size; version by semver. Equal items stay. A list of yes or no is an error |
| [`1 to 5`, in the `for`](../website/src/content/docs/reference/for.mdx) | numbers | both ends are included. It accepts `number` values. If the first is larger, none |
| [`file … exists`](../website/src/content/docs/reference/file-exists.mdx), [`folder … exists`](../website/src/content/docs/reference/folder-exists.mdx) | yes or no | each one sees only its own kind. A `*` that the file writes is a letter of the name, so it gives a warning [warn-pattern]. If a known path exists as the other kind, `--check` gives a warning [warn-kind] with the right word. There is none if the task asks for both kinds, if an earlier program or needed task can change the path, or in a side of an `if` that this computer never runs. The answer is "no" only if nothing is there, or if a part of the path is a file. If the system does not let dale look, it is an error [system-refused], because "no" could be false. A loop of links leads to nothing, so the answer is "no". A step that needs the path is an error with the reason of the system. An empty path is an error [empty-path] |
| [`file … read`](../website/src/content/docs/reference/file-read.mdx) | text | removes one line break from the end, `\n` or `\r\n`. A file that is not UTF-8 is an error. The file goes up to 16 MB, as every text. Above that, it is an error [too-big] that points to `stdin file`. A folder, a device and a named pipe are errors |
| [`file … size`](../website/src/content/docs/reference/file-size.mdx), [`sha256`](../website/src/content/docs/reference/file-sha256.mdx) | `number`, text | bytes; 64 lower-case signs. A missing file is an error |
| [`folder … list`](../website/src/content/docs/reference/folder-list.mdx), [`glob P`](../website/src/content/docs/reference/folder-glob.mdx) | list | alphabetical order, with paths from the folder where the line runs, so that a program beside it can use them. A path keeps each `..`, because after a link the shorter one is of another file. Hidden ones stay out, unless the pattern starts with a dot. `glob` accepts `*` and `**`. A `/` at the end, as in `*/`, asks for only folders, as in a shell, because a program that deletes the list would delete the files too. A missing folder is an error; nothing found is not. An empty pattern is an error [empty-path]. The pattern starts at the folder, so a written `/` in front gives a warning [warn-glob-start]. A folder that dale cannot enter is an error [system-refused] with its path, because the list would miss files in silence. `glob` does not look inside a loop of links. `**` does not go into a folder that is a link, as in bash `globstar`, ripgrep and `git ls-files`, but a pattern that names the link, such as `linked/*.txt`, finds its files. A Ctrl-C and the `timeout` end a long search. A `for` over an empty `glob`, directly or through a name, does not run and writes `▸ migrations/*.sql: no files`, because a wrong pattern would pass in silence |
| [`folder temporary`](../website/src/content/docs/reference/folder-temporary.mdx) | text | section [3.8](#38-lock-spawn-and-temporary-folder) |
| [`now F`](../website/src/content/docs/reference/now.mdx) | text; `number` with `"seconds"` | always in UTC: `"utc"` gives `2026-12-22T17:53:55Z`, `"file"` gives `2026-12-22-175355`, and `"seconds"`, the seconds since 1970. In 0.1 only `"utc"` and `"file"` are valid, because `number` comes in 0.2 |
| [`program P exists`, `path`](../website/src/content/docs/reference/program.mdx) | yes or no, text | uses the `PATH` of the task. It never finds a function. It starts nothing. A closed folder of the `PATH` counts as one without the program, as in a shell |
| [`env X exists`](../website/src/content/docs/reference/env-exists.mdx) | yes or no | yes also if it is empty. It does not need a declaration |
| `response … status`, `json`, `text`, `header "X"` | `number`, `json`, text, text | reads the response of `name = request`. Section [3.15](#315-request-and-response) |
| [`env PATH contains D`](../website/src/content/docs/reference/env-path.mdx) | yes or no | compares whole folders |

**Patterns** use RE2, the engine of Go. The letters at the end are the ones of JavaScript:

| Letter | What it does |
|---|---|
| `i` | ignores the difference between capital and lower-case letters |
| `g` | takes all, and not only the first. In `find` and `matches` it changes nothing, and gives a warning |
| `m` | `^` and `$` apply to each line. Without it, only to the start and the end of the text |
| `s` | the `.` also takes the line break |

With `m` and in `find`, `$` stops before `\r\n`, and `.` does not take the `\r` at the end.

### 2.9 Actions that change something

| Action | Rules |
|---|---|
| [`list … add X`](../website/src/content/docs/reference/add.mdx) | changes the list of the task. A different type is an error |
| [`file … write`](../website/src/content/docs/reference/file-write.mdx), [`append`](../website/src/content/docs/reference/file-append.mdx) | `append` creates the file. Both write in the file itself, and not in one beside it, to keep its owner, permissions and links. A list is an error that suggests `join`. For the output of a program there is `stdout file`, because a text stays in memory and must be UTF-8 |
| [`file … copy to`](../website/src/content/docs/reference/file-copy.mdx), [`folder … copy to`](../website/src/content/docs/reference/folder-copy.mdx), [`file … move to`](../website/src/content/docs/reference/file-move.mdx), [`folder … move to`](../website/src/content/docs/reference/folder-move.mdx) | the source exists; the destination does not exist. The destination is the full path. `folder copy` takes the hidden ones and keeps the links inside the folder. If the source is a link, it copies the content of the source. A copy that fails leaves nothing in the destination |
| [`folder … create`](../website/src/content/docs/reference/folder-create.mdx) | creates the folders of the path. If it already exists, it passes. A file with that name is an error |
| [`file … delete`](../website/src/content/docs/reference/file-delete.mdx), [`folder … delete`](../website/src/content/docs/reference/folder-delete.mdx) | what is already missing passes. A link: deletes only the link. The wrong kind is an error |
| `download … to` | writes a file from the internet, and replaces what already exists. Section [3.14](#314-download) |

**Paths.** They use `/` and start from the folder where the line runs. `~/` at the start is an error.

**The folder of a line.** `in` is a `cd` that ends with its block. After a link, `..` is the folder around the real folder, as in `cd -P`, because the programs of the line see that folder. One place of the code owns this rule, `internal/engine/eval/folder.go`, and the plan, `--check` and the run ask it.

1. A task starts in the root of the project, also one that another task needs, or one of an included file.
2. All that is inside an `in` runs in its folder: programs, `file`, `folder`, `stdin file`, `program ./x exists`, and the functions that it calls, also through another function. After the block, the folder is the one from before.
3. The folder of an `in` starts from the folder around it, so a nested `in` adds up. An absolute path does not change. `@root` is the way back to the root of the project.
4. `in "web" run …` has this folder for the command, for its `stdin file` and for all the steps of a function. The steps of its block and its `on error` run in the folder around the line.
5. An `on exit` keeps the folder of the place where it is written.
6. A value has no folder. A path in it starts where the line that uses it runs, as in a shell.
7. If only the run knows the folder of an `in`, no relative path below it is known before the run.
8. The folder of the process of dale never changes, because parallel tasks have different ones. Each program gets its folder also in `PWD`, as with `cd` and without a `.`, a `..` or a `/` at the end, because a program such as `make` trusts this variable. On Windows, that is so only if `PWD` exists.
9. Before 0.1.2, only a program written in the block started there. A file, a folder, an inner `in` and all that is in a called function started at the root. So `--check` and each call give a warning [warn-moved] for a known path, or an inner `in`, that does not exist from its folder and exists from the root. The warning has the path that works now. For an `exists` it comes only in `--check`, because "no" can be the right answer. For a missing program with a path, for a missing file of `stdin file` before the start, and for the missing folder of either, the error has it, and there is no second warning. There is no warning if an earlier program or needed task can create the path.

**Missing folders.** `write`, `append`, `copy to`, `move to`, `stdout file` and `download` create the missing folders of the path, like `folder … create`.

1. dale makes the other checks of the action first, so that an error of them does not leave a new folder.
2. If it created a folder, it writes `▸ created the folder build/reports` at that moment, because a typing mistake in the path must appear. It is only one line, with the whole path and the secrets hidden.
3. If the folder already existed, there is no line. The final summary does not count the folder. `folder … create` does not write the line, because the file already says that the folder is created there.
4. A part of the path that is a file is an error [is-file]. A missing permission is an error [system-refused].
5. Parallel tasks can create the same folder, and none fails because of that.
6. The folder stays if the action or the program fails later, because another task may already use the folder.

**Delete,** and the source of a `move`, in this order:

1. Build the path with the values and resolve `..` and links.
2. An empty path, the root of the disk and the whole folders `@home`, `@system_temp` and `@system_cache` are an error. The root of the project is an error too. A folder that contains one of these is an error too, because it would take them along. dale follows the links of the path, except the last name.
3. If the text has a fixed part before the first `${ }`, the result must stay inside it. A built-in value counts as a fixed part. If the fixed part ends in the middle of a name, such as `dist/app-`, the name after `dist/` must start with `app-`. This protects against a wrong input.
4. Inside the project, delete. Inside a `folder temporary` of the same call, delete.
5. Outside the project, ask with the resolved path, or require `--confirm`. It is allowed with a question, because dale does not limit the person.
6. A path that starts with a value, such as `"${dir}/cache"`, is an error if the value is empty, also with `--confirm`, because it becomes `/cache`. The rule also applies to `write`, `append`, `copy`, `move` and `download`.
7. At the moment of the deletion, open each folder of the path and delete from the last one. If one of them became a link, it is an error, because the person approved another place. `write`, `append`, `copy` and `read` follow the links, because a link of the project can lead outside on purpose.

### 2.10 JSON

1. **Origin:** a value or `json file "x"`. Comments and a comma at the end are valid only in `json file`. A repeated key is an error.
2. **Path:** `"a.b[0].c"`, with `[-1]` for the last one, `['name.with.dot']` and `[]` for all. It does not start with a dot. `${name}` is always only one name; in `[${i}]`, it must be a `number`.
3. **`get`** gives the text without quotes. A number comes out as it is written. An object or a list without `[]` gives the JSON text. With `[]`, it gives a list.
4. **Missing or `null`** is an error, except with `default`. An empty text, `0` and `false` are not missing. The `default` does not cover invalid JSON or a wrong type. With `[]`, it covers the whole list, and not a field of an item.
   - The word is `default`, and it is valid also in `version … latest` and `program … path`. `else` makes the reader expect an `if`, and `or` is easy to confuse with the one of `where`.
   - An `else` in its place is an error [not-expected], with the right line ready.
5. **`where`** needs exactly one `[]`. An item without the field does not match `is`, `<` or `>`, and matches `is not`. It comes before the `default`.
6. **`keys`** gives the names in the order of the file.
7. **`set`** creates a new key at the end of the object, which must exist. It refuses to change the type; `null` does not count as a type. **`add`** needs a list that exists. **`remove`** of what is missing passes. None of the three accepts `[]`.
8. In `json file`, only the bytes of that part change. A new object or list follows the indentation of the file, and stays on one line only if its neighbor does too. dale writes in a file beside it and changes the name.
9. **`json { }`** gives one line. `number` becomes a number, `yes` becomes `true`, a list becomes a list and `json` goes in as it is. A version and a `secret` become text.

### 2.11 Versions

1. The order is the one of semver. A missing part is 0. `+build` does not count, not even in `is`.
2. `bump` needs three numbers, without a zero on the left. The `v` stays and the `+build` goes away. The result is always larger.
3. `bump minor` of `1.3.0-rc.2` gives `1.3.0`. With `with "rc"`, it gives `1.4.0-rc.1`. The first test number is 1.
4. `bump prerelease` and `bump release` of a final version are an error. `with` is valid only in `major`, `minor`, `patch` and `prerelease`.
5. `latest` needs a `list of version` and ignores the test versions, except with `with prerelease`. Without any version, the `default` applies, or it is an error.
6. The name in `with` is the name of a test version, such as `rc`. It has only ASCII letters, digits and hyphens ([SemVer 2.0.0](https://semver.org/#spec-item-9), item 9). It is not empty and does not have only digits, because dale adds the number. `--check` refuses another name written in the file. dale refuses a name that comes from a value when the step runs.

| From | `bump` | To |
|---|---|---|
| `v1.2.3` | `major` | `v2.0.0` |
| `1.2.3` | `minor`; `patch` | `1.3.0`; `1.2.4` |
| `1.2.3` | `minor with "rc"` | `1.3.0-rc.1` |
| `1.3.0-rc.9` | `prerelease` | `1.3.0-rc.10` |
| `1.3.0-beta.4` | `prerelease with "rc"` | `1.3.0-rc.1` |
| `1.3.0-rc.2` | `release`, `minor` or `patch` | `1.3.0` |
| `1.3.0-rc.2` | `major`; `minor with "rc"` | `2.0.0`; `1.4.0-rc.1` |
| `1.2.3` | `prerelease`, `release` | error [not-prerelease] |
| `1.3.0-rc.1` | `prerelease with "beta"` | error [bump-back] |
| `22.4`, `24.04.1`, `1.2.3.4` | any | error [bump-three] |

## 3. Execution

### 3.1 From the command line to the exit code

![The path of a call: read, check, build the plan, look for the programs, ask and run, with the code of each exit](diagrams/call.svg)

The numbers of the diagram are the ones of this list.

1. Read the options. One that does not exist is an error.
2. Find the `tasks.dale` in the current folder or in the closest one above. Its folder is `@root`. The rules are in [The search for the file](#the-search-for-the-file).
3. Read the file and the included ones. Only `tasks.dale` has `include`. A file goes up to 1 MB, and a text built with `${ }`, up to 16 MB. The reason: a file from a stranger must not take over the computer.
4. Check the grammar. If there is an error, show one per block and stop. dale never skips a line that it cannot read.
5. Check names, types, options, places, `nil`, use, cycles and recursion of the whole file. Show all the errors in the order of the file.
6. Find the task. Read the parameters and what comes after `--`.
7. Read the environment and each `--env-file`. Check the variables of the header of each task that the call runs. Of the ones declared at the top, check **only the ones that the plan uses** ([3.9](#39-environment-and-path)). The ones of an `if` and of a function come with the plan ([3.9](#39-environment-and-path)). dale takes the secrets from the environment before the plan, so that an error of the plan hides them.
8. Build the plan: the task and its `needs`, with the values. The same task with the same values goes in once. The plan goes up to 1000 tasks.
9. With `--dry-run`, show the plan with the steps ([4.2](#42-options)) and exit with 0. A missing program and a missing `secret` do not prevent it. A step that runs a task as a program stops it with the error of the run, also in a step that may not run, because the file itself is wrong. No line runs.
10. Look for the programs of the plan ([3.3](#33-programs)) and the known files of `stdin file` and `body file`, and check the known paths of `delete`. The table of [3.3](#33-programs) says when a missing program, a missing file or a wrong value stops the call here, and when the error comes at its line. If a task reads `@pipe` and nothing comes, stop ([3.12](#312-what-comes-through-a-pipe)).
11. Ask the questions that depend only on what is known ([3.2](#32-the-question)).
12. Run the plan ([3.4](#34-dependencies-and-parallel-tasks)) and the tasks ([3.5](#35-a-task)).
13. Show the final list and give back the code ([3.11](#311-exit-code)).

Steps 1 to 11 do not start any program. An error in 1 to 10 exits with 2, and the answer "no", with 1.

#### The search for the file

dale resolves the links of the current folder first, as git does, and ignores the `PWD` of the shell. The reason: the same folder always finds the same project.

1. **The closest `tasks.dale` decides.** If it exists and dale cannot use it, dale stops with an error. Examples are a broken link, a folder with this name and a missing permission. dale does not take the next one above, because that one belongs to another project.
2. **The search ends before a folder of another owner.** dale compares the owner of each folder with the one of the folder above it. The reason: the file of another user would run with the permissions of the person.
3. **A `tasks.dale` of a folder above must have the owner of its folder.** If not, dale stops with an error that names the two users. The reason: every user can put a file in a folder such as `/tmp`. For a link, dale looks at the owner of the link and at the one of the file. dale does not ask this in the current folder, because the person chose it.
4. dale compares files and folders, and never compares them with the person. So root in a container and `sudo` still find the file of a project that belongs to another user.
5. If dale cannot read an owner, it stops with an error. On Windows, the folders of a disk without owners, such as FAT, count as folders of one owner.
6. The search does not end at a `.git`, because a `tasks.dale` can be above several repositories.
7. If there is no file, the error says up to which folder dale looked, and whether an owner ended the search.
8. **When the file is in a folder above, dale names it first,** in the error output: `tasks.dale: ../../tasks.dale`. The standard output has only what the tasks write. A dale that a task started does not write this line, because the task chose the folder.

### 3.2 The question

1. The lines of a task run in the written order. `needs` is a line: what is above it runs before the needed tasks, and what is below runs after them.
2. Before the first task, dale asks each `confirm` that it can reach with only these lines above it: `needs`, `name = …` and `env NAME = …` with a known value, another `confirm`, and an `if` with a known answer. The same applies to the lines above each `needs` that leads to the task, and to the lines above each call that leads to a function. These questions come together, with the plan.
3. Every other `confirm` asks at its line. A line that forgot to ask before the start asks there too, so no question is lost.
4. A question is **sure** if it is in no `if` with an unknown answer, no `for` that can be empty and no block with an `on error`, and no `return` that may run comes before it. A `fail` that may run does not change this. A question below a line that surely ends the task does not count at all, see [the steps in `--dry-run`](#42-options). Without a person and without `--confirm`, a sure question stops the call before the first line [needs-person]. The others stop the task at their line. In a function, a `return` ends only the function, so it makes only the questions below it in the function unsure. If the call has an `on error`, a question of the function is sure only until a step that can fail stands above it, because after that failure the task goes on without the question. An `on error` that always ends in `fail` changes nothing, because the failure then stops the task. dale follows each known item of a `for`, so a question that comes for one item is sure.

5. `--check` gives a warning [warn-question] if a `needs` is above the first question of a task and that question waits for its line in every call, because the needed tasks then run before the answer. There is no warning if the question needs a result from below the `needs`: its text has a value from there, or an `if` there that only the run can answer decides whether it comes, or the `on error` of a `name = run` there can end the task. There is none either if a `run` or a `check` stands between the `needs` and the question, because the person can have to see its output before the answer, and because it can stop the task before the question.

What is known is in [What is known before the start](#26-what-is-known-before-the-start). **Nothing below a `confirm` runs without a yes.** A `print` above it delays the question, because the person has to read the text before the answer. A `fail` does not make a question unsure. Without a person, to stop before a long build costs less than to stop after it.

**The answer:**

- `y`, `Y` and `yes` approve. Any other answer is a "no", with the code 1.
- A "no" before the first task ends the call and says that nothing ran. At a line, it stops only its task, as a failure does ([3.4](#34-dependencies-and-parallel-tasks)). Each `on exit` above the question runs, also if no other step ran. The error says if other steps already ran, or if the other tasks continue [no-in-the-middle]. It never says that nothing ran, because a program can have given a value to a line above.
- With `--confirm`, dale writes one line per approval and goes on. The option approves the whole call, because who writes it wants to go to the end. Without a question, dale ignores it.
- The answer comes from the terminal, never from a pipe. If a pipe takes the input, dale opens the terminal (`/dev/tty`, or `CONIN$` on Windows). An input from `/dev/null` counts as no terminal.
- Without a terminal, the error has each question and the next step, which goes through the person. An AI that knows what to show asks the person, and does not invent a way. A value that only the run gives appears as `${tag}`, because nothing ran.
- `quiet` does not hide a question.

**A question at a line:**

- In a `for`, it comes once for each item. A "no" stops the whole task.
- In a function, it comes once for each call, with the values of that call. A "no" stops the task that called the function, and no `on error` of a call catches it. The error names the lines that called the function.
- In parallel, dale asks one at a time. The other tasks go on, and their output waits. After 64 KB, a program that writes waits too, and its `timeout` still counts.
- The plan appears while no program worked, because the person still decides about all of it. Then only the question appears. If the call has several tasks, the name of the task stands before the question, because two parallel tasks can ask the same thing. A task that comes twice has its values too: `ship to=staging: Go?`. A program that gives a value to a line above a `needs` or a `confirm` does not count as work.
- The time of the person is not in the time of the task or in the history, and not in a `timeout` around the call of the function.
- A Ctrl-C ends the question and stops the task. No other question appears.
- A path outside the project that only a step knows also causes a question at its line (0.2).

### 3.3 Programs

- Before the first step, dale looks for each program of the tasks of the plan and of their functions.
- **When the error of something missing comes.** A `for` over known items counts as the body of the task. The words after `--` are known in a call, also in a function that gets them, and unknown in `--check`. An `on exit` too, but it runs after the other steps, so any of them can create what it uses.

  | Where the step is | Missing program | Missing file of `stdin file`, or wrong value |
  |---|---|---|
  | in the body of the task | before the first step | before the first step |
  | after a step that can end the task, such as an `if` with a `fail` or a `return`, also inside a function | by its name, such as `docker`: before the first step. With `/`, such as `./app`: at its line | at its line |
  | in an `if`, in an `on error`, below an `on error` in the same block, or in a `for` that can have no items | at its line | at its line |
  | after a program that can create it, such as a build | with `/` in its name, such as `./app`: at its line | a file: at its line |

  The reason: a task must not stop because of something that it does not use. But to stop in the middle of a deploy costs more than to ask for a program that the task normally uses. A program with `/` in its name is a file of the project, so it follows the rule of the files: the task can make it, or ask about it and end with its own message.
- **A step that surely does not run needs nothing,** also not a program by its name. Examples are the other side of an `if` with a known answer, and a line below a `return` that surely runs. A `return` in the other side changes nothing for the lines below the `if`.
- **It also does not look before for these:** a program called with `on error`; one that the task asks about with `program … exists` or `path`; a `run ${name}` with a value that is still unknown; and all of them, if an `env PATH` uses a folder that is still unknown. dale looks for these at their line.
- `--check` gives a warning [warn-program], and not an error, for a missing program that dale does not look for before. There is no warning if the task asks about it. Two things are an error of `--check` in an `on error`, below it and in a `for` too, because they are wrong in the file itself: the name of a task in the place of a program, and a known wrong value.
- `--check` gives a warning [warn-file] for each known file of `stdin file` that no program can read, also inside an `if`, a `for` or an `on error`. It is never an error, because another task, such as a build, can make the file. There is no warning if an earlier step or a needed task can make it, or if the task asks about it with `file … exists`.
- A name with `/` starts from the folder where the command runs. Without `/`, the `PATH` of the task applies. On Windows, dale tries the extensions of `PATHEXT`. dale ignores a relative folder that came in the `PATH` of the system, because it would run a program of the current folder.
- In a `run ${name}`, the value is always a program, never a function.
- With the name written, a function of the project wins over a program. A task never does: `run test` starts the program `test`. If no program has the name, it is an error [task-as-program]. If one has it, and the command has no argument and no quotes, `--check` gives a warning [warn-task], and a failure of the program says it too. The task `test` itself can call the program `test`.

### 3.4 Dependencies and parallel tasks

1. A task can have several `needs` lines, with or without `parallel`. They run from top to bottom: a line starts only when the one above ended well. A line that prepares ([1.5](#15-place-of-each-step)) can come above a `needs`, and it runs before the needed tasks. If it ends the task with `return`, the tasks that only this one asks for do not run, and appear as `skipped`. The order applies to the task that asked: if another task of the plan asks for the same one, it runs once, at the first request that comes. The order is the one of the file, because it is the order in which a person reads.
2. A ready task first takes the `lock`, then waits for memory and CPU, and then starts. A task that waits for the `lock` does not reserve resources.
3. **A failure stops only the tasks that need the task that failed.** This is also true in a block inside another one and in a task that two blocks ask for.
   - In a `needs parallel`, the other tasks run to their end, also the ones that did not start yet and their `needs`. The reason: the person sees all the failures at once, and the free memory does not change the result.
   - A `needs` without `parallel` stops at the first failure, because the line below counts on the one above.
   - The task that asked does not run, and fails too, because its work did not happen. Its result line names the first task of the line that failed, in the order of the file: `check   failed   because lint failed`. It has no code of its own, so the code below stays the one of the task that failed. A task of the line that only did not run, as after a Ctrl-C, makes no failure.
   - The code is the one of the first task that failed in the order of the file, and not in time. This way the same failures always give the same code.
   - An error of dale in the middle of a task, such as a file that does not exist, is a failure of that task. A `fail` and a `timeout` are too.
   - A "no" to a question at its line is one too.
   - Only a Ctrl-C and a signal stop everything.
4. The plan numbers each task after the ones that it needs, in the order of the file. A needs that never runs gives no place to a task that runs.
5. A task that another one asks for does not receive the `@args` of the task that asked.
6. A `needs` does not pass on a `param` by itself. `--check` gives a warning [warn-default] if the call leaves out a `param` with a default, and the line has a value with the same name that the `param` can take. If nothing else reads that value, there is one message: this warning for a `param`, and the error [never-used] with the right call for a value of a step. The call of a function has the same warning. The reason: the person can think that the value passed. To pass any value, also the default itself, removes the warning.
7. In `name=${target}`, also for a function, `target` can be a `param` with options that the other `param` does not accept. A call with one of them is an error, and `--check` gives a warning [warn-options] that names them. The questions about `target` above the line count: after `if target is demo { fail "…" }`, a `run` has no warning for `demo`. A `needs` has it, because dale reads its values before any line. Only a `param` counts, because a person chooses its option. `@system` and a copy of it have one option on each computer.

**Resources.** dale decides by itself how many tasks run, from the memory and the CPU, and the file has no limit to write. It only waits **before** it starts a task. It never kills or pauses one because of a lack of resources, because it can be a deploy that is half done. There is always at least one running. The algorithm is in [How many tasks at the same time](architecture.md#4-how-many-tasks-at-the-same-time).

### 3.5 A task

1. Run the lines up to the last `needs` or `confirm` that has only lines that prepare above it. At a `needs`, run the needed tasks and wait for them. These lines come before the `lock` and the wait for resources. The reason: they decide if there is work, and a person who thinks does not hold memory.
2. Take the `lock`.
3. Wait for the resources. The time of the task starts here, or at its first line if no line is left.
4. Run the other steps in order. At an `on exit`, keep it, with the folder of the `in` around it. At a `spawn`, start the programs and go on.
5. If the last step is `spawn` or `wait`, stay until Ctrl-C or until a program ends.
6. The task ends at the end of the steps, at a `return`, at the first error without `on error`, at a `fail`, at a "no", at a `timeout` or at a Ctrl-C. A `return` is no failure.
7. End the programs of the `spawn`. None stays alive after the task, because a port in use breaks the next run.
8. Run the kept `on exit` blocks, from the last to the first, each one in its folder. One that is in an `if` or in an `in` also waits until here. If its folder does not exist anymore, this block fails.
9. Delete the folders of `folder temporary`.
10. Release the claim and the `lock`, write the history and write the result line.

`on exit` does not change the code of the task. If the task worked and the cleanup fails, the code of the cleanup applies. If a step of the cleanup fails, the steps below it in the same block do not run, as in a task. The other `on exit` blocks still run, and each one that fails shows its error.

### 3.6 A command

1. Replace the values. dale already refused a `nil` value or a name without a value before.
2. Check the folder of the `in`. If it is missing, the task stops, even with `on error`.
3. If the first word is a function, go to [3.7](#37-a-function).
4. Look for the program. If a program with `/` in its name is missing because its folder is, the error names the folder, also before the first step. If only the program is missing, `@exit_code` is 127 and the `on error` applies. Without `on error`, the task stops: `is not installed` [not-installed], or `does not exist` for a name with `/` [program-missing], because that is a file and nobody installs it.
5. Open the file of `stdin file`, if there is one. A folder and a named pipe are errors, because the open of a pipe waits without end. A device, such as `/dev/null`, is valid.
6. Start the program with the environment of [3.9](#39-environment-and-path). A program without a keyboard stays in its own session; one with a keyboard stays in the group of dale, so that both receive the Ctrl-C. How to start and stop on each system is in [Start and stop programs](architecture.md#3-start-and-stop-programs).
   - An argument or a variable with the character U+0000 is an error [null-byte].
   - On macOS and Linux, arguments that are longer than the system accepts are an error [too-many-arguments].
   - If the system refuses the program for another reason, the error [cannot-start] gives it.
7. Connect the input and the outputs:

| Form | Input | Standard output | Error output |
|---|---|---|---|
| `run` | keyboard; empty without a terminal | direct | direct |
| `run` with `stdin` | the text, the bytes or the pipe | direct | direct |
| `run` with `stdout file` | keyboard, or `stdin` | the file, in bytes | direct |
| `run` whose block uses `@output` | keyboard | kept; all of it, if it fails | direct |
| `name = run` | keyboard | kept; all of it, if it fails | direct |
| `quiet run` | empty | hidden; all of it, if it fails | same |
| `check` | empty, or `stdin` | the one of the last try, if the time runs out | same |
| `spawn`, parallel task | empty | at once, with the name in front | same |

8. A program without a keyboard runs without a terminal, so a hidden `sudo` fails and does not wait.
9. If the `timeout` runs out, end the program and its group. The `@exit_code` of the `on error` is 124. It is the number that the `timeout` of Linux uses. In a function, the `timeout` also ends a `glob` between two folders, and the search of an `extract`.
10. If a program cannot be stopped, the command fails, also when its code is 0.
11. Code 0: run the other steps of the block. Another code: run the `on error`, and then the task **goes on** at the line after the block. Without `on error`, the task stops. The default is to stop, because the default must be the safe one. To go on after an error is a written choice. If the `on error` has only `print`, the result line counts the failure ([4.4](#44-the-screen)). If a step of the `on error` fails, its error stops the task and has the first failure as a cause, as `fail` does.

- **`name = run …` with an `on error`** gives the name a value also if the command fails:
  - Each way through the block gives the name a new value of the same type, or ends with `fail`, `return` or `skip`. If not, it is an error [maybe-no-value]. A value from above the line does not count, because the person can take it for the new one.
  - `@exit_code` and `@output` are the ones of this command. If the name is a secret, `@output` and each value of the block for the name are secrets too, because a program can write a part of the secret before it fails.
  - The block covers the command, and not its text. In `count: number = run …`, a text that is not a number stops the task.
  - The same applies to `env NAME = run …`, whose block then has `env NAME = …`.
  - Above a `needs`, the block has only lines that prepare ([1.5](#15-place-of-each-step)).
- A kept output, in `@output` or in `name = run`, goes up to 16 MB. Above that, it is an error [too-big], and the error points to `stdout file`. An output that is not UTF-8 is an error too. In both cases the `on error` runs, also if the program ended with 0, because the value that the task asked for does not exist.
- **dale shows a kept output once if the program fails,** before the `on error`, because the reason of the failure is often in it. This is also true in parallel, with `quiet` and after a `timeout`. Only the end of a parallel task that failed can repeat it ([4.4](#44-the-screen)). In a `check`, only the last try counts. If the time cuts a try that wrote nothing yet, the one before it is the last. dale does not show it in these cases:
  - The `on error` uses `@output` for more than a question, because the file then decides what the person sees. After a `timeout`, dale shows it here too, because `@output` is empty.
  - A name or a `param` that is `secret` gets the output, or the program runs in a function that gives a secret.
  - The output is too big, or a Ctrl-C ended the call.
- In a function that gives a secret, the `@output` of an `on error` is a secret too, because the program can write a part of the secret before it fails.
- `@output` is the standard output, without the last line break. It is an empty text, and never `nil`, if the command gave none: after a `timeout`, a missing program or an output that is too big. It is valid in the block and in the `on error`, also inside an `in`, an `if` or a `for` there, and belongs to the command of the closest block.
- `stdin` sends the value with nothing at the end; a list goes with one item per line. If the program closes the input before, it is not an error. A function, `spawn` and `name = run` do not accept `stdin`. `stdin @pipe` gives what came to dale, see [3.12](#312-what-comes-through-a-pipe).
- When dale gives up on an `extract`, the search goes on alone until it ends or until dale ends. It uses one core, because the engine of Go cannot stop.
- `stdout file "x"` writes the standard output directly to the file, of any size and also if it is not text. dale creates the missing folders before the program starts, as in [2.9](#29-actions-that-change-something). dale writes in a file beside it and changes the name at the end, only if the program worked. If it fails, the new file disappears and the old one stays. It does not go together with `@output`, `quiet`, `name = run`, `check`, `spawn` or a function.
- An end by a signal gives `stopped by signal N`, and the code is 128 + N. On Windows, the code of the program applies.
- **`check`:** repeats the command, the function or the `request` ([3.15](#315-request-and-response)) until it works, with `interval` between the tries (`1s` if it is missing). `timeout` counts everything. When it runs out, end the try and run the `on error`, with the `@exit_code` of the last one. Without `on error`, the task stops with 1. If the `timeout` of a step around the `check` runs out first, dale shows the output and the reason of the last try too. The `timeout` is required, because a stuck program holds a CI for hours. If it works after it failed, a line says how many tries failed and the reason of the last one: `Ready after 6s, 6 tries failed before: curl localhost (exit code 7)`. A try that fails may already have done part of the work. The output of each try does not appear, because to wait for a server fails many times.

### 3.7 A function

1. The call is `run name param=value`. The same rule applies in `check`. A parameter that is missing, extra or repeated is an error before running.
2. It runs in the folder of its call ([Paths](#29-actions-that-change-something)). `in "web" run f` is the same as `in "web" { run f }`.
3. The first error ends the function. An `on error` in the call covers all its steps.
4. If one path returns a value, all of them end in `return` or `fail`, with the same type.
5. Its `on exit` runs when it ends. The `timeout` of the call does not reach it, because a cleanup that is cut leaves things behind. An `env` created in it ends with it.
6. `quiet` hides the `print` and the programs of a function. If a step fails, dale shows only the output of the program that failed.
7. A function does not call itself, not even through another one. It has no `needs`, `help`, `lock`, `spawn` or `wait`.
8. Its `confirm` follows [the rules of the question](#32-the-question).

### 3.8 `lock`, `spawn` and temporary folder

**`lock`.** It applies to all the terminals and projects of the same user. If dale dies, it releases itself, after the guardian ends the programs of that dale. A dale that a task with a `lock` started does not wait: if the lock is in use, it is an error. `--dry-run` and `--check` do not take it. It goes in the first line of the task, because it changes when the task starts.

**`spawn`.**

| What happens | During the steps | In the final wait |
|---|---|---|
| a program ends with an error | the task stops at once | the others stop, and the task fails |
| a program ends with 0 | the task goes on | the others stop, and the task fails |
| Ctrl-C | the task ends | the task ends |

If all of them already ended with 0 before the wait, it is an error [no-program-running]. After a Ctrl-C in the wait, the code is 130.

**`folder temporary`.** It creates an empty and unique folder, only for the user. Inside a function, it lives until the end of the task that called. In a `for`, each item creates one. `--dry-run` creates nothing.

### 3.9 Environment and `PATH`

dale builds the environment of a program in this order. The last one wins.

1. The environment of dale.
2. The declared names that are in an `--env-file`. With two files, the last one applies.
3. The default of each `env NAME: type` that is missing or empty. A default `""` does not create the variable: it leaves the environment.
4. `env NAME = …` and `env PATH …` of the top.
5. The changes of the task up to that line, and the ones of the function that runs now.
6. `PWD`, the folder where the program starts ([2.9](#29-actions-that-change-something)). It wins over a line of the file, because another folder there is always wrong.

- An empty variable counts as missing, because in a CI a secret that nobody registered comes empty. Without a default, it is an error before running.
- **A required variable of the top stops only the tasks that use it,** because nobody needs the database to run the lint. A use is its name, with or without `${ }`. It can be in the task, in the functions that it calls, in the tasks of the `needs` or in a value of the top that they use. The default of another variable that they use counts too, if that one is missing or empty: with `env TARGET: text = BRANCH`, a task that uses `TARGET` needs `BRANCH` only without a `TARGET`. In a line `env … =` of the top, it counts for all. For the other tasks, a missing variable or a value of the wrong type is not an error, and the program receives the variable as it is. A script that reads the variable when the task does not name it needs the `env` inside the task.
- A function receives the environment of the task in its programs, but does not read these names.
- **A variable is needed only where its line runs.** The header of a task counts if the call runs the task, and not if the plan leaves the task out. For the header of a function and for an `if`, the line must surely run, by the rule of a sure question ([3.2](#32-the-question)). Then a missing or wrong variable is an error before the first step. If only the run knows it, the task stops at the line, with exit code 2, and `--dry-run` says it before: `needs` if the variable is missing, and `may need` if only some ways to the line give it a value, or replace a wrong one from outside. `--check` says nothing about the second case, because the file can be right. No `on error` of a call catches this error, because the environment of the whole call is wrong.
- **A function reads what its caller has.** Its `env X: type` gets the value of a line `env X = …`, of the header or of a default of the caller, also through another function. Without one, it reads `X` from outside. So each function has its own form: if one has `env X: text = "d"` and another one `env X: text`, a task that surely calls both needs `X`.
- **A secret stays a secret in a function,** whatever type reads it there. If a caller gives `env X = run …` to a function that declares `X` as a `secret`, the mark comes after the program, so `--check` gives the warning [warn-late-secret] at the line of the caller ([2.5](#25-secret)).
- In `env PATH`, a relative folder starts from the folder where the line runs, as `$PWD/…` in a shell. At the top of the file, that is the root of the project. dale searches the last `prepend` first. An empty value, or one with the separator of the system, is an error. `remove` of what is not there passes. On Windows, a folder in quotes in the `PATH` of the system can have a `;`. The quote opens at the start of the entry and closes before a `;`, a `\`, a `/` or the end. dale ignores each other quote when it searches, because one quote too many must not hide the folders after it. A change of the `PATH` leaves the other entries as they came, also their quotes.
- `env NAME = …` accepts a text, a name, `run` and `file … read`. The other actions that give a value are valid too. A calculation is not valid.
- dale adds the internal variable `DALE_TASK`, with the name of the task that started the program. From it, a dale inside another one knows that its first task must not wait for resources, and does not name a `tasks.dale` of a folder above. From 0.2 on, a variable also says which `lock` the task has.

**File of `--env-file`**: a line is `NAME=value`, empty or `#`. It accepts `export` in front and quotes. `${ }` stays as text, and a `#` after the value is part of it. The file goes up to 1 MB. Another form is an error, without showing the content.

### 3.10 Ctrl-C

1. The programs receive the Ctrl-C too. After it, nothing new starts: not a task, not a step, not an `on error`. Only the steps of the `on exit` run. A `glob` ends between two folders, and dale gives up on the search of an `extract`.
2. In a `run` connected to the keyboard, dale waits for the program to end. If it ends with 0, the task still stops.
3. In the others, it waits 5 s and ends the program and its group, as the terminal does. A program that left the group does not belong to dale. A service, such as the one of docker, is for the `on exit`.
4. Then it goes on from [3.5](#35-a-task), step 7. In this cleanup, dale does not ask and deletes nothing outside the project.
5. The programs of the `on exit` run without a keyboard and do not receive the Ctrl-C, because a cleanup that is cut leaves things behind. If a Ctrl-C, `SIGTERM`, `SIGHUP` or `SIGQUIT` for the group of dale comes while the system creates such a program, dale starts it again, because it did nothing yet. Another signal, such as `SIGKILL`, can end each new start too, so that program is not started again. Three quick Ctrl-C (item 6) also end these starts. On Windows this does not happen, because the program gets its own group when it is created. A Ctrl-C during it only shows how to force the end: `On exit: running, press Ctrl-C three times quickly to stop it`.
6. Three quick Ctrl-C end everything at once, also the cleanup. Each one comes up to 2 s after the one before. The result says `On exit: not run`, or `On exit: stopped` if it had already started. Only Ctrl-C counts for the three, because a supervisor can send another signal more than once.
7. If dale itself does not end 3 s after the three, as in a call of the system that hangs, it ends by force. It restores the terminal, writes one line and exits with 130.
8. The code is 130. On macOS and Linux, dale then ends by the signal itself, as `sleep` does. A shell shows the same code, and a script such as `dale test; dale deploy` stops too. If a program gives the code 130 and nobody pressed Ctrl-C, dale only gives the code. A task whose `on exit` was still running says that it stopped, and not `done`. If all the tasks ended before the Ctrl-C, also their `on exit`, dale shows their result and gives their code.
9. `SIGTERM`, `SIGHUP` and `SIGQUIT` stop dale in the same way as one Ctrl-C. Their codes are 143, 129 and 131, because a shell also gives 128 + the number of the signal. On Windows, the code is always 130, because there are no signals there. The result says what stopped it: `by Ctrl-C`, `by SIGTERM`, `by SIGHUP` or `by SIGQUIT`, and on Windows `by Windows`, for a closed window or the end of the session.
10. After the first signal, each write of dale has 1 s. If nobody reads the output, as in a stopped `dale | less`, dale gives up on it, does the cleanup and ends.

**The output is lost.** Two cases stop the call like a signal, and the `on exit` runs:

| What happened | The result says | Code |
|---|---|---|
| the reader of the standard output ended, as in `dale build \| head -1` | `by a closed output` | 141, or the one of a task that failed |
| dale cannot write to the standard output, as on a full disk | `by a failed write`, and an error with the reason at the end | 1 |

- The end of the reader is not shown as an error, because the other program chose to stop. The code is 141, as a shell gives for a program that `SIGPIPE` ended, because with 0 a script would believe that all the steps ran. It is the same on Windows.
- If all the steps of all the tasks had already ended, the code is theirs, also if only an `on exit` still wrote. An `on exit` that three quick Ctrl-C cut is no success, so then the code is 141, or 1 for a failed write. A call that runs no task, such as `--help`, `--version`, `--check` or `--dry-run`, keeps its own code.
- The error output counts too while a program that runs alone writes there, if it is not a terminal. That program is not a failure, so its `on error` does not run. In a parallel task and in an `on exit`, a lost error output stops nothing.
- A failed write is an error, because the next step of a pipeline would use an incomplete file. No step starts after the failed write.
- dale knows only about its own writes. A program of a common `run` writes directly, so the program itself has to say that it failed. In an `on exit`, dale writes the output of the program if the standard output is a pipe, so there it knows.
- On macOS and Linux, a program of a common `run` that stops because the reader ended counts as stopped, and not as failed. On Windows, dale sees the end of the reader only at its own next write.

### 3.11 Exit code

| Code | When |
|---|---|
| 0 | everything worked |
| the one of the program | a command failed and stopped the task. With several failures, the rule of [3.4](#34-dependencies-and-parallel-tasks) applies |
| 1 | `fail`; an answer that is not yes; `timeout` of `run` or `check`; `download` or `request` that failed; program of the `spawn` that ended with 0 in the wait; `--fmt --check` with a file out of the format; a standard output that dale could not write; a program that dale could not stop, if nothing else failed |
| 2 | error of dale: invalid file, wrong call, call without a task and without a terminal, environment, program that is missing before the start, file that does not exist, value that does not fit |
| 126 | a program that is there and that the system does not start, as Bash gives: no permission to run, a folder, a file that cannot be read, a binary of another CPU, a file without a first line that says what runs it, a script whose first line names a missing program, a file on a `noexec` disk, a file that a program has open to write (`ETXTBSY` of Unix), arguments that are longer than the system accepts. If the plan finds one of the first three before the first step, as [3.3](#33-programs) says, the code is 2. Each other case is 126, also in the first step |
| 127 | a missing program, found out in the middle of the task. It is the number that Bash uses |
| 128 + N | a signal ended the program, or dale: 143 is `SIGTERM`, 129 is `SIGHUP` and 131 is `SIGQUIT` |
| 130 | Ctrl-C |
| 141 | the reader of the output ended before all the steps did, and no task had failed ([3.10](#310-ctrl-c)) |

In `on exit`, `@exit_code` is this number. In `on error`, it is the one of the command. In the one of a `download` or `request` there is `@status` ([3.13](#313-network-requests)).

### 3.12 What comes through a pipe

`@pipe` is what comes to dale through a pipe or through a file of the shell: `helm template my-app | dale apply` and `dale restore < backup.sql`. The file says which task expects an input, so nothing gets lost and nothing is read by accident.

1. It is valid in two places, inside a task or function. In another place it is an error [pipe-needs-name].
   - `stdin @pipe`: the program receives the input of dale itself, of any size and also if it is not text. Nothing passes through the memory.
   - `name = @pipe` or `name: type = @pipe`: a text in UTF-8, up to 16 MB, without the last line break. The name is valid everywhere, like another value.
2. The content passes only once. Two reads in the same path of a task are an error in `--check` [pipe-twice], and inside `for` or `check` too [pipe-repeats]. Two tasks of the same call that read are an error before running, also in `needs parallel`. Both sides of an `if` can read, because only one runs.
3. If the task reads and nothing comes (a terminal or `/dev/null`), the call stops before the first program, with 2 [pipe-missing]. If only a program decides whether the line runs, the error comes at the line. An empty pipe is an empty text, and not an error.
4. dale never gives the pipe to a program by itself. Without `@pipe`, a `run` without a terminal has an empty input.
5. If no task of the call reads and content is left, dale gives a warning at the end [warn-pipe]. The code does not change. It looks once, without waiting and without reading. There is no warning when:
   - git called dale (`GIT_PREFIX` or `GIT_DIR` exists), because it always writes to the input of some hooks, such as `pre-push`;
   - a file was already read in part, as in a loop `while read … done < list`, because it belongs to another program. In a loop with a pipe, the person who writes uses `dale lint < /dev/null`.
6. `--dry-run` and `--check` never read the pipe.

### 3.13 Network requests

`download` (0.2) keeps a file. `request` (0.3) talks to an API, and `response` (0.3) reads the response. dale makes the request without another program, because not every system has `curl` or `wget`. `debian:stable-slim` has neither of them.

```dale
answer = request GET "https://registry.npmjs.org/my-app/${release}" {
  header {
    Accept = "application/json"
  }
  retry 3
}
code = response answer status
```

What is valid for only one of them is in [3.14](#314-download) and [3.15](#315-request-and-response).

**When a failure stops the task.** A network failure is not to have the whole response: server not found, certificate refused, connection lost, also in the middle of the response, or `timeout`.

| Form | Network failure | Code outside 200 to 299 |
|---|---|---|
| `request` | stops | stops, because nobody reads the code |
| `request` with `on error` | runs the block, and the task goes on | runs the block, and the task goes on |
| `name = request` | stops, because the name has no value. It does not accept `on error` | does not stop. A 404 or a 500 is a response, and the person decides with `response name status` |
| `check request` | tries again until the `timeout` | tries again until the `timeout` |
| `download` | stops, and writes nothing | stops, and writes nothing, because an error page is not the file |
| `download` with `on error` | runs the block, and the task goes on. It writes nothing | same |

1. After the `on error`, the task goes on at the line after the block, as in [3.6](#36-a-command). A `fail` in the block stops it.
2. The `on error` also covers a wrong `sha256`. It does not cover an error of dale: an invalid address or header, a missing file of `body file`, a destination that does not accept the file. In these cases, the task stops.
3. **`@status`** (0.2) is a `number`: the code of the last response. It is 0 if there was no whole response. It exists only inside the `on error` of a `download` or of a `request`, also with `check`, and belongs to the closest block. In another place it is an error [not-here]. With a wrong `sha256`, it is the code that came, such as 200.
4. In this `on error` there is no `@output` and no `@exit_code`, because no program ran. The `@exit_code` of the `on error` of a function is 1, if it was a request that failed in it.
5. A request that stops the task exits with 1. An error of dale exits with 2.

**The block.** The lines go in any order, and each one appears at most once. No step fits in the block outside the `on error`, because the next steps go after it.

| Line | `download` | `request` | `name = request` | `check request` |
|---|---|---|---|---|
| `method` | yes | no, because the method comes after the word | no | no |
| `query`, `header`, `body` | yes | yes | yes | yes |
| `sha256`, `executable` | yes | no, because it writes no file | no | no |
| `retry` | yes | yes | yes | no, because the `check` already repeats every failure |
| `interval` | no | no | no | yes. `1s` if it is missing |
| `timeout` | yes | yes | yes | required |
| `on error` | yes | yes | no | yes |

**Methods.** The list is closed, and comes from the [IANA registry](https://www.iana.org/assignments/http-methods/methods.csv). `GET`, `HEAD`, `OPTIONS`, `TRACE` and `QUERY` read. `POST`, `PUT`, `PATCH` and `DELETE` send.

1. Another method, or one in lower case, is an error before running, with the right one in `Next`. `CONNECT` and the ones of WebDAV stay out, because they are for proxies and remote folders.
2. `body` with `GET`, `HEAD` or `TRACE` is an error before running, because HTTP gives it no meaning. With the other methods, `body` is optional.
3. `TRACE` with a secret in a header is an error before running, because the server gives back in the body everything that it received.

**Address.**

1. It starts with `http://` or `https://` and has a server. A wrong address is an error, before running if it is already known.
2. The text of the address goes as it is, also a value inside it. dale encodes nothing there, because it does not know if a `/` or a `?` of the value is on purpose. A space or a control sign is an error, and a space is written `%20`.
   - For a value after the `?`, use `query { }`, which encodes.
   - For a value in the path, there is no form that encodes. A `/`, a `?` or a `#` in it changes the address.
3. A `user:password@` before the server goes in the `Authorization` header, in the Basic form, and never appears on the screen. Together with an `Authorization` in the block, it is an error.
4. dale does not send what comes after `#`.
5. dale always checks the certificate of `https://`, and nothing turns this off.

**Fields of the address.** `query { }` puts fields after the `?`, in the order of the file, with any method.

```dale
answer = request GET "https://api.example.com/search" {
  query {
    name = name
    page = 2
  }
}
```

1. dale encodes each name and each value, in UTF-8. Only letters without an accent, numbers, `-`, `.`, `_` and `~` stay as they are. A space becomes `%20`, and not `+`, because `+` is a space only in a form. dale encodes a `%` too, so write the value without encoding it.
2. If the address already has a `?`, the fields come after what it has, and nothing in it changes, also with an equal name. The fields go before the `#`.
3. The fields follow the rules of `body form { }`: a list, a `nil` and a field inside a field are an error, the same name can repeat, a name with other signs goes in quotes, and `yes` goes as `yes`.
4. A redirect uses the address that the server gave. dale does not put the fields in it.

**Headers.**

1. The name goes without quotes, with the signs that HTTP accepts. `#` and `'` stay out, because they already have a meaning in dale. Another sign is an error before running.
2. The value becomes text, as in `${ }`. A list and `nil` are an error. A line break or another control sign in the value is an error, because it would create another header.
3. The same name twice is an error before running, also with other capital letters, because for HTTP it is the same header.
4. Capital letters are not an error. `--fmt` writes the first letter of each part as a capital and does not change the others: `content-type` becomes `Content-Type`, and `DD-API-KEY` stays the same.
5. `Content-Length`, `Transfer-Encoding` and `Connection` are an error, because dale calculates them. In a `download`, `Range` and `If-Range` are too.
6. dale sends `User-Agent: dale/VERSION`, because some APIs refuse a request without it. The one of the block wins.
7. The same headers in several requests go in a function that makes the request. There is no word to share them.

**Body.** dale writes the `Content-Type`. If `header` has one, that one applies.

| Form | What it sends | `Content-Type` |
|---|---|---|
| `body json { }` | the JSON, with the rules of `json { }` in [2.10](#210-json) | `application/json` |
| `body form { }` | the fields of a form, in the order of the file. dale encodes the signs of each name and value | `application/x-www-form-urlencoded` |
| `body file "x"` | the bytes of the file, of any size, without passing through the memory | `application/octet-stream`. dale does not guess from the name of the file |
| `body VALUE` | a value that already exists. A list and `nil` are an error | `application/json` if the type is `json`. If not, `text/plain; charset=utf-8` |

1. A form has no field inside a field, no list and no `nil`. The same field can repeat, because that is how a form sends several values. A name with other signs goes in quotes: `"items[0][price]" = price`.
2. In a form, `yes` goes as `yes`. If the API expects `true`, write `"true"`.
3. The path of `body file` starts from the folder where the line runs. dale reads the file again in each try.
4. `body json { }` and a value of the type `json` come in 0.3, also in `download`, because JSON comes in that version. The other forms come with `download`, in 0.2.

**`retry`.** Nothing tries again by itself. The person writes `retry 3`, which is 3 more tries after the first one. It is valid for any method. The number is written in the file, and `retry 0` is an error.

| What happened | Tries again |
|---|---|
| server not found, connection refused or lost, 30 s without receiving anything | yes |
| 429, 502, 503, 504 | yes |
| another code, such as 401, 403, 404 and 500 | no, because it almost never goes away by itself. `check request` repeats |
| certificate refused, wrong `sha256` | no, because it can be an attack or the wrong file |

1. The wait is 1 s, and doubles at each try up to 30 s. If the response has a `Retry-After`, that one applies. Each new try appears on the screen.
2. A `Retry-After` of more than 5 min ends the tries, if there is no `timeout`, because a server must not hold the task. The error says how long it asked for.
3. When the tries run out, the last result applies. In `name = request`, a 503 in the last try is the response.
4. Without `retry`, the error of a lost connection suggests `retry 3`. In a method that sends, it does not suggest it. It says that the server may have received the request, because to repeat can charge twice.

**`timeout`.** It counts everything together: the tries, the waits and the redirects.

1. Without it, 30 s without receiving anything count as a lost connection.
2. With it, only it counts until the first byte of the response, because an API can take long to make a report. After the first byte, the 30 s count too, because `retry 5` with `timeout 30m` must not spend the 30 min on a dead connection.
3. If the next wait does not fit in the time that is left, dale does not wait, and the last result applies.
4. In a `check request`, the 30 s always apply, also before the first byte, so that a stopped connection does not spend all the time.

**Redirect.** dale follows 301, 302, 303, 307 and 308, up to 10 times. The code that counts is the one of the last response.

1. A 303 becomes a `GET`, without the body, except in a `HEAD`. A 301 or 302 of a `POST` also becomes a `GET`. In the other cases, the method and the body stay, as in a browser.
2. **When the server changes,** dale does not send a header with a secret in the value. It also never sends `Authorization`, `Cookie` or the `user:password@`, with a secret or not. A change of server is a change of the name, of the port, or between `http` and `https`. What dale took out does not come back in the next redirects.
3. dale does not follow from `https://` to `http://`, and does not take a body with a secret to another server. It also does not follow after 10 times. In these cases, the response is the one of the redirect itself, such as 302, and the cause of the error says the reason.

**Secrets.** The rules of [2.5](#25-secret) apply.

1. An address that is a secret appears as `${SLACK_WEBHOOK}`. In a body that appears on the screen, the value of a secret becomes `***`.
2. The response is not a secret because of what dale sent, like the output of a program. If it has one, keep it in a name that is `secret`: `token: secret = response answer text`.
3. dale never shows the headers, neither the ones that it sends nor the ones that it receives.

**On the screen.** The lines go to the error output.

| Moment | What appears |
|---|---|
| `request` that worked | one line with the method, the address, the code and the time: `POST api.github.com/repos/acme/app/deployments/42/statuses   201, 0.4s`. Never the body, because it can be large or have a token |
| `name = request` that had a response | no line, because the task reads the response |
| new try | `GET api.example.com/status answered 503, trying again in 1s (try 2 of 4)` |
| `check request` | the same as a `check`: `Ready after 6s, 6 tries failed before: GET localhost:3000/health (no answer)`. If the time runs out, the last response |
| `download` in progress | the name of the file and the size: `kubectl   32 MB of 58 MB`. Without the total, only what already came |
| `download` with the connection lost | `dataset.zip   48 MB of 120 MB, connection lost, trying again in 1s (try 2 of 6)`, and then `continuing from 48 MB` or `the server cannot continue, starting again` |
| `download` done | `dataset.zip   120 MB, done`, or `node.tar.gz   already here, sha256 is right` |
| failure | the method, the address and the code, and also the body, because that is where the API says the reason |

1. The address appears without `https://` in a line and whole in an error. What comes after `?`, also the fields of `query { }`, appears as `?…`, because many APIs put a key there. Of a redirect, only the name of the server appears.
2. The body of a failure appears also with `on error`, because the block cannot read the body. Only the first 4 KB appear, without control codes. If it is not text, only the size appears.
3. A failure whose `on error` has only `print` goes in the result line ([4.4](#44-the-screen)): `1 failure ignored: POST ${SLACK_WEBHOOK} (answered 500)`, or `(no answer)`. The warning [warn-only-prints] applies too.

**Before running.** `--dry-run` sends nothing. It shows the request among the steps of the task, as in a `run` ([4.2](#42-options)), and the address hides the same as on the screen. `--check` also sends nothing, and does not check if the server exists.

**Ctrl-C.** The request stops at once, and the half-written file disappears. The server may already have received a send. A request in an `on exit` runs to its end, like its programs ([3.10](#310-ctrl-c)).

### 3.14 `download`

`download "URL" to "PATH"` writes the bytes of the response to a file, of any size and without passing through the memory. The common rules are in [3.13](#313-network-requests).

```dale
download "https://dl.k8s.io/release/${latest}/bin/linux/amd64/kubectl" to "bin/kubectl" {
  sha256 sum
  executable
  retry 3
  timeout 5m
}
```

1. **Method.** Without `method`, it is `GET`. A file that only a send returns needs `method POST` and, if necessary, `body`. `method HEAD` is an error before running, because its response never has a file.
2. **Destination.** It is the full path, with the name of the file, as in `copy to`. A path that ends in `/` is an error before running. A folder with this name is an error [is-folder]. The path rules of [2.9](#29-actions-that-change-something) apply.
3. **The old file.** dale replaces a file that already exists, unlike `copy to`, because to download again is to update. dale writes in a file beside it and changes the name only at the end, if everything came and the `sha256` is right. In a failure, the file beside it disappears and the old one stays. A link and the permissions of the old one stay, as in `stdout file`.
4. **Missing folders.** dale creates them, with the line of [2.9](#29-actions-that-change-something). dale creates them only after a code from 200 to 299, so that a 404 does not leave a new folder.
5. **`sha256`** takes a text with 64 hexadecimal digits. Capital letters and spaces around it do not count. Another text is an error, before running if it is already known. If not, before the request.
6. **Already here.** If the file exists and its `sha256` is the one of the block, dale does not make the request, with any method. Without `sha256`, it always downloads, because it does not know if the file changed.
7. **`executable`** gives the permission to run on macOS and Linux to who can read the file. It applies also when the file was already here. On Windows it does nothing, because there the `.exe` of the name counts.
8. **Continue from where it stopped.** With `retry`, the next try asks only for what is missing, with `Range` and `If-Range`.
   - It is valid only with `GET` and inside the same `download`. Each try starts from the written address, because the one of a redirect may have expired.
   - dale starts from zero again if the server cannot continue, if the file changed there, or if the response has no mark to compare (a strong `ETag` or `Last-Modified`). To join two versions damages the file.
   - A response with fewer bytes than the server announced is a lost connection.
9. **`http://`** without `sha256` gives a warning, and not an error, because many companies have an internal server with only `http`. The warning says that someone on the network can replace the file, and the `Next` suggests `https` or `sha256`.
   - There is no warning for `localhost`, `127.0.0.1` and `[::1]`.
   - `--check` gives the warning if the text of the address starts with `http://`. If only a value of the task says this, the warning comes at that moment, before the request.
10. `check download` does not exist. To wait for a file, use `check request HEAD` before the `download`.

### 3.15 `request` and `response`

The method is always written: `request POST "URL"`. A `request` accepts `http://` without a warning. It does not write a file: `download` exists for that. The common rules are in [3.13](#313-network-requests).

**`check request`** repeats the request until a code from 200 to 299, also a send, because the person wrote `check`. It repeats every network failure and every other code, also a 404. The wait is always the `interval`, also if the response has a `Retry-After`. An error of dale stops at once. The other rules are the ones of `check` in [3.6](#36-a-command). In the `on error`, `@status` is the one of the last try.

**The response.** `name = request` keeps a response, and only `response` reads it.

1. A response is not a text and has no type that you can write. `${answer}` is an error, with `response answer text` in the `Next`. `json answer get` is too, with `response answer json`.
2. It does not go to a `print`, a `param`, a list, a `json { }`, a `return`, an `env` or a comparison. A function returns what it read from it.
3. `answer: text = request …` and `env NAME = request …` are errors, for the same reason.
4. A response that no `response` reads is an error [never-used], like every value ([2.2](#22-scope)). To read nothing, write `request` without a name.
5. The body stays in memory, up to 16 MB after dale decompresses it. Above that, it is an error [too-big], and the error points to `download`.

| Form | Type | Rules |
|---|---|---|
| `response NAME status` | `number` | the code of the response, such as 200 |
| `response NAME json` | `json` | the body, checked as in [2.10](#210-json). A body that is empty or is not JSON is an error [not-json] |
| `response NAME text` | `text` | the body, without the last line break, as in `file … read`. An empty body gives `""`. One that is not UTF-8 is an error [not-utf8] |
| `response NAME header "X"` | `text` | capital letters in the name do not count. If it came more than once, the values are joined with a comma and a space. A missing one is an error, except with `default`. An empty one is not missing |

1. `response` reads the body of any code, also of a 404. Who needs a 200 asks for the `status` first.
2. `default` is valid only in `header`, because the rest exists in every response. It accepts a value or `nil`, as in `json … get`.
3. The name is only the one of a response. Another value is an error before running.
4. What a `response` gives needs a use, as in every action: a line with only `response answer status` is an error [result-unused].
5. In a question, `response` is valid on the left, like the other actions: `if response answer status is 404`. With `default`, it needs a name before.

## 4. The `dale` command

### 4.1 Form

```text
dale [--help] [--version]
dale TASK --help
dale --check [--env-file=PATH]...
dale --fmt [--check]
dale TASK [--name=value | --name value | --name]... [--dry-run] [--confirm] [--plain] [--env-file=PATH]... [-- WORDS]
```

1. The task comes first. After it the order is free, up to `--`.
2. The value starts after the first `=`, or is the next word.
   - `--name` alone means `--name=yes` for a `param` of the type `yes or no`, so this type never takes the next word. `--watch no` is an error that suggests `--watch=no`.
   - For the other types, `--name` without a value is an error. A next word that starts with `-` is not the value, because it can be an option after a forgotten value. Such a value needs the `=`: `--name=-x`. The error suggests this form only if the `param` accepts the word.
   - This is also true for `--help`: `dale TASK --name --help` is the error, and not the help ([4.2](#42-options)).
   - The next word must be right after the name. In `--target --dry-run prod` it is not, and after `--` no word is of dale.

   dale writes each form as `--name=value` before all else, so the errors, the `Next` and `TASK --help` know only this one. `param web_port` in the file is only `--web-port` in the call. The reason: `-` is the common form of an option, and `_`, the one of a name in a file. `--web_port` is an error that suggests `--web-port`.
3. A list repeats the option. To repeat another `param` is an error. A list without a default needs one item or more.
4. `--name=` is valid only in `text`. In a `secret` without a default it is an error too, because a pipeline gives an empty text for a secret that nobody registered.
5. `--` in a task that does not use `@args` is an error. The same goes for `--` in the call of a function that does not use `@args`, as in `run f -- --force`. `--check` finds it, because dale never drops a word that the person wrote.
6. The path of `--env-file` starts from the folder where the person is.
7. If the task has a `param` of the type `secret`, an error of the call never shows a typed value, because any word can be the secret. It says the option or the place of the word.
8. The `Next` that repeats the call gives exactly the same values, on Windows also in `cmd` and in PowerShell. If a value does not fit safely on one line, or has a secret that dale knows, or if the line of the command is longer than the one of an error ([4.3](#43-outputs)), the `Next` has no command: it says to repeat the same call and which value to give again. A command without the value would use the default of the `param`, and would be another run without any error.
9. dale follows a `tasks.dale` that is a link. If it leaves the project, and its first line is not dale or it has no task and no function, the error says which file it is. It does not show the content, because it can be private.

### 4.2 Options

| Option | What it does |
|---|---|
| `--help` | shows the tasks and the sentence of each `help`, and exits with 0. Without a `tasks.dale`, it shows the options and how to start, and also exits with 0, because the person asked for help and got it. A file with an error that stops each call ([5.1](#51-form)) shows it and exits with 2 |
| `TASK --help` | shows only the task: the sentence of the `help`, each `param` with what it accepts and the default, the tasks of the `needs` and how to run it. It runs nothing and exits with 0. The rules are below |
| nothing | shows the same as `--help`. Without a `tasks.dale`, it also stops with [no-file] and exits with 2. Without a terminal, by the same rule as the question ([3.2](#32-the-question)), it shows the list, stops with [nothing-ran] and exits with 2, because nothing ran and a pipeline must not pass |
| `--version` | shows the version of dale. In a terminal with colors and UTF-8 it stands beside the logo. Any other output gets only `dale` and the number, because scripts read it. It is valid only alone |
| `--check` | checks the whole file and looks for all the programs, for the known files of `stdin file` and for the known folder of an `in` that surely runs and that no line above can create. It also counts the plan of each call without values, and reports one that needs more than 1000 tasks. An error exits with 2, and only warnings, with 0 |
| `--fmt` | writes the standard format in the files of the project and shows the ones that changed |
| `--fmt --check` | changes nothing, shows the ones that would change and exits with 1 |
| `--dry-run` | shows the plan with the values, the questions and the steps of each task. It does not start, change or ask anything. The rules are below |
| `--confirm` | approves the whole call. It takes no value |
| `--env-file=PATH` | reads variables. Only the declared names go in |
| `--plain` | turns off color and animation |

**The help of a task:**

1. `dale --help TASK` is the same as `dale TASK --help`.
2. `--help` wins over the other parameters and options of the call, and dale does not check them. The reason: the person who asks for help may have a mistake in the call. Two mistakes are still an error:
   - the name of a second task;
   - a `--help` right after the `--name` of a `param` that expects a value ([4.1](#41-form)). It can be a value from outside, as in `--title "$TITLE"`. With the code 0, a script would believe that the task ran.
3. A task that does not exist, a function and an error that stops the call of the task ([5.1](#51-form)) give the same error as in a call. Without a `tasks.dale`, the error is [no-file].
4. After `--`, the `--help` goes to the program.
5. The default appears as the file writes it, because the help does not read the environment. The default of a `secret` never appears.
6. Only the tasks that it asks for itself with `needs` appear. `--dry-run` shows all of them, in order.

**The steps in `--dry-run`:**

1. A value that is known before running appears ready: a `param`, a constant, a variable of the environment and a calculation with them. A value that only the run gives keeps its name, `${app_version}`. The line that gives this value appears, to explain the name. So does a line with a known value in a block that may not run, such as an `if` with an unknown answer, if a line below the block shows the name: below the block, the plan does not know which value it has. The plan follows the task a second time to know this, only if such a line exists. If a line of the task or function gives the name to a secret, the line of the name shows `***` in place of its value, as `other = ***` before `LOGIN = other`, because the value can be the secret. It sees the name itself and the name in a `${ }`, in a line that gives a secret, a `list … add` to a secret list and a `param` of type secret of a call. Such a `param` shows `${name}` when its word has a known value that is no secret. An `env NAME = …` of a task or function always appears, because it changes the programs, and so does the `NAME = …` of a variable that the top declares. If it takes away a value that comes from the environment of dale, the line ends with `replaces the one from outside`, and never shows that value. The note stays out if the variable is missing or empty there, or has the same value. If only the run knows the new value, the note appears. An `env NAME = …` at the top of the file has no line in the plan, and so no note. Both stay out if the task or a called function declares the name `secret`. dale does not read a file to know a value.
2. A `secret` appears as `${name}`, also inside a longer text. A text or number that the file compares with a secret becomes `***`, as in `if pw is ***`, because it can be the secret.
   - An `env NAME: secret` that is missing or empty is a value that only the run gives, so an `if` about it shows its question. After the steps, one line names all of them: `The real run needs a secret that is missing or empty: GH_TOKEN`. The reason: who reviews a plan often does not have the key of production, and the plan never shows it.
   - Another variable that is missing is still an error, because its value is a part of what the plan shows.
3. An `if` with a known answer shows only the steps that run. In an `and` or `or`, the part that decides is enough. Without the answer, the question as the file writes it, the steps and the `else` appear.
4. A `for` shows the list and the steps once, with the name of the item, because the list can be long. A known and empty list shows nothing. dale still follows each known item, up to 1000 steps for one `for`. So a step that no item gets to does not appear, and a question that comes for one item has `asks`.
5. A function shows the call and its steps. The steps of the block of the call come below `then`, because they run after the function and in the folder around the line. After 20 thousand steps, each function appears only once more in each task, because functions that call others twice double the text.
6. `check` shows the `timeout`, and a command, the `stdin`. `in`, `on error` and `on exit` show their steps. The folder of an `in … run` with steps in its block appears beside the command, as in `npm test   in "web"`, because it applies only to the command and not to the steps. A command whose `on error` can go on to the line below has `continues if it fails`, also if the block has nothing to show, such as one with only `print`. A block that always ends in `fail` or `return` has no such note, because its last line says it.
7. `print`, `quiet` and the `timeout` of a `run` do not appear, because they do not say what changes. A step after a certain `fail` or `return` does not appear either, and so a step after one of these:
   - a call of a function that always ends in `fail`, unless its `on error` goes on;
   - an `if` with an unknown answer whose sides all end, also the `else`;
   - a `for` whose list is known and not empty, if its steps end;
   - a `needs` of a task that surely fails, also in a `parallel`.

   The questions and the tasks of the call follow the same steps. So a question or a `needs` below such a line does not count: nobody has to answer it, and the task appears as `skipped`. If dale cannot know, the step appears. A task whose `needs` surely runs and has a task that surely fails appears as `fails because build fails`, with the first such task, because the run gives it the state `failed` ([3.4](#34-dependencies-and-parallel-tasks)).
8. A question of the start appears beside its task, and another one at its line. `asks` is for a sure question, and `may ask` for one that an `if`, a `for` or a `return` decides ([3.2](#32-the-question)).
9. A `needs` has a line, such as `needs build`, only if a line of its task runs above it, also one that does not appear, such as a `print`, because then the task waits there and not at its start. A task that a certain `return` or `fail` leaves out appears as `skipped`, without steps.
10. **`At the same time`** joins the tasks that the plan lets run at the same time. It comes from the order of the `needs`, and not from the free memory. A `needs` below a line that surely ends its task gives no wait, and its tasks come after the first one that asks for them. Inside it, `after 3` says that the task waits for task 3. A task that two places ask for starts at the first request, so only the wait that applies to all of them counts.

**Format of `--fmt`:** UTF-8, LF, one line break at the end, no space at the end of the line, two spaces per level and 80 columns. A long command gets one option per line, with `\`. A text and a condition do not break. No new name appears.

### 4.3 Outputs

- Standard output: `print` and the standard output of the programs.
- Error output: everything that dale writes and the error output of the programs.
- `print` of a list writes one item per line. Nothing comes in front of the item, because another program can read the output.
- A line that passes through dale can have a carriage return, as in a progress bar. A terminal gets only the text after the last one. A file and a pipe get the whole line, because nothing is written over there. In both, a `print` loses the codes that move the cursor and signs such as the bell. A program that gets the text in its `stdin` gets all of it.
- In an error, dale cuts a line of more than 2000 characters and says how long it was: `(cut, it has 889000 characters)`. The secrets are hidden before the cut. In a question, dale cuts each long value in the same way, and the words around it stay.

### 4.4 The screen

What appears at each moment, and how, is in [The screen](architecture.md#5-the-screen). **The exact text of each output** is the one of the pages [`command`](../website/src/content/docs/reference/command.mdx) and [`confirm`](../website/src/content/docs/reference/confirm.mdx) of the website, because the examples of the website are tests of the tool. Examples are the list of `--help`, the plan of `--dry-run`, the question and the line of each approval of `--confirm`. Four rules apply to who reads the output with a program:

1. **Plain text,** without color or animation: with `--plain`, with `CI`, with `TERM=dumb`, with an empty `TERM` (except on Windows) or when the error output is not a terminal.
2. **Result line:** task, parameters with the name of the file, `done` or `failed`, time, such as `deploy env=production   done   12s`. A text with a space goes in quotes, a list repeats the name, and a `secret` shows `${name}`. If two tasks look the same because of a secret, each one gets a number: `deploy token=${token} (2)`. A failure whose `on error` has only `print`, or a `return` without a value and no other step than `print`, appears after the `done`: `deploy   done, 1 failure ignored: npm test (exit code 1)   12s`. A failure without an exit code says its reason, as in `act (the output of act is too big)`. With several, the line gives the number and the first two. Any other step in the block handles the failure. Such a failure comes before the ignored ones, in the same form: `deploy   done, 1 failure handled: npm test (exit code 1), 1 failure ignored: npm run lint (exit code 1)   12s`. The reason: who reads only the last line of a pipeline must know that a step failed. A task whose need failed has no time, and names the need: `publish   failed   because build failed` ([3.4](#34-dependencies-and-parallel-tasks)). The warning [warn-only-prints] of `--check` is only for `print`, because with it the task goes on. The code is still 0, and there is no warning at that moment, because the program already showed the error.
   - **A skipped step appears too,** because a deploy that did not happen looks like one that worked: `release   done, 1 step skipped: GITHUB_REF is "refs/heads/main", not "main"   3s`. With several, the line gives the number and the first reason: `2 steps skipped, first: …`. What the file compares with a secret is `***` here too, as in the plan of `--dry-run`: `PASS is "${PASS}", not "***"`.
   - It counts each time that an `if` without `else` gives "no", with a `run`, `check`, `spawn`, `download`, `request` or a file change in the block. A block that ends in `fail`, `skip` or `return` does not count.
   - It counts only if the "no" comes from a `name is value`, where the value is not an empty text. In an `and`, the part that decided applies; in an `or`, the first one of this kind. The other questions, such as `is not ""`, `exists` and `contains`, almost always ask if there is work to do.
   - A name of the type `yes or no` or of a choice, such as `@system`, does not count, because the person or the computer already chose. An `if` inside `on error` or `on exit`, which asks what happened, does not count either.
   - **A `return` of a task appears too,** if it leaves out a step below it or an item of a `for`: `release   done, returned at line 5   0.1s`. The reason is the same: a deploy that did not happen looks like one that worked.
   - A long value appears cut, always after dale hides the secrets, because dale would not recognize a piece of a secret.
3. **The failures in parallel come at the end,** before the list of tasks, one after the other and in the order of the file.
   - Each one has the title `Output of npx, from lint`, the output of the program that failed and the error. Without output, the title is `From lint`.
   - Of a long output, only the last 50 lines come, because it already appeared whole when it ran. The one of a `quiet` appears whole when it fails, if it has more than 50 lines.
   - A failure that an `on error` handles does not come at the end, also in an `on exit`. If a step of the `on error` fails, the end has the error and repeats the output that already appeared before the `on error`. It repeats only outputs of programs: the error of an `on exit` in the handled call appears once, before the `on error`. If a Ctrl-C stops the `on error`, the task has no error, so the end does not repeat the output. If a `check` works, the error of an `on exit` in its last try appears just after the `check`.
   - In plain text, a line says the failure at once, if other tasks still run or will start: `lint failed, the other tasks continue`. Without it, a CI stays silent until the end. The live line already shows the failure.
4. **Warnings and problems of the file:** if the tasks of the call have warnings, dale says how many in one line, once: `1 warning in the tasks of this call. To see it, run "dale --check"`. The text of each warning appears only in `--check`.
   - The line comes before the question of the `confirm`, because that is where the person decides. `--dry-run` shows it too. It does not stop the call or change the code.
   - These count: the warnings of the tasks of the call, of the ones that they ask for with `needs`, of their functions and of the lines of the top that they use.
   - An error that does not stop the call ([5.1](#51-form)) has a line of the same form, before the one of the warnings: `1 problem outside the tasks of this call. To see it, run "dale --check"`. It counts all the errors of the file, because the call only goes on if none is in its tasks. `--help` has neither line.
   - The warnings that depend on the computer, such as [warn-program], [warn-file] and [warn-kind], do not count. A [warn-moved] does not count either, because the call shows its whole text. The reason: to look for programs makes a small call slow, and the person cannot always fix what is missing.

### 4.5 Variables that dale reads

| Variable | Effect |
|---|---|
| `NO_COLOR` | no color |
| `CI`, `TERM` | plain text, as in [4.4](#44-the-screen) |
| `LC_ALL`, `LC_CTYPE`, `LANG` | the first one that is not empty says if the terminal uses UTF-8. If it does not, or if all are empty, the symbols become ASCII. Windows reads none of them |
| `GITHUB_ACTIONS=true` | groups in the parallel output |
| `GIT_PREFIX`, `GIT_DIR` | no warning about the pipe ([3.12](#312-what-comes-through-a-pipe)) |
| `DALE_RESOURCES=off` | does not wait for memory or CPU, with at most one task per core. The `lock` still works. Another value is an error |
| `HOME`, `USERPROFILE`, `TMPDIR`, `TMP`, `TEMP`, `XDG_CACHE_HOME`, `LOCALAPPDATA` | `@home`, `@system_temp` and `@system_cache` |
| `PATH`, `PATHEXT` | to look for programs |
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY`, also in lower case | the proxy of `download` and `request`, because in a company the network often works only through it. The environment of the task applies ([3.9](#39-environment-and-path)) |

### 4.6 Built-in values of the system

| Value | Content |
|---|---|
| `@root`, `@home`, `@system_temp`, `@system_cache` | full path, with `/` and without a `/` at the end |
| `@system` | `macos`, `linux`, `windows` |
| `@system_arch` | `amd64`, `arm64`, `x86`, `armv5`, `armv6`, `armv7`, `riscv64`, `loong64`, `ppc64`, `ppc64le`, `s390x`, `mips`, `mipsle`, `mips64`, `mips64le`. It is the one of the machine, and the 32-bit one on a 32-bit system |
| `@system_name` | the `ID` of Linux, or `linux`; `macos`; `windows` |
| `@system_version` | `version`: the `VERSION_ID`, the one of macOS or the one of Windows. `nil` if it does not exist |

### 4.7 Effects and MCP

The effects come from the tree of the file, without running anything. They add up both sides of each `if` and everything that the task reaches through `needs`, functions and `on exit`.

```json
{
  "task": "clean", "line": 12, "needs": [], "params": {}, "confirm": false,
  "effects": {
    "reads": [], "writes": [], "reads_env": [],
    "deletes": [{"path": "dist", "task": "clean", "line": 13}],
    "runs": [{"command": "docker image prune --force", "task": "clean", "line": 14}],
    "requests": [], "unknown": ["docker"]
  }
}
```

- `confirm` is `true` if the task can ask. A path outside the project has `"outside_project": true`. A calculated path appears as a template: `backups/${m}.dump`.
- `requests` lists each `download` and `request`, with method, address, task and line: `{"method": "POST", "address": "https://api.example.com/reports", "task": "report", "line": 9}`. The address hides the same as on the screen ([3.13](#313-network-requests)). The destination of a `download` goes in `writes`, and a `body file`, in `reads`.
- `unknown` lists the programs of `runs`, because dale does not know what they do.
- The MCP only consults: tasks, effects, `--dry-run` and `--check`. It never executes.

## 5. Errors and warnings

### 5.1 Form

```text
tasks.dale:4:17  error: imge does not exist

  run docker push ${imge}
                  ^^^^^^^
  Cause: …
  did you mean: ${image}
```

1. An error of the call has no place: `error: …`.
2. `Cause:`, `Next:` and `did you mean:` appear only if they add something. `Next:` says the next step when there is no name to suggest. The suggestion by similarity uses the closest name. A suggestion uses only what the version in use has, because the person will write what they read. A suggestion of a whole line is accepted in the place of the error. A … at its end stands for the words of the line that stay, as in `run npm …`. A name of a value in a text or in a command has its `${ }`. The closest name starts with the same letter or has one wrong letter, and it has the same numbers, because `uninstall` is no wrong `install` and `v1` is no wrong `v2`. There is no suggestion if dale cannot tell what the person meant, if the line is too long to show whole, or if the line would change another value, because a person can run it without reading it again. **Every error helps a person and an AI to take the right next step.**
3. The column is the one of the wrong piece. In `name = …`, it is the one of the value. In an error of JSON, it is the one of the word `json`.
4. **Command that fails:** only one line, and the cause if the command is only the name of a task. In a function, with `${ }` in the command or in the `in`, the long form: the line of the command, one line per call (the closest first), the values used and the folder.
5. In the long form, a text goes in quotes, an option and a number go without, and a list goes as `["a", "b"]`.
6. The `id` does not appear on the screen. It is for the code and the tests.
7. **An error that says only that a task or a function is unfinished or has something left over stops `--check` and the calls that reach it, and no other call.** So a person can take out a line of one task to try something, and the other tasks still run.
   - These are: a block without a step [empty-block], a value that nothing uses [never-used], an answer that nothing uses [result-unused], a step that never runs [never-runs], an `on exit` without a step below it [on-exit-last] and a function that can end without a return [no-return]. The mark `onlyItsTask` of the table says it.
   - A call reaches its task, the tasks of each `needs`, also of one that it may not run, and the functions that they call.
   - Every other error stops each call, because it makes the file itself uncertain, or because it is a mistake and nothing says that the person is not done: a wrong word, a name that is taken twice, a cycle, a wrong type or a value that does not exist.
8. **A missing person** has its own line, `Question`, and its `Next` goes through the person. With several questions, there is one `Question` for each: `Question of migrate: Changes the database`.
9. **A right file gets no warning,** because a person who sees false warnings stops reading the right ones. dale never guesses from a part of a name: a known name, such as `GITHUB_TOKEN`, comes from an exact table with the source of each one. If only the run knows whether a line is wrong, there is no warning.
10. **An error in a statement that touches a secret shows no part of its line.** It has no excerpt, no `Next:` and no `did you mean:`, and it ends with `Note: the line is not shown, because it names a secret`. The rule and its reason are in [2.5](#25-secret), item 10.

```text
error: publish needs a person to confirm it
  Cause: there is no terminal to ask
  Question: Updates the live site
  Next: show the person "dale publish --dry-run".
        If they agree, run "dale publish --confirm"
```

### 5.2 Table

The text, the cause, the suggestion and the code of each error and warning are in [table.go](../internal/diagnostic/table.go). The `id` of each one is in [id.go](../internal/diagnostic/id.go), in groups by subject. If the cause depends on the case, the code that gives the error chooses it.

## 6. A word used before its version

1. The parser reads the whole language since 0.1, except `download`, `request` and `response`. For them, it only says the version, and skips the line with its block, to give only one error. A single table in the code says the version of each form, with the same data as [versions.mjs](../website/src/versions.mjs).
2. A form of a version that did not come yet is an error [too-early], with line and column. The **form** is what counts, such as `x = json …`. The word is already reserved since 0.1, because then a new version never breaks a file.
3. A built-in value that did not come yet is an error [too-early] too. `home` without `@` is [no-value], and the cause says the version of `@home`. No name has to stay reserved for it, because only dale creates names with `@`.
4. `default nil` in `program … path` comes with `nil`.

## 7. What the language does not have

Three refusals are next to their rule: the single quotes in [1.2](#12-signs), a command at the top of the file in [1.5](#15-place-of-each-step) and to stop a task because of a lack of memory in [3.4](#34-dependencies-and-parallel-tasks).

| Does not exist | Why |
|---|---|
| `\|`, `&&`, `>` and a shell underneath | a pipe hides the failure of the first program. `stdin`, `stdout file` and the actions of `text` cover the cases. The pipe into dale exists: `@pipe` |
| `max parallel`, or another limit of tasks | the right number changes from machine to machine, and dale measures |
| `try`, `optional`, `continue`, `on success` | `on error`, `fail` and `skip` already say everything |
| `while` | a loop without a limit may never end. `check` waits, and `for` counts |
| YAML and TOML | almost every program gives JSON with an option, such as `-o json` |
| errors in JSON | the text of the error already has a place, a cause and a suggestion, for a person and for an AI |
| to skip by itself what did not change, and a cache | it needs to know all the inputs of a program. A task with git solves it |
| to read the `.env` without a request, or through a line in the file | a forgotten `.env` changes the task and nobody sees it, and the right file changes with the environment |
| `check` on a value, and values shared between parallel tasks | the value does not change between two tries, and to share brings errors that appear only sometimes |
| `retry` in a `run`, and a new try that nobody asked for | dale does not know if the failure of a program goes away by itself, or if to repeat changes something twice. `check` repeats a command |
| cookies, custom certificates and a login in steps in a `request` | they need to keep state between requests or many options. `run curl` covers these cases |
| to write the response of a `request` to a file, or to read its bytes | a value of dale is text. `download` writes the file, also with `method POST` |
| `private` | dale already closes a file that has a secret |
| the distribution inside `@system` | `if @system is linux` would stop being true on an Ubuntu. For the distribution there is `@system_name` |
| ranges such as `^1.2` and `~1.2` | they are hard to read. `>= 1.2` and `< 2` say the same |
| options in `--fmt` | only one format ends the discussion about style |
