/**
 * The order of the menu. The text of a link is the title of its page.
 * @typedef {{ label: string, translations: Record<string, string>, collapsed: boolean }} Heading
 * @typedef {Heading & { items: Item[] }} Group
 * @typedef {{ slug: string, label: string, translations: Record<string, string> }} Link
 * @typedef {string | Link | Group} Item
 */

/**
 * @template {Item} T
 * @param {string} label
 * @param {string} pt
 * @param {string} es
 * @param {T[]} items
 * @returns {Heading & { items: T[] }}
 */
const group = (label, pt, es, items) => ({
  label,
  translations: { 'pt-BR': pt, es },
  collapsed: true,
  items,
})

/** @type {(label: string, pt: string, es: string, items: Item[]) => Group} */
const openGroup = (...parts) => ({ ...group(...parts), collapsed: false })

/**
 * The groups of the words have names of things, and the recipes have names of actions, because who opens
 * the reference already saw a word, and who opens a recipe has a goal.
 * @type {(Heading & { items: string[] })[]}
 */
export const wordGroups = [
  group('Tasks and functions', 'Tarefas e funções', 'Tareas y funciones', [
    'reference/task',
    'reference/help',
    'reference/needs',
    'reference/needs-parallel',
    'reference/needs-value',
    'reference/confirm',
    'reference/lock',
    'reference/function',
    'reference/return',
    'reference/include',
  ]),
  group('Parameters and environment', 'Parâmetros e ambiente', 'Parámetros y entorno', [
    'reference/param',
    'reference/default',
    'reference/choice',
    'reference/yes-no',
    'reference/number',
    'reference/text',
    'reference/list-of',
    'reference/args',
    'reference/env-input',
    'reference/secret',
    'reference/env-exists',
    'reference/env-define',
    'reference/env-path',
  ]),
  group('Programs and output', 'Programas e saída', 'Programas y salida', [
    'reference/run',
    'reference/in',
    'reference/in-run',
    'reference/stdin',
    'reference/pipe',
    'reference/output',
    'reference/stdout-file',
    'reference/quiet',
    'reference/check',
    'reference/spawn',
    'reference/wait',
    'reference/program',
    'reference/print',
  ]),
  group('Conditions and loops', 'Condições e laços', 'Condiciones y bucles', [
    'reference/if',
    'reference/else',
    'reference/if-else',
    'reference/is',
    'reference/compare',
    'reference/not',
    'reference/and-or',
    'reference/for',
    'reference/skip',
  ]),
  group('Errors and cleanup', 'Erros e limpeza', 'Errores y limpieza', [
    'reference/on-error',
    'reference/fail',
    'reference/on-exit',
    'reference/exit-code',
  ]),
  group('Values', 'Valores', 'Valores', [
    'reference/equals',
    'reference/value',
    'reference/number-value',
    'reference/math',
    'reference/now',
  ]),
  group('Text', 'Texto', 'Texto', [
    'reference/long-text',
    'reference/contains',
    'reference/text-lines',
    'reference/text-split',
    'reference/text-find',
    'reference/text-extract',
    'reference/text-matches',
    'reference/text-replace',
    'reference/text-upper',
    'reference/text-lower',
    'reference/text-trim',
    'reference/text-pad',
    'reference/text-floor',
  ]),
  group('Lists', 'Listas', 'Listas', [
    'reference/list-value',
    'reference/add',
    'reference/list-item',
    'reference/list-size',
    'reference/list-join',
    'reference/list-contains',
    'reference/list-sort',
  ]),
  group('Files and folders', 'Arquivos e pastas', 'Archivos y carpetas', [
    'reference/file-exists',
    'reference/file-size',
    'reference/file-sha256',
    'reference/file-read',
    'reference/file-write',
    'reference/file-append',
    'reference/file-copy',
    'reference/file-move',
    'reference/file-delete',
    'reference/folder-exists',
    'reference/folder-list',
    'reference/folder-glob',
    'reference/folder-create',
    'reference/folder-temporary',
    'reference/folder-copy',
    'reference/folder-move',
    'reference/folder-delete',
  ]),
  group('Paths and system', 'Caminhos e sistema', 'Rutas y sistema', [
    'reference/root',
    'reference/home',
    'reference/system-temp',
    'reference/system-cache',
    'reference/system',
    'reference/system-arch',
    'reference/system-name',
    'reference/system-version',
  ]),
  group('Network', 'Rede', 'Red', [
    'reference/download',
    'reference/request',
    'reference/response',
    'reference/status',
  ]),
  group('JSON', 'JSON', 'JSON', [
    'reference/json-get',
    'reference/json-where',
    'reference/json-keys',
    'reference/json-set',
    'reference/json-new',
    'reference/nil',
  ]),
  group('Version numbers', 'Números de versão', 'Números de versión', [
    'reference/version',
    'reference/version-bump',
    'reference/version-latest',
  ]),
]

/** @type {(Heading & { items: string[] })[]} */
export const recipeGroups = [
  group('Start the project', 'Começar o projeto', 'Empezar el proyecto', [
    'recipes/setup',
    'recipes/each-system',
    'recipes/start-servers',
  ]),
  group('Test and check', 'Testar e verificar', 'Probar y revisar', [
    'recipes/test',
    'recipes/lint-changed',
    'recipes/git-hook',
    'recipes/pass-options',
    'recipes/clean-up',
    'recipes/test-with-server',
    'recipes/check-generated',
    'recipes/json-answer',
  ]),
  group('Build and package', 'Fazer o build e empacotar', 'Construir y empaquetar', [
    'recipes/for-each-app',
    'recipes/build-changed',
    'recipes/git-version',
    'recipes/package-version',
    'recipes/package-release',
  ]),
  group('Publish', 'Publicar', 'Publicar', [
    'recipes/check-before',
    'recipes/release',
    'recipes/build-first',
    'recipes/choose-target',
    'recipes/secret',
    'recipes/push-image',
    'recipes/deploy-server',
    'recipes/keep-history',
  ]),
  group('Keep the project tidy', 'Manter o projeto em ordem', 'Mantener el proyecto en orden', [
    'recipes/reuse-steps',
    'recipes/split-file',
    'recipes/build-options',
    'recipes/replace-text',
    'recipes/delete-files',
    'recipes/clean-docker',
    'recipes/back-up-database',
  ]),
]

const steps = Array.from({ length: 8 }, (_, index) => `learn/${index + 1}`)

const guides = openGroup('Using dale', 'Usar a dale', 'Usar dale', [
  'reference/command',
  'reference/rules',
  'reference/cheat-sheet',
  'built-in-values',
  'ai',
  'colors',
  'speed',
])

// The title of the page is the name of its group.
const allRecipes = { slug: 'recipes', label: 'All recipes', translations: { 'pt-BR': 'Todas as receitas', es: 'Todas las recetas' } }

/**
 * A group is a link of the top bar and has its own menu. A page outside the groups has no menu.
 * @type {Item[]}
 */
export const sidebar = [
  group('Learn', 'Aprender', 'Aprender', [
    'install',
    openGroup('Tutorial', 'Passo a passo', 'Paso a paso', steps),
    'from-bash-or-make',
    'compare',
    openGroup('Recipes', 'Receitas', 'Recetas', [allRecipes, ...recipeGroups]),
  ]),
  group('Reference', 'Referência', 'Referencia', ['reference', guides, ...wordGroups]),
  'blog',
  'blog/roadmap',
  'blog/dale-0-1',
  'blog/dale-0-1-1',
  'blog/dale-0-1-2',
]
