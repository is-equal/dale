// The versions, in order, in the three languages: what a released one has, and the plan of the others.
// A word that no version lists belongs to the first one, so a new word needs no line here.

/**
 * @typedef {import('./address.mjs').Texts} Texts
 * @typedef {{ label: Texts, href?: Texts }} Feature
 * @typedef {{ id: string, status: keyof typeof statuses, name: Texts, goal: Texts, words: string[], features: Feature[] }} Version
 */

/** @type {(root: string, pt: string, es: string) => Texts} */
const inEach = (root, pt, es) => ({ root, 'pt-br': pt, es })

/** @type {(label: Texts, href?: string | Texts) => Feature} */
const feature = (label, href) => ({ label, href: typeof href === 'string' ? inEach(href, href, href) : href })

// The text of a tag comes before the number of the version.
export const statuses = {
  released: {
    label: inEach('Released', 'Lançada', 'Publicada'),
    tag: inEach('Works since version', 'Funciona desde a versão', 'Funciona desde la versión'),
  },
  planned: {
    label: inEach('Planned', 'Planejada', 'Planeada'),
    tag: inEach('Planned for version', 'Planejada para a versão', 'Planeada para la versión'),
  },
}

const systems = inEach('/reference/rules/#macos-linux-and-windows', '/reference/rules/#macos-linux-e-windows', '/reference/rules/#macos-linux-y-windows')

/** @type {Version[]} */
export const versions = [
  {
    id: '0.1',
    status: 'released',
    name: inEach('Replace the Makefile', 'Trocar o Makefile', 'Reemplazar el Makefile'),
    goal: inEach(
      'The tasks of a project in one file, on macOS, Linux and Windows.',
      'As tarefas de um projeto em um arquivo, no macOS, no Linux e no Windows.',
      'Las tareas de un proyecto en un archivo, en macOS, Linux y Windows.',
    ),
    words: [],
    features: [
      feature(inEach('The command `dale`', 'O comando `dale`', 'El comando `dale`'), '/reference/command/'),
      feature(inEach('`--check` looks for mistakes', '`--check` procura erros', '`--check` busca errores'), '/reference/command/#--check'),
      feature(inEach('`--dry-run` shows the plan', '`--dry-run` mostra o plano', '`--dry-run` muestra el plan'), '/reference/command/#--dry-run'),
      feature(inEach('`--confirm` for a pipeline', '`--confirm` para um pipeline', '`--confirm` para un pipeline'), '/reference/command/#--confirm'),
      feature(
        inEach('The time and the progress in the terminal', 'O tempo e o progresso no terminal', 'El tiempo y el progreso en la terminal'),
        inEach('/reference/command/#what-the-terminal-shows', '/reference/command/#o-que-o-terminal-mostra', '/reference/command/#qué-muestra-la-terminal'),
      ),
      feature(inEach('macOS, Linux and Windows', 'macOS, Linux e Windows', 'macOS, Linux y Windows'), systems),
    ],
  },
  {
    id: '0.2',
    status: 'planned',
    name: inEach('Replace the scripts', 'Trocar os scripts', 'Reemplazar los scripts'),
    goal: inEach(
      'The work with files, text and services that now needs a Bash script.',
      'O trabalho com arquivos, textos e serviços que hoje pede um script em Bash.',
      'El trabajo con archivos, textos y servicios que hoy necesita un script en Bash.',
    ),
    words: [
      'reference/include',
      'reference/number',
      'reference/number-value',
      'reference/compare',
      'reference/math',
      'reference/env-exists',
      'reference/env-path',
      'reference/skip',
      'reference/exit-code',
      'reference/home',
      'reference/system-temp',
      'reference/system-cache',
      'reference/system-arch',
      'reference/system-name',
      'reference/file-size',
      'reference/file-sha256',
      'reference/file-write',
      'reference/file-append',
      'reference/file-copy',
      'reference/file-delete',
      'reference/folder-list',
      'reference/folder-create',
      'reference/folder-temporary',
      'reference/folder-copy',
      'reference/folder-delete',
      'reference/text-find',
      'reference/text-matches',
      'reference/text-replace',
      'reference/text-split',
      'reference/text-upper',
      'reference/list-contains',
      'reference/list-item',
      'reference/list-join',
      'reference/list-sort',
      'reference/stdout-file',
      'reference/spawn',
      'reference/lock',
      'reference/download',
      'reference/status',
    ],
    features: [
      feature(
        inEach('Write, copy and delete files and folders', 'Gravar, copiar e apagar arquivos e pastas', 'Escribir, copiar y borrar archivos y carpetas'),
        '/reference/file-write/',
      ),
      feature(inEach('Search and change text', 'Procurar e mudar texto', 'Buscar y cambiar texto'), '/reference/text-find/'),
      feature(inEach('Split a text and take one item of a list', 'Dividir um texto e pegar um item de uma lista', 'Dividir un texto y tomar un elemento de una lista'), '/reference/text-split/'),
      feature(inEach('Sort a list and search in it', 'Ordenar uma lista e procurar nela', 'Ordenar una lista y buscar en ella'), '/reference/list-sort/'),
      feature(
        inEach('Repeat a number of times', 'Repetir um número de vezes', 'Repetir un número de veces'),
        inEach('/reference/for/#repeat-a-number-of-times', '/reference/for/#repetir-um-número-de-vezes', '/reference/for/#repetir-un-número-de-veces'),
      ),
      feature(inEach('Tasks in several files', 'Tarefas em vários arquivos', 'Tareas en varios archivos'), '/reference/include/'),
      feature(inEach('`--env-file` reads a `.env`', '`--env-file` lê um `.env`', '`--env-file` lee un `.env`'), '/reference/command/#--env-file'),
      feature(inEach('Sums with whole numbers', 'Contas com números inteiros', 'Cuentas con números enteros'), '/reference/math/'),
      feature(
        inEach('The time in seconds, with `now "seconds"`', 'A hora em segundos, com `now "seconds"`', 'La hora en segundos, con `now "seconds"`'),
        inEach('/reference/now/#how-much-time-has-passed', '/reference/now/#quanto-tempo-passou', '/reference/now/#cuánto-tiempo-pasó'),
      ),
      feature(
        inEach('The full path of a program', 'O caminho completo de um programa', 'La ruta completa de un programa'),
        inEach('/reference/program/#the-full-path', '/reference/program/#o-caminho-completo', '/reference/program/#la-ruta-completa'),
      ),
      feature(inEach('Start a server, use it and stop it', 'Iniciar um servidor, usar e encerrar', 'Iniciar un servidor, usarlo y detenerlo'), '/reference/spawn/'),
      feature(inEach('One task at a time on the computer', 'Uma tarefa por vez no computador', 'Una tarea a la vez en la computadora'), '/reference/lock/'),
      feature(inEach('Download a file and check its checksum', 'Baixar um arquivo e conferir o checksum', 'Descargar un archivo y revisar su suma de verificación'), '/reference/download/'),
    ],
  },
  {
    id: '0.3',
    status: 'planned',
    name: inEach('Work with data and versions', 'Trabalhar com dados e versões', 'Trabajar con datos y versiones'),
    goal: inEach(
      'JSON without `jq`, and the next version of a project without a sum by hand.',
      'JSON sem o `jq`, e a próxima versão de um projeto sem conta à mão.',
      'JSON sin `jq`, y la próxima versión de un proyecto sin cuentas a mano.',
    ),
    words: [
      'reference/json-get',
      'reference/json-where',
      'reference/json-keys',
      'reference/json-set',
      'reference/json-new',
      'reference/nil',
      'reference/version',
      'reference/version-bump',
      'reference/version-latest',
      'reference/system-version',
      'reference/wait',
      'reference/file-move',
      'reference/folder-move',
      'reference/list-size',
      'reference/text-lower',
      'reference/text-trim',
      'reference/text-pad',
      'reference/text-floor',
      'reference/request',
      'reference/response',
    ],
    features: [
      feature(inEach('Read, filter and change JSON', 'Ler, filtrar e mudar JSON', 'Leer, filtrar y cambiar JSON'), '/reference/json-get/'),
      feature(inEach('Compare versions and calculate the next one', 'Comparar versões e calcular a próxima', 'Comparar versiones y calcular la próxima'), '/reference/version/'),
      feature(inEach('Call an API and read its answer', 'Chamar uma API e ler a resposta', 'Llamar a una API y leer su respuesta'), '/reference/request/'),
      feature(
        inEach('Remove a folder from the `PATH`', 'Tirar uma pasta do `PATH`', 'Quitar una carpeta del `PATH`'),
        inEach('/reference/env-path/#remove-a-folder-or-ask-for-it', '/reference/env-path/#tirar-uma-pasta-ou-perguntar-por-ela', '/reference/env-path/#quitar-una-carpeta-o-preguntar-por-ella'),
      ),
    ],
  },
  {
    id: '0.4',
    status: 'planned',
    name: inEach('Editors and AI', 'Editores e IA', 'Editores e IA'),
    goal: inEach(
      'An editor and an AI understand the tasks without running them.',
      'Um editor e uma IA entendem as tarefas sem rodar nenhuma.',
      'Un editor y una IA entienden las tareas sin ejecutar ninguna.',
    ),
    words: [],
    features: [
      feature(inEach('`--fmt` formats the files', '`--fmt` formata os arquivos', '`--fmt` da formato a los archivos'), '/reference/command/#--fmt'),
      feature(
        inEach('An AI asks about the tasks, by MCP', 'Uma IA pergunta sobre as tarefas, por MCP', 'Una IA pregunta sobre las tareas, por MCP'),
        inEach('/ai/#mcp-it-asks-it-does-not-run', '/ai/#mcp-pergunta-não-executa', '/ai/#mcp-pregunta-no-ejecuta'),
      ),
      feature(
        inEach('The effects of a task, in JSON', 'Os efeitos de uma tarefa, em JSON', 'Los efectos de una tarea, en JSON'),
        inEach('/ai/#the-effects-come-from-the-file', '/ai/#os-efeitos-saem-do-arquivo', '/ai/#los-efectos-salen-del-archivo'),
      ),
      feature(
        inEach('The VS Code extension, published', 'A extensão do VS Code, publicada', 'La extensión de VS Code, publicada'),
        '/colors/',
      ),
    ],
  },
  {
    id: '1.0',
    status: 'planned',
    name: inEach('Stable language', 'Linguagem estável', 'Lenguaje estable'),
    goal: inEach('An update does not break your file.', 'Uma atualização não quebra o seu arquivo.', 'Una actualización no rompe tu archivo.'),
    words: [],
    features: [
      feature(
        inEach(
          'A file that works in 1.0 keeps working in every 1.x',
          'Um arquivo que funciona na 1.0 continua funcionando em toda 1.x',
          'Un archivo que funciona en la 1.0 sigue funcionando en toda 1.x',
        ),
      ),
    ],
  },
]

export const notPlanned = [
  feature(inEach('Skip what did not change', 'Pular o que não mudou', 'Omitir lo que no cambió'), '/recipes/build-changed/'),
  feature(inEach('A cache that the team shares', 'Um cache compartilhado com a equipe', 'Una caché compartida con el equipo')),
  feature(inEach('Run tasks on other machines', 'Rodar tarefas em outras máquinas', 'Ejecutar tareas en otras máquinas')),
]
