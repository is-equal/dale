// The words around the measured numbers, in the three languages. The numbers are in bench/.

/**
 * @typedef {import('./address.mjs').Locale} Locale
 * @typedef {import('./address.mjs').Texts} Texts
 */

/** @type {(root: string, pt: string, es: string) => Texts} */
const inEach = (root, pt, es) => ({ root, 'pt-br': pt, es })

/** The name of each measure of bench/measures.json. The build fails if one is missing. @type {Record<string, Texts>} */
export const measureNames = {
  start: inEach('Start, with `--help`', 'Início, com `--help`', 'Inicio, con `--help`'),
  empty: inEach('A task that does nothing', 'Uma tarefa que não faz nada', 'Una tarea que no hace nada'),
  list100: inEach('List 100 tasks', 'Listar 100 tarefas', 'Listar 100 tareas'),
  run100: inEach('Run 1 of 100 tasks', 'Rodar 1 de 100 tarefas', 'Ejecutar 1 de 100 tareas'),
  parallel: inEach('8 waits of 1 second at the same time', '8 esperas de 1 segundo ao mesmo tempo', '8 esperas de 1 segundo al mismo tiempo'),
  parallel_new: inEach('8 waits, the first time', '8 esperas, na primeira vez', '8 esperas, la primera vez'),
  lines: inEach('100,000 lines of output', '100 mil linhas de saída', '100 mil líneas de salida'),
  memory: inEach('Memory', 'Memória', 'Memoria'),
  cpu: inEach('CPU while it waits', 'CPU enquanto espera', 'CPU mientras espera'),
  size: inEach('Size of the program', 'Tamanho do programa', 'Tamaño del programa'),
  heavy_time: inEach('Heavy work: time', 'Trabalho pesado: tempo', 'Trabajo pesado: tiempo'),
  heavy_memory: inEach('Heavy work: most memory in use', 'Trabalho pesado: maior uso de memória', 'Trabajo pesado: mayor uso de memoria'),
  heavy_swap: inEach('Heavy work: rounds that wrote to swap', 'Trabalho pesado: rodadas que gravaram no swap', 'Trabajo pesado: rondas que escribieron en el swap'),
}

/** Why dale loses a measure, when it does. A person writes this part. @type {Record<string, Texts>} */
export const lossReasons = {
  empty: inEach(
    'Before the program, dale checks the task and starts a second process, which ends the programs if someone kills dale.',
    'Antes do programa, a dale verifica a tarefa e abre um segundo processo, que encerra os programas se alguém matar a dale.',
    'Antes del programa, dale revisa la tarea y abre un segundo proceso, que termina los programas si alguien mata a dale.',
  ),
  parallel_new: inEach(
    'In the first run, dale does not know yet how much memory each task uses, so it may not start all of them together.',
    'Na primeira vez, a dale ainda não sabe quanta memória cada tarefa usa, então pode não começar todas juntas.',
    'La primera vez, dale todavía no sabe cuánta memoria usa cada tarea, así que puede no empezar todas juntas.',
  ),
}

/**
 * Why a measure changed between versions. A person writes this part. A change without a reason shows only its numbers.
 * @type {{ version: string, measures: string[], text: Texts }[]}
 */
export const versionReasons = []

/** @param {string} sentence */
const capitalized = (sentence) => sentence.charAt(0).toUpperCase() + sentence.slice(1)

/** @param {number} count @param {string} one @param {string} many */
const plural = (count, one, many) => (count === 1 ? one : many)

/**
 * The sentences of the pages. A number arrives already written in the form of the language, and `code` becomes code.
 * A sentence says nothing that another number could make false.
 */
export const texts = {
  root: {
    // The form of the numbers, and of a list of names.
    language: 'en',
    listLanguage: 'en-GB',
    situation: 'Situation',
    fastest: 'The fastest',
    measure: 'Measure',
    time: 'Time',
    spread: 'Fastest and slowest round',
    range: (/** @type {string} */ min, /** @type {string} */ max) => `${min} to ${max}`,
    peak: 'Most memory in use',
    swap: 'Rounds that wrote to swap',
    situations: {
      start: () => 'Start',
      empty: () => 'A small task',
      list100: () => 'List 100 tasks',
      lines: () => '100,000 lines of output',
      parallel: () => '8 waits at the same time',
      parallel_new: () => '8 waits, the first time',
      heavy_time: (/** @type {number} */ steps) => `${steps} heavy steps at the same time`,
    },
    intro: (/** @type {{ version: string, start: string, heavy: string, makes: string }} */ n) =>
      `dale ${n.version} takes ${n.start} to start. In heavy work, it takes ${n.heavy}, and it chooses by itself how many tasks run at the same time. ${n.makes}. The tables and the list below show each measure, also where dale loses.`,
    takes: (/** @type {string} */ tool, /** @type {string} */ time) => `${tool} takes ${time}`,
    cpu: (/** @type {string} */ dale, /** @type {string} */ others) =>
      `While it waits, dale uses ${dale} of one core. The highest number of the other tools is ${others}. The size of zx includes Node.`,
    loses: {
      time: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'takes', 'take')} less time.`,
      memory: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'uses', 'use')} less memory.`,
      size: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'is', 'are')} smaller.`,
      cpu: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'uses', 'use')} less CPU.`,
      swap: (/** @type {string} */ who) => `${who} had fewer rounds that wrote to swap.`,
    },
    noLoss: 'In these numbers, no tool had a lower number than dale.',
    heavy: (/** @type {{ steps: number, makes: string, warmup: number }} */ n) =>
      `${n.steps} steps on a small web server in Go ran together: builds for this system, Linux and Windows, \`go vet\`, the tests and the tests with the race detector. The work uses none of the code of dale, and make runs the same scripts. ${n.makes}, and you choose that number. dale chooses it by itself. Rounds that dale ran before the counted ones, to learn the steps: ${n.warmup}.`,
    runsUpTo: (/** @type {string} */ tool, /** @type {string} */ jobs) => `${tool} runs up to ${jobs} steps at the same time`,
    timeAgainst: (/** @type {string} */ dale, /** @type {string} */ difference, /** @type {number} */ sign, /** @type {string} */ make) =>
      sign === 0
        ? `The median time of dale was ${dale}, the same as that of ${make}.`
        : `The median time of dale was ${dale}, ${difference} ${sign > 0 ? 'more' : 'less'} than that of ${make}.`,
    memoryAgainst: (/** @type {string} */ percent, /** @type {number} */ sign, /** @type {string} */ make) =>
      sign === 0 ? `dale used the same memory as ${make}.` : `dale used ${percent} ${sign > 0 ? 'more' : 'less'} memory than ${make}.`,
    free: (/** @type {string} */ free) => `Before each round, at least ${free} GB of memory were free.`,
    swapIs: 'Swap is the disk that the system uses when the memory ends.',
    noSwap: 'No round wrote to it.',
    someSwap: 'The table shows how many rounds wrote to it.',
    otherComputer: 'We measured on one computer. With another project, another computer or less free memory, the difference can change, and either tool can be the faster one.',
    home: (/** @type {{ steps: number, chip: string, memory: string }} */ n) =>
      `${n.steps} heavy steps on a small web server in Go, on one computer with ${n.chip} and ${n.memory} GB of memory.`,
    homeNobody: (/** @type {number} */ warmup) =>
      `Nobody chose a number of tasks for dale. Rounds that dale ran before the counted ones, to learn the steps: ${warmup}. A first run can be slower.`,
    method: {
      computer: 'Computer',
      cores: (/** @type {number} */ cores, /** @type {string} */ kinds) => `${cores} cores${kinds && ` (${kinds})`}`,
      kinds: { Performance: 'fast', Efficiency: 'efficient' },
      power: { 'plugged in': 'It was plugged in.', 'on battery': 'It was on battery.' },
      date: (/** @type {string} */ dates) => `on ${dates} (UTC)`,
      load: (/** @type {string} */ small, /** @type {string} */ heavy) => `The load at the start was ${small} for the small tasks and ${heavy} for the heavy work.`,
      versions: 'Versions',
      built: (/** @type {string} */ go, /** @type {string} */ commit) => `built with Go ${go} from the commit \`${commit}\``,
      withNode: (/** @type {string} */ zx, /** @type {string} */ node) => `zx ${zx} with Node ${node}`,
      system: 'make and Bash are the ones that come with macOS.',
      work: 'Same work',
      sameWork: 'each tool calls the same program, by its full path, in its usual form. The code of the tasks of each tool is in `bench/work/`.',
      repetition: 'Repetition',
      runs: (/** @type {{ small: number, waits: number, rounds: number }} */ n) =>
        `runs of each small task: ${n.small}. Runs of the 8 waits: ${n.waits}. The order of the tools changed in each round. Rounds of the heavy work with each tool: ${n.rounds}.`,
    },
  },
  'pt-br': {
    language: 'pt-BR',
    listLanguage: 'pt-BR',
    situation: 'Situação',
    fastest: 'O mais rápido',
    measure: 'Medida',
    time: 'Tempo',
    spread: 'Rodada mais rápida e mais lenta',
    range: (/** @type {string} */ min, /** @type {string} */ max) => `${min} a ${max}`,
    peak: 'Maior uso de memória',
    swap: 'Rodadas que gravaram no swap',
    situations: {
      start: () => 'Início',
      empty: () => 'Uma tarefa pequena',
      list100: () => 'Listar 100 tarefas',
      lines: () => '100 mil linhas de saída',
      parallel: () => '8 esperas ao mesmo tempo',
      parallel_new: () => '8 esperas, na primeira vez',
      heavy_time: (/** @type {number} */ steps) => `${steps} passos pesados ao mesmo tempo`,
    },
    intro: (/** @type {{ version: string, start: string, heavy: string, makes: string }} */ n) =>
      `A dale ${n.version} leva ${n.start} para começar. No trabalho pesado, ela leva ${n.heavy} e escolhe sozinha quantas tarefas rodam ao mesmo tempo. ${capitalized(n.makes)}. As tabelas e a lista abaixo mostram cada medida, também onde a dale perde.`,
    takes: (/** @type {string} */ tool, /** @type {string} */ time) => `o ${tool} leva ${time}`,
    cpu: (/** @type {string} */ dale, /** @type {string} */ others) =>
      `Enquanto espera, a dale usa ${dale} de um núcleo. O maior número das outras ferramentas é ${others}. O tamanho do zx inclui o Node.`,
    loses: {
      time: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'leva', 'levam')} menos tempo.`,
      memory: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'usa', 'usam')} menos memória.`,
      size: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'é menor', 'são menores')}.`,
      cpu: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'usa', 'usam')} menos CPU.`,
      swap: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'teve', 'tiveram')} menos rodadas que gravaram no swap.`,
    },
    noLoss: 'Nestes números, nenhuma ferramenta teve um número menor que o da dale.',
    heavy: (/** @type {{ steps: number, makes: string, warmup: number }} */ n) =>
      `${n.steps} passos em um pequeno servidor web em Go rodaram juntos: builds para este sistema, Linux e Windows, \`go vet\`, os testes e os testes com o detector de condições de corrida. O trabalho não usa nada do código da dale, e o make roda os mesmos scripts. ${capitalized(n.makes)}, e quem escolhe esse número é você. A dale escolhe sozinha. Rodadas que a dale fez antes das contadas, para aprender os passos: ${n.warmup}.`,
    runsUpTo: (/** @type {string} */ tool, /** @type {string} */ jobs) => `o ${tool} roda até ${jobs} passos ao mesmo tempo`,
    timeAgainst: (/** @type {string} */ dale, /** @type {string} */ difference, /** @type {number} */ sign, /** @type {string} */ make) =>
      sign === 0
        ? `O tempo mediano da dale foi ${dale}, o mesmo do ${make}.`
        : `O tempo mediano da dale foi ${dale}, ${difference} ${sign > 0 ? 'a mais' : 'a menos'} que o do ${make}.`,
    memoryAgainst: (/** @type {string} */ percent, /** @type {number} */ sign, /** @type {string} */ make) =>
      sign === 0 ? `A dale usou a mesma memória que o ${make}.` : `A dale usou ${percent} ${sign > 0 ? 'mais' : 'menos'} memória que o ${make}.`,
    free: (/** @type {string} */ free) => `Antes de cada rodada, pelo menos ${free} GB de memória estavam livres.`,
    swapIs: 'Swap é o disco que o sistema usa quando a memória acaba.',
    noSwap: 'Nenhuma rodada gravou nele.',
    someSwap: 'A tabela mostra quantas rodadas gravaram nele.',
    otherComputer: 'Medimos em um só computador. Com outro projeto, outro computador ou menos memória livre, a diferença pode mudar, e qualquer uma das ferramentas pode ser a mais rápida.',
    home: (/** @type {{ steps: number, chip: string, memory: string }} */ n) =>
      `${n.steps} passos pesados em um pequeno servidor web em Go, em um computador com ${n.chip} e ${n.memory} GB de memória.`,
    homeNobody: (/** @type {number} */ warmup) =>
      `Ninguém escolheu um número de tarefas para a dale. Rodadas que a dale fez antes das contadas, para aprender os passos: ${warmup}. A primeira vez pode ser mais lenta.`,
    method: {
      computer: 'Computador',
      cores: (/** @type {number} */ cores, /** @type {string} */ kinds) => `${cores} núcleos${kinds && ` (${kinds})`}`,
      kinds: { Performance: 'rápidos', Efficiency: 'econômicos' },
      power: { 'plugged in': 'Estava na tomada.', 'on battery': 'Estava na bateria.' },
      date: (/** @type {string} */ dates) => `em ${dates} (UTC)`,
      load: (/** @type {string} */ small, /** @type {string} */ heavy) => `A carga no começo era ${small} nas tarefas pequenas e ${heavy} no trabalho pesado.`,
      versions: 'Versões',
      built: (/** @type {string} */ go, /** @type {string} */ commit) => `feita com Go ${go} a partir do commit \`${commit}\``,
      withNode: (/** @type {string} */ zx, /** @type {string} */ node) => `zx ${zx} com Node ${node}`,
      system: 'O make e o Bash são os que vêm no macOS.',
      work: 'Mesmo trabalho',
      sameWork: 'cada ferramenta chama o mesmo programa, pelo caminho completo, na forma comum dela. O código das tarefas de cada ferramenta está em `bench/work/`.',
      repetition: 'Repetição',
      runs: (/** @type {{ small: number, waits: number, rounds: number }} */ n) =>
        `execuções de cada tarefa pequena: ${n.small}. Execuções das 8 esperas: ${n.waits}. A ordem das ferramentas mudou a cada rodada. Rodadas do trabalho pesado com cada ferramenta: ${n.rounds}.`,
    },
  },
  es: {
    // Latin America writes 0.3, and "es" alone gives 0,3.
    language: 'es-MX',
    listLanguage: 'es',
    situation: 'Situación',
    fastest: 'El más rápido',
    measure: 'Medida',
    time: 'Tiempo',
    spread: 'Ronda más rápida y más lenta',
    range: (/** @type {string} */ min, /** @type {string} */ max) => `${min} a ${max}`,
    peak: 'Mayor uso de memoria',
    swap: 'Rondas que escribieron en el swap',
    situations: {
      start: () => 'Inicio',
      empty: () => 'Una tarea pequeña',
      list100: () => 'Listar 100 tareas',
      lines: () => '100 mil líneas de salida',
      parallel: () => '8 esperas al mismo tiempo',
      parallel_new: () => '8 esperas, la primera vez',
      heavy_time: (/** @type {number} */ steps) => `${steps} pasos pesados al mismo tiempo`,
    },
    intro: (/** @type {{ version: string, start: string, heavy: string, makes: string }} */ n) =>
      `dale ${n.version} tarda ${n.start} en empezar. En el trabajo pesado, tarda ${n.heavy} y elige por sí solo cuántas tareas se ejecutan al mismo tiempo. ${n.makes}. Las tablas y la lista de abajo muestran cada medida, también dónde pierde dale.`,
    takes: (/** @type {string} */ tool, /** @type {string} */ time) => `${tool} tarda ${time}`,
    cpu: (/** @type {string} */ dale, /** @type {string} */ others) =>
      `Mientras espera, dale usa ${dale} de un núcleo. El número más alto de las otras herramientas es ${others}. El tamaño de zx incluye Node.`,
    loses: {
      time: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'tarda', 'tardan')} menos.`,
      memory: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'usa', 'usan')} menos memoria.`,
      size: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'es más pequeño', 'son más pequeños')}.`,
      cpu: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'usa', 'usan')} menos CPU.`,
      swap: (/** @type {string} */ who, /** @type {number} */ n) => `${who} ${plural(n, 'tuvo', 'tuvieron')} menos rondas que escribieron en el swap.`,
    },
    noLoss: 'En estos números, ninguna herramienta tuvo un número menor que el de dale.',
    heavy: (/** @type {{ steps: number, makes: string, warmup: number }} */ n) =>
      `${n.steps} pasos en un pequeño servidor web en Go se ejecutaron juntos: builds para este sistema, Linux y Windows, \`go vet\`, las pruebas y las pruebas con el detector de condiciones de carrera. El trabajo no usa nada del código de dale, y make ejecuta los mismos scripts. ${n.makes}, y ese número lo eliges tú. dale lo elige por sí solo. Rondas que dale hizo antes de las contadas, para aprender los pasos: ${n.warmup}.`,
    runsUpTo: (/** @type {string} */ tool, /** @type {string} */ jobs) => `${tool} ejecuta hasta ${jobs} pasos al mismo tiempo`,
    timeAgainst: (/** @type {string} */ dale, /** @type {string} */ difference, /** @type {number} */ sign, /** @type {string} */ make) =>
      sign === 0
        ? `El tiempo mediano de dale fue ${dale}, el mismo que el de ${make}.`
        : `El tiempo mediano de dale fue ${dale}, ${difference} ${sign > 0 ? 'más' : 'menos'} que el de ${make}.`,
    memoryAgainst: (/** @type {string} */ percent, /** @type {number} */ sign, /** @type {string} */ make) =>
      sign === 0 ? `dale usó la misma memoria que ${make}.` : `dale usó ${percent} ${sign > 0 ? 'más' : 'menos'} memoria que ${make}.`,
    free: (/** @type {string} */ free) => `Antes de cada ronda, por lo menos ${free} GB de memoria estaban libres.`,
    swapIs: 'Swap es el disco que el sistema usa cuando la memoria se acaba.',
    noSwap: 'Ninguna ronda escribió en él.',
    someSwap: 'La tabla muestra cuántas rondas escribieron en él.',
    otherComputer: 'Medimos en una sola computadora. Con otro proyecto, otra computadora o menos memoria libre, la diferencia puede cambiar, y cualquiera de las herramientas puede ser la más rápida.',
    home: (/** @type {{ steps: number, chip: string, memory: string }} */ n) =>
      `${n.steps} pasos pesados en un pequeño servidor web en Go, en una computadora con ${n.chip} y ${n.memory} GB de memoria.`,
    homeNobody: (/** @type {number} */ warmup) =>
      `Nadie eligió un número de tareas para dale. Rondas que dale hizo antes de las contadas, para aprender los pasos: ${warmup}. La primera vez puede ser más lenta.`,
    method: {
      computer: 'Computadora',
      cores: (/** @type {number} */ cores, /** @type {string} */ kinds) => `${cores} núcleos${kinds && ` (${kinds})`}`,
      kinds: { Performance: 'rápidos', Efficiency: 'eficientes' },
      power: { 'plugged in': 'Estaba conectada a la corriente.', 'on battery': 'Estaba con batería.' },
      date: (/** @type {string} */ dates) => `el ${dates} (UTC)`,
      load: (/** @type {string} */ small, /** @type {string} */ heavy) => `La carga al empezar era ${small} en las tareas pequeñas y ${heavy} en el trabajo pesado.`,
      versions: 'Versiones',
      built: (/** @type {string} */ go, /** @type {string} */ commit) => `hecho con Go ${go} desde el commit \`${commit}\``,
      withNode: (/** @type {string} */ zx, /** @type {string} */ node) => `zx ${zx} con Node ${node}`,
      system: 'make y Bash son los que vienen con macOS.',
      work: 'Mismo trabajo',
      sameWork: 'cada herramienta llama al mismo programa, por su ruta completa, en su forma habitual. El código de las tareas de cada herramienta está en `bench/work/`.',
      repetition: 'Repetición',
      runs: (/** @type {{ small: number, waits: number, rounds: number }} */ n) =>
        `ejecuciones de cada tarea pequeña: ${n.small}. Ejecuciones de las 8 esperas: ${n.waits}. El orden de las herramientas cambió en cada ronda. Rondas del trabajo pesado con cada herramienta: ${n.rounds}.`,
    },
  },
}
