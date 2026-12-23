import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { compareExamples, examplesOfPages, listFiles, writeExamples } from './example-files.mjs'
import { formatProblems } from './format-problems.mjs'

const docs = fileURLToPath(new URL('../src/content/docs/', import.meta.url))
const examples = fileURLToPath(new URL('../../examples/', import.meta.url))

// The files that an include of a page names. The page shows only the file that includes them.
const includedFiles = {
  'recipes/split-file/tasks/api.dale': 'task check-api {\n  in "api" run go test ./...\n}\n',
  'recipes/split-file/tasks/web.dale': 'task check-web {\n  in "web" run npm test\n}\n',
  'words/include/release.dale': 'task release {\n  run ./release.sh\n}\n',
  'words/include/tasks/web.dale': 'task check-web {\n  in "web" run npm test\n}\n',
  'words/include/tasks/api.dale': 'task check-api {\n  in "api" run go test ./...\n}\n',
  'words/include/tasks/docker.dale': 'task image {\n  run docker build --tag my-app:latest .\n}\n',
}

function formatProblemsOfPages() {
  return listFiles(docs)
    .filter((path) => path.endsWith('.mdx'))
    .flatMap((path) =>
      formatProblems(path, readFileSync(join(docs, path), 'utf8')),
    )
}

try {
  const wanted = examplesOfPages(docs, includedFiles)
  const { outdated, unknown } = compareExamples(examples, wanted)
  const onlyCheck = process.argv.includes('--check')
  if (!onlyCheck) writeExamples(examples, wanted, outdated)

  const problems = [
    ...formatProblemsOfPages(),
    ...[...wanted].flatMap(([path, text]) => formatProblems(path, text)),
    ...(onlyCheck ? outdated : []).map((path) => `${path}: differs from its page. Run "npm run examples".`),
    ...unknown.map((path) => `${path}: no page writes this file. Delete it, or name it in the "example" of a page.`),
  ]
  if (problems.length > 0) throw new Error(`${problems.length} problems in the examples\n${problems.join('\n')}`)
  console.log(onlyCheck ? `examples: ${wanted.size} files equal the pages` : `examples: ${outdated.length} of ${wanted.size} files written`)
} catch (error) {
  console.error(`examples: ${error.message}`)
  process.exitCode = 1
}
