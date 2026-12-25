const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

test('Zed and VS Code have the same snippets', () => {
  const [zed, vscode] = ['zed', 'vscode'].map((editor) =>
    fs.readFileSync(path.join(__dirname, '../..', editor, 'snippets/dale.json'), 'utf8'))
  assert.ok(zed === vscode, 'copy editors/vscode/snippets/dale.json to editors/zed/snippets/')
})
