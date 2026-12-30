/// <reference types="tree-sitter-cli/dsl" />
// The grammar accepts more than dale does, because an editor also shows a file that is half written.
// The exact rule is docs/language.md, section 1, and `dale --check` finds the errors.

// The words that no value can have as its name, as in starters of internal/language/syntax/names.go.
// A task, an option, a field and an environment variable can have them.
const RESERVED = [
  'include', 'task', 'function', 'lock', 'help', 'param', 'needs', 'run', 'quiet', 'in', 'check', 'spawn', 'wait',
  'if', 'else', 'for', 'on', 'print', 'confirm', 'fail', 'skip', 'return', 'stdin', 'stdout', 'timeout', 'interval',
  'download', 'request', 'response', 'retry', 'query', 'header', 'body', 'method', 'sha256', 'executable', 'is', 'not',
  'and', 'or', 'default', 'now', 'number', 'secret', 'true', 'false', 'null', 'file', 'folder', 'text', 'list', 'json',
  'version', 'program', 'env',
]

const PLAIN = '[^\\s"\'$\\\\|&;<>*?`{}]'

// The last entry can have the } on its line, as in { print "on" }.
const fields = ($, entry) => seq('{', repeat(choice('\n', seq(entry, '\n'))), optional(entry), '}')

module.exports = grammar({
  name: 'dale',

  word: ($) => $.identifier,

  extras: ($) => [/[ \t\r]/, $.comment, $.line_join],

  // After the } of an if, only the first word below says whether a line break ends the if or goes on to its else.
  conflicts: ($) => [[$.if]],

  // An inline word gives its place to the name that uses it, so a task_name has no identifier inside.
  inline: ($) => [$._word, $._field_word],

  rules: {
    file: ($) => seq(repeat(choice('\n', seq($._item, '\n'))), optional($._item)),

    _item: ($) => choice($.include, $.task, $.function, $._statement),

    comment: () => token(prec(-1, /#[^\n]*/)),
    line_join: () => token(seq('\\', /\r?\n/)),

    include: ($) => seq('include', $.string),
    task: ($) =>
      seq('task', field('name', alias($._word, $.task_name)),
        optional(seq('lock', field('lock', alias($._word, $.lock_name)))),
        field('body', $.block)),
    function: ($) => seq('function', field('name', alias($._word, $.task_name)), field('body', $.block)),

    block: ($) => fields($, $._statement),

    _statement: ($) =>
      choice(
        $.help, $.param, $.needs, $.env, $.assignment, $.command, $.in_block, $.check, $.spawn, $.if, $.for, $.on,
        $.print, $.confirm, $.fail, $.return, $.wait, $.skip, $.stdin, $.stdout, $.timeout, $.interval, $.spawn_name,
        $.download, $.request_step, $.query, $.header, $.body, $.method_line, $.sha256, $.executable, $.retry, $.change,
      ),

    help: ($) => seq('help', $._text),
    param: ($) => seq('param', field('name', $._new_name), ':', $._type, optional($._first_value)),
    _first_value: ($) => seq('=', choice($._expression, $._loose_option)),
    needs: ($) =>
      seq('needs', choice(repeat1($._call_part), seq('parallel', alias($.calls, $.block)))),
    calls: ($) => fields($, repeat1($._call_part)),
    _call_part: ($) => choice(alias($._word, $.task_name), $.call_value),
    call_value: ($) => seq(field('name', alias($._word, $.identifier)), token.immediate('='), optional($.call_word)),
    // The word comes right after the "=".
    call_word: ($) =>
      prec.right(seq($._next_part, repeat($._next_part))),

    env: ($) =>
      seq('env', field('name', alias($._word, $.env_name)),
        choice(
          seq(':', $._type, optional($._first_value)),
          seq('=', $._answer),
          seq(alias(choice('prepend', 'append', 'remove'), $.action), $._expression),
        )),

    assignment: ($) =>
      seq(field('name', $._new_name), optional(seq(':', $._type)), '=', choice($._answer, $.new_folder)),
    _answer: ($) => choice($._expression, $.command, $.request_step, $._loose_option),
    new_folder: ($) => seq(alias('folder', $.action), alias('temporary', $.action)),

    _new_name: ($) => choice($.identifier, alias('name', $.identifier), $.built_in),

    _type: ($) => choice($.type, $.yes_or_no, $.choice),
    type: () => seq(optional(seq('list', 'of')), choice('text', 'number', 'version', 'secret', 'json')),
    yes_or_no: ($) => seq(optional(seq(alias('list', $.type), alias('of', $.type))), alias('yes', $.option), 'or', alias('no', $.option)),
    choice: ($) => seq($._option, repeat1(seq('or', $._option))),
    // The quotes of an option change nothing.
    _option: ($) =>
      choice(alias($._word, $.option), alias($.number, $.option), alias($.version, $.option), alias($.duration, $.option), $._loose_option, $.string),
    _loose_option: ($) => alias($.option_word, $.option),

    command: ($) =>
      seq(optional(seq('in', $._operand)), optional('quiet'), 'run', $.words, optional($.block)),
    in_block: ($) => seq('in', $._operand, $.block),
    // "check request GET …" is also only words here, and highlights.scm gives them their colors.
    check: ($) => seq('check', $.words, $.block),
    spawn: ($) => seq('spawn', $.block),
    spawn_name: ($) => seq('name', $._text),

    words: ($) => repeat1($.command_word),
    command_word: ($) => prec.right(seq($._first_part, repeat($._next_part))),
    _first_part: ($) =>
      choice(alias(token(prec(-1, new RegExp(PLAIN.replace('[^', '[^#') + PLAIN + '*'))), $.plain), $.string, $.long_string, $.interpolation),
    _next_part: ($) =>
      choice(
        alias(token.immediate(new RegExp(PLAIN + '+')), $.plain),
        alias(token.immediate('$'), $.plain),
        alias($._next_string, $.string),
        alias($._next_interpolation, $.interpolation),
      ),

    if: ($) =>
      seq('if', $._expression, $.block, repeat(seq($._else, 'if', $._expression, $.block)), optional(seq($._else, $.block))),
    // The else can be in a line below the }, also after empty lines and comments.
    _else: () => seq(repeat('\n'), 'else'),
    for: ($) => seq('for', field('name', $._new_name), 'in', $._expression, optional(seq('to', $._expression)), $.block),
    on: ($) => seq('on', choice('error', 'exit'), $.block),

    print: ($) => seq(alias('print', $.action), $._expression),
    confirm: ($) => seq('confirm', $._text),
    fail: ($) => seq('fail', $._text),
    return: ($) => prec.right(seq('return', optional($._expression))),
    wait: () => 'wait',
    skip: () => 'skip',
    stdin: ($) => seq('stdin', choice(seq(alias('file', $.action), $._operand), $._value)),
    stdout: ($) => seq('stdout', alias('file', $.action), $._operand),
    timeout: ($) => seq('timeout', $.duration),
    interval: ($) => seq('interval', $.duration),

    download: ($) => seq('download', $._operand, 'to', $._operand, optional($.block)),
    ask: ($) => seq('request', alias($._word, $.option), $._operand),
    request_step: ($) => seq($.ask, optional($.block)),
    query: ($) => seq('query', $.json_fields),
    header: ($) => seq('header', alias($.header_fields, $.json_fields)),
    header_fields: ($) => fields($, alias($.header_field, $.json_field)),
    header_field: ($) => seq(field('name', alias(/[\w!$%&*+.^`|~-]+/, $.field_name)), '=', $._value),
    body: ($) =>
      seq('body', choice(
        seq(alias(choice('json', 'form'), $.action), $.json_fields),
        seq(alias('file', $.action), $._operand),
        alias('form', $.identifier),
        $._value,
      )),
    method_line: ($) => seq('method', alias($._word, $.option)),
    sha256: ($) => seq('sha256', $._operand),
    executable: () => 'executable',
    retry: ($) => seq('retry', $.number),

    change: ($) =>
      choice(
        seq(alias(choice('file', 'folder'), $.action), $._path,
          choice(
            seq(alias(choice('write', 'append'), $.action), $._value),
            seq(alias(choice('copy', 'move'), $.action), alias('to', $.action), $._operand),
            alias('delete', $.delete),
            alias('create', $.action),
          )),
        seq(alias('list', $.action), $._reference, alias('add', $.action), $._value),
        seq($._json_source,
          choice(
            seq(alias('set', $.action), $._text, alias('to', $.action), $._value),
            seq(alias('add', $.action), $._value, alias('to', $.action), $._text),
            seq(alias('remove', $.action), $._text),
          )),
      ),

    _expression: ($) =>
      choice($._value, $.calculation, $.comparison, $.logic, $.not, $.group, $.conditional, $.question, $.new_json),

    conditional: ($) => prec.right(1, seq($._value, 'if', $._expression, 'else', $._value)),
    logic: ($) => prec.left(2, seq($._expression, choice('and', 'or'), $._expression)),
    not: ($) => prec(3, seq('not', $._expression)),
    comparison: ($) =>
      prec.left(4, seq($._expression, choice(seq('is', optional('not')), '<', '<=', '>', '>='), $._compared)),
    _compared: ($) =>
      choice($._text, $.number, $.version, $.constant, $.list, $.built_in, alias($._word, $.option), $._loose_option),
    calculation: ($) =>
      prec.left(5, seq($._value, alias(choice('+', '-', '*', '/', '%', '^'), $.operator), $._value)),
    // Inside ( ), a line can also end before or after an and or an or.
    group: ($) =>
      seq('(', repeat('\n'), $._expression,
        repeat(choice(
          seq(repeat1('\n'), choice('and', 'or'), repeat('\n'), $._expression),
          seq(choice('and', 'or'), repeat1('\n'), $._expression),
        )),
        repeat('\n'), ')'),

    // An action that gives a value.
    question: ($) =>
      prec.right(6, choice(
        seq(alias('file', $.action), $._path, alias(choice('exists', 'size', 'sha256', 'read'), $.action)),
        seq(alias('folder', $.action), $._path,
          choice(alias(choice('exists', 'list'), $.action), seq(alias('glob', $.action), $._operand))),
        seq(alias('text', $.action), $._reference, $._text_action),
        seq(alias('list', $.action), $._reference,
          choice(
            alias(choice('size', 'sort'), $.action),
            seq(alias(choice('item', 'join', 'contains'), $.action), $._value),
          )),
        seq($._json_source,
          choice(seq(alias('get', $.action), $._text), seq(alias('keys', $.action), optional($._text))),
          optional(seq(alias('where', $.action), $._expression)),
          optional($._default)),
        seq(alias('version', $.action), $._reference, $._version_action),
        seq(alias('program', $.action), $.command_word,
          choice(alias('exists', $.action), seq(alias('path', $.action), optional($._default)))),
        seq('env', alias($._word, $.env_name),
          choice(alias('exists', $.action), seq(alias('contains', $.action), $._operand))),
        seq(alias('response', $.action), $._reference,
          choice(
            alias(choice('status', 'json', 'text'), $.action),
            seq(alias('header', $.action), $._text, optional($._default)),
          )),
        seq(alias('now', $.action), $._text),
      )),
    _json_source: ($) =>
      seq(alias('json', $.action), choice(seq(alias('file', $.action), $._operand), $._reference)),
    _text_action: ($) =>
      choice(
        alias(choice('lines', 'upper', 'lower', 'trim', 'floor'), $.action),
        seq(alias(choice('contains', 'split'), $.action), $._operand),
        seq(alias(choice('find', 'extract', 'matches'), $.action), choice($.pattern, $._operand)),
        seq(alias('replace', $.action), choice($.pattern, $._operand), alias('with', $.action), $._operand),
        seq(alias('pad', $.action), alias(choice('left', 'right'), $.action), $._value, alias('with', $.action), $._text),
      ),
    _version_action: ($) =>
      prec.right(choice(
        seq(alias('bump', $.action), alias(choice('major', 'minor', 'patch', 'prerelease', 'release'), $.action),
          optional(seq(alias('with', $.action), $._text))),
        seq(alias('latest', $.action), optional(seq(alias('with', $.action), alias('prerelease', $.action))),
          optional($._default)),
        alias(choice('major', 'minor', 'patch', 'prerelease'), $.action),
      )),
    _default: ($) => seq('default', $._value),

    new_json: ($) => seq(alias('json', $.action), $.json_fields),
    json_fields: ($) => fields($, $.json_field),
    json_field: ($) =>
      seq(field('name', choice(alias($._field_word, $.field_name), alias($.string, $.field_name))),
        choice(seq('=', $._value), $.json_fields)),
    _field_word: ($) => choice($._word, 'yes', 'no', 'nil'),

    _value: ($) => choice($._text, $.number, $.version, $.constant, $.list, $._reference),
    // The items can be on several lines, with a comma after the last one.
    list: ($) => seq('[', repeat(choice('\n', ',', $._value)), ']'),
    constant: () => choice('yes', 'no', 'nil'),
    _operand: ($) => choice($._text, $._reference),
    _path: ($) => choice($._operand, alias('temporary', $.identifier)),
    _reference: ($) => choice($.identifier, $.built_in),
    built_in: () => /@[A-Za-z_][A-Za-z0-9_-]*/,

    _text: ($) => choice($.string, $.long_string),
    string: ($) => seq('"', repeat($._string_part), token.immediate('"')),
    _next_string: ($) => seq(token.immediate('"'), repeat($._string_part), token.immediate('"')),
    _string_part: ($) =>
      choice(token.immediate(prec(1, /[^"\\$\n]+/)), token.immediate('$'), $.escape, alias($._next_interpolation, $.interpolation)),
    long_string: ($) =>
      seq('"""',
        repeat(choice(
          token.immediate(prec(1, /[^"\\$]+/)), token.immediate('$'), token.immediate(/""?/), $.escape,
          alias($._next_interpolation, $.interpolation),
        )),
        // The last three quotes close the text, and the ones before them are text.
        alias(token.immediate(/"""+/), '"""')),
    escape: () => token.immediate(/\\[^\n]/),
    interpolation: ($) => seq('${', $._inside),
    _next_interpolation: ($) => seq(token.immediate('${'), $._inside),
    _inside: ($) => seq(choice(alias($._word, $.identifier), $.built_in), optional('...'), '}'),
    pattern: () => token(seq('/', repeat1(choice(/[^\/\\\n]/, /\\[^\n]/)), '/', /[a-z]*/)),

    number: () => /\d+/,
    duration: () => /\d+(ms|s|m|h)/,
    version: () =>
      token(choice(
        /v?\d+(\.\d+)+(\.x)?(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?/,
        /\d+\.x/,
        /\d+[-+][0-9A-Za-z.-]+/,
      )),
    // An option that has no other reading, such as t3.micro or 2xlarge. It comes last, because the first rule wins a tie.
    option_word: () => /[A-Za-z_][\w-]*(\.[\w-]+)+|\d+[A-Za-z_][\w-]*(\.[\w-]+)*/,

    _word: ($) => choice($.identifier, ...RESERVED.map((word) => alias(word, $.identifier))),
    identifier: () => /[A-Za-z_][A-Za-z0-9_-]*/,
  },
})
