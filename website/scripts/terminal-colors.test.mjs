import assert from 'node:assert/strict'
import { test } from 'node:test'
import { meaningOf } from '../src/plugins/dale-meaning.mjs'
import terminal from '../src/plugins/terminal.tmLanguage.json' with { type: 'json' }

const isRed = (line) => terminal.patterns.find(({ match }) => new RegExp(match).test(line))?.name === 'constant.language.terminal'

for (const line of [
  'tasks.dale:9:3  error: npm failed with exit code 1',
  'error: publish needs the param --env',
  '  error: docker is not installed',
  'test      failed',
  '     ^^^^',
]) {
  test(`"${line}" is an error`, () => assert.equal(isRed(line), true))
}

for (const line of [
  '  Cause: it exists only inside on exit and on error',
  '  Cause: npm test failed',
  '  run LOG_LEVEL=error npm test',
  '    on error {',
  'build   done   8.0s',
]) {
  test(`"${line}" is not an error`, () => assert.equal(isRed(line), false))
}

function coloredWords(code, scope) {
  const lines = code.split('\n')
  return meaningOf(code)
    .filter((part) => part.scope === scope)
    .map(({ line, columnStart, columnEnd }) => lines[line].slice(columnStart, columnEnd))
}

test('a word of dale is a choice when an env or a param of the same task lists it', () => {
  const code = [
    'env TIER: staging or live',
    'task a {',
    '  param mode: fast or slow = slow',
    '  if mode is fast and TIER is live {',
    '  }',
    '}',
    'task b {',
    '  param mode: text',
    '  if mode is slow or TIER is staging {',
    '  }',
    '}',
  ].join('\n')
  assert.deepEqual(coloredWords(code, 'variable.other.enummember'), ['fast', 'live', 'staging'])
})

test('a name in capitals in the form of a word is a place for a name, and not an error', () => {
  const code = 'task NAME lock LOCK {\nfunction NAME {\nparam NAME: text\nfor NAME in LIST {\nparam webPort: text'
  assert.deepEqual(coloredWords(code, 'entity.name.function'), ['NAME', 'NAME'])
  assert.deepEqual(coloredWords(code, 'variable.parameter'), ['NAME', 'NAME'])
  assert.deepEqual(coloredWords(code, 'variable.other.enummember'), ['LOCK'])
})

test('a call in a comment or a text is not a call of dale', () => {
  const code = 'function up {\n}\n  print """\n    run up\n    """ # run up\n  # run up\n  print "run up"\n  run up # run up'
  assert.deepEqual(coloredWords(code, 'entity.name.function'), ['up'])
})

test('the values that a call gives to a function of dale have a color, and those of a program do not', () => {
  const code = 'function push {\n}\n  run push target=staging to=${dir}/app port=3 name="a b=c"\n  run make target=staging'
  assert.deepEqual(coloredWords(code, 'variable.parameter'), ['target', 'to', 'port', 'name'])
  assert.deepEqual(coloredWords(code, 'variable.other.enummember'), ['staging', '/app'])
  assert.deepEqual(coloredWords(code, 'constant.numeric'), ['3'])
})
