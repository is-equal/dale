import assert from 'node:assert/strict'
import { test } from 'node:test'
import { commandsOf } from '../src/plugins/terminal-copy.mjs'

test('the commands of a terminal come without the prompt and without the output', () => {
  const code = '$ dale build\n\nbuild   done   8.0s\n$ dale test --all\ntest   done   2.1s'
  assert.deepEqual(commandsOf(code), ['dale build', 'dale test --all'])
})

test('a dollar sign inside a command or inside the output is not a prompt', () => {
  assert.deepEqual(commandsOf('$ echo $HOME\ntasks.dale:1:8  error: $HOME is not a value\n  run ls $HOME'), ['echo $HOME'])
})

test('a terminal with only output has no command', () => {
  assert.deepEqual(commandsOf('tasks.dale:1:1  error: check has no timeout'), [])
})
