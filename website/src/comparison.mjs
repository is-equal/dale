// The facts of the comparison table, in the three languages. Each fact has the page that proves it. A fact
// about another tool without a page comes from our own runs, and compare.mdx says how we did them.
// When you change a fact, open its page again and change the date and the versions in each compare.mdx.

/**
 * @typedef {import('./address.mjs').Texts} Texts
 * @typedef {keyof typeof answers} Answer
 * @typedef {{ answer: Answer, href?: string, text: Texts }} Cell
 * @typedef {(page: string) => string} AddressOf
 */

/** @type {AddressOf} */
const bash = (page) => `https://www.gnu.org/software/bash/manual/html_node/${page}.html`
/** @type {AddressOf} */
const make = (page) => `https://www.gnu.org/software/make/manual/html_node/${page}.html`
/** @type {AddressOf} */
const just = (page) => `https://just.systems/man/en/${page}.html`
/** @type {AddressOf} */
const task = (page) => `https://taskfile.dev/docs/${page}`
/** @type {AddressOf} */
const zx = (page) => `https://google.github.io/zx/${page}`

/** @type {(text: string) => Texts} */
const same = (text) => ({ root: text, 'pt-br': text, es: text })
/** @type {(answer: Answer, href: string | undefined, root: string, pt: string, es: string) => Cell} */
const cell = (answer, href, root, pt, es) => ({ answer, href, text: { root, 'pt-br': pt, es } })
/** @type {(number: string, href: string) => Cell} */
const version = (number, href) => cell('yes', href, `Version ${number}.`, `Versão ${number}.`, `Versión ${number}.`)
/** @type {(id: string, root: string, pt: string, es: string, cells: Cell[]) => { id: string, label: Texts, cells: Cell[] }} */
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
  { id: 'dale', name: same('dale') },
]

const goesOn = cell('no', undefined, 'In our run, the program went on.', 'No nosso teste, o programa continuou.', 'En nuestra prueba, el programa siguió.')

export const rows = [
  row('parallel', 'Decides by itself how many tasks run together, by the free memory and CPU', 'Decide sozinha quantas tarefas rodam juntas, pela memória e pela CPU livres', 'Decide sola cuántas tareas se ejecutan juntas, por la memoria y la CPU libres', [
    cell('no', bash('Job-Control-Builtins'), 'You write the limit in the script, with `wait -n`.', 'Você escreve o limite no script, com `wait -n`.', 'Tú escribes el límite en el script, con `wait -n`.'),
    cell('partly', make('Parallel'), 'You set a number with `-j`. With `-l`, it also looks at the load of the system.', 'Você define um número com `-j`. Com `-l`, também olha a carga do sistema.', 'Tú defines un número con `-j`. Con `-l`, también mira la carga del sistema.'),
    cell('no', just('parallelism'), '`[parallel]` runs them together, and you set a number with `--jobs`.', '`[parallel]` roda tudo junto, e você define um número com `--jobs`.', '`[parallel]` ejecuta todo junto, y tú defines un número con `--jobs`.'),
    cell('no', task('reference/cli'), 'You set a number with `--concurrency`.', 'Você define um número com `--concurrency`.', 'Tú defines un número con `--concurrency`.'),
    cell('no', zx('getting-started'), '`Promise.all` starts all of them at once.', '`Promise.all` começa tudo de uma vez.', '`Promise.all` empieza todo a la vez.'),
    cell('yes', '/reference/needs-parallel/', 'With `needs parallel`. It also looks at what each task used the last times.', 'Com `needs parallel`. Também olha o que cada tarefa usou nas últimas vezes.', 'Con `needs parallel`. También mira lo que cada tarea usó las últimas veces.'),
  ]),
  row('check', 'Checks the whole file before the first command', 'Verifica o arquivo inteiro antes do primeiro comando', 'Revisa el archivo entero antes del primer comando', [
    cell('partly', bash('The-Set-Builtin'), 'With `bash -n`, a separate command, and only the syntax.', 'Com `bash -n`, um comando à parte, e só a sintaxe.', 'Con `bash -n`, un comando aparte, y solo la sintaxis.'),
    cell('partly', make('Reading-Makefiles'), 'Reads the whole file first. A missing target can show up halfway.', 'Lê o arquivo inteiro antes. O erro de um alvo que falta pode aparecer só no meio.', 'Lee el archivo entero antes. Un objetivo que falta puede aparecer a mitad de camino.'),
    cell('yes', just('introduction'), 'Syntax and the names of recipes and variables.', 'Sintaxe e nomes de receitas e variáveis.', 'Sintaxis y nombres de recetas y variables.'),
    cell('partly', 'https://github.com/go-task/task/blob/v3.55.0/task.go#L396-L400', 'Reads all the YAML first. A wrong task name can show up halfway.', 'Lê todo o YAML antes. O erro de um nome de tarefa errado pode aparecer só no meio.', 'Lee todo el YAML antes. Un nombre de tarea equivocado puede aparecer a mitad de camino.'),
    cell('partly', zx('cli#non-standard-extension'), 'Node refuses a syntax error first. A wrong name can show up halfway.', 'O Node recusa antes um erro de sintaxe. O erro de um nome errado pode aparecer só no meio.', 'Node rechaza antes un error de sintaxis. Un nombre equivocado puede aparecer a mitad de camino.'),
    cell('yes', '/learn/8/', 'Syntax, names, types and missing programs.', 'Sintaxe, nomes, tipos e programas que faltam.', 'Sintaxis, nombres, tipos y programas que faltan.'),
  ]),
  row('logic', 'Has `if`, loops, text and files in the language itself', 'Traz `if`, laços, texto e arquivos na própria linguagem', 'Trae `if`, bucles, texto y archivos en el propio lenguaje', [
    cell('yes', bash('Compound-Commands'), '`if`, `for` and text. To copy or delete a file, it calls `cp` or `rm`.', '`if`, `for` e texto. Para copiar ou apagar um arquivo, chama `cp` ou `rm`.', '`if`, `for` y texto. Para copiar o borrar un archivo, llama a `cp` o `rm`.'),
    cell('partly', make('Functions'), 'Functions for text, lists and files. The steps are shell.', 'Funções para texto, listas e arquivos. Os passos são shell.', 'Funciones para texto, listas y archivos. Los pasos son shell.'),
    cell('partly', just('functions'), '`if` and functions for text and files. Loops are shell.', '`if` e funções para texto e arquivos. Os laços são shell.', '`if` y funciones para texto y archivos. Los bucles son shell.'),
    cell('partly', task('guide/conditional-execution#conditional-execution-with-if'), '`for` and text functions. An `if` holds a shell command.', '`for` e funções de texto. O `if` leva um comando de shell.', '`for` y funciones de texto. El `if` lleva un comando de shell.'),
    cell('yes', zx('shell#shell'), 'It is JavaScript, with functions for files and commands.', 'É JavaScript, com funções para arquivos e comandos.', 'Es JavaScript, con funciones para archivos y comandos.'),
    cell('partly', '/reference/', '`if`, `for` and text, and it reads files. It writes, copies and deletes them only in a later version.', '`if`, `for` e texto, e lê arquivos. Gravar, copiar e apagar arquivos chega em uma versão posterior.', '`if`, `for` y texto, y lee archivos. Escribir, copiar y borrar archivos llega en una versión posterior.'),
  ]),
  row('params', 'Typed parameters and fixed choices', 'Parâmetros com tipo e opções fixas', 'Parámetros con tipo y opciones fijas', [
    cell('no', bash('Bourne-Shell-Builtins'), '`getopts` reads the options. You check the values, with a `case`.', '`getopts` lê as opções. Você verifica os valores, com um `case`.', '`getopts` lee las opciones. Tú revisas los valores, con un `case`.'),
    cell('no', make('Overriding'), 'They are variables, `NAME=value`. You write the check, with `$(error)`.', 'São variáveis, `NAME=value`. Você escreve a verificação, com `$(error)`.', 'Son variables, `NAME=value`. Tú escribes la revisión, con `$(error)`.'),
    cell('partly', just('recipe-parameters'), 'Has `--name` options, and a `pattern` limits the values. There are no types.', 'Tem opções `--name`, e um `pattern` limita os valores. Não há tipos.', 'Tiene opciones `--name`, y un `pattern` limita los valores. No hay tipos.'),
    cell('partly', task('guide/required-variables#ensuring-required-variables-have-allowed-values'), 'An `enum` limits the values. It does not check types.', 'Um `enum` limita os valores. Não verifica tipos.', 'Un `enum` limita los valores. No revisa tipos.'),
    cell('partly', zx('api#argv'), '`argv` reads the options, and `minimist` can mark one as yes or no. You check the values.', '`argv` lê as opções, e o `minimist` marca uma como sim ou não. Você verifica os valores.', '`argv` lee las opciones, y `minimist` marca una como sí o no. Tú revisas los valores.'),
    cell('yes', '/reference/param/', 'Text, yes or no, list and fixed choices. The type `number` comes in a later version.', 'Texto, sim ou não, lista e opções fixas. O tipo `number` chega em uma versão posterior.', 'Texto, sí o no, lista y opciones fijas. El tipo `number` llega en una versión posterior.'),
  ]),
  row('confirm', 'Asks before a dangerous step', 'Pergunta antes de um passo perigoso', 'Pregunta antes de un paso peligroso', [
    cell('partly', bash('Bash-Builtins'), '`read -p` asks. You write what each answer does.', '`read -p` pergunta. Você escreve o que cada resposta faz.', '`read -p` pregunta. Tú escribes qué hace cada respuesta.'),
    cell('no', make('Recipes'), 'You write the question in the shell.', 'Você escreve a pergunta no shell.', 'Tú escribes la pregunta en el shell.'),
    cell('yes', just('requiring-confirmation-for-recipes'), 'With `[confirm]` on the recipe.', 'Com `[confirm]` na receita.', 'Con `[confirm]` en la receta.'),
    cell('yes', task('guide/conditional-execution#confirmation-prompts'), 'With `prompt`, after the dependencies run.', 'Com `prompt`, depois que as dependências rodam.', 'Con `prompt`, después de ejecutar las dependencias.'),
    cell('partly', zx('api#question'), '`question()` asks. You write what each answer does.', '`question()` pergunta. Você escreve o que cada resposta faz.', '`question()` pregunta. Tú escribes qué hace cada respuesta.'),
    cell('yes', '/reference/confirm/', 'With `confirm`, at the line where you write it.', 'Com `confirm`, na linha em que você escreve.', 'Con `confirm`, en la línea donde lo escribes.'),
  ]),
  row('cleanup', 'Cleans up at the end, also after an error or Ctrl-C', 'Limpa no fim, mesmo depois de um erro ou de Ctrl-C', 'Limpia al final, también después de un error o de Ctrl-C', [
    cell('yes', bash('Bourne-Shell-Builtins'), 'With `trap … EXIT`, one line in the script.', 'Com `trap … EXIT`, uma linha no script.', 'Con `trap … EXIT`, una línea en el script.'),
    cell('partly', make('Interrupts'), 'Ctrl-C can delete the half-made file. There is no cleanup step.', 'Ctrl-C pode apagar o arquivo que ficou incompleto. Não há passo de limpeza.', 'Ctrl-C puede borrar el archivo a medio hacer. No hay paso de limpieza.'),
    cell('no', just('shebang-recipes'), 'A recipe that is a Bash script can use the `trap` of Bash.', 'Uma receita que é um script Bash pode usar o `trap` do Bash.', 'Una receta que es un script de Bash puede usar el `trap` de Bash.'),
    cell('yes', task('guide/errors-and-cleanup#cleanup-with-defer'), 'With `defer`, once the task reaches that line.', 'Com `defer`, depois que a tarefa chega a essa linha.', 'Con `defer`, cuando la tarea ya llegó a esa línea.'),
    cell('partly', 'https://nodejs.org/api/process.html#signal-events', '`finally` runs after an error. For Ctrl-C you write a handler.', 'O `finally` roda depois de um erro. Para Ctrl-C, você escreve o tratamento.', '`finally` se ejecuta después de un error. Para Ctrl-C, tú escribes el manejo.'),
    cell('yes', '/reference/on-exit/', 'With `on exit`.', 'Com `on exit`.', 'Con `on exit`.'),
  ]),
  row('background', 'Stops the programs that a task left in the background', 'Encerra os programas que uma tarefa deixou em segundo plano', 'Detiene los programas que una tarea dejó en segundo plano', [
    cell('partly', bash('Signals'), 'With a `trap` that you write.', 'Com um `trap` que você escreve.', 'Con un `trap` que tú escribes.'),
    cell('no', make('Recipes'), 'It waits for the line of the recipe, and not for what the line left.', 'Espera a linha da receita, e não o que ela deixou.', 'Espera la línea de la receta, y no lo que ella dejó.'),
    cell('no', just('signal-handling'), 'It passes on a `SIGTERM`, but only to a recipe that still runs.', 'Repassa um `SIGTERM`, mas só a uma receita que ainda roda.', 'Pasa un `SIGTERM`, pero solo a una receta que todavía se ejecuta.'),
    cell('no', 'https://github.com/go-task/task/blob/v3.55.0/signals.go', 'On Ctrl-C, it waits for the programs. It does not stop what a task left.', 'No Ctrl-C, espera os programas. Não encerra o que uma tarefa deixou.', 'Con Ctrl-C, espera a los programas. No detiene lo que una tarea dejó.'),
    cell('partly', zx('process-promise#kill'), '`kill()` stops a program and its children, when you call it.', '`kill()` encerra um programa e os filhos dele, quando você chama.', '`kill()` detiene un programa y sus hijos, cuando tú lo llamas.'),
    cell('yes', '/reference/command/', 'When the task ends, in any way. A program that leaves its group stays.', 'Quando a tarefa termina, de qualquer jeito. Um programa que sai do grupo fica.', 'Cuando la tarea termina, de cualquier modo. Un programa que sale de su grupo se queda.'),
  ]),
  row('killed', 'Stops the programs even if the tool itself is killed, with `kill -9`', 'Encerra os programas mesmo se alguém matar a própria ferramenta, com `kill -9`', 'Detiene los programas aunque alguien mate a la propia herramienta, con `kill -9`', [
    goesOn,
    goesOn,
    goesOn,
    goesOn,
    goesOn,
    cell('yes', '/speed/', 'But `on exit` does not run, and a program that leaves its group stays.', 'Mas o `on exit` não roda, e um programa que sai do grupo fica.', 'Pero `on exit` no se ejecuta, y un programa que sale de su grupo se queda.'),
  ]),
  row('secret', 'Hides a secret in the commands and errors that the tool shows', 'Esconde um segredo nos comandos e erros que a ferramenta mostra', 'Oculta un secreto en los comandos y errores que la herramienta muestra', [
    cell('no', bash('The-Set-Builtin'), '`set -x` shows the value.', '`set -x` mostra o valor.', '`set -x` muestra el valor.'),
    cell('partly', make('Echoing'), 'An `@` hides the whole line, and not only the secret.', 'Um `@` esconde a linha inteira, e não só o segredo.', 'Un `@` oculta la línea entera, y no solo el secreto.'),
    cell('partly', just('quiet-recipes'), 'An `@` hides the whole line, and not only the secret.', 'Um `@` esconde a linha inteira, e não só o segredo.', 'Un `@` oculta la línea entera, y no solo el secreto.'),
    cell('yes', task('guide/secret-variables#limits-of-masking'), 'With `secret: true`, in the commands that it shows.', 'Com `secret: true`, nos comandos que mostra.', 'Con `secret: true`, en los comandos que muestra.'),
    cell('partly', zx('configuration#log'), 'You write the function that hides it, in `$.log`.', 'Você escreve a função que o esconde, em `$.log`.', 'Tú escribes la función que lo oculta, en `$.log`.'),
    cell('yes', '/reference/secret/', 'With the type `secret`, it shows the name in place of the value.', 'Com o tipo `secret`, mostra o nome no lugar do valor.', 'Con el tipo `secret`, muestra el nombre en lugar del valor.'),
  ]),
  row('secret-output', 'Hides a secret that a program prints', 'Esconde um segredo que um programa escreve na tela', 'Oculta un secreto que un programa escribe en la pantalla', [
    cell('no', bash('Redirections'), 'You filter the output yourself.', 'Você mesmo filtra a saída.', 'Tú mismo filtras la salida.'),
    cell('no', make('Echoing'), 'An `@` hides the command, and not its output.', 'Um `@` esconde o comando, e não a saída dele.', 'Un `@` oculta el comando, y no su salida.'),
    cell('no', just('quiet-recipes'), 'An `@` hides the command, and not its output.', 'Um `@` esconde o comando, e não a saída dele.', 'Un `@` oculta el comando, y no su salida.'),
    cell('no', task('guide/secret-variables#limits-of-masking'), '`secret: true` does not change the output of a command.', '`secret: true` não muda a saída de um comando.', '`secret: true` no cambia la salida de un comando.'),
    cell('partly', zx('configuration#log'), 'You write the function that hides it, in `$.log`.', 'Você escreve a função que o esconde, em `$.log`.', 'Tú escribes la función que lo oculta, en `$.log`.'),
    cell('partly', '/reference/secret/', 'Not in a plain `run`, where the program writes straight to the terminal.', 'Não num `run` comum, onde o programa escreve direto no terminal.', 'No en un `run` común, donde el programa escribe directamente en la terminal.'),
  ]),
  row('service', 'Waits for a service to be ready', 'Espera um serviço ficar pronto', 'Espera a que un servicio esté listo', [
    cell('no', bash('Looping-Constructs'), 'You write the loop with `until`.', 'Você escreve o laço com `until`.', 'Tú escribes el bucle con `until`.'),
    cell('no', make('Recipes'), 'You write the loop in the shell.', 'Você escreve o laço no shell.', 'Tú escribes el bucle en el shell.'),
    cell('no', just('multi-line-constructs'), 'You write the loop in the shell.', 'Você escreve o laço no shell.', 'Tú escribes el bucle en el shell.'),
    cell('no', task('reference/schema'), 'You write the loop in the shell.', 'Você escreve o laço no shell.', 'Tú escribes el bucle en el shell.'),
    cell('yes', zx('api#retry'), '`retry()` repeats a command, up to a number of times.', '`retry()` repete um comando, até um limite de tentativas.', '`retry()` repite un comando, hasta un número de veces.'),
    cell(
      'yes',
      '/reference/check/',
      `\`check\` repeats a command, with a time limit.`,
      `\`check\` repete um comando, com tempo limite.`,
      `\`check\` repite un comando, con un tiempo límite.`,
    ),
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
    cell('partly', bash('Installing-Bash'), 'Through ports that other projects make.', 'Com versões feitas por outros projetos.', 'Con versiones que hacen otros proyectos.'),
    cell('yes', make('Choosing-the-Shell'), 'Choosing the shell is harder there.', 'Escolher o shell é mais difícil lá.', 'Elegir el shell es más difícil ahí.'),
    cell('yes', just('prerequisites'), 'With the `sh` of Git for Windows, or another shell that you set.', 'Com o `sh` do Git for Windows, ou outro shell que você define.', 'Con el `sh` de Git for Windows, u otro shell que definas.'),
    cell('yes', task('faq#are-shell-core-utilities-available-on-windows'), 'It brings the most common Unix commands.', 'Traz os comandos mais comuns do Unix.', 'Trae los comandos más comunes de Unix.'),
    cell('yes', zx('setup#bash'), 'It needs Bash, or you switch to PowerShell.', 'Precisa do Bash, ou você troca para o PowerShell.', 'Necesita Bash, o cambias a PowerShell.'),
    cell('yes', '/reference/system/', 'Without Bash.', 'Sem o Bash.', 'Sin Bash.'),
  ]),
  row('language', 'A step can be written in Python, JavaScript or another language, in the same file', 'Um passo pode ser escrito em Python, JavaScript ou outra linguagem, no mesmo arquivo', 'Un paso se puede escribir en Python, JavaScript u otro lenguaje, en el mismo archivo', [
    cell('partly', bash('Redirections'), 'As text that you pass to the program, with `<<`.', 'Como texto que você passa ao programa, com `<<`.', 'Como texto que pasas al programa, con `<<`.'),
    cell('partly', make('One-Shell'), 'With `.ONESHELL` and another `SHELL`.', 'Com `.ONESHELL` e outro `SHELL`.', 'Con `.ONESHELL` y otro `SHELL`.'),
    cell('yes', just('shebang-recipes'), 'Each recipe can name its own language on the first line.', 'Cada receita pode dizer a sua linguagem na primeira linha.', 'Cada receta puede indicar su lenguaje en la primera línea.'),
    cell('partly', task('faq#i-can-t-reuse-my-shell-in-a-task-s-commands'), 'The steps are shell. For longer code, the docs suggest a separate file.', 'Os passos são shell. Para código maior, a documentação sugere um arquivo à parte.', 'Los pasos son shell. Para código más largo, la documentación sugiere un archivo aparte.'),
    cell('yes', zx('cli#install'), 'The script is JavaScript, with any package from npm.', 'O script é JavaScript, com qualquer pacote do npm.', 'El script es JavaScript, con cualquier paquete de npm.'),
    cell('no', '/reference/run/', 'The code stays in another file, and `run` calls it.', 'O código fica em outro arquivo, e o `run` o chama.', 'El código queda en otro archivo, y `run` lo llama.'),
  ]),
  row('install', 'Runs without installing anything', 'Roda sem instalar nada', 'Funciona sin instalar nada', [
    cell('yes', bash('What-is-Bash_003f'), 'It is the default shell of the GNU system, so most Linux systems bring it.', 'É o shell padrão do sistema GNU, então a maioria dos Linux já o traz.', 'Es el shell por defecto del sistema GNU, así que la mayoría de los Linux ya lo traen.'),
    cell('partly', 'https://packages.debian.org/stable/build-essential', 'It often comes with the tools that compile C, as on Debian.', 'Costuma vir com as ferramentas que compilam C, como no Debian.', 'Suele venir con las herramientas que compilan C, como en Debian.'),
    cell('no', just('packages'), 'You install one program.', 'Você instala um programa.', 'Instalas un programa.'),
    cell('no', task('installation'), 'You install one program.', 'Você instala um programa.', 'Instalas un programa.'),
    cell('no', zx('setup#requirements'), 'It needs Node.js, Bun or Deno, and the package.', 'Precisa do Node.js, do Bun ou do Deno, e do pacote.', 'Necesita Node.js, Bun o Deno, y el paquete.'),
    cell('no', '/install/', 'You install one program.', 'Você instala um programa.', 'Instalas un programa.'),
  ]),
  row('today', 'You can use it today', 'Dá para usar hoje', 'Se puede usar hoy', [
    version('5.3', 'https://ftp.gnu.org/gnu/bash/'),
    version('4.4.1', 'https://ftp.gnu.org/gnu/make/'),
    version('1.60.0', 'https://github.com/casey/just/releases/tag/1.60.0'),
    version('3.55.0', 'https://github.com/go-task/task/releases/tag/v3.55.0'),
    cell('yes', 'https://github.com/google/zx', 'Version 8.8.5. Its repository was archived on 2026-12-21 and is read-only.', 'Versão 8.8.5. O repositório foi arquivado em 2026-12-21 e é somente leitura.', 'Versión 8.8.5. El repositorio se archivó el 2026-12-21 y es de solo lectura.'),
    cell('partly', 'https://github.com/is-equal/dale/releases/tag/v0.1.2', 'Version 0.1.2. The language can still change before 1.0.', 'Versão 0.1.2. A linguagem ainda pode mudar antes da 1.0.', 'Versión 0.1.2. El lenguaje todavía puede cambiar antes de la 1.0.'),
  ]),
]

/** The rows of the short table, in its order. */
export const shortRows = ['parallel', 'check', 'confirm', 'cache', 'today'].map((id) => {
  const found = rows.find((row) => row.id === id)
  if (!found) throw new Error(`comparison: no row has the id "${id}"`)
  return found
})
