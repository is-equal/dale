; The colors have the same roles as in the VS Code extension: editors/vscode/CONTRIBUTING.md.
; A later pattern wins over an earlier one. With two names, the last one wins if the theme has it.

(comment) @comment
(identifier) @variable
(built_in) @constant @constant.builtin
(env_name) @variable

(string) @string
(long_string) @string
(pattern) @string.regex
(escape) @string.escape
(number) @number
(version) @number
(duration) @number
(constant) @constant
(option) @constant
(lock_name) @constant
(field_name) @property

(task_name) @function
(type) @type
(action) @function @function.builtin
(delete) @function @function.builtin
(operator) @operator

[
  "include"
  "task"
  "function"
  "help"
  "param"
  "env"
  "lock"
  "needs"
  "parallel"
  "in"
  "quiet"
  "run"
  "check"
  "spawn"
  "name"
  "if"
  "else"
  "for"
  "to"
  "on"
  "error"
  "exit"
  "confirm"
  "fail"
  "return"
  "stdin"
  "stdout"
  "timeout"
  "interval"
  "download"
  "request"
  "query"
  "header"
  "body"
  "method"
  "sha256"
  "retry"
  "is"
  "not"
  "and"
  "or"
  "default"
  (wait)
  (skip)
  (executable)
] @keyword

["=" "<" "<=" ">" ">=" "..."] @operator
["{" "}" "[" "]" "(" ")"] @punctuation.bracket
[":" ","] @punctuation.delimiter

(interpolation ["${" "}"] @punctuation.special)
(interpolation (identifier) @variable)
(interpolation (built_in) @constant @constant.builtin)

(check
  (words . (command_word (plain) @keyword) . (command_word (plain) @constant))
  (#eq? @keyword "request"))
