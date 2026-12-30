import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

const pipeline = readFileSync(new URL('../../.github/workflows/ci.yml', import.meta.url), 'utf8')
const hasPrograms = process.platform !== 'win32' && spawnSync('jq', ['--version']).status === 0
const options = { skip: !hasPrograms && 'needs bash and jq, which the Ubuntu of the pipeline has' }

/** The script of the step, as the pipeline has it. */
function publishStep() {
  const [, script] = /- name: Publish the release\n(?:.*\n)*?        run: \|\n((?: {10}.*\n|\n)+)/.exec(pipeline)
  return script
}

const published = (...tags) => tags.map((name) => ({ tag_name: name, draft: false, prerelease: false }))

/** Runs the step with a gh that only gives the releases and writes its arguments. */
function publish(t, tag, others, code = 0) {
  const root = mkdtempSync(join(tmpdir(), 'dale-release-'))
  t.after(() => rmSync(root, { recursive: true }))
  writeFileSync(join(root, 'releases'), JSON.stringify(others))
  const answer = `case "$*" in *--paginate*/releases*) ;; *) exit 9 ;; esac\nfor filter; do :; done\njq -r "$filter" releases\nexit ${code}`
  writeFileSync(join(root, 'gh'), `#!/bin/sh\nif [ "$1" = api ]; then\n${answer}\nfi\necho "$@"\n`, { mode: 0o755 })
  const env = { PATH: `${root}:${process.env.PATH}`, GITHUB_REF_NAME: tag, GH_REPO: 'is-equal/dale' }
  // The options of "shell: bash" in GitHub Actions.
  return spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', publishStep()], { cwd: root, env, encoding: 'utf8' })
}

const releases = [
  { tag: 'v0.1.0', beside: 'no other', others: [], latest: true },
  { tag: 'v0.2.0', beside: 'an older one', others: published('v0.1.2'), latest: true },
  { tag: 'v0.1.3', beside: 'a newer one', others: published('v0.2.0', 'v0.1.2'), latest: false },
  // The tag v0.2.0 exists, and its pipeline failed.
  { tag: 'v0.1.3', beside: 'a newer tag without a release', others: published('v0.1.2'), latest: true },
  { tag: 'v0.1.3', beside: 'a newer draft', others: [{ tag_name: 'v0.2.0', draft: true, prerelease: false }], latest: true },
  { tag: 'v0.1.3', beside: 'a newer prerelease', others: [{ tag_name: 'v0.2.0', draft: false, prerelease: true }], latest: true },
  { tag: 'v0.10.0', beside: 'v0.9.9', others: published('v0.9.9', 'v0.2.0'), latest: true },
  { tag: 'v0.9.10', beside: 'v0.10.0', others: published('v0.10.0', 'v0.9.9'), latest: false },
  { tag: 'v0.3.0-rc1', beside: 'an older one', others: published('v0.2.0'), latest: false },
]

for (const { tag, beside, others, latest } of releases) {
  test(`the release of ${tag} beside ${beside} is ${latest ? '' : 'not '}the latest`, options, (t) => {
    const { status, stdout, stderr } = publish(t, tag, others)
    assert.equal(status, 0, stderr)
    assert.match(stdout, new RegExp(`^release create ${tag} .*--latest=${latest}( |$)`, 'm'))
  })
}

test('a release without the list of the others is not published', options, (t) => {
  const { status, stdout } = publish(t, 'v0.2.0', published('v0.1.2'), 1)
  assert.notEqual(status, 0)
  assert.doesNotMatch(stdout, /release create/)
})
