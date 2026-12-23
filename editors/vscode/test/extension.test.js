const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const editor = require('./editor')

const EXAMPLES = path.join(__dirname, '../../../examples')

test('needs goes to the task and run goes to the function', async () => {
  const project = editor.openProject({
    'tasks.dale': 'task build-api {\n  needs lint_all\n  x = in "web" run make-it a=1\n}\n',
    'tasks/more.dale': 'function make-it {\n}\n\ntask lint_all {\n}\n',
  })
  const file = project.open('tasks.dale')
  assert.deepEqual(await editor.definition(file, 'needs lint|_all'), ['tasks/more.dale:4'])
  assert.deepEqual(await editor.definition(file, 'run make-|it'), ['tasks/more.dale:1'])
})

test('run of a program does not go to a task with the same name', async () => {
  const file = editor.openProject({ 'a.dale': 'task test {\n  run test -f x\n}\n' }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'run te|st'), [])
})

test('a call in a text, a comment or the arguments of a program is not a call', async () => {
  const text = 'function up {\n}\ntask a {\n  # run up now\n  print "run up here"\n  run docker run up\n  check wget run up {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, '# run u|p'), [])
  assert.deepEqual(await editor.definition(file, '"run u|p'), [])
  assert.deepEqual(await editor.definition(file, 'docker run u|p'), [])
  assert.deepEqual(await editor.colors(file), [])
})

test('a line of needs parallel is a call, also after a line that ends with ${name}', async () => {
  const text = 'task all {\n  param env: text\n  needs parallel {\n    build env=${env}\n    lint\n  }\n}\ntask build {\n}\ntask lint {\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, '    li|nt'), ['a.dale:10'])
})

test('a variable goes to the last value before it in the same task, then to the top of a file', async () => {
  const project = editor.openProject({
    'a.dale': 'task a {\n  tag = "1"\n  print tag\n}\n\ntask b {\n  tag = "2"\n  run push my:${tag} ${registry}\n}\n',
    'b.dale': 'registry = "x"\n\ntask c {\n  registry_2 = "y"\n}\n',
  })
  const file = project.open('a.dale')
  assert.deepEqual(await editor.definition(file, 'print ta|g'), ['a.dale:2'])
  assert.deepEqual(await editor.definition(file, '${ta|g}'), ['a.dale:7'])
  assert.deepEqual(await editor.definition(file, '${reg|istry}'), ['b.dale:1'])
})

test('a task with an open block does not take the values of the next task', async () => {
  const text = 'task a {\n  if x {\n    print tag\n}\n\ntask b {\n  tag = "2"\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'print t|ag'), [])
  assert.deepEqual(editor.symbols(file).map(({ name }) => name), ['a', 'b'])
})

test('only the folder of the file is searched when the window has more than one', async () => {
  const files = { 'one/a.dale': 'task a {\n  needs setup\n}\n', 'two/b.dale': 'task setup {\n}\n' }
  const file = editor.openProject(files, { folders: ['one', 'two'] }).open('one/a.dale')
  assert.deepEqual(await editor.definition(file, 'needs set|up'), [])
})

test('a name in two files gives the two places', async () => {
  const files = { 'a.dale': 'task a {\n  needs x\n}\n', 'b.dale': 'task x {\n}\n', 'c.dale': '\ntask x {\n}\n' }
  const file = editor.openProject(files).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'needs |x'), ['b.dale:1', 'c.dale:2'])
})

test('a large file and a file that is not text do not stop the search', async () => {
  const project = editor.openProject({
    'a.dale': 'task a {\n  needs x\n  needs big\n}\n',
    'b.dale': Buffer.from([0, 255, 254, 0, 10, 200]),
    'c.dale': 'task big {\n}\n' + '#\n'.repeat(600_000),
    'd.dale': 'task x {\n}\n',
  })
  fs.symlinkSync(path.join(project.root, 'gone'), path.join(project.root, 'broken.dale'))
  const file = project.open('a.dale')
  assert.deepEqual(await editor.definition(file, 'needs |x'), ['d.dale:1'])
  assert.deepEqual(await editor.definition(file, 'needs b|ig'), [])
})

test('a change of the text does not read the other files again', async () => {
  const project = editor.openProject({ 'a.dale': 'task a {\n  run up\n}\n', 'b.dale': 'function up {\n}\n' })
  const file = project.open('a.dale')
  assert.deepEqual(await editor.colors(file), ['function up'])
  const { searches, reads } = project.state
  file.change(file.text + '# more\n')
  assert.deepEqual(await editor.colors(file), ['function up'])
  assert.deepEqual([project.state.searches, project.state.reads], [searches, reads])
})

test('a file that changes, appears or goes away on disk changes the names', async () => {
  const project = editor.openProject({ 'a.dale': 'task a {\n  run up\n}\n', 'b.dale': 'function up {\n}\n' })
  const file = project.open('a.dale')
  const other = path.join(project.root, 'b.dale')
  await editor.colors(file)
  fs.writeFileSync(other, 'function down {\n}\n')
  project.state.watcher.change.fire(editor.Uri.file(other))
  assert.deepEqual(await editor.colors(file), [])
  const added = path.join(project.root, 'c.dale')
  fs.writeFileSync(added, 'function up {\n}\n')
  project.state.watcher.create.fire(editor.Uri.file(added))
  assert.deepEqual(await editor.colors(file), ['function up'])
  fs.rmSync(added)
  project.state.watcher.delete.fire(editor.Uri.file(added))
  assert.deepEqual(await editor.colors(file), [])
})

test('the text of an open file wins over the file on disk', async () => {
  const project = editor.openProject({ 'a.dale': 'task a {\n  needs new\n}\n', 'b.dale': 'task old {\n}\n' })
  const file = project.open('a.dale')
  project.open('b.dale').change('task new {\n}\n')
  assert.deepEqual(await editor.definition(file, 'needs n|ew'), ['b.dale:1'])
})

test('a cancelled request gives no colors', async () => {
  const file = editor.openProject({ 'a.dale': 'function up {\n}\ntask a {\n  run up\n}\n' }).open('a.dale')
  assert.equal(await editor.colors(file, { isCancellationRequested: true }), undefined)
})

test('a word has the color of a choice only when the param lists it', async () => {
  const text =
    'task a {\n  param env: staging or production\n  if env is production and env is prodution {\n  }\n  run echo env is staging\n}\ntask b {\n  if env is staging {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.colors(file), ['enumMember production'])
})

test('an include links to a file of the project, from this folder up to the root', async () => {
  const include = ['b.dale', 'tasks/c.dale', '../../secret.dale', '/etc/hosts', 'folder', 'gone.dale', 'out.dale']
  const project = editor.openProject(
    {
      'project/tasks/a.dale': include.map((name) => `include "${name}"\r\n`).join(''),
      'project/tasks/b.dale': '',
      'project/tasks/c.dale': '',
      'project/tasks/folder/x.txt': '',
      'secret.dale': '',
    },
    { folders: ['project'] },
  )
  fs.symlinkSync(path.join(project.root, 'secret.dale'), path.join(project.root, 'project/tasks/out.dale'))
  assert.deepEqual(await editor.links(project.open('project/tasks/a.dale')), [
    ['b.dale', 'project/tasks/b.dale'],
    ['tasks/c.dale', 'project/tasks/c.dale'],
  ])
})

test('a file that was never saved has an outline and definitions, and no links', async () => {
  const file = editor.openProject({}).openUntitled('include "a.dale"\ntask a {\n  needs b\n}\ntask b {\n}\n')
  assert.deepEqual(await editor.definition(file, 'needs |b'), ['Untitled-1:5'])
  assert.deepEqual(editor.symbols(file).map(({ name }) => name), ['a', 'b'])
  assert.deepEqual(await editor.links(file), [])
})

test('the outline shows each task and function with its help, from the first line to the last', () => {
  const text = '# x\r\ntask build {\r\n\thelp "Builds \\"it\\""\r\n\tif a {\r\n\t}\r\n}\r\n\r\nfunction up {\r\n}\r\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  const shown = editor.symbols(file).map((each) => [each.name, each.detail, each.range.start.line, each.range.end.line])
  assert.deepEqual(shown, [
    ['build', 'Builds "it"', 1, 5],
    ['up', 'function', 7, 8],
  ])
})

test('the name of a task shows its params and its help, where it is called and where it is created', async () => {
  const project = editor.openProject({
    'a.dale': 'task a {\n  needs push\n}\n',
    'b.dale': 'task push {\n  help "Sends the image"\n  param env: staging or production\n}\n',
  })
  const shown = await editor.hover(project.open('a.dale'), 'needs pu|sh')
  assert.match(shown, /task push\n  param env: staging or production\n/)
  assert.match(shown, /Sends the image/)
  assert.equal(await editor.hover(project.open('b.dale'), 'task pu|sh'), shown)
})

test('the help of a task cannot add an image or a link to the explanation', async () => {
  const text = 'task a {\n  help "![x](https://example.com/x.png)"\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.doesNotMatch(await editor.hover(file, 'task |a'), /!\[x\]\(/)
})

test('a word of dale has an explanation, but not inside a text, a comment or a command', async () => {
  const text =
    '# print it\ntask a {\n  x = file "file.txt" exists\n  run print file\n  print "if not"\n  if not x {\n  } else {\n  }\n  y = "a" if x else "b"\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.match(await editor.hover(file, 'fi|le "'), /\*\*file exists\*\*/)
  assert.match(await editor.hover(file, 'exi|sts'), /\*\*file exists\*\*/)
  assert.match(await editor.hover(file, '} el|se'), /\*\*else\*\*/)
  assert.match(await editor.hover(file, 'x el|se'), /\*\*value if … else\*\*/)
  assert.equal(await editor.hover(file, '# pr|int'), undefined)
  assert.equal(await editor.hover(file, 'run pri|nt'), undefined)
  assert.equal(await editor.hover(file, '"i|f not'), undefined)
})

test('a built-in value has an explanation where it is a value', async () => {
  const text = 'task a {\n  run cp ${root}/x root\n  toString = 1\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.match(await editor.hover(file, '${ro|ot}'), /built in/)
  assert.equal(await editor.hover(file, 'x ro|ot'), undefined)
  assert.equal(await editor.hover(file, 'toStr|ing'), undefined)
})

test('needs offers the tasks and run offers the functions, first those of this file', async () => {
  const project = editor.openProject({
    'a.dale': 'task a {\n  needs \n  run b\n  needs parallel {\n    x\n  }\n  run docker b\n}\nfunction z {\n}\n',
    'b.dale': 'function b {\n}\ntask c {\n}\n',
  })
  const file = project.open('a.dale')
  const labels = (items) => items.toSorted((a, b) => (a.sortText < b.sortText ? -1 : 1)).map(({ label }) => label)
  assert.deepEqual(labels(await editor.complete(file, 'needs |\n')), ['a', 'c'])
  assert.deepEqual(labels(await editor.complete(file, 'run b|')), ['z', 'b'])
  assert.deepEqual(labels(await editor.complete(file, '    x|')), ['a', 'c'])
  assert.ok(!(await editor.complete(file, 'docker b|')).some(({ label }) => label === 'z'))
})

test('a built-in value enters in the form that its place needs', async () => {
  const text = 'task a {\n  print "${}"\n  run cp ro\n  if ar is not [] {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  const inserted = async (marked, name) =>
    (await editor.complete(file, marked)).find(({ label }) => label === name)?.insertText
  assert.equal(await inserted('"${|}', 'args'), 'args...')
  assert.equal(await inserted('cp ro|', 'root'), '${root}')
  assert.equal(await inserted('cp ro|', 'args'), '${args...}')
  assert.equal(await inserted('if ar|', 'args'), 'args')
  assert.equal(await inserted('task a {|', 'root'), undefined)
})

test('in the examples, each include, called task and inserted value has a destination', async () => {
  const project = editor.start(EXAMPLES)
  const missing = []
  for (const absolute of editor.daleFiles(EXAMPLES)) {
    const name = path.relative(EXAMPLES, absolute)
    const file = project.open(name)
    const lines = file.text.split('\n')
    const includes = lines.filter((line) => line.startsWith('include '))
    if ((await editor.links(file)).length !== includes.length) missing.push(`${name}: include`)
    for (const line of lines) {
      const places = [...line.matchAll(/\$\{([\w-]+)/g)].map((match) => [match.index + 2, match[1]])
      const needed = line.match(/^(\s*needs )(?!parallel)([\w-]+)/)
      if (needed) places.push([needed[1].length, needed[2]])
      for (const [start, word] of places) {
        const marked = `${line.slice(0, start)}|${line.slice(start)}`
        const isBuiltIn = ['root', 'args', 'output', 'exit_code'].includes(word)
        const found = isBuiltIn ? await editor.hover(file, marked) : (await editor.definition(file, marked))[0]
        if (!found) missing.push(`${name}: ${line.trim()}`)
      }
    }
  }
  assert.deepEqual(missing, [])
})
