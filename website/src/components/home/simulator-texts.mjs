// The texts of the simulator in the three languages. Each {name} comes from src/simulator.json, so a text has no number.
export const texts = {
  root: {
    // The form of the numbers
    language: 'en',
    memory: 'Free memory, of {memory} GB',
    cases: ['nothing else is open', 'a browser is open', 'a browser and Docker are open'],
    results: {
      dale: {
        title: 'dale ends first, by {by} s',
        text: 'dale takes {dale} s and runs up to {daleMost} tasks at the same time. `make -j4` takes {make} s, because it never runs more than {makeMost}, even with {makeFree} GB or more free.',
      },
      make: {
        title: '`make -j4` ends first, by {by} s',
        text: '`make -j4` takes {make} s, and dale takes {dale} s. dale makes tasks wait to keep {kept} GB for the rest of the computer. `make -j4` leaves only {makeFree} GB.',
      },
      stopped: {
        title: 'The tasks of `make -j4` do not fit',
        text: 'dale takes {dale} s, because some tasks wait for memory. The first {makeMost} tasks of `make -j4` need {short} GB more than there is. What happens then depends on the system: it can use the disk and get slower. So this page gives no time for it.',
      },
    },
    play: { ready: 'Run', playing: 'Pause', paused: 'Continue', over: 'Run again' },
    time: 'Second {second} of {total}',
    phases: { running: '{count} running', ended: '✓ Ended in {seconds} s', stopped: '✗ {short} GB short' },
    states: { waiting: 'waiting', running: 'running', done: 'done' },
    other: 'other programs, {other} GB',
    kept: '{kept} GB kept for the rest of the computer',
    inMemory: 'In the memory',
    outside: 'Waiting or done',
    screen: 'What dale writes on the screen',
    table: { free: 'Free memory', result: 'Result', noTime: 'no time' },
    note: 'The project and the computer are invented, and dale already knows the tasks from three earlier runs. Here a task takes the same time alone or beside others. In a real computer, tasks that run together can make each other slower. With `make`, you can choose another number by hand. Its option `-l` looks at the load of the system, not at the memory.',
  },
  'pt-br': {
    language: 'pt-BR',
    memory: 'Memória livre, de {memory} GB',
    cases: ['nada mais aberto', 'um navegador aberto', 'navegador e Docker abertos'],
    results: {
      dale: {
        title: 'A dale termina primeiro, {by} s antes',
        text: 'A dale leva {dale} s e roda até {daleMost} tarefas ao mesmo tempo. O `make -j4` leva {make} s, porque nunca roda mais de {makeMost}, mesmo com {makeFree} GB ou mais livres.',
      },
      make: {
        title: 'O `make -j4` termina primeiro, {by} s antes',
        text: 'O `make -j4` leva {make} s, e a dale leva {dale} s. A dale faz tarefas esperarem para guardar {kept} GB para o resto do computador. O `make -j4` deixa só {makeFree} GB.',
      },
      stopped: {
        title: 'As tarefas do `make -j4` não cabem',
        text: 'A dale leva {dale} s, porque algumas tarefas esperam por memória. As {makeMost} primeiras tarefas do `make -j4` precisam de {short} GB a mais do que existe. O que acontece depois depende do sistema: ele pode usar o disco e ficar mais lento. Por isso, esta página não dá um tempo para ele.',
      },
    },
    play: { ready: 'Rodar', playing: 'Pausar', paused: 'Continuar', over: 'Rodar de novo' },
    time: 'Segundo {second} de {total}',
    phases: { running: '{count} rodando', ended: '✓ Pronto em {seconds} s', stopped: '✗ Faltam {short} GB' },
    states: { waiting: 'na fila', running: 'rodando', done: 'pronta' },
    other: 'outros programas, {other} GB',
    kept: '{kept} GB para o resto do computador',
    inMemory: 'Na memória',
    outside: 'Na fila ou prontas',
    screen: 'O que a dale escreve na tela',
    table: { free: 'Memória livre', result: 'Resultado', noTime: 'sem tempo' },
    note: 'O projeto e o computador são inventados, e a dale já conhece as tarefas de três rodadas anteriores. Aqui, uma tarefa leva o mesmo tempo sozinha ou ao lado de outras. Num computador de verdade, tarefas que rodam juntas podem deixar umas às outras mais lentas. No `make`, você pode escolher outro número na mão. A opção `-l` dele olha a carga do sistema, e não a memória.',
  },
  es: {
    // Latin America writes 0.3, and "es" alone gives 0,3.
    language: 'es-MX',
    memory: 'Memoria libre, de {memory} GB',
    cases: ['nada más abierto', 'un navegador abierto', 'navegador y Docker abiertos'],
    results: {
      dale: {
        title: 'dale termina primero, {by} s antes',
        text: 'dale tarda {dale} s y ejecuta hasta {daleMost} tareas al mismo tiempo. `make -j4` tarda {make} s, porque nunca ejecuta más de {makeMost}, incluso con {makeFree} GB o más libres.',
      },
      make: {
        title: '`make -j4` termina primero, {by} s antes',
        text: '`make -j4` tarda {make} s, y dale tarda {dale} s. dale hace esperar tareas para guardar {kept} GB para el resto de la computadora. `make -j4` deja solo {makeFree} GB.',
      },
      stopped: {
        title: 'Las tareas de `make -j4` no caben',
        text: 'dale tarda {dale} s, porque algunas tareas esperan memoria. Las primeras {makeMost} tareas de `make -j4` necesitan {short} GB más de lo que hay. Lo que pasa después depende del sistema: puede usar el disco y volverse más lento. Por eso, esta página no da un tiempo para él.',
      },
    },
    play: { ready: 'Ejecutar', playing: 'Pausar', paused: 'Continuar', over: 'Ejecutar de nuevo' },
    time: 'Segundo {second} de {total}',
    phases: { running: '{count} en curso', ended: '✓ Listo en {seconds} s', stopped: '✗ Faltan {short} GB' },
    states: { waiting: 'en espera', running: 'en curso', done: 'lista' },
    other: 'otros programas, {other} GB',
    kept: '{kept} GB para el resto de la computadora',
    inMemory: 'En la memoria',
    outside: 'En espera o listas',
    screen: 'Lo que dale escribe en la pantalla',
    table: { free: 'Memoria libre', result: 'Resultado', noTime: 'sin tiempo' },
    note: 'El proyecto y la computadora son inventados, y dale ya conoce las tareas de tres ejecuciones anteriores. Aquí, una tarea tarda lo mismo sola o al lado de otras. En una computadora real, las tareas que se ejecutan juntas pueden hacerse más lentas unas a otras. Con `make`, puedes elegir otro número a mano. Su opción `-l` mira la carga del sistema, no la memoria.',
  },
}
