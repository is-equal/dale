// The order of the menu. The text of a link is the title of its page.
const group = (label, pt, es, items) => ({
  label,
  translations: { 'pt-BR': pt, es },
  collapsed: true,
  items,
})

const openGroup = (...parts) => ({ ...group(...parts), collapsed: false })

export const wordGroups = [
  group('Create tasks', 'Criar tarefas', 'Crear tareas', [
    'reference/task',
    'reference/help',
    'reference/needs',
    'reference/needs-parallel',
    'reference/needs-value',
    'reference/function',
    'reference/return',
  ]),
  group('Receive values', 'Receber valores', 'Recibir valores', [
    'reference/param',
    'reference/default',
    'reference/args',
    'reference/choice',
    'reference/yes-no',
    'reference/number',
    'reference/text',
    'reference/list-of',
    'reference/env-input',
    'reference/secret',
  ]),
  group('Run programs', 'Rodar programas', 'Ejecutar programas', [
    'reference/run',
    'reference/stdin',
    'reference/output',
    'reference/value',
    'reference/list-value',
    'reference/in',
    'reference/in-run',
    'reference/env-define',
    'reference/env-path',
    'reference/quiet',
    'reference/spawn',
    'reference/wait',
    'reference/print',
  ]),
  group('Decide and repeat', 'Decidir e repetir', 'Decidir y repetir', [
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
  group('Keep results', 'Guardar resultados', 'Guardar resultados', [
    'reference/equals',
    'reference/math',
    'reference/number-value',
    'reference/add',
    'reference/list-item',
    'reference/list-size',
    'reference/list-join',
    'reference/root',
    'reference/system',
    'reference/system-arch',
    'reference/system-name',
    'reference/system-version',
    'reference/contains',
    'reference/text-lines',
    'reference/text-split',
    'reference/text-find',
    'reference/text-extract',
    'reference/text-replace',
    'reference/text-upper',
    'reference/text-lower',
    'reference/text-trim',
    'reference/text-pad',
    'reference/text-floor',
    'reference/now',
  ]),
  group('JSON', 'JSON', 'JSON', [
    'reference/json-get',
    'reference/json-where',
    'reference/json-keys',
    'reference/json-set',
    'reference/json-new',
    'reference/nil',
  ]),
  group('Versions', 'Versões', 'Versiones', [
    'reference/version',
    'reference/version-bump',
    'reference/version-latest',
  ]),
  group('Handle failures', 'Lidar com falhas', 'Manejar fallas', [
    'reference/on-error',
    'reference/fail',
    'reference/on-exit',
    'reference/exit-code',
    'reference/check',
  ]),
  group('Protect', 'Proteger', 'Proteger', [
    'reference/confirm',
    'reference/lock',
  ]),
  group('Organize files', 'Organizar arquivos', 'Organizar archivos', [
    'reference/include',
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
    'reference/folder-copy',
    'reference/folder-move',
    'reference/folder-delete',
  ]),
]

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
  'ai',
  'reference/cheat-sheet',
  'reference/rules',
  'built-in-values',
  'colors',
])

// The title of the page is the name of its group.
const allRecipes = { slug: 'recipes', label: 'All recipes', translations: { 'pt-BR': 'Todas as receitas', es: 'Todas las recetas' } }

/** A group is a link of the top bar and has its own menu. A page outside the groups has no menu. */
export const sidebar = [
  group('Learn', 'Aprender', 'Aprender', [
    openGroup('Tutorial', 'Passo a passo', 'Paso a paso', steps),
    'from-bash-or-make',
    openGroup('Recipes', 'Receitas', 'Recetas', [allRecipes, ...recipeGroups]),
  ]),
  group('Reference', 'Referência', 'Referencia', ['reference', guides, ...wordGroups]),
  'blog',
  'blog/roadmap',
]
