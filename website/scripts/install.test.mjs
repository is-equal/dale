import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

const script = readFileSync(new URL('../public/install.sh', import.meta.url), 'utf8')
const names = ['dale_darwin_arm64', 'dale_darwin_amd64', 'dale_linux_arm64', 'dale_linux_amd64']
const options = { skip: process.platform === 'win32' && 'install.sh is for macOS and Linux' }

/** A computer with its own home, where uname, sysctl and curl answer what the test says. */
function computer(t, { system = 'Linux', processor = 'x86_64', translated = false, sums } = {}) {
  const root = mkdtempSync(join(tmpdir(), 'dale-install-'))
  t.after(() => rmSync(root, { recursive: true }))
  const folder = (name) => {
    mkdirSync(join(root, name))
    return join(root, name)
  }
  const [home, programs, release] = ['home', 'programs', 'release'].map(folder)
  const program = (name, code) => writeFileSync(join(programs, name), `#!/bin/sh\n${code}\n`, { mode: 0o755 })
  program('uname', `[ "$1" = -s ] && echo ${system} || echo ${processor}`)
  program('sysctl', translated ? 'echo 1' : 'exit 1')
  program('curl', `for last; do :; done; cp "${release}/\${last##*/}" "$5"`)

  const lines = names.map((name) => {
    const content = folder(name)
    writeFileSync(join(content, 'dale'), `#!/bin/sh\necho "dale 0.1.0 of ${name}"\n`, { mode: 0o755 })
    writeFileSync(join(content, 'LICENSE'), 'MIT')
    const file = join(release, `${name}.tar.gz`)
    assert.equal(spawnSync('tar', ['-czf', file, '-C', content, 'dale', 'LICENSE']).status, 0)
    return `${createHash('sha256').update(readFileSync(file)).digest('hex')}  ${name}.tar.gz\n`
  })
  writeFileSync(join(release, 'SHA256SUMS'), sums ?? lines.join(''))

  const bin = join(home, '.local/bin')
  return {
    bin,
    dale: join(bin, 'dale'),
    run: (input, path = '') =>
      spawnSync('sh', { input, encoding: 'utf8', env: { HOME: home, PATH: `${path}${programs}:/usr/bin:/bin:/usr/sbin:/sbin` } }),
  }
}

const machines = [
  { system: 'Darwin', processor: 'arm64', name: 'dale_darwin_arm64' },
  { system: 'Darwin', processor: 'x86_64', name: 'dale_darwin_amd64' },
  { system: 'Darwin', processor: 'x86_64', translated: true, name: 'dale_darwin_arm64' },
  { system: 'Linux', processor: 'aarch64', name: 'dale_linux_arm64' },
  { system: 'Linux', processor: 'x86_64', name: 'dale_linux_amd64' },
]

for (const { name, ...machine } of machines) {
  test(`install.sh installs ${name} on ${JSON.stringify(machine)}`, options, (t) => {
    const { run, dale, bin } = computer(t, machine)
    const { status, stdout, stderr } = run(script)
    assert.equal(status, 0, stderr)
    assert.match(stdout, new RegExp(`Installed dale 0.1.0 of ${name} in`))
    assert.match(readFileSync(dale, 'utf8'), new RegExp(name))
    assert.deepEqual(readdirSync(bin), ['dale'])
  })
}

test('install.sh keeps the old dale if the SHA-256 is wrong', options, (t) => {
  const { run, dale, bin } = computer(t, { sums: `${'0'.repeat(64)}  dale_linux_amd64.tar.gz\n` })
  mkdirSync(bin, { recursive: true })
  writeFileSync(dale, 'old')
  const { status, stderr } = run(script)
  assert.equal(status, 1)
  assert.match(stderr, /SHA-256/)
  assert.equal(readFileSync(dale, 'utf8'), 'old')
  assert.deepEqual(readdirSync(bin), ['dale'])
})

test('install.sh installs nothing if a folder has the name of the program', options, (t) => {
  const { run, dale } = computer(t)
  mkdirSync(dale, { recursive: true })
  const { status, stderr } = run(script)
  assert.equal(status, 1)
  assert.match(stderr, /is a folder/)
  assert.deepEqual(readdirSync(dale), [])
})

test('install.sh installs nothing on a processor without a program', options, (t) => {
  const { run, bin } = computer(t, { processor: 'armv7l' })
  const { status, stderr } = run(script)
  assert.equal(status, 1)
  assert.match(stderr, /armv7l/)
  assert.equal(existsSync(bin), false)
})

test('install.sh that arrives cut at any line does nothing', options, (t) => {
  const { run, bin } = computer(t)
  const lines = script.trimEnd().split('\n')
  for (let count = 1; count < lines.length; count++) {
    run(lines.slice(0, count).join('\n'))
    assert.equal(existsSync(bin), false, `cut after the line ${count}`)
  }
})

test('install.ps1 keeps a folder in quotes of the PATH whole, and loses none after a quote that does not close', () => {
  // PowerShell does not run here, and this regular expression means the same in the two languages.
  const windows = readFileSync(new URL('../public/install.ps1', import.meta.url), 'utf8')
  const [, folder] = /\[regex\]::Matches\(\$paths, '(.+?)'\)/.exec(windows) ?? assert.fail('install.ps1 splits the PATH in another way')
  const split = (paths) => paths.match(new RegExp(folder, 'g')).map((entry) => entry.replaceAll('"', '')).filter(Boolean)
  // internal/system/env_test.go has the same rows for dale.
  const raw = String.raw
  const rows = [
    [raw`C:\a;C:\b`, [raw`C:\a`, raw`C:\b`]],
    [raw`"C:\a;b";;C:\c`, [raw`C:\a;b`, raw`C:\c`]],
    [raw`"C:\a;b"\bin;C:\c`, [raw`C:\a;b\bin`, raw`C:\c`]],
    [raw`"C:\a;b"/bin;C:\c`, [raw`C:\a;b/bin`, raw`C:\c`]],
    [raw`C:\c;"C:\a;b"`, [raw`C:\c`, raw`C:\a;b`]],
    [raw`"C:\a;b";C:\c;"C:\d`, [raw`C:\a;b`, raw`C:\c`, raw`C:\d`]],
    [raw`C:\x";"C:\y z";C:\w`, [raw`C:\x`, raw`C:\y z`, raw`C:\w`]],
    [raw`C:\a";C:\b;C:\c";C:\d`, [raw`C:\a`, raw`C:\b`, raw`C:\c`, raw`C:\d`]],
    [raw`C:\a;"C:\b;C:\c`, [raw`C:\a`, raw`C:\b`, raw`C:\c`]],
    [raw`"C:\a;C:\b"x;C:\c`, [raw`C:\a`, raw`C:\bx`, raw`C:\c`]],
    [raw`"C:\a;b"\"c d";C:\e`, [raw`C:\a;b\c d`, raw`C:\e`]],
    [raw`C:\"a b"\bin;C:\c`, [raw`C:\a b\bin`, raw`C:\c`]],
    [raw`C:\"a;b"\bin;C:\c`, [raw`C:\a`, raw`b\bin`, raw`C:\c`]],
    [raw`""C:\a;C:\b`, [raw`C:\a`, raw`C:\b`]],
    [raw`"";C:\a;"`, [raw`C:\a`]],
    [raw`"C:\a";"C:\b"`, [raw`C:\a`, raw`C:\b`]],
  ]
  for (const [paths, folders] of rows) assert.deepEqual(split(paths), folders, paths)
})

test('install.sh tells how to find dale only if the PATH does not have its folder', options, (t) => {
  const { run, bin } = computer(t)
  assert.match(run(script).stdout, /export PATH=/)
  assert.doesNotMatch(run(script, `${bin}:`).stdout, /export PATH=/)
})
