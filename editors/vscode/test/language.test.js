const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const { readLines } = require('../src/line')
const { builtIns } = require('../src/built-ins')
const { words, wordAt } = require('../src/words')
const snippets = require('../snippets/dale.json')
const configuration = require('../language-configuration.json')

const WEBSITE = path.join(__dirname, '../../../website')
// The engine of the colors comes from the packages of the website. This folder has no package.
const ENGINE = path.join(WEBSITE, 'node_modules/@shikijs')
const withoutEngine = fs.existsSync(ENGINE) ? false : 'install the packages of website/ to test the colors'

test('each word has the explanation of its reference page', () => {
  for (const { page, says } of words.filter(({ isPart }) => !isPart)) {
    const text = fs.readFileSync(path.join(WEBSITE, `src/content/docs/reference/${page}.mdx`), 'utf8')
    assert.equal(says, JSON.parse(text.match(/^description: (.+)$/m)[1]), page)
  }
})

test('each word finds its own explanation', () => {
  const lines = {
    'needs parallel {': 'needs-parallel',
    '  env PORT: text': 'env-input',
    '  env PORT = "1"': 'env-define',
    'env PATH prepend "tools"': 'env-path',
    'env PATH remove "tools"': 'env-path',
    '  in "web" quiet run ls': 'in-run',
    '  in folder {': 'in',
    '  file "a" copy to "b"': 'file-copy',
    '  text all lines': 'text-lines',
    '  interval 1s': 'check',
    '  timeout 1m': 'run',
    '    name "docs"': 'spawn',
    '    skip': 'skip',
  }
  for (const [text, page] of Object.entries(lines)) {
    const [line] = readLines(text)
    assert.equal(wordAt(line, text.search(/\S/) + 1)?.page, page, text)
  }
})

test('each word of a calculation or of a list finds its own explanation, but not in a command', () => {
  const lines = {
    '  next = last |+ 1': 'math',
    '  half = 8 |/ 2': 'math',
    '  last: num|ber = run ./last': 'number-value',
    '  param last: num|ber = 1': 'number',
    '  names = list apps jo|in ", "': 'list-join',
    '  major = list parts it|em 1': 'list-item',
    '  apps = text csv spl|it ","': 'text-split',
    '  whole = text load flo|or': 'text-floor',
    '  tag = text build pad left 4 wi|th "0"': 'text-pad',
    '  name = text app pad ri|ght 12 with " "': 'text-pad',
    '  app = text part tr|im': 'text-trim',
    '  x = run expr 1 |+ 1': undefined,
    '  x = "a |+ b"': undefined,
    '  port|-1 = 2': undefined,
  }
  for (const [marked, page] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.page, page, marked)
  }
})

test('a sign has the explanation of the form that it belongs to', () => {
  const lines = {
    '  param target: staging or production |= staging': 'default',
    '  env PORT: number |= 8080': 'env-input',
    '  env MODE |= "test"': 'env-define',
    '  image |= "my-app"': 'equals',
    '  last: number |= run ./last': 'number-value',
    '  needs build env|=staging': 'needs-value',
    '  needs build a=1 target|=${target}': 'needs-value',
    '  run docker push $|{image}': 'value',
    '  print "Hello, $|{name}"': 'value',
    '  run ls ${files|...}': 'list-value',
    '  run ls \\$|{files}': undefined,
    '  run ls ./x # see $|{files}': undefined,
    '  x = text all find /$|{word}/i': 'value',
    '  run ./build env|=staging': undefined,
  }
  for (const [marked, page] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.page, page, marked)
  }
})

test('else if is one word, and an if or an else alone keeps its own explanation', () => {
  const lines = {
    '} el|se if env is staging {': 'else if',
    '} else i|f env is staging {': 'else if',
    '} el|se {': 'else',
    '  i|f watch {': 'if',
    'mode = "dev" if watch el|se "build"': 'value if … else',
    '  run ./x el|se if y': undefined,
  }
  for (const [marked, title] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.title, title, marked)
  }
})

test('the size of pad can be the name of a value', () => {
  const text = '  tag = text build pad left size with "0"'
  const [line] = readLines(text)
  assert.equal(wordAt(line, text.indexOf('with'))?.page, 'text-pad')
})

test('an editor closes a parenthesis, because a condition groups with it', () => {
  assert.ok(configuration.brackets.some(([open]) => open === '('))
  assert.ok(configuration.autoClosingPairs.some(({ open, close }) => open === '(' && close === ')'))
})

test('secret has an explanation only as the type of a param or an env', () => {
  const lines = {
    '  env TOKEN: sec|ret': 'secret',
    'param password: sec|ret': 'secret',
    '  param tokens: list of sec|ret': 'secret',
    '  param tokens: li|st of secret': 'list-of',
    '  sec|ret = "x"': undefined,
    '  print sec|ret': undefined,
    '  run vault sec|ret': undefined,
  }
  for (const [marked, page] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.page, page, marked)
  }
})

test('each word of the reference has an explanation', () => {
  const general = ['index', 'cheat-sheet', 'command', 'rules']
  const explained = [...general, ...words.map(({ page }) => page), ...Object.keys(builtIns).map((name) => name.slice(1).replace('_', '-'))]
  const pages = fs.readdirSync(path.join(WEBSITE, 'src/content/docs/reference')).map((file) => path.parse(file).name)
  assert.deepEqual(pages.filter((page) => !explained.includes(page)), [])
})

test('each word of dale is in a snippet', () => {
  const offered = new Set()
  for (const line of Object.values(snippets).flatMap(writtenForms).flatMap(readLines)) {
    for (let character = 0; character < line.text.length; character++) offered.add(wordAt(line, character)?.page)
  }
  assert.deepEqual(words.map(({ page }) => page).filter((page) => !offered.has(page)), [])
})

test('a snippet has the format of dale: two spaces for each level and at most 80 columns', () => {
  for (const [name, snippet] of Object.entries(snippets)) {
    for (const text of writtenForms(snippet)) {
      let depth = 0
      for (const line of text.split('\n')) {
        if (/^\s*\}/.test(line)) depth--
        assert.ok(line.length <= 80, name)
        if (line.trim()) assert.equal(line.match(/^\s*/)[0], '  '.repeat(depth), name)
        if (/\{$/.test(line)) depth++
      }
      assert.equal(depth, 0, name)
    }
  }
})

test('no two snippets start with the same words, and each has a description', () => {
  const prefixes = Object.values(snippets).map(({ prefix }) => prefix)
  assert.equal(new Set(prefixes).size, prefixes.length)
  for (const [name, { description }] of Object.entries(snippets)) assert.ok(description, name)
})

test('a name with - or _ is one word', () => {
  const pattern = new RegExp(configuration.wordPattern, 'g')
  assert.deepEqual('run build-api image_name 8080'.match(pattern), ['run', 'build-api', 'image_name', '8080'])
})

test('a step in a block on one line finds the explanation that it has on its own line', () => {
  const lines = {
    '  if watch { pr|int "on" }': 'print',
    '  i|f watch { print "on" }': 'if',
    '  if watch { run ls } el|se { run cat }': 'else',
    '  run a { time|out 5m }': 'run',
    '  run a { on er|ror { fail "no" } }': 'on-error',
    '  run a { on error { fa|il "no" } }': 'fail',
    '  for x in all { sk|ip }': 'skip',
    'task a { hel|p "x" }': 'help',
    '  if watch { run ls pr|int }': undefined,
    '  if watch { x |= "{ print }" }': 'equals',
  }
  for (const [marked, page] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.page, page, marked)
  }
})

test('a step in a block on one line has the colors that it has on its own line', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const colored = (text) =>
    tokenize(text)
      .flat()
      .filter(({ scopes, text: piece }) => scopes.length > 1 && !/^[\s{}]*$/.test(piece))
      .map(({ text: piece, scopes }) => `${piece.trim()} ${scopes.at(-1)}`)
  const pairs = {
    'if watch { print "on" } # c': 'if watch {\nprint "on"\n} # c',
    'if a { run ls ${b} } else { fail "no" }': 'if a {\nrun ls ${b}\n} else {\nfail "no"\n}',
    'if a { x = "b" }': 'if a {\nx = "b"\n}',
    'for x in all { skip }': 'for x in all {\nskip\n}',
    'run a { timeout 5m }': 'run a {\ntimeout 5m\n}',
    'run a { on error { print @output } }': 'run a {\non error {\nprint @output\n}\n}',
    'check curl a { timeout 1m }': 'check curl a {\ntimeout 1m\n}',
    'needs parallel { build to=b }': 'needs parallel {\nbuild to=b\n}',
    'task a { needs b }': 'task a {\nneeds b\n}',
    'task a { param x: b or c }': 'task a {\nparam x: b or c\n}',
    'x = json { a = 1 }': 'x = json {\na = 1\n}',
  }
  for (const [short, long] of Object.entries(pairs)) assert.deepEqual(colored(`${short}\nrun last`), colored(`${long}\nrun last`), short)
})

test('a line that opens a block makes the next line move in, and a comment does not', () => {
  const pattern = new RegExp(configuration.indentationRules.increaseIndentPattern)
  assert.match('  run docker build --label "#1" {', pattern)
  assert.match('  if ( # why', pattern)
  assert.match('  names = [', pattern)
  assert.doesNotMatch('  # like this {', pattern)
  assert.doesNotMatch('  if (a and b) or c', pattern)
})

test('a half-typed run or an open needs parallel does not color the next task', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  for (const open of ['  run', '  run ', '  check ', '  needs parallel {']) {
    const [, , next] = tokenize(`task a {\n${open}\ntask b {\n`)
    assert.ok(next.some(({ text, scopes }) => text === 'task' && scopes.includes('storage.type.dale')), open)
  }
})

test('a line of a command that ends with \\ goes on in the next line', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const [, next] = tokenize('run docker build \\\n  if text\n')
  assert.ok(next.every(({ scopes }) => scopes.length === 1))
})

test('a sign has the color of an operator only in a calculation after name = or before a comparison', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const signs = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.includes('keyword.operator.arithmetic.dale'))
      .map(({ text }) => text)
  for (const sign of ['+', '-', '*', '/', '%', '^']) {
    assert.deepEqual(signs(`  next = last_one ${sign} 1`), [sign])
    assert.deepEqual(signs(`  half = 8 ${sign} other`), [sign])
    assert.deepEqual(signs(`  if used ${sign} 10 > limit {`), [sign])
  }
  const others = [
    '  x = run expr 1 + 1',
    '  x = run - 1',
    '  x = in "web" run ls / 1',
    '  run ls -l / + 1',
    '  x = "1 + 1"',
    '  x = file "a - b" read',
    '  x = port-1',
    '  # x = 1 + 1',
    '  run expr 1 + 1 > limit',
    '  print "a" + 1',
  ]
  for (const line of others) assert.deepEqual(signs(line), [], line)
})

test('name: number =, item, join, split, trim, floor and pad have the colors of their role', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text === word)?.scopes.at(-1)
  const read = '  last: number = run ./last number'
  assert.equal(scopeOf(read, 'last'), 'variable.parameter.dale')
  assert.equal(scopeOf(read, 'number'), 'support.type.dale')
  assert.equal(scopeOf(read, '='), 'keyword.operator.assignment.dale')
  assert.equal(scopeOf(read, 'run'), 'keyword.control.dale')
  assert.equal(scopeOf('  names = list apps join ", "', 'join'), 'support.function.dale')
  assert.equal(scopeOf('  major: number = list parts item 1', 'item'), 'support.function.dale')
  assert.equal(scopeOf('  major: number = list parts item 1', '1'), 'constant.numeric.dale')
  assert.equal(scopeOf('  one = list parts item position', 'position'), 'variable.parameter.dale')
  assert.equal(scopeOf('  apps = text csv split ","', 'split'), 'support.function.dale')
  assert.equal(scopeOf('  whole = text load floor', 'floor'), 'support.function.dale')
  assert.equal(scopeOf('  app = text part trim', 'trim'), 'support.function.dale')
  for (const side of ['left', 'right']) {
    const padded = `  tag = text build pad ${side} 4 with "0"`
    for (const word of ['pad', side, 'with']) assert.equal(scopeOf(padded, word), 'support.function.dale')
    assert.equal(scopeOf(padded, '4'), 'constant.numeric.dale')
  }
  assert.equal(scopeOf('  next: number = text tag floor', 'floor'), 'support.function.dale')
  assert.equal(scopeOf('  next = last + 1', 'last'), 'variable.parameter.dale')
  assert.equal(scopeOf('  next = 7 + last', '7'), 'constant.numeric.dale')
})

test('a pattern between slashes has one color, with its letters, and only after an action that takes a pattern', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const patterns = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.includes('string.regexp.dale'))
      .map(({ text }) => text)
      .join('')
  assert.equal(patterns('  code = text source extract /code = ([0-9]+)/m'), '/code = ([0-9]+)/m')
  assert.equal(patterns('  if text name matches /^v[0-9]+/ {'), '/^v[0-9]+/')
  assert.equal(patterns('  x = text page replace /a\\/b/g with "c"'), '/a\\/b/g')
  assert.equal(patterns('  half = 8 / 2'), '')
  assert.equal(patterns('  run grep /etc/hosts'), '')
})

test('the words after a pattern keep their color', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text === word)?.scopes.at(-1)
  assert.equal(scopeOf('  if text log find /^ERROR/ is not [] {', 'is not'), 'keyword.control.dale')
  assert.equal(scopeOf('  if text a matches /b/ and text c contains "d" {', 'contains'), 'support.function.dale')
})

test('single quotes have the color of an error', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const wrong = (line) => tokenize(line)[0].some(({ scopes }) => scopes.at(-1).startsWith('invalid.'))
  assert.ok(wrong("  name = 'my-app'"))
  assert.ok(wrong("  run docker ps --format '{{.Names}}'"))
  assert.ok(!wrong('  print "it\'s ready"'))
  assert.ok(!wrong("  # it's ready"))
  const [, next] = tokenize("  run echo it's\n  print name")
  assert.ok(next.some(({ text, scopes }) => text === 'print' && scopes.includes('support.function.dale')))
})

test('a version, a call of a task, a program, stdin file and a choice named run have the colors of their role', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text === word)?.scopes.at(-1)
  const action = 'support.function.dale'
  const choice = 'variable.other.enummember.dale'
  const number = 'constant.numeric.dale'
  const lines = [
    ['  last = version tags latest default v0.0.0', { default: 'keyword.control.dale', 'v0.0.0': number }],
    ['  where = program node path default nil', { path: action, default: 'keyword.control.dale', nil: choice }],
    ['  json data set "b" to default', { default: 'variable.parameter.dale' }],
    ['  param last: version = 1.2.3-rc.1+build.5', { '1.2.3-rc.1+build.5': number }],
    ['  x = v1', { v1: 'variable.parameter.dale' }],
    ['  needs build port=3 tag=v1.2.0 to=dist/app', { build: 'entity.name.function.dale', 3: number, 'v1.2.0': number, 'dist/app': choice }],
    ['  needs build to=${dir}/app env=staging', { '/app': choice, staging: choice }],
    ['  if program ./tools/x exists {', { program: action, exists: action }],
    ['  if program "my tool" exists {', { program: action, exists: action, 'my tool': 'string.quoted.double.dale' }],
    ['    stdin file dump', { file: action, dump: 'variable.parameter.dale' }],
    ['  if mode is run {', { run: 'variable.parameter.dale' }],
    ['  if mode is not run {', { run: 'variable.parameter.dale' }],
    ['  folder "dist" delete', { delete: 'support.function.delete.dale' }],
    ['  file path delete', { delete: 'support.function.delete.dale' }],
  ]
  for (const [line, expected] of lines) {
    for (const [word, scope] of Object.entries(expected)) assert.equal(scopeOf(line, word), scope, `${word} in ${line}`)
  }
})

test('a line that ends with \\ goes on in the next line, but a comment that ends with \\ does not', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const nextScope = (text, word) => tokenize(text)[1].find((token) => token.text === word)?.scopes.at(-1)
  assert.equal(nextScope('  x = json a get "b" \\\n    where "c" is 1', 'where'), 'support.function.dale')
  assert.equal(nextScope('  x = text a replace "b" \\\n    with "c"', 'with'), 'support.function.dale')
  assert.equal(nextScope('  needs build \\\n    env=staging', 'staging'), 'variable.other.enummember.dale')
  assert.equal(nextScope('  param env_name: staging or \\\n    production', 'production'), 'variable.other.enummember.dale')
  for (const line of ['  needs build # a \\', '  needs ', '  needs', '  x = text a find "b" # a \\']) {
    assert.equal(nextScope(`${line}\n  print name`, 'print'), 'support.function.dale', line)
  }
})

test('a long text goes on until its three quotes, and its lines have no words of dale', { skip: withoutEngine }, async () => {
  const text = '  payload = """\n  run "it" # ${name}\n  """\n  run ls'
  const tokenize = await createTokenizer()
  const [, inside, , after] = tokenize(text)
  assert.ok(inside.every(({ scopes }) => scopes.includes('string.quoted.triple.dale')))
  assert.ok(inside.some(({ text: word, scopes }) => word === 'name' && scopes.includes('meta.interpolation.dale')))
  assert.ok(after.some(({ text: word, scopes }) => word === 'run' && scopes.includes('keyword.control.dale')))

  const lines = readLines(text)
  assert.equal(wordAt(lines[1], 3)?.page, undefined)
  assert.equal(wordAt(lines[1], lines[1].text.indexOf('${') + 1)?.page, 'value')
  assert.equal(wordAt(lines[3], 3)?.page, 'run')
})

test('a comment can end a line, also the line of a command', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const comments = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.includes('comment.line.number-sign.dale'))
      .map(({ text }) => text.trim())
      .join('')
  assert.equal(comments('  run npm test # the fast ones'), '# the fast ones')
  assert.equal(comments('  run npm test { # the fast ones'), '# the fast ones')
  assert.equal(comments('  image = "a" # my image'), '# my image')
  assert.equal(comments('  needs build # first'), '# first')
  assert.equal(comments('  skip # next'), '# next')
  assert.equal(comments('  run curl http://localhost/#top'), '')
  assert.equal(comments('  run git commit --message "Fix #1 # now"'), '')
  assert.equal(wordAt(readLines('  image = "a" # run it')[0], 16)?.page, undefined)
})

test('\\${name} is only text', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  for (const line of ['  print "\\${HOME}"', '  run echo \\${HOME}']) {
    assert.ok(!tokenize(line)[0].some(({ scopes }) => scopes.includes('meta.interpolation.dale')), line)
  }
})

test('contains, sort, matches, stdout file and the to of a for find their explanation and their color', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const lines = [
    ['  if list tags contains release {', 'contains', 'list-contains', 'support.function.dale'],
    ['  names = list tags sort', 'sort', 'list-sort', 'support.function.dale'],
    ['  if text name matches /^v/ {', 'matches', 'text-matches', 'support.function.dale'],
    ['  if text name contains "v" {', 'contains', 'contains', 'support.function.dale'],
    ['    stdout file "backup.sql"', 'stdout', 'stdout-file', 'keyword.control.dale'],
    ['  for i in 1 to 5 {', 'to', 'for', 'keyword.control.dale'],
    ['  payload = """', '"""', 'long-text', 'string.quoted.triple.dale'],
  ]
  for (const [text, word, page, scope] of lines) {
    assert.equal(wordAt(readLines(text)[0], text.lastIndexOf(word) + 1)?.page, page, text)
    assert.equal(tokenize(text)[0].findLast((token) => token.text === word)?.scopes.at(-1), scope, text)
  }
})

test('skip and wait have the color of fail, but not in a command or as the name of a value', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const colored = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.at(-1) === 'keyword.control.dale')
      .map(({ text }) => text)
  assert.deepEqual(colored('    skip'), ['skip'])
  assert.deepEqual(colored('  run npm skip'), ['run'])
  assert.deepEqual(colored('  skip = 1'), [])
  assert.deepEqual(colored('  wait'), ['wait'])
  assert.deepEqual(colored('  run ./job wait'), ['run'])
  assert.deepEqual(colored('  wait = 1'), [])
})

test('a question about a variable or a program has an explanation, but not in a command', () => {
  const lines = {
    '  if env CI exi|sts {': 'env-exists',
    '  in_ci = e|nv CI exists': 'env-exists',
    '  if not env PATH cont|ains "/opt/tools" {': 'env-path',
    '  if pro|gram docker exists {': 'program',
    '  if program ${tool} exi|sts {': 'program',
    '  where = program docker pa|th': 'program',
    '  where = program docker path def|ault nil': 'program',
    '  run echo program docker exi|sts': undefined,
  }
  for (const [marked, page] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.page, page, marked)
  }
})

test('a question about a variable or a program has the colors of its words, but not in a command', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text.trim() === word)?.scopes.at(-1)
  const lines = [
    ['  if env CI exists {', 'exists'],
    ['  in_ci = env CI exists', 'exists'],
    ['  if not env PATH contains "/opt/tools" {', 'contains'],
    ['  if program docker exists {', 'program'],
    ['  if program ${tool} exists {', 'exists'],
    ['  where = program docker path', 'path'],
  ]
  for (const [line, word] of lines) assert.equal(scopeOf(line, word), 'support.function.dale', line)
  assert.equal(scopeOf('  if env CI exists {', 'CI'), 'variable.parameter.dale')
  assert.notEqual(scopeOf('  run echo program docker exists', 'program'), 'support.function.dale')
})

test('an action inside an if or a for has its colors and its explanation', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const lines = [
    ['  if not file ".env" exists {', { file: 'file-exists', exists: 'file-exists' }],
    ['  } else if folder "dist" exists {', { folder: 'folder-exists', exists: 'folder-exists' }],
    ['  if file "a.log" size > 1000 {', { size: 'file-size' }],
    ['  if ready and text notes contains "TODO" {', { text: 'contains', contains: 'contains' }],
    ['  if json data get "draft" is yes {', { json: 'json-get', get: 'json-get' }],
    ['  mode = "a" if file "x" exists else "b"', { file: 'file-exists', exists: 'file-exists' }],
    ['  for pkg in folder "packages" glob "*" {', { folder: 'folder-glob', glob: 'folder-glob' }],
    ['  for pr in json answer get "[]" where "draft" is no {', { json: 'json-where', get: 'json-get', where: 'json-where' }],
  ]
  for (const [text, expected] of lines) {
    const [line] = readLines(text)
    for (const [word, page] of Object.entries(expected)) {
      const place = text.search(new RegExp(`\\b${word}\\b`))
      assert.equal(tokenize(text)[0].find((token) => token.text === word)?.scopes.at(-1), 'support.function.dale', `${word} in ${text}`)
      assert.equal(wordAt(line, place + 1)?.page, page, `${word} in ${text}`)
    }
  }
  const sum = '  if used + 10 > limit {'
  assert.equal(wordAt(readLines(sum)[0], sum.indexOf('+'))?.page, 'math')
})

test('a folder of the computer has the color of a built-in value, also inside a command', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  for (const name of ['@home', '@system_temp', '@system_cache', '@roots']) {
    for (const line of [`  config = ${name}`, `  run ls \${${name}}/a`, `  print "In \${${name}}"`]) {
      assert.equal(tokenize(line)[0].find(({ text }) => text === name)?.scopes.at(-1), 'variable.other.constant.dale', line)
    }
  }
})

test('an @ has the color of a value of dale only where a value goes', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const given = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.at(-1) === 'variable.other.constant.dale')
      .map(({ text }) => text)
  const lines = {
    '  if @exit_code is not 0 {': ['@exit_code'],
    '  if @exit_code + 1 > limit {': ['@exit_code'],
    '  names = text @output lines': ['@output'],
    '  if text @output matches /a/ {': ['@output'],
    '  if list @args contains "a" {': ['@args'],
    '  files = folder @root list': ['@root'],
    '  in @root run ls': ['@root'],
    '  run npm test ${@args...}': ['@args'],
    '    stdin @pipe': ['@pipe'],
    '  token: secret = @pipe': ['@pipe'],
    '  param dir: text = @root': ['@root'],
    '  run npm install @scope/pkg user@host': [],
    '  run curl --data @-': [],
    '  print "ana@home"': [],
    '  root = home': [],
    '  if system is linux {': [],
  }
  for (const [line, names] of Object.entries(lines)) assert.deepEqual(given(line), names, line)
})

test('folder temporary is an action only alone after =', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line) => tokenize(line)[0].find(({ text }) => text === 'temporary')?.scopes.at(-1)
  const pageOf = (line) => wordAt(readLines(line)[0], line.indexOf('temporary') + 1)?.page
  assert.equal(scopeOf('  work = folder temporary'), 'support.function.dale')
  assert.equal(pageOf('  work = folder temporary'), 'folder-temporary')
  for (const line of ['  if folder temporary {', '  for item in folder temporary {', '  ready = folder temporary exists', '  run ls folder temporary']) {
    assert.notEqual(scopeOf(line), 'support.function.dale', line)
    assert.notEqual(pageOf(line), 'folder-temporary', line)
  }
})

test('prepend and append have a color only after env PATH', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text === word)?.scopes.at(-1)
  for (const word of ['prepend', 'append']) assert.equal(scopeOf(`env PATH ${word} "tools"`, word), 'support.function.dale')
  assert.notEqual(scopeOf('env HOME prepend "tools"', 'prepend'), 'support.function.dale')
})

test('a new name in the wrong form has the color of an error, but the name of an environment variable does not', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const wrong = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.at(-1) === 'invalid.illegal.name.dale')
      .map(({ text }) => text)
  const lines = {
    'task Build lock Data {': ['Build', 'Data'],
    'function buildApi {': ['buildApi'],
    '  param webPort: number = 3000': ['webPort'],
    '  param web-port: number = 3000': ['web-port'],
    '  for file-name in names {': ['file-name'],
    '  webPort = 1': ['webPort'],
    '  web-port = last + 1': ['web-port'],
    '  web-port: number = 1': ['web-port'],
    '  @root = "x"': ['@root'],
    '  @total = 1 + 2': ['@total'],
    '  param @root: text': ['@root'],
    '  for @file in names {': ['@file'],
    'task build-api lock my-app_db {': [],
    '  param web_port2: number = 3000': [],
    '  env PORT = "${port}"': [],
    '  env TF_VAR_region: text': [],
    '  TF_VAR_region = "us"': [],
    '  JAVA_HOME = run java-home': [],
    '  http_proxy = ""': [],
  }
  for (const [line, names] of Object.entries(lines)) assert.deepEqual(wrong(line), names, line)
})

test('a reserved word has the color of an error as the name of a value, and a free word does not', { skip: withoutEngine }, async () => {
  const names = fs.readFileSync(path.join(__dirname, '../../../internal/language/syntax/names.go'), 'utf8')
  const starters = names.match(/var starters = .+?\n\}/s)[0].matchAll(/"(\w+)":/g)
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].findLast(({ text }) => text === word)?.scopes.at(-1)
  for (const [, word] of starters) {
    for (const line of [`  param ${word}: html or css`, `  for ${word} in names {`, `  ${word} = 1`]) {
      const scopes = tokenize(line)[0].filter(({ text }) => text === word).map(({ scopes }) => scopes.at(-1))
      assert.ok(scopes.includes('invalid.illegal.name.dale'), line)
    }
  }
  for (const word of ['name', 'path', 'size', 'lines', 'app_version', 'root', 'args', 'output']) {
    assert.equal(scopeOf(`  param ${word}: html or css`, word), 'variable.parameter.dale')
    assert.equal(scopeOf(`  ${word} = 1`, word), 'variable.parameter.dale')
  }
  assert.equal(scopeOf('task check {', 'check'), 'entity.name.function.dale')
})

test('lock has a color and an explanation only after the name of a task', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopesOf = (line) => Object.fromEntries(tokenize(line)[0].map(({ text, scopes }) => [text, scopes.at(-1)]))
  const declared = scopesOf('task lock lock my-app-db {')
  assert.equal(declared.lock, 'keyword.control.dale')
  assert.equal(declared['my-app-db'], 'variable.other.enummember.dale')
  assert.equal(scopesOf('task lock {').lock, 'entity.name.function.dale')
  assert.notEqual(scopesOf('function migrate lock database {').lock, 'keyword.control.dale')

  const pageAt = (text, character) => wordAt(readLines(text)[0], character)?.page
  assert.equal(pageAt('task migrate lock database {', 14), 'lock')
  assert.equal(pageAt('task lock {', 6), undefined)
  assert.equal(pageAt('  run ./x lock y', 11), undefined)
})

test('else if and a condition with parentheses have the colors of a condition', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const textsOf = (line, scope) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.at(-1) === scope)
      .map(({ text }) => text)
  const line = '  } else if (fast and not staging) or @system is linux {'
  assert.deepEqual(textsOf(line, 'keyword.control.dale'), ['else', 'if', 'and', 'not', 'or', 'is'])
  assert.deepEqual(textsOf(line, 'variable.parameter.dale'), ['fast', 'staging'])
  assert.deepEqual(textsOf(line, 'punctuation.section.group.dale'), ['(', ')'])
  assert.deepEqual(textsOf('  run ./x (a and b)', 'punctuation.section.group.dale'), [])
})

test('the size of pad has the color of its kind', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text === word)?.scopes.at(-1)
  const line = '  tag = text build pad left size with "0"'
  assert.equal(scopeOf(line, 'size'), 'variable.parameter.dale')
  for (const word of ['pad', 'left', 'with']) assert.equal(scopeOf(line, word), 'support.function.dale')
})

test('a system has the color of a choice only when dale has it', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const choices = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.at(-1) === 'variable.other.enummember.dale')
      .map(({ text }) => text)
  assert.deepEqual(choices('  if @system is macos or @system is not windows {'), ['macos', 'windows'])
  assert.deepEqual(choices('ending = ".exe" if @system is linux else ""'), ['linux'])
  assert.deepEqual(choices('  if @system is darwin {'), [])
  assert.deepEqual(choices('  if name is linux {'), [])
})

test('an architecture has the color of a choice only when dale has it, and any name of a system has it', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const textsOf = (line, scope) =>
    tokenize(line)[0]
      .filter(({ scopes }) => scopes.at(-1) === scope)
      .map(({ text }) => text)
  const choices = (line) => textsOf(line, 'variable.other.enummember.dale')
  assert.deepEqual(choices('  if @system_arch is amd64 or @system_arch is not mips64le {'), ['amd64', 'mips64le'])
  for (const other of ['x86_64', 'aarch64', '386', 'arm']) assert.deepEqual(choices(`  if @system_arch is ${other} {`), [], other)
  assert.deepEqual(choices('  if @system_name is opensuse-leap {'), ['opensuse-leap'])
  assert.deepEqual(choices('  if @system_version is "24.04" {'), [])
  const builtIn = 'variable.other.constant.dale'
  assert.deepEqual(textsOf('  if @system_version is "24.04" {', builtIn), ['@system_version'])
  assert.deepEqual(textsOf('  if @system_name is alpine {', builtIn), ['@system_name'])
  assert.deepEqual(textsOf('  system_color = 1', builtIn), [])
})

test('secret has the color of a type only after env NAME: and param name:', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line) => tokenize(line)[0].find(({ text }) => text === 'secret')?.scopes.at(-1)
  assert.equal(scopeOf('  env TOKEN: secret'), 'support.type.dale')
  assert.equal(scopeOf('  param password: secret'), 'support.type.dale')
  assert.equal(scopeOf('  param tokens: list of secret'), 'support.type.dale')
  assert.equal(scopeOf('  secret = "x"'), 'invalid.illegal.name.dale')
  assert.equal(scopeOf('  param secret: text'), 'invalid.illegal.name.dale')
})

test('each word of json, version, stdin and sha256 finds its own explanation', () => {
  const lines = {
    '  x = js|on file "a.json" get "b"': 'json-get',
    '  x = json data g|et "b" default nil': 'json-get',
    '  x = json data get "b" def|ault nil': 'json-get',
    '  x = json data keys "b" def|ault []': 'json-keys',
    '  x = program node path def|ault nil': 'program',
    '  x = json data get "b" default n|il': 'nil',
    '  if port is n|il {': 'nil',
    '  x = json runs get "[].a" wh|ere "b" is "c"': 'json-where',
    '  x = json data ke|ys': 'json-keys',
    '  json file "a.json" s|et "b" to c': 'json-set',
    '  json file "a.json" set "b" t|o c': 'json-set',
    '  json file "a.json" ad|d c to "b"': 'json-set',
    '  json data rem|ove "b"': 'json-set',
    '  payload = js|on {': 'json-new',
    '  param options: js|on': 'json-new',
    '  data: js|on = run ./x': 'json-new',
    '  param format: html or js|on': undefined,
    '  total = list files si|ze': 'list-size',
    '  hash = file "a" sha2|56': 'file-sha256',
    '    std|in TOKEN': 'stdin',
    '    std|in file "a.sql"': 'stdin',
    '  std|in = 1': undefined,
    '  run cat std|in': undefined,
    '  node: ver|sion = run node --version': 'version',
    '  param last: ver|sion': 'version',
    '  tags: list of ver|sion = text all lines': 'version',
    '  major = version node ma|jor': 'version',
    '  next = version last bu|mp minor': 'version-bump',
    '  next = version last bump mi|nor with "rc"': 'version-bump',
    '  last = version tags la|test default 0.0.0': 'version-latest',
    '  last = version tags latest def|ault 0.0.0': 'version-latest',
    '  version |= run git describe': 'equals',
    '  if total |>= 10 {': 'compare',
    '  if node is 22|.x {': 'compare',
    '  run test a |> b': undefined,
    '  token: sec|ret = run ./token': 'secret',
    '  names: li|st of text = json data': 'list-of',
  }
  for (const [marked, page] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.page, page, marked)
  }
})

test('json, versions, stdin and nil have the colors of their role', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text === word)?.scopes.at(-1)
  const action = 'support.function.dale'
  const type = 'support.type.dale'
  const keyword = 'keyword.control.dale'
  const lines = [
    ['  x = json file "a.json" get "b" default nil', { json: action, file: action, get: action, default: keyword, nil: 'variable.other.enummember.dale' }],
    ['  x = json runs get "[].a" where "b" is "c"', { runs: 'variable.parameter.dale', where: action, is: keyword }],
    ['  json file "a.json" set "b" to 3', { set: action, to: action, 3: 'constant.numeric.dale' }],
    ['  json file "a.json" remove "b"', { remove: action }],
    ['  total = list files size', { size: action }],
    ['  hash = file "a" sha256', { sha256: action }],
    ['  stdin TOKEN', { stdin: keyword, TOKEN: 'variable.parameter.dale' }],
    ['  node: version = run node', { version: type, run: keyword }],
    ['  tags: list of version = text all lines', { 'list of': type, version: type, lines: action }],
    ['  param options: json', { json: type }],
    ['  param node: 18 or 3.10 or t3.micro = 2xlarge', { 18: 'variable.other.enummember.dale', '3.10': 'variable.other.enummember.dale', 't3.micro': 'variable.other.enummember.dale', '2xlarge': 'variable.other.enummember.dale' }],
    ['  param format: html or json = html', { json: 'variable.other.enummember.dale' }],
    ['  next = version last bump minor with "rc"', { version: action, last: 'variable.parameter.dale', bump: action, minor: action, with: action }],
    ['  last = version tags latest default 0.0.0', { latest: action, '0.0.0': 'constant.numeric.dale' }],
    ['  major = version @system_version major', { '@system_version': 'variable.other.constant.dale' }],
    ['  if node < 22.4 or node is 24.x {', { '<': keyword, 22.4: 'constant.numeric.dale', '24.x': 'constant.numeric.dale' }],
  ]
  for (const [line, expected] of lines) {
    for (const [word, scope] of Object.entries(expected)) assert.equal(scopeOf(line, word), scope, `${word} in ${line}`)
  }
})

test('the fields of a json block are names, also when they are words of dale', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const lines = tokenize('  payload = json {\n    help = message\n    "a.b" = 1\n    if {\n      run = yes\n    }\n  }\n  run ls')
  const scopeOf = (number, word) => lines[number].find(({ text }) => text === word)?.scopes.at(-1)
  assert.equal(scopeOf(0, 'json'), 'support.function.dale')
  const field = 'support.type.property-name.json.dale'
  assert.equal(scopeOf(1, 'help'), field)
  assert.equal(scopeOf(1, 'message'), 'variable.parameter.dale')
  assert.equal(scopeOf(2, 'a.b'), field)
  assert.equal(scopeOf(3, 'if'), field)
  assert.equal(scopeOf(4, 'run'), field)
  assert.equal(scopeOf(7, 'run'), 'keyword.control.dale')
})

test('download, request, response and the lines of their blocks have the colors of their role', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const scopeOf = (line, word) => tokenize(line)[0].find(({ text }) => text === word)?.scopes.at(-1)
  const action = 'support.function.dale'
  const keyword = 'keyword.control.dale'
  const choice = 'variable.other.enummember.dale'
  const number = 'constant.numeric.dale'
  const value = 'variable.parameter.dale'
  const wrong = 'invalid.illegal.name.dale'
  const lines = [
    ['  download "https://a.b/c#d" to "bin/c" {', { download: keyword, to: keyword }],
    ['  download url to path', { download: keyword, url: value, to: keyword, path: value }],
    ['  request POST SLACK_WEBHOOK {', { request: keyword, POST: choice, SLACK_WEBHOOK: value }],
    ['  answer = request GET "https://a.b"', { answer: value, request: keyword, GET: choice }],
    ['  check request HEAD url {', { check: keyword, request: keyword, HEAD: choice, url: value }],
    ['  request get url', { get: wrong, url: value }],
    ['  request CONNECT url', { CONNECT: wrong }],
    ['    method POST', { method: keyword, POST: choice }],
    ['    method HEAD', { HEAD: wrong }],
    ['  if response answer status is 404 {', { response: action, answer: value, status: action, 404: number }],
    ['  data = response answer json', { response: action, json: action }],
    ['  page = response answer text', { text: action }],
    ['  left = response answer header "X-Left" default nil', { header: action, default: keyword, nil: choice }],
    ['    body file "a.zip"', { body: keyword, file: action }],
    ['    body payload', { body: keyword, payload: value }],
    ['    body form', { body: keyword, form: value }],
    ['    sha256 "abc"', { sha256: keyword }],
    ['    sha256 sum', { sha256: keyword, sum: value }],
    ['    executable # for macOS', { executable: keyword }],
    ['    retry 3', { retry: keyword, 3: number }],
  ]
  for (const [line, expected] of lines) {
    for (const [word, scope] of Object.entries(expected)) assert.equal(scopeOf(line, word), scope, `${word} in ${line}`)
  }
})

test('a field of query, header, body json and body form is a name, also when it is a word of a request', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const field = 'support.type.property-name.json.dale'
  for (const open of ['query', 'header', 'body json', 'body form']) {
    const lines = tokenize(`    ${open} {\n      method = method\n      retry = 3\n      header = "x"\n    }\n    retry 3`)
    const scopeOf = (number, word) => lines[number].find(({ text }) => text === word)?.scopes.at(-1)
    assert.equal(scopeOf(0, open.split(' ')[0]), 'keyword.control.dale', open)
    assert.deepEqual([scopeOf(1, 'method'), scopeOf(2, 'retry'), scopeOf(3, 'header')], [field, field, field], open)
    assert.equal(scopeOf(5, 'retry'), 'keyword.control.dale', open)
  }
  const [, header] = tokenize('header {\n  X-GitHub-Api.Version = "1"\n}')
  assert.equal(header.find(({ text }) => text === 'X-GitHub-Api.Version')?.scopes.at(-1), field)
})

test('the words of a request have no color in a text or in the arguments of a program', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const colored = (line) =>
    tokenize(line)[0]
      .filter(({ scopes }) => /^(keyword|support|variable|invalid)/.test(scopes.at(-1)))
      .map(({ text }) => text)
  assert.deepEqual(colored('  run ./api request GET x response a status retry 3'), ['run'])
  assert.deepEqual(colored('  run download a to b'), ['run'])
  assert.deepEqual(colored('  check "request" GET x {'), ['check'])
  assert.deepEqual(colored('  check request-ready GET {'), ['check'])
  assert.deepEqual(colored('  print "request GET x, response a status"'), ['print'])
})

test('each word of a download, a request and a response finds its own explanation', () => {
  const lines = {
    '  down|load "https://a.b" to "c"': 'download … to',
    '  download "https://a.b" t|o "c"': 'download … to',
    '  download url t|o path {': 'download … to',
    '  requ|est POST url {': 'request',
    '  request PO|ST url {': 'POST, PUT, PATCH, DELETE',
    '  answer = requ|est GET url': 'request',
    '  answer = request G|ET url': 'GET, HEAD, OPTIONS, TRACE, QUERY',
    '  ch|eck request GET url {': 'check',
    '  check requ|est GET url {': 'check request',
    '    meth|od POST': 'method',
    '    que|ry {': 'query',
    '    head|er {': 'header',
    '    body js|on {': 'body json',
    '    body fo|rm {': 'body form',
    '    body fi|le "a.zip"': 'body file',
    '    bo|dy payload': 'body',
    '    sha2|56 "abc"': 'sha256',
    '    execu|table # for macOS': 'executable',
    '    ret|ry 3': 'retry',
    '  if resp|onse answer status is 404 {': 'response',
    '  code = response answer sta|tus': 'response … status',
    '  data = response answer js|on': 'response … json',
    '  page = response answer te|xt': 'response … text',
    '  left = response answer hea|der "X" default nil': 'response … header',
    '  left = response answer header "X" def|ault nil': 'response … header',
    '      meth|od = "x"': undefined,
    '      sha2|56 = "x"': undefined,
    '  run curl requ|est GET x': undefined,
    '  check "x" requ|est GET x {': undefined,
  }
  for (const [marked, title] of Object.entries(lines)) {
    const [line] = readLines(marked.replace('|', ''))
    assert.equal(wordAt(line, marked.indexOf('|'))?.title, title, marked)
  }
})

test('the lines of a block of a snippet are in the order of the docs', () => {
  const order = ['method', 'query', 'header', 'body', 'sha256', 'executable', 'retry', 'interval', 'timeout', 'on error']
  for (const [name, snippet] of Object.entries(snippets)) {
    for (const text of writtenForms(snippet)) {
      if (!/^(?:\w+ = |check )?(?:request|download) /.test(text)) continue
      const places = [...text.matchAll(/^  (on error|\w+)/gm)].map(([, word]) => order.indexOf(word))
      assert.ok(!places.includes(-1), name)
      assert.deepEqual(places, places.toSorted((a, b) => a - b), name)
    }
  }
})

// Gives each text that a snippet can write: one for each option of its choice.
function writtenForms({ body }) {
  const text = [body].flat().join('\n')
  const options = text.match(/\$\{\d+\|(.+?)\|\}/)?.[1].split(',') ?? ['']
  return options.map((option) =>
    text
      .replace(/\$\{\d+\|.+?\|\}/, () => option)
      .replace(/\$\{\d+:([^{}]*)\}/g, '$1')
      .replace(/\$\d+/g, '')
      .replace(/\\(.)/g, '$1'),
  )
}

async function createTokenizer() {
  const textmate = await import(path.join(ENGINE, 'vscode-textmate/dist/index.js'))
  const { createOnigurumaEngine } = await import(path.join(ENGINE, 'engine-oniguruma/dist/index.mjs'))
  const wasm = await import(path.join(ENGINE, 'engine-oniguruma/dist/wasm-inlined.mjs'))
  const grammar = loadGrammar(textmate, await createOnigurumaEngine(wasm))
  return (text) => {
    let state = textmate.INITIAL
    return text.split('\n').map((line) => {
      const result = grammar.tokenizeLine(line, state)
      state = result.ruleStack
      return result.tokens.map((token) => ({ text: line.slice(token.startIndex, token.endIndex), scopes: token.scopes }))
    })
  }
}

function loadGrammar(textmate, engine) {
  const registry = new textmate.Registry({
    onigLib: {
      createOnigScanner: (patterns) => engine.createScanner(patterns),
      createOnigString: (text) => engine.createString(text),
    },
    loadGrammar: () => require('../syntaxes/dale.tmLanguage.json'),
  })
  return registry.loadGrammar('source.dale')
}
