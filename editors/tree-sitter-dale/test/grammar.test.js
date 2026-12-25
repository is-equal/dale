const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

const read = (name) => fs.readFileSync(path.join(__dirname, '..', name), 'utf8')

test('the grammar has the same reserved words as dale', () => {
  const names = read('../../internal/language/syntax/names.go')
  const starters = [...names.match(/var starters = .+?\n\}/s)[0].matchAll(/"(\w+)":/g)].map(([, word]) => word)
  const { rules } = JSON.parse(read('src/grammar.json'))
  const literals = (rule) => rule.members.map(({ value, content }) => content?.value ?? value).filter(Boolean)
  assert.deepEqual([...literals(rules._word), ...literals(rules.constant)].sort(), starters.sort())
})
