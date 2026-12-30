const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const editor = require('./editor')
const { builtIns } = require('../src/built-ins')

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

test('a call and a name in a block on one line have their definition and their color, and the next task its own name', async () => {
  const text = 'function up { run ls }\ntask a { needs parallel { b } }\ntask b {\n  if ready { tag = "1" }\n  if ready { run up } else { print tag }\n}\ntask c { help "Last" }\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, '{ run u|p }'), ['a.dale:1'])
  assert.deepEqual(await editor.definition(file, 'parallel { b| }'), ['a.dale:3'])
  assert.deepEqual(await editor.definition(file, 'print ta|g'), ['a.dale:4'])
  assert.deepEqual(await editor.colors(file), ['function up'])
  assert.deepEqual((await editor.complete(file, '{ run u|p }')).map(({ label }) => label), ['up'])
  assert.deepEqual((await editor.complete(file, 'parallel { b| }')).map(({ label }) => label), ['a', 'b', 'c'])
})

test('an option in quotes keeps the color of the option in a question', async () => {
  const text = 'task a {\n  param to: "staging" or "live" = "live" # not old\n  if to is live { print "a" }\n  if to is old { print "a" }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.colors(file), ['enumMember live'])
})

test('check of a function has its definition, its color and its explanation, as run has', async () => {
  const text = 'function is-ready {\n  help "Asks the database"\n}\ntask a {\n  check is-ready {\n    timeout 1m\n  }\n  check curl is-ready {\n    timeout 1m\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'check is-|ready'), ['a.dale:1'])
  assert.deepEqual(await editor.definition(file, 'curl is-|ready'), [])
  assert.deepEqual(await editor.colors(file), ['function is-ready'])
  assert.deepEqual((await editor.complete(file, 'check is|-ready')).map(({ label }) => label), ['is-ready'])
  assert.match(await editor.hover(file, 'check is-|ready'), /Asks the database/)
})

test('a variable is a link in the command of check, but not alone, because check needs a command', async () => {
  const text = 'task a {\n  url = "x"\n  check curl ${url} {\n    timeout 1m\n  }\n  check url {\n    timeout 1m\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'curl ${u|rl}'), ['a.dale:2'])
  assert.deepEqual(await editor.definition(file, 'check u|rl'), [])
  assert.deepEqual(await editor.colors(file), [])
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
  const text = 'task all {\n  param target: text\n  needs parallel {\n    build target=${target}\n    lint\n  }\n}\ntask build {\n}\ntask lint {\n}\n'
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

test('a value that a task changes goes to the place that gave the value that the line reads', async () => {
  const text =
    'env JAVA_HOME: text\n\ntask a {\n  run echo ${JAVA_HOME}/bin\n  JAVA_HOME = "/opt/java-17"\n  run java ${JAVA_HOME}\n  failures = 0\n  failures = failures + 1\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'echo ${JAVA|_HOME}'), ['a.dale:1'])
  assert.deepEqual(await editor.definition(file, 'java ${JAVA|_HOME}'), ['a.dale:5'])
  assert.deepEqual(await editor.definition(file, '= fail|ures + 1'), ['a.dale:7'])
  assert.deepEqual(await editor.definition(file, 'fail|ures = failures + 1'), ['a.dale:8'])
})

test('a value of a calculation, name: number =, join, split and pad goes to its line', async () => {
  const text =
    'task a {\n  last: number = run ./last\n  next = last + 1\n  parts = text tag split "."\n  all = list parts join "-"\n  padded = text next pad left 4 with "0"\n  run push ${next} ${all} ${padded}\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'la|st + 1'), ['a.dale:2'])
  assert.deepEqual(await editor.definition(file, '${ne|xt}'), ['a.dale:3'])
  assert.deepEqual(await editor.definition(file, 'pa|rts join'), ['a.dale:4'])
  assert.deepEqual(await editor.definition(file, '${a|ll}'), ['a.dale:5'])
  assert.deepEqual(await editor.definition(file, '${pad|ded}'), ['a.dale:6'])
})

test('run after name: number = calls and offers a function', async () => {
  const text = 'function last {\n}\ntask a {\n  build: number = run last\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'run la|st'), ['a.dale:1'])
  assert.deepEqual((await editor.complete(file, 'run la|st')).map(({ label }) => label), ['last'])
})

test('a value of any type goes to its line, and a field of a json block is not a value', async () => {
  const text =
    'function last {\n}\ntask a {\n  content = "x"\n  tags: list of version = run last\n  payload = json {\n    content = content\n    base {\n      tags = tags\n    }\n  }\n  hook = "y"\n  run push ${content} ${payload} ${tags} ${hook}\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, '${con|tent}'), ['a.dale:4'])
  assert.deepEqual(await editor.definition(file, '${pay|load}'), ['a.dale:6'])
  assert.deepEqual(await editor.definition(file, '${ta|gs}'), ['a.dale:5'])
  assert.deepEqual(await editor.definition(file, '${ho|ok}'), ['a.dale:12'])
  assert.deepEqual(await editor.definition(file, '= run la|st'), ['a.dale:1'])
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
  project.reportOnDisk('change', 'b.dale')
  assert.deepEqual(await editor.colors(file), [])
  const added = path.join(project.root, 'c.dale')
  fs.writeFileSync(added, 'function up {\n}\n')
  project.reportOnDisk('create', 'c.dale')
  assert.deepEqual(await editor.colors(file), ['function up'])
  fs.rmSync(added)
  project.reportOnDisk('delete', 'c.dale')
  assert.deepEqual(await editor.colors(file), [])
})

test('a definition does not lead to a file of a deleted folder', async () => {
  const project = editor.openProject({ 'a.dale': 'task a {\n  needs x\n}\n', 'old/b.dale': 'task x {\n}\n' })
  const file = project.open('a.dale')
  assert.deepEqual(await editor.definition(file, 'needs |x'), ['old/b.dale:1'])
  fs.rmSync(path.join(project.root, 'old'), { recursive: true })
  project.reportOnDisk('delete', 'old')
  assert.deepEqual(await editor.definition(file, 'needs |x'), [])
})

test('a search of files that fails runs again at the next request', async () => {
  const project = editor.openProject({ 'a.dale': 'task a {\n  needs x\n}\n', 'b.dale': 'task x {\n}\n' })
  const file = project.open('a.dale')
  project.state.searchFails = true
  await assert.rejects(editor.definition(file, 'needs |x'))
  project.state.searchFails = false
  assert.deepEqual(await editor.definition(file, 'needs |x'), ['b.dale:1'])
})

test('the colors update when an open file gets or loses a function without a save', async () => {
  const project = editor.openProject({ 'a.dale': 'task a {\n  run up\n}\n', 'b.dale': 'function up {\n}\n' })
  const file = project.open('a.dale')
  const other = project.open('b.dale')
  await editor.colors(file)
  let updates = 0
  editor.onColorsChange(() => updates++)
  other.change('function up {\n  run ls\n}\n')
  assert.equal(updates, 0)
  other.change('function down {\n}\n')
  assert.equal(updates, 1)
  assert.deepEqual(await editor.colors(file), [])
  other.close()
  assert.equal(updates, 2)
  assert.deepEqual(await editor.colors(file), ['function up'])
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
    'task a {\n  param target: staging or production\n  if target is production and target is prodution {\n  }\n  run echo target is staging\n}\ntask b {\n  if target is staging {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.colors(file), ['enumMember production'])
})

test('an option with a number or a dot has the color of a choice', async () => {
  const text = 'task a {\n  param node: 18 or 3.10 or t3.micro\n  if node is 3.10 or node is t3.micro or node is 3.1 {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.colors(file), ['enumMember 3.10', 'enumMember t3.micro'])
})

test('the values that a call gives to a function have the colors of needs, and those of a program have none', async () => {
  const text =
    'function push {\n}\ntask a {\n  run push target=staging to=${dir}/app port=3 name="a b=c" # x=y\n  run make target=staging\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  const colors = await editor.colors(file)
  assert.deepEqual(colors.filter((each) => !/^(parameter|operator) /.test(each)), ['function push', 'enumMember staging', 'enumMember /app', 'number 3'])
  assert.deepEqual(colors.filter((each) => each.startsWith('parameter')), ['parameter target', 'parameter to', 'parameter port', 'parameter name'])
})

test('a choice has its color in an else if and inside parentheses', async () => {
  const text =
    'task a {\n  param target: staging or production\n  param fast: yes or no\n  if (target is production and fast) or target is local {\n  } else if target is staging {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.colors(file), ['enumMember production', 'enumMember staging'])
  assert.deepEqual(await editor.definition(file, 'if (ta|rget'), ['a.dale:2'])
})

test('the name of a program can be a value, which is a link and never a function', async () => {
  const text = 'function docker {\n  tool = "docker"\n  run ${tool} build .\n  check ${tool} info {\n    timeout 1m\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'run ${to|ol}'), ['a.dale:2'])
  assert.deepEqual(await editor.definition(file, 'check ${to|ol}'), ['a.dale:2'])
  assert.deepEqual(await editor.colors(file), [])
})

test('a word has the color of a choice when an env of the task or of the top of the file lists it', async () => {
  const text =
    'env TIER: staging or production\n\ntask a {\n  env MODE: dev or live\n  if MODE is live {\n  }\n  if TIER is production {\n  }\n}\ntask b {\n  if TIER is staging {\n  }\n  if MODE is dev {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.colors(file), ['enumMember live', 'enumMember production', 'enumMember staging'])
})

test('a command that ends with \\ goes on in the next line, which has no words, calls or tasks of dale', async () => {
  const text =
    'function up {\n}\ntask a {\n  tag = "1"\n  run docker build \\\n    if text ro \\\n    task x \\\n    --tag ${tag} \\\n    run up {\n    print @output\n  }\n  print @root\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.equal(await editor.hover(file, '    i|f'), undefined)
  assert.deepEqual(await editor.definition(file, '    run u|p'), [])
  assert.deepEqual(await editor.definition(file, '${ta|g}'), ['a.dale:4'])
  assert.deepEqual(await editor.colors(file), [])
  const root = (await editor.complete(file, 'text ro|')).find(({ label }) => label === '@root')
  assert.equal(root.insertText, '${@root}')
  const shown = editor.symbols(file).map((each) => [each.name, each.range.start.line, each.range.end.line])
  assert.deepEqual(shown, [
    ['up', 0, 1],
    ['a', 2, 12],
  ])
  assert.match(await editor.hover(file, 'print @ro|ot'), /built in/)
})

test('a name with a letter that is not allowed is not a name', async () => {
  const text = 'task publicação {\n  tag = "1"\n}\ntask b {\n  needs publica\n  print tag\n  print ${maçã}\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(editor.symbols(file).map(({ name }) => name), ['b'])
  assert.deepEqual(await editor.definition(file, 'needs pub|lica\n'), [])
  assert.deepEqual(await editor.definition(file, 'print ta|g'), [])
})

test('a task with 10,000 lines gets its colors in less than two seconds', async () => {
  const text = 'function up {\n}\ntask a {\n' + '  run echo x\n'.repeat(10_000) + '  run up\n}\n'
  const file = editor.openProject({}).openUntitled(text)
  const start = performance.now()
  assert.deepEqual(await editor.colors(file), ['function up'])
  assert.ok(performance.now() - start < 2000)
})

test('the path of an include starts at the folder of tasks.dale, and not at the folder of the file', async () => {
  const project = editor.openProject({
    'api/tasks.dale': '',
    'api/shared.dale': '',
    'api/tasks/a.dale': 'include "shared.dale"\ninclude "b.dale"\ninclude "tasks/b.dale"\n',
    'api/tasks/shared.dale': '',
    'api/tasks/b.dale': '',
    'b.dale': '',
  })
  assert.deepEqual(await editor.links(project.open('api/tasks/a.dale')), [
    ['shared.dale', 'api/shared.dale'],
    ['tasks/b.dale', 'api/tasks/b.dale'],
  ])
})

test('an include links only to a file of the project that exists', async () => {
  const include = ['b.dale', 'tasks/c.dale', '../secret.dale', '/etc/hosts', 'tasks', 'gone.dale', 'out.dale']
  const project = editor.openProject(
    {
      'project/tasks/a.dale': include.map((name) => `include "${name}"\r\n`).join(''),
      'project/b.dale': '',
      'project/tasks/c.dale': '',
      'secret.dale': '',
    },
    { folders: ['project'] },
  )
  fs.symlinkSync(path.join(project.root, 'secret.dale'), path.join(project.root, 'project/out.dale'))
  assert.deepEqual(await editor.links(project.open('project/tasks/a.dale')), [
    ['b.dale', 'project/b.dale'],
    ['tasks/c.dale', 'project/tasks/c.dale'],
  ])
})

test('an include with \\ has no link, because a path of dale uses /', async () => {
  const project = editor.openProject({
    'tasks.dale': 'include "tasks\\b.dale"\ninclude "tasks/b.dale"\n',
    'tasks\\b.dale': '',
    'tasks/b.dale': '',
  })
  assert.deepEqual(await editor.links(project.open('tasks.dale')), [['tasks/b.dale', 'tasks/b.dale']])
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

test('a task with a lock keeps its name, its lines and its explanation', async () => {
  const text = 'task migrate lock database {\n  run ./x\n}\ntask all {\n  needs migrate\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(editor.symbols(file).map(({ name, range }) => [name, range.start.line, range.end.line]), [
    ['migrate', 0, 2],
    ['all', 3, 5],
  ])
  assert.deepEqual(await editor.definition(file, 'needs mi|grate'), ['a.dale:1'])
  assert.match(await editor.hover(file, 'migrate lo|ck'), /same lock/)
})

test('a line break in the help of a task shows as a space', () => {
  const file = editor.openProject({ 'a.dale': 'task a {\n  help "One\\nTwo"\n}\n' }).open('a.dale')
  assert.equal(editor.symbols(file)[0].detail, 'One Two')
})

test('the name of a task shows its params and its help, where it is called and where it is created', async () => {
  const project = editor.openProject({
    'a.dale': 'task a {\n  needs push\n}\n',
    'b.dale': 'task push {\n  help "Sends the image"\n  param target: staging or production\n}\n',
  })
  const shown = await editor.hover(project.open('a.dale'), 'needs pu|sh')
  assert.match(shown, /task push\n  param target: staging or production\n/)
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
  const text = 'task a {\n  run cp ${@root}/x @root\n  run ls ${@home}/.ssh\n  toString = 1\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.match(await editor.hover(file, '${@ro|ot}'), /built in/)
  assert.match(await editor.hover(file, '${@ho|me}'), /your home folder/)
  assert.equal(await editor.hover(file, 'x @ro|ot'), undefined)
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

test('the methods are offered after request and method, and HEAD does not go in a download', async () => {
  const text = 'task a {\n  request \n  x = request P\n  check request \n    method \n  run ./x request \n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  const labels = async (marked) => ((await editor.complete(file, marked)) ?? []).map(({ label }) => label)
  for (const marked of ['{\n  request |', 'x = request P|', 'check request |']) {
    assert.deepEqual((await labels(marked)).toSorted(), ['DELETE', 'GET', 'HEAD', 'OPTIONS', 'PATCH', 'POST', 'PUT', 'QUERY', 'TRACE'], marked)
  }
  assert.ok((await labels('method |')).includes('POST'))
  assert.ok(!(await labels('method |')).includes('HEAD'))
  assert.deepEqual(await labels('./x request |'), [])
})

test('a value in a request is a link, also in check request, and a field of its block is not a value', async () => {
  const text =
    'task a {\n  url = "x"\n  name = "y"\n  check request GET url {\n    query {\n      name = name\n    }\n    header {\n      url = "z"\n    }\n    timeout 1m\n  }\n  run ./x ${url} ${name}\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, 'GET u|rl'), ['a.dale:2'])
  assert.deepEqual(await editor.definition(file, '${u|rl}'), ['a.dale:2'])
  assert.deepEqual(await editor.definition(file, '${na|me}'), ['a.dale:3'])
})

test('a built-in value enters in the form that its place needs', async () => {
  const text = 'task a {\n  print "${}"\n  run cp ro\n  if ar is not [] {\n  }\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  const inserted = async (marked, name) =>
    (await editor.complete(file, marked)).find(({ label }) => label === name)?.insertText
  assert.equal(await inserted('"${|}', '@args'), '@args...')
  assert.equal(await inserted('cp ro|', '@root'), '${@root}')
  assert.equal(await inserted('cp ro|', '@home'), '${@home}')
  assert.equal(await inserted('cp ro|', '@system_temp'), '${@system_temp}')
  assert.equal(await inserted('cp ro|', '@system_cache'), '${@system_cache}')
  assert.equal(await inserted('cp ro|', '@args'), '${@args...}')
  assert.equal(await inserted('if ar|', '@args'), '@args')
  assert.equal(await inserted('task a {|', '@root'), undefined)
})

test('an @ opens the list of the values of dale, and the choice takes the place of the @', async () => {
  const text = 'task a {\n  run cp @\n  if @ is\n  print "${@}"\n  run ssh user@\n  run up name=@\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  const chosen = async (marked) => {
    const root = (await editor.complete(file, marked))?.find(({ label }) => label === '@root')
    return root && [root.insertText, root.filterText, root.range.end.character - root.range.start.character]
  }
  assert.deepEqual(await chosen('cp @|'), ['${@root}', '@root', 1])
  assert.deepEqual(await chosen('if @|'), ['@root', '@root', 1])
  assert.deepEqual(await chosen('"${@|}'), ['@root', '@root', 1])
  assert.deepEqual(await chosen('name=@|'), ['${@root}', '@root', 1])
  assert.equal(await chosen('user@|'), undefined)
})

test('a name without @ is a value of the person, and one with @ is not', async () => {
  const text = 'root = "x"\ntask a {\n  run ls ${root} ${@root}\n}\n'
  const file = editor.openProject({ 'a.dale': text }).open('a.dale')
  assert.deepEqual(await editor.definition(file, '${ro|ot}'), ['a.dale:1'])
  assert.equal(await editor.hover(file, 'ls ${ro|ot}').then((shown) => /built in/.test(shown)), false)
  assert.deepEqual(await editor.definition(file, '${@ro|ot}'), [])
})

test('in the complete examples, each include, called task and inserted value has a destination', async () => {
  const project = editor.start(EXAMPLES)
  const missing = []
  for (const absolute of editor.daleFiles(EXAMPLES)) {
    const name = path.relative(EXAMPLES, absolute)
    // The folders of examples/README.md that hold no complete example: a piece needs the other code of its page,
    // a mistake is wrong on purpose, and a call is a command line.
    if (/^(pieces|wrong|calls)[\\/]/.test(name)) continue
    const file = project.open(name)
    const lines = file.text.split('\n')
    const includes = lines.filter((line) => line.startsWith('include '))
    if ((await editor.links(file)).length !== includes.length) missing.push(`${name}: include`)
    for (const line of lines) {
      const places = [...line.matchAll(/\$\{(@?[\w-]+)/g)].map((match) => [match.index + 2, match[1]])
      const needed = line.match(/^(\s*needs )(?!parallel)([\w-]+)/)
      if (needed) places.push([needed[1].length, needed[2]])
      for (const [start, word] of places) {
        const marked = `${line.slice(0, start)}|${line.slice(start)}`
        const isBuiltIn = Object.hasOwn(builtIns, word)
        const found = isBuiltIn ? await editor.hover(file, marked) : (await editor.definition(file, marked))[0]
        if (!found) missing.push(`${name}: ${line.trim()}`)
      }
    }
  }
  assert.deepEqual(missing, [])
})
