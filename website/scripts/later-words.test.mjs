import assert from 'node:assert/strict'
import { test } from 'node:test'
import { withLaterWords } from '../src/later-words.mjs'

const link = (word, folder = '') => `<a href="${folder}/reference/${word}/"><code>x</code></a>`

test('a link to a word of a later version has the number of the version', () => {
  assert.match(withLaterWords(link('file-write'), '/dale/reference/run/'), /Planned for version <\/span>0\.2/)
  assert.match(withLaterWords(link('file-write', '/es'), '/dale/es/learn/1/'), /Planeada para la versión <\/span>0\.2/)
})

test('a link to a word that arrives with the page, or before it, gets no number', () => {
  assert.equal(withLaterWords(link('run'), '/dale/learn/1/'), link('run'))
  assert.equal(withLaterWords(link('file-write'), '/dale/reference/json-get/'), link('file-write'))
})
