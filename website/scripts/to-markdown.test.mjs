import assert from 'node:assert/strict'
import { test } from 'node:test'
import { markdownLink } from '../src/markdown/address.mjs'
import { toMarkdown } from '../src/markdown/to-markdown.mjs'
import { notices } from '../src/notice.mjs'

function markdownOf(body, lang = 'en', banner = '') {
  const html = `<main lang="${lang}">${banner}<h1 class="word">run</h1>${body}</main>`
  return toMarkdown(html, { path: 'a', addressOf: markdownLink, index: '/dale/llms.txt' })
}

/** The text after the title and the notice, which every page has. */
function bodyOf(...parts) {
  return markdownOf(...parts).split('llms.txt](/dale/llms.txt)\n')[1].trim()
}

const line = (code) => `<div class="ec-line"><div class="code">${code}</div></div>`
const block = (language, lines, classes = '') =>
  `<div class="expressive-code"><figure class="frame ${classes}"><figcaption>Terminal window</figcaption><pre data-language="${language}"><code>${lines.map(line).join('')}</code></pre><div class="copy"><button>Copy</button></div></figure></div>`

test('the file starts with the title and says that the language can change, also when the page has no banner', () => {
  const { text, plan } = notices.es
  const start = `# \`run\`\n\n> ${text} [${plan}](/dale/es/blog/roadmap/index.md)\n>\n> Todas las páginas: [llms.txt](/dale/llms.txt)\n`
  assert.equal(markdownOf('', 'es'), start)
  assert.equal(markdownOf('', 'es', `<p data-pagefind-ignore>${text}</p>`), start)
})

test('a block of code keeps its language, its spaces, its tabs and its empty lines', () => {
  const html = block('make', ['<span>test:</span>', '\n', '<span>\t</span><span>npm &amp;&amp; &lt;a&gt;</span>'])
  assert.equal(bodyOf(html), '```make\ntest:\n\n\tnpm && <a>\n```')
})

test('a link to a page goes to its Markdown, and a link to another site stays', () => {
  const html = '<p><a href="/dale/es/reference/if/#x">a</a> <a href="/dale/es/">b</a> <a href="https://a.org/b/">c</a></p>'
  assert.equal(bodyOf(html), '[a](/dale/es/reference/if/index.md#x) [b](/dale/es/index.md) [c](https://a.org/b/)')
})

test('a note of LineByLine names its line in the language of the page', () => {
  const html = `<div class="line-by-line"><p class="legend">Novo</p><ol><li value="3"><span class="number">3</span><span>Chama <code>npm</code>.</span></li></ol></div>`
  assert.equal(bodyOf(html, 'pt-BR'), '- Linha 3: Chama `npm`.')
})

test('a row of PageList has the version and the description', () => {
  const html = `<ul><li><a href="/dale/reference/spawn/"><span>spawn</span> <span class="version-tag" data-pagefind-ignore><span class="sr-only">Planned for version </span>0.2</span> </a><span>Starts a program.</span></li></ul>`
  assert.equal(bodyOf(html), '- [spawn](/dale/reference/spawn/index.md) (Planned for version 0.2): Starts a program.')
})

test('a row of Equal names the two tools', () => {
  const html = `<div class="equal"><div class="row" style="--from:'Make'">${block('make', ['a:'])}<p>Nothing to write</p><p>Why.</p></div></div>`
  assert.equal(bodyOf(html), 'Make:\n\n```make\na:\n```\n\ndale:\n\nNothing to write\n\nWhy.')
})

test('the exercise shows the question and a right answer', () => {
  const html = `<dale-exercise data-start="  " data-solution="  run npm test"><h2>Your turn</h2><label>Write it.</label>
    <div class="sheet">${block('dale', ['task a {'])}<textarea>  </textarea>${block('dale', ['}'])}</div><button>Check</button>
    <div hidden><div data-match="run npm"><p>Wrong.</p></div><div data-match="run npm test"><p>Right.</p></div></div></dale-exercise>`
  assert.equal(bodyOf(html), '## Your turn\n\nWrite it.\n\n**Answer**\n\n```dale\ntask a {\n  run npm test\n}\n```\n\nRight.')
})

test('the simulator becomes the table of its results and its note', () => {
  const html = `<dale-simulator><div><label><input type="radio">11 GB</label><p>6 running</p></div>
    <noscript><table><tr><th>Free memory</th><th>dale</th></tr><tr><td>11 GB</td><td>12 s</td></tr></table></noscript>
    <p data-note>The project is invented.</p></dale-simulator>`
  assert.equal(bodyOf(html), '| Free memory | dale |\n| --- | --- |\n| 11 GB | 12 s |\n\nThe project is invented.')
})

test('an answer of the comparison and its text stand apart, and a | does not break the table', () => {
  const html = `<table role="table"><thead><tr><td></td><th>Bash</th></tr></thead><tbody><tr><th>Asks</th><td><span aria-hidden="true">Bash</span><strong>No</strong><span>You write <code>a | b</code>.</span></td><td class="details">Again</td></tr></tbody></table>`
  assert.equal(bodyOf(html), '|  | Bash |\n| --- | --- |\n| Asks | **No**. You write `a \\| b`. |')
})

test('the error under two columns goes with the code that is wrong', () => {
  const html = `<div class="columns"><div><h3>This does not work</h3><p>a</p></div><div><h3>This works</h3><p>b</p></div></div>${block('terminal', ['error: a'], 'is-terminal')}`
  assert.equal(bodyOf(html), '### This does not work\n\na\n\n```terminal\nerror: a\n```\n\n### This works\n\nb')
})

test('a sign of Markdown in the text stays as text', () => {
  assert.equal(bodyOf('<p>a * b, [c] and &lt;name&gt;</p>'), 'a \\* b, \\[c\\] and \\<name>')
})

test('a tag without a rule stops the build and says where', () => {
  assert.throws(() => bodyOf('<new-part class="x">a</new-part>'), /^Error: a: Markdown version: no rule for <new-part class="x">.*to-markdown\.mjs/)
})
