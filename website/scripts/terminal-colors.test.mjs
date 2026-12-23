import assert from 'node:assert/strict'
import { test } from 'node:test'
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
