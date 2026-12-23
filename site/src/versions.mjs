// The plan of the versions, in order, in the three languages. It is a draft, and no version is released.
// A word that no version lists belongs to the first one, so a new word needs no line here.
const inEach = (root, pt, es) => ({ root, 'pt-br': pt, es })
const feature = (label, href) => ({ label, href: typeof href === 'string' ? inEach(href, href, href) : href })

// The text of a tag comes before the number of the version.
export const statuses = {
  planned: {
    label: inEach('Planned', 'Planejada', 'Planeada'),
    tag: inEach('Planned for version', 'Planejada para a versão', 'Planeada para la versión'),
  },
}

// A version can also have "deprecated", a list of { word, replacement }: from this version on, a reader
// uses the replacement. Both are pages of words, such as 'reference/run'.

export const versions = [
  {
    id: '0.1',
    status: 'planned',
    name: inEach('Run the tasks of a project', 'Rodar as tarefas de um projeto', 'Ejecutar las tareas de un proyecto'),
    goal: inEach(
      'One file for the commands that are now in the Makefile and in scripts.',
      'Um arquivo para os comandos que hoje ficam no Makefile e em scripts.',
      'Un archivo para los comandos que hoy están en el Makefile y en scripts.',
    ),
    words: [],
    features: [
      feature(inEach('The command `dale`', 'O comando `dale`', 'El comando `dale`'), '/reference/command/'),
      feature(inEach('`--check` looks for mistakes', '`--check` procura erros', '`--check` busca errores'), '/reference/command/#--check'),
      feature(inEach('`--fmt` formats the files', '`--fmt` formata os arquivos', '`--fmt` da formato a los archivos'), '/reference/command/#--fmt'),
      feature(inEach('`--dry-run` shows the plan', '`--dry-run` mostra o plano', '`--dry-run` muestra el plan'), '/reference/command/#--dry-run'),
      feature(inEach('`--confirm` for a pipeline', '`--confirm` para um pipeline', '`--confirm` para un pipeline'), '/reference/command/#--confirm'),
      feature(
        inEach('The time and the progress in the terminal', 'O tempo e o progresso no terminal', 'El tiempo y el progreso en la terminal'),
        inEach('/reference/command/#what-the-terminal-shows', '/reference/command/#o-que-o-terminal-mostra', '/reference/command/#qué-muestra-la-terminal'),
      ),
      feature(
        inEach('macOS and Linux', 'macOS e Linux', 'macOS y Linux'),
        inEach('/reference/rules/#macos-linux-and-windows', '/reference/rules/#macos-linux-e-windows', '/reference/rules/#macos-linux-y-windows'),
      ),
    ],
  },
  {
    id: '0.2',
    status: 'planned',
    name: inEach('Services, parallel work and Windows', 'Serviços, trabalho em paralelo e Windows', 'Servicios, trabajo en paralelo y Windows'),
    goal: inEach(
      'A task starts several programs, waits for them and stops them, on the three systems.',
      'Uma tarefa inicia vários programas, espera por eles e encerra todos, nos três sistemas.',
      'Una tarea inicia varios programas, los espera y los detiene, en los tres sistemas.',
    ),
    words: ['reference/needs-parallel', 'reference/lock', 'reference/spawn', 'reference/check', 'reference/json-set'],
    features: [
      feature(
        inEach('Tested on Windows', 'Testada no Windows', 'Probada en Windows'),
        inEach('/reference/rules/#macos-linux-and-windows', '/reference/rules/#macos-linux-e-windows', '/reference/rules/#macos-linux-y-windows'),
      ),
    ],
  },
  {
    id: '0.3',
    status: 'planned',
    name: inEach('Editors and AI', 'Editores e IA', 'Editores e IA'),
    goal: inEach(
      'An editor and an AI understand the tasks without running them.',
      'Um editor e uma IA entendem as tarefas sem rodar nenhuma.',
      'Un editor y una IA entienden las tareas sin ejecutar ninguna.',
    ),
    words: [],
    features: [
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
  feature(inEach('A cache that the team shares', 'Um cache dividido com a equipe', 'Una caché compartida con el equipo')),
  feature(inEach('Run tasks on other machines', 'Rodar tarefas em outras máquinas', 'Ejecutar tareas en otras máquinas')),
]
