// The facts of the comparison table, in the three languages. Each fact has the page that proves it.
// When you change a fact, open its page again and change the date and the versions in compare.mdx.
const bash = (page) => `https://www.gnu.org/software/bash/manual/html_node/${page}.html`
const make = (page) => `https://www.gnu.org/software/make/manual/html_node/${page}.html`
const just = (page) => `https://just.systems/man/en/${page}.html`
const task = (page) => `https://taskfile.dev/docs/${page}`
const zx = (page) => `https://google.github.io/zx/${page}`

const same = (text) => ({ root: text, 'pt-br': text, es: text })
const cell = (answer, href, root, pt, es) => ({ answer, href, text: { root, 'pt-br': pt, es } })
const version = (number, href) => cell('yes', href, `Version ${number}.`, `Versão ${number}.`, `Versión ${number}.`)
const row = (id, root, pt, es, cells) => ({ id, label: { root, 'pt-br': pt, es }, cells })

export const answers = {
  yes: { root: 'Yes', 'pt-br': 'Sim', es: 'Sí' },
  partly: { root: 'Partly', 'pt-br': 'Em parte', es: 'En parte' },
  no: { root: 'No', 'pt-br': 'Não', es: 'No' },
}

// The order is the order of the cells of each row.
export const tools = [
  { id: 'bash', name: same('Bash') },
  { id: 'make', name: same('Make') },
  { id: 'just', name: same('just') },
  { id: 'task', name: same('Task') },
  { id: 'zx', name: same('zx') },
  { id: 'dale', name: { root: 'dale (planned)', 'pt-br': 'dale (planejado)', es: 'dale (planeado)' } },
]

export const rows = [
  row('check', 'Checks the whole file before the first command', 'Verifica o arquivo inteiro antes do primeiro comando', 'Revisa el archivo entero antes del primer comando', [
    cell('no', bash('The-Set-Builtin'), '`bash -n` checks only the syntax, and you run it yourself.', '`bash -n` verifica só a sintaxe, e é você quem roda.', '`bash -n` revisa solo la sintaxis, y lo ejecutas tú.'),
    cell('partly', make('Reading-Makefiles'), 'Reads the whole file first. A missing target can show up halfway.', 'Lê o arquivo inteiro antes. Um alvo que falta pode aparecer no meio.', 'Lee el archivo entero antes. Un objetivo que falta puede aparecer a mitad de camino.'),
    cell('yes', just('introduction'), 'Syntax and the names of recipes and variables.', 'Sintaxe e nomes de receitas e variáveis.', 'Sintaxis y nombres de recetas y variables.'),
    cell('partly', 'https://github.com/go-task/task/blob/v3.55.0/task.go#L396-L400', 'Reads all the YAML first. A wrong task name can show up halfway.', 'Lê todo o YAML antes. Um nome de tarefa errado pode aparecer no meio.', 'Lee todo el YAML antes. Un nombre de tarea equivocado puede aparecer a mitad de camino.'),
    cell('partly', zx('cli#non-standard-extension'), 'Node refuses a syntax error first. A wrong name can show up halfway.', 'O Node recusa antes um erro de sintaxe. Um nome errado pode aparecer no meio.', 'Node rechaza antes un error de sintaxis. Un nombre equivocado puede aparecer a mitad de camino.'),
    cell('yes', '/learn/8/', 'Syntax, names, types and missing programs.', 'Sintaxe, nomes, tipos e programas que faltam.', 'Sintaxis, nombres, tipos y programas que faltan.'),
  ]),
  row('logic', 'Has its own logic, without the shell: if, for, files, text', 'Tem lógica própria, sem o shell: if, for, arquivos, texto', 'Tiene lógica propia, sin el shell: if, for, archivos, texto', [
    cell('no', bash('Compound-Commands'), 'It is the shell, with `if`, `for` and text.', 'Ele é o shell, com `if`, `for` e texto.', 'Es el shell, con `if`, `for` y texto.'),
    cell('partly', make('Functions'), 'Functions for text, lists and files. The steps are shell.', 'Funções para texto, listas e arquivos. Os passos são shell.', 'Funciones para texto, listas y archivos. Los pasos son shell.'),
    cell('partly', just('functions'), '`if` and functions for text and files. Loops are shell.', '`if` e funções para texto e arquivos. Os laços são shell.', '`if` y funciones para texto y archivos. Los bucles son shell.'),
    cell('partly', task('guide/conditional-execution#conditional-execution-with-if'), '`for` and text functions. An `if` holds a shell command.', '`for` e funções de texto. O `if` leva um comando de shell.', '`for` y funciones de texto. El `if` lleva un comando de shell.'),
    cell('yes', zx('shell#shell'), 'It is JavaScript, with functions for files and commands.', 'É JavaScript, com funções para arquivos e comandos.', 'Es JavaScript, con funciones para archivos y comandos.'),
    cell('yes', '/reference/', '`if`, `for`, `file`, `folder` and `text`.', '`if`, `for`, `file`, `folder` e `text`.', '`if`, `for`, `file`, `folder` y `text`.'),
  ]),
  row('params', 'Typed parameters and fixed choices', 'Parâmetros com tipo e opções fixas', 'Parámetros con tipo y opciones fijas', [
    cell('no', bash('Positional-Parameters'), 'They arrive as `$1`, `$2`. You write the check.', 'Chegam como `$1`, `$2`. Você escreve a verificação.', 'Llegan como `$1`, `$2`. Tú escribes la revisión.'),
    cell('no', make('Overriding'), 'It accepts any `NAME=value`.', 'Aceita qualquer `NOME=valor`.', 'Acepta cualquier `NOMBRE=valor`.'),
    cell('partly', just('recipe-parameters'), 'A `pattern` limits the values. There are no types.', 'Um `pattern` limita os valores. Não há tipos.', 'Un `pattern` limita los valores. No hay tipos.'),
    cell('partly', task('guide/required-variables#ensuring-required-variables-have-allowed-values'), 'An `enum` limits the values. It does not check types.', 'Um `enum` limita os valores. Não verifica tipos.', 'Un `enum` limita los valores. No revisa tipos.'),
    cell('no', zx('api#argv'), 'They arrive in `argv`. You write the check.', 'Chegam em `argv`. Você escreve a verificação.', 'Llegan en `argv`. Tú escribes la revisión.'),
    cell('yes', '/reference/param/', 'Text, number, yes or no, list and fixed choices.', 'Texto, número, sim ou não, lista e opções fixas.', 'Texto, número, sí o no, lista y opciones fijas.'),
  ]),
  row('confirm', 'Asks before a dangerous step', 'Pergunta antes de um passo perigoso', 'Pregunta antes de un paso peligroso', [
    cell('no', bash('Bash-Builtins'), 'You write the question with `read -p`.', 'Você escreve a pergunta com `read -p`.', 'Tú escribes la pregunta con `read -p`.'),
    cell('no', make('Recipes'), 'You write the question in the shell.', 'Você escreve a pergunta no shell.', 'Tú escribes la pregunta en el shell.'),
    cell('yes', just('requiring-confirmation-for-recipes'), 'With `[confirm]` on the recipe.', 'Com `[confirm]` na receita.', 'Con `[confirm]` en la receta.'),
    cell('yes', task('guide/conditional-execution#confirmation-prompts'), 'With `prompt`, after the dependencies run.', 'Com `prompt`, depois que as dependências rodam.', 'Con `prompt`, después de ejecutar las dependencias.'),
    cell('no', zx('api#question'), 'You write the question with `question()`.', 'Você escreve a pergunta com `question()`.', 'Tú escribes la pregunta con `question()`.'),
    cell('yes', '/reference/confirm/', 'With `confirm`, once, before anything runs.', 'Com `confirm`, uma vez, antes de qualquer passo.', 'Con `confirm`, una vez, antes de cualquier paso.'),
  ]),
  row('cleanup', 'Cleans up at the end, also after an error or Ctrl-C', 'Limpa no fim, também depois de um erro ou de Ctrl-C', 'Limpia al final, también después de un error o de Ctrl-C', [
    cell('yes', bash('Bourne-Shell-Builtins'), 'With `trap … EXIT`, in each script.', 'Com `trap … EXIT`, em cada script.', 'Con `trap … EXIT`, en cada script.'),
    cell('partly', make('Interrupts'), 'Ctrl-C can delete the half-made file. There is no cleanup step.', 'Ctrl-C pode apagar o arquivo pela metade. Não há passo de limpeza.', 'Ctrl-C puede borrar el archivo a medio hacer. No hay paso de limpieza.'),
    cell('no', just('dependencies'), 'A step after the recipe runs only if the recipe succeeds.', 'O passo depois da receita só roda se ela der certo.', 'El paso después de la receta solo se ejecuta si esta sale bien.'),
    cell('yes', task('guide/errors-and-cleanup#cleanup-with-defer'), 'With `defer`, once the task reaches that line.', 'Com `defer`, depois que a tarefa chega a essa linha.', 'Con `defer`, cuando la tarea ya llegó a esa línea.'),
    cell('partly', 'https://nodejs.org/api/process.html#signal-events', '`finally` runs after an error. For Ctrl-C you write a handler.', 'O `finally` roda depois de um erro. Para Ctrl-C, você escreve o tratamento.', '`finally` se ejecuta después de un error. Para Ctrl-C, tú escribes el manejo.'),
    cell('yes', '/reference/on-exit/', 'With `on exit`.', 'Com `on exit`.', 'Con `on exit`.'),
  ]),
  row('service', 'Waits for a service to be ready', 'Espera um serviço ficar pronto', 'Espera a que un servicio esté listo', [
    cell('no', bash('Looping-Constructs'), 'You write the loop with `until`.', 'Você escreve o laço com `until`.', 'Tú escribes el bucle con `until`.'),
    cell('no', make('Recipes'), 'You write the loop in the shell.', 'Você escreve o laço no shell.', 'Tú escribes el bucle en el shell.'),
    cell('no', just('multi-line-constructs'), 'You write the loop in the shell.', 'Você escreve o laço no shell.', 'Tú escribes el bucle en el shell.'),
    cell('no', task('reference/schema'), 'You write the loop in the shell.', 'Você escreve o laço no shell.', 'Tú escribes el bucle en el shell.'),
    cell('yes', zx('api#retry'), '`retry()` repeats a command, up to a number of times.', '`retry()` repete um comando, até um número de vezes.', '`retry()` repite un comando, hasta un número de veces.'),
    cell('yes', '/reference/check/', '`check` repeats a command, with a time limit.', '`check` repete um comando, com tempo limite.', '`check` repite un comando, con un tiempo límite.'),
  ]),
  row('cache', 'Skips what did not change', 'Pula o que não mudou', 'Omite lo que no cambió', [
    cell('no', bash('Bash-Conditional-Expressions'), '`-nt` compares the dates of two files. You write the rest.', '`-nt` compara as datas de dois arquivos. Você escreve o resto.', '`-nt` compara las fechas de dos archivos. Tú escribes el resto.'),
    cell('yes', make('Rule-Syntax'), 'It compares the dates of the files.', 'Compara as datas dos arquivos.', 'Compara las fechas de los archivos.'),
    cell('partly', just('cached-recipes'), '`[cache]` exists, but it is still unstable.', '`[cache]` existe, mas ainda é instável.', '`[cache]` existe, pero todavía es inestable.'),
    cell('yes', task('guide/up-to-date'), 'It compares the content of the `sources`.', 'Compara o conteúdo dos `sources`.', 'Compara el contenido de los `sources`.'),
    cell('no', zx('api'), 'You write the comparison in the script.', 'Você escreve a comparação no script.', 'Tú escribes la comparación en el script.'),
    cell('no', '/recipes/build-changed/', 'A recipe with git does part of it.', 'Uma receita com git faz uma parte.', 'Una receta con git hace una parte.'),
  ]),
  row('windows', 'Works on Windows', 'Funciona no Windows', 'Funciona en Windows', [
    cell('partly', bash('Installing-Bash'), 'Through ports that other projects make.', 'Por versões que outros projetos fazem.', 'Con versiones que hacen otros proyectos.'),
    cell('yes', make('Choosing-the-Shell'), 'Choosing the shell is harder there.', 'Escolher o shell é mais difícil lá.', 'Elegir el shell es más difícil ahí.'),
    cell('yes', just('prerequisites'), 'It needs `sh`, or you set another shell.', 'Precisa do `sh`, ou você define outro shell.', 'Necesita `sh`, o defines otro shell.'),
    cell('yes', task('faq#are-shell-core-utilities-available-on-windows'), 'It brings the most common Unix commands.', 'Traz os comandos mais comuns do Unix.', 'Trae los comandos más comunes de Unix.'),
    cell('yes', zx('setup#bash'), 'It needs Bash, or you switch to PowerShell.', 'Precisa do Bash, ou você troca para o PowerShell.', 'Necesita Bash, o cambias a PowerShell.'),
    cell('yes', '/versions/', 'The same file works there, without Bash. See in which version.', 'O mesmo arquivo funciona lá, sem o Bash. Veja em qual versão.', 'El mismo archivo funciona ahí, sin Bash. Mira en qué versión.'),
  ]),
  row('today', 'You can use it today', 'Dá para usar hoje', 'Se puede usar hoy', [
    version('5.3', 'https://ftp.gnu.org/gnu/bash/'),
    version('4.4.1', 'https://ftp.gnu.org/gnu/make/'),
    version('1.60.0', 'https://github.com/casey/just/releases/tag/1.60.0'),
    version('3.55.0', 'https://github.com/go-task/task/releases/tag/v3.55.0'),
    version('8.8.5', 'https://github.com/google/zx/releases/tag/8.8.5'),
    cell('no', undefined, 'It is a design. There is nothing to install.', 'Ainda está em projeto. Não há nada para instalar.', 'Es un diseño. No hay nada que instalar.'),
  ]),
]
