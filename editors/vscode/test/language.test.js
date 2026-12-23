const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const { readLines } = require('../src/line')
const { words, wordAt } = require('../src/words')
const snippets = require('../snippets/dale.json')
const configuration = require('../language-configuration.json')

const SITE = path.join(__dirname, '../../../site')
// The engine of the colors comes from the packages of the site. This folder has no package.
const ENGINE = path.join(SITE, 'node_modules/@shikijs')
const withoutEngine = fs.existsSync(ENGINE) ? false : 'install the packages of site/ to test the colors'

test('each word has the explanation of its reference page', () => {
  for (const { page, says } of words) {
    const text = fs.readFileSync(path.join(SITE, `src/content/docs/reference/${page}.mdx`), 'utf8')
    assert.equal(says, JSON.parse(text.match(/^description: (.+)$/m)[1]), page)
  }
})

test('each word finds its own explanation', () => {
  const lines = {
    'needs parallel {': 'needs-parallel',
    '  env PORT: text': 'env-input',
    '  env PORT = "1"': 'env-define',
    '  in "web" quiet run ls': 'in-run',
    '  in folder {': 'in',
    '  file "a" copy to "b"': 'file-copy',
    '  text all lines': 'text-lines',
    '  timeout 1m': 'check',
  }
  for (const [text, page] of Object.entries(lines)) {
    const [line] = readLines(text)
    assert.equal(wordAt(line, text.search(/\S/) + 1)?.page, page, text)
  }
})

test('no two snippets start with the same words, and each has a description', () => {
  const prefixes = Object.values(snippets).map(({ prefix }) => prefix)
  assert.equal(new Set(prefixes).size, prefixes.length)
  for (const [name, { description }] of Object.entries(snippets)) assert.ok(description, name)
})

test('a name with - or _ is one word', () => {
  const pattern = new RegExp(configuration.wordPattern, 'g')
  assert.deepEqual('run build-api image_name 8080'.match(pattern), ['run', 'build-api', 'image_name', '8080'])
})

test('a line that opens a block makes the next line move in, and a comment does not', () => {
  const pattern = new RegExp(configuration.indentationRules.increaseIndentPattern)
  assert.match('  run docker build --label "#1" {', pattern)
  assert.doesNotMatch('  # like this {', pattern)
})

test('a half-typed run or an open needs parallel does not color the next task', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  for (const open of ['  run', '  run ', '  check ', '  needs parallel {']) {
    const [, , next] = tokenize(`task a {\n${open}\ntask b {\n`)
    assert.ok(next.some(({ text, scopes }) => text === 'task' && scopes.includes('storage.type.dale')), open)
  }
})

test('a line of a command that ends with \\ goes on in the next line', { skip: withoutEngine }, async () => {
  const tokenize = await createTokenizer()
  const [, next] = tokenize('run docker build \\\n  if text\n')
  assert.ok(next.every(({ scopes }) => scopes.length === 1))
})

async function createTokenizer() {
  const textmate = await import(path.join(ENGINE, 'vscode-textmate/dist/index.js'))
  const { createOnigurumaEngine } = await import(path.join(ENGINE, 'engine-oniguruma/dist/index.mjs'))
  const wasm = await import(path.join(ENGINE, 'engine-oniguruma/dist/wasm-inlined.mjs'))
  const grammar = loadGrammar(textmate, await createOnigurumaEngine(wasm))
  return (text) => {
    let state = textmate.INITIAL
    return text.split('\n').map((line) => {
      const result = grammar.tokenizeLine(line, state)
      state = result.ruleStack
      return result.tokens.map((token) => ({ text: line.slice(token.startIndex, token.endIndex), scopes: token.scopes }))
    })
  }
}

function loadGrammar(textmate, engine) {
  const registry = new textmate.Registry({
    onigLib: {
      createOnigScanner: (patterns) => engine.createScanner(patterns),
      createOnigString: (text) => engine.createString(text),
    },
    loadGrammar: () => require('../syntaxes/dale.tmLanguage.json'),
  })
  return registry.loadGrammar('source.dale')
}
