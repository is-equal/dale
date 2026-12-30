import assert from 'node:assert/strict'
import { test } from 'node:test'
import { newsOf, release } from '../src/release.mjs'
import { sidebar } from '../src/sidebar.mjs'
import { versions } from '../src/versions.mjs'

const posts = sidebar.filter((page) => /^blog\/dale-\d/.test(page))

test('the number of the top bar has three parts and belongs to the newest released version', () => {
  const newest = versions.findLast(({ status }) => status === 'released').id
  assert.match(release, /^\d+\.\d+\.\d+$/)
  assert.ok(release.startsWith(`${newest}.`), `src/versions.mjs releases ${newest}, and src/release.mjs says ${release}`)
})

test('the number of the top bar is not older than the newest post of a release', () => {
  const partsOf = (text) => text.match(/\d+/g).map(Number)
  const compare = (a, b) => a.map((part, index) => part - (b[index] ?? 0)).find((difference) => difference !== 0) ?? 0
  const newer = posts.filter((post) => compare(partsOf(release), partsOf(post)) < 0)
  assert.deepEqual(newer, [], `src/release.mjs says ${release}`)
})

test('the number opens the post of its version, and the list of posts while the post does not exist', () => {
  assert.deepEqual([newsOf('0.1.0'), newsOf('0.1.1'), newsOf('99.0.0')], ['blog/dale-0-1', 'blog/dale-0-1-1', 'blog'])
})
