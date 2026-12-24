# Arquitetura da dale

Como o código se divide, como a dale inicia e para programas, como decide quantas tarefas rodam e como escreve na tela. As regras da linguagem estão em [language.md](language.md). A dale é um programa só, em Go, sem serviço de fundo.

## 1. As partes

![As partes do código: o arquivo passa por syntax, check e plan até run, que pergunta ao schedule e usa o process; terminal escreve na tela](diagrams/partes.svg)

| Pacote | O que faz | Não faz |
|---|---|---|
| `cmd/dale` | lê a linha de comando, acha e lê o arquivo, faz o `--check` e devolve o código de saída | nenhuma regra da linguagem |
| `internal/diagnostic` | a tabela de erros e avisos, e o desenho deles com linha, coluna e `^^^` | não decide quando há erro |
| `internal/language/syntax` | a tabela das palavras, dos valores prontos e da versão de cada forma; lê o texto e dá a árvore, com lugar e comentários | não conhece tipos |
| `internal/language/check` | nomes, tipos, usos, lugares, ciclos, `nil` | não lê o ambiente nem procura programas |
| `internal/engine/plan` | o que vai rodar, com valores, programas, perguntas e os passos que o `--dry-run` mostra | não inicia nada |
| `internal/engine/eval` | o valor de cada expressão, para `plan` e `run` | não inicia programas |
| `internal/language/value` | os valores e as ações de texto, lista, número e hora | não toca no disco |
| `internal/language/jsondoc` | lê um JSON por caminho e muda só um trecho | não conhece a linguagem |
| `internal/language/version` | lê, ordena e aumenta versões | não conhece a linguagem |
| `internal/system` | o computador: arquivos, ambiente, `PATH`, pastas do usuário, sistema | |
| `internal/engine/run` | a ordem das tarefas, os passos, `on error`, `on exit`, `lock` | não chama `os/exec` |
| `internal/engine/process` | **o único lugar que inicia e para programas** | |
| `internal/engine/schedule` | mede a máquina, em `machine_*.go`, e decide quem começa, em `Decide`; guarda no disco o histórico, as reservas e as travas | `Decide` não lê relógio nem arquivo |
| `internal/terminal` | **o único lugar que escreve no terminal** | |
| `internal/docstest` | os exemplos do website, como testes da dale | não entra no binário |

O módulo fica na raiz do repositório, `github.com/is-equal/dale`. O binário é `dale`.

## 2. Os limites entre as partes

1. **Um lugar só inicia programas.** O grupo, o Job Object e a lista do guardião valem para todo programa.
2. **A árvore guarda arquivo, linha, coluna e comentários.** O arquivo faz parte do lugar, por causa do `include`. Sem os comentários, o `--fmt` pediria outro parser.
3. **O plano vem antes da execução.** Ele guarda as tarefas, os valores, os programas e as perguntas. `--dry-run`, a busca dos programas, a pergunta e a execução leem o mesmo plano. Por isso, o que a pessoa aprova é o que roda. Um passo que o plano não conhece é erro [unknown-step], e nada roda.
4. **Um lugar só escreve na tela.** Os segredos somem ali, e uma pergunta no meio da tarefa não se mistura com nada.
5. **A decisão de começar é só conta.** Trocar um número não mexe em quem roda, e o teste não espera.
6. **O tipo de um valor diz se ele pode faltar,** porque `nil`, `number` e `version` entram na mesma conferência.
7. **O motivo de uma espera é um dado,** e não um texto. A tela escreve a frase.
8. **O relógio vem de fora em todas as partes,** para testar sem `sleep`.
9. **O `process` recebe tudo pronto:** o caminho do programa, os argumentos, a pasta e o ambiente inteiro. Ele não procura nada.
10. **Tudo o que vai para o disco leva um número de versão,** porque duas versões da dale podem rodar juntas.

## 3. Iniciar e parar programas

A regra: **a dale encerra o programa que ela abriu e o grupo dele, como o terminal faz com o Ctrl-C.** Vale para sucesso, falha, `timeout`, Ctrl-C e também se alguém mata a dale com `kill -9`. Um programa que sai do grupo não é da dale, porque ele saiu de propósito. Um serviço, como o do docker, é para o `on exit`.

**A dale nunca precisa de administrador,** em nenhum sistema. Uma função que só funciona com `sudo` não entra.

![Enquanto a tarefa roda, a dale mede o grupo e segura o cano do guardião. Para encerrar, ela pede ao grupo, espera 5 s e força. Se alguém a mata, o cano fecha e o guardião encerra os grupos da lista](diagrams/parar.svg)

### 3.1 Com e sem teclado

| | Com teclado | Sem teclado |
|---|---|---|
| Usada em | `run`, `nome = run`, `run` com `@output` ou `stdout file` | `quiet`, `check`, paralelo, `spawn`, e com `stdin` |
| Entrada | a da dale | vazia, ou o que `stdin` diz: um texto, um arquivo ou o cano da dale, com `@pipe` |
| Terminal | o mesmo da dale | nenhum: sessão própria |
| Ctrl-C | o terminal manda aos dois | só a dale recebe, e ela repassa |
| Quem espera | a dale espera sem limite; três toques em 2 s forçam o fim | 5 s, e depois a dale encerra |

- Um `run` com `stdin` numa tarefa sozinha escreve direto no terminal, mas não tem teclado.
- Sem teclado, a sessão é própria, e não só o grupo. Assim, um programa que abre `/dev/tty` falha na hora. Só com um grupo próprio, o sistema o congela, e a dale espera para sempre.
- **Quando as duas saídas vão para o mesmo lugar, o programa recebe um cano só,** porque com dois canos as linhas trocam de ordem. Com destinos diferentes, ficam separadas.
- Depois que o programa termina, a dale lê o que falta por no máximo 1 s, porque um filho esquecido pode segurar a saída aberta.
- A dale não usa um pseudoterminal, porque ele junta a saída padrão com a de erro, e o Ctrl-C não chega à dale.
- Uma goroutine escreve o `stdin`, ao mesmo tempo que a dale lê a saída, porque um texto grande travaria os dois lados. Um arquivo e o cano de `@pipe` não passam por ela: o programa recebe a própria entrada e lê direto.

### 3.2 Em cada sistema

| | macOS | Linux | Windows |
|---|---|---|---|
| Sessão sem teclado | `Setsid` | `Setsid` | `CREATE_NEW_PROCESS_GROUP` e sem console de entrada |
| O grupo | o grupo da sessão; com teclado, o da dale | igual | Job Object, um por programa |
| Pedir para parar | `SIGINT` no Ctrl-C; `SIGTERM` no `timeout`, no fim da tarefa e no `SIGTERM` à dale | igual | `CTRL_BREAK_EVENT` ao grupo; com teclado ou sem console, não há como pedir |
| Forçar, depois de 5 s | `SIGKILL` ao grupo | igual | `TerminateJobObject` |
| Se a dale é morta à força | o guardião | o guardião | `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` |

- **O que um programa deixou rodando no grupo,** como `server &` num script, vive até o fim da tarefa. Num Ctrl-C, um programa em segundo plano ignora o `SIGINT`, porque o shell faz isso. Por isso, se só o resto do grupo sobrou depois de 1 s, a dale pede mais uma vez, com `SIGTERM`.
- **No macOS, um sinal ao grupo não alcança um programa que está nascendo naquele instante,** e a lista do grupo também não o mostra. A dale manda o mesmo sinal a ele assim que ele aparece, se ele começou antes do sinal. Um programa que começou depois não recebe, porque pode ser a limpeza de outro. **Limite conhecido:** um script pode ainda abrir um programa até alguns milésimos de segundo depois do sinal. Esse só para com o pedido de 1 s.
- **Com teclado, o programa fica no grupo da dale,** porque assim o terminal manda o Ctrl-C aos dois. Num grupo próprio em primeiro plano, a dale não vê o Ctrl-C, e o passo seguinte começa. O grupo da dale também tem programas de outros, como o `tee` de `dale test | tee log`. A dale anota quem já está lá antes de abrir o programa, e só encerra o que veio dele.
- **O guardião** é a própria dale, numa sessão própria. Ela o abre enquanto prepara a execução, se já sabe que um programa vai rodar, ou então com o primeiro programa. Ele só segura a ponta de um cano e uma lista de grupos: a dale escreve quando um começa e quando um acaba. Se a dale morre, o cano fecha, e ele manda `SIGKILL` aos grupos da lista. No fim normal, a lista está vazia, e ele só termina.
- **Um guardião morto ou parado não prende a dale.** Se alguém o para com `SIGSTOP`, ninguém lê o cano. Quando o cano enche, a dale mata o guardião em cerca de 0,1 s e segue sem ele. Ela não pula linhas, porque um guardião que volta com uma lista velha pode matar o grupo de outro programa. Um guardião só lento não perde linhas: a dale espera por ele. **Limite conhecido:** sem o guardião, um `kill -9` na dale deixa os programas vivos.
- **Um grupo sai da lista quando fica vazio,** porque o sistema pode dar o número dele a outro programa.
- **O guardião conhece o grupo antes de o programa rodar.** Com teclado, a dale escreve a linha antes de abrir o programa, porque o grupo é o dela. Sem teclado, o número do grupo é o pid, que só existe depois de abrir. Por isso, o programa abre e espera, e cada sistema faz isso de um jeito.
- **No macOS, o programa abre parado,** com o `posix_spawn` da biblioteca do sistema (`internal/engine/process/spawn_darwin.go`), porque o Go não tem essa opção. A dale escreve o pid no cano do guardião e só então manda `SIGCONT`. Um programa curto leva cerca de 1 ms, do início ao fim.
- **Se a dale morre antes de escrever o pid,** o programa parado não está na lista. O guardião então procura os programas parados que lideram a própria sessão e que esta dale abriu. O macOS guarda em cada processo um número do pai que não muda nem se repete. O guardião também é filho da dale, então compara esse número com o dele. Um programa mais velho que o guardião fica de fora, porque quem o abriu foi um script que depois virou a dale com `exec`. No fim normal, a dale escreve `closed`, e ele não procura.
- **Um programa aberto parado recebe o limite de arquivos abertos da dale,** e o Go aumenta esse limite. Por isso, a dale volta ao limite que recebeu antes do primeiro programa sem teclado. **Limite conhecido, no macOS:** quando os arquivos abertos da dale passam da metade desse limite, ela o aumenta, e os programas seguintes recebem o limite maior. Com os 256 do macOS, isso pede cerca de 60 programas ao mesmo tempo, se a saída e o erro vão por canos separados. Sem isso, eles não abririam.
- **O programa recebe os arquivos que o shell deu à dale,** como o de `dale build 3>log`, e nenhum da dale. Os da dale fecham quando um programa abre. No macOS, o Go só marca um cano novo para isso logo depois de criá-lo, então a dale abre um programa por vez, com a trava `syscall.ForkLock`, que o Go usa ao criar o cano. **Limite conhecido:** se um programa está num disco de rede que não responde, os outros esperam o início dele. No Linux, os dois canos da cópia usam números que o shell não usou.
- **No Linux, a dale abre uma cópia dela mesma,** já na sessão própria. A cópia escreve o pid no cano do guardião e vira o programa com `exec`.
- **O programa não vê a cópia.** Os canos do guardião e do erro fecham no `exec`. Se o programa segurasse o do guardião, o guardião não veria o fim da dale. As variáveis chegam à cópia com um número na frente, porque uma como `GODEBUG` mudaria a própria cópia. Se o `exec` falha, a cópia manda o erro do sistema pelo outro cano.
- **A cópia custa cerca de 1 ms por programa.** A CPU dela entra na conta do programa.
- **A dale prepara vários programas ao mesmo tempo,** no máximo um por núcleo, e não segura a trava do Ctrl-C enquanto o sistema abre um. Um programa que acaba de abrir depois do Ctrl-C para na hora.
- **O guardião não abre os programas.** Isso evitaria a cópia e o início parado, mas um guardião morto ou parado deixaria programas vivos, tiraria o `on exit` e prenderia o Ctrl-C.
- **Uma atualização da dale não para a execução,** mesmo se apaga ou troca o arquivo dela. No macOS, só o guardião vem desse arquivo, e ele abre no começo. No Linux, a cópia vem de `/proc/self/exe`, que é sempre a mesma versão.
- **Limite conhecido, num Linux sem `/proc`:** a dale não abre nenhum programa, porque o guardião e a cópia vêm de `/proc/self/exe`.
- **Limite conhecido, no macOS e no Linux:** a dale não consegue parar um programa de outro usuário, como o que o `sudo` abre. Ela espera 2 s e diz `cannot stop`.
- **No Windows**, o programa entra no Job antes da primeira linha dele. A dale o cria com `CreateProcess` e a lista de atributos `PROC_THREAD_ATTRIBUTE_JOB_LIST`, porque o `os/exec` não tem essa opção. Um Job dentro de outro vale desde o Windows 8.
- **Um `.cmd` ou `.bat` no Windows** passa pelo `cmd.exe`, que lê os argumentos de outro jeito. A dale monta as aspas dele. Se não dá para proteger um sinal, como uma quebra de linha, é erro [cannot-start].
- **O `cmd.exe` procura um programa na pasta atual antes do `PATH`,** e um `node.exe` do projeto rodaria no lugar do `node` que o `npm.cmd` chama. A dale dá `NoDefaultCurrentDirectoryInExePath` ao `.cmd`, e isso desliga a busca. Um `.cmd` que chama um programa da pasta atual escreve `.\nome`.
- **Limite conhecido, num `.cmd`:** a dale escreve uma aspa como `""`, que o Node, o Python e os programas em C e Rust leem certo. Um programa em Go fecha as aspas ali: se o argumento tem uma aspa e depois um espaço, ele recebe dois.
- **O Windows pode segurar um programa que já acabou.** Ele tem o código de saída e não roda mais nada, mas os arquivos dele ficam abertos. A dale espera 2 s por ele e segue.
- `SIGTERM` e `SIGHUP` na dale param todos os programas, também um com teclado que ignorou o Ctrl-C.
- **Um programa do `on exit`** nunca tem o teclado, porque o Ctrl-C do terminal o mataria.
- Um Ctrl-Z limpa a linha viva antes de parar e a desenha de novo depois do `fg`.

### 3.3 O arquivo de `stdout file`

A dale abre um arquivo ao lado, com um nome único, e dá o descritor ao programa. Os bytes não passam por ela, então o tamanho não importa. Quando ela troca o nome e quando apaga o arquivo está em [Um comando](language.md#36-a-command).

## 4. Quantas tarefas ao mesmo tempo

Uma tarefa começa se sobra memória e CPU depois de contar o que as outras ainda vão pedir. A dale decide a cada 0,5 s e quando uma tarefa acaba, com uma trava curta que vale na máquina inteira. Ela começa pela tarefa com o maior tempo até o fim do plano.

![Cinco perguntas em ordem: se esta dale não roda nada, começa; entre tarefas grandes, com aperto ou sem memória, espera; sem CPU, ou na primeira rodada sem memória de sobra, espera; senão, começa](diagrams/decidir.svg)

| Pergunta | Conta exata |
|---|---|
| 1 | nenhuma tarefa que acaba está rodando nesta dale, e ela não precisa esperar [outra dale](#41-duas-dales-ao-mesmo-tempo) |
| 2 | o sinal de aperto de [Medir](#43-medir), entre tarefas grandes |
| 3 | `free - missing - forecast < margin`, entre tarefas grandes |
| 4 | a tarefa não é pequena, e `busy + 0.6 * cpu forecast > cores` |
| 5 | é desconhecida, duas desconhecidas rodam, e `free - missing - forecast - doubt < margin` |

```text
margin  = min(clamp(10% of memory, 512 MB, 4 GB), 25% of memory)
cores   = min(cores of the machine, limit of the container)
missing = sum(max(0, forecast - used now)) of the running tasks
busy    = sum(max(cpu forecast, cpu now)) of the running tasks + cpu of other programs
doubt   = max(forecast, used now) of the largest running unknown task that started under 2 s ago
          or grew 5% in the last second; 0 without one
light   = known, memory <= 5% of memory
small   = light and cpu <= 1
```

**As perguntas 2 e 3 só valem entre tarefas grandes.** Elas não seguram uma tarefa em dois casos:

- Ela é leve e, somada às leves que rodam nesta dale, fica em até 5% da memória.
- Todas as que rodam nesta dale são conhecidas e, somadas, ficam em até 5% da memória. O fim delas não abriria espaço, então esperar não protege nada. Ao lado de outra dale, vale a regra de [Duas dales ao mesmo tempo](#41-duas-dales-ao-mesmo-tempo).

Por isso, quando a memória falta, a dale começa no máximo uma tarefa grande por vez, com até 5% da memória em tarefas leves ao lado. É quase o mesmo que rodar uma depois da outra.

**A pergunta 5 cobre um palpite errado.** A previsão de uma desconhecida é um palpite, então `doubt` guarda espaço para uma delas usar o dobro. Com memória de sobra, as desconhecidas começam juntas: com 20 GB livres de 32 GB, 8 começam na hora, se há CPU. Com 8 GB livres de 16 GB, começam 5, e com 4 GB, 2. As outras começam quando as que rodam param de crescer ou acabam. **Limite conhecido:** várias desconhecidas que crescem tarde, além do palpite, ainda podem deixar a máquina lenta na primeira vez.

`missing` evita contar duas vezes: o que uma tarefa já usa já saiu do que a máquina diz que está livre. `free` é um sinal vivo, então inclui o docker, o navegador e o resto.

A previsão vem das últimas 20 rodadas:

| Rodadas | Memória | CPU e tempo |
|---|---|---|
| 3 ou mais | maior pico × 1,1 | mediana |
| 1 ou 2 | maior pico × 1,5, e conta como desconhecida | mediana |
| nenhuma | menor entre 1 GB e um quinto do livre; desconhecida | 1 núcleo |

A memória usa o maior pico, porque a mediana erra para menos em 19% a 46% das vezes. O 0,6 é o número da Bazel. O 1 GB ou um quinto vem do Buck2.

O × 1,1 cobre a diferença entre duas execuções iguais: em 116, nenhuma passou da previsão, e sem ele 7 passariam. Ele não cobre um cache que sumiu, porque a mesma compilação pode então usar 20 vezes mais.

Uma desconhecida que só espera, como um `sleep`, não devolve o palpite antes de acabar. Num container de 1 GB, 8 tarefas esperaram 2 s e depois compilaram: com a devolução, 6 rodaram juntas e o sistema matou parte delas. O preço é uma primeira execução mais lenta para quem só espera.

### 4.1 Duas dales ao mesmo tempo

Uma dale que não roda nada, ou só tarefas leves, começa a primeira tarefa grande na hora, porque esperar outro terminal parece um programa travado. Ela só espera se tudo isto vale:

1. **A memória falta de verdade.** Para uma tarefa conhecida, é a pergunta 2 ou a 3. Para uma desconhecida, é o aperto ou `free < margin`, porque a previsão dela é um palpite.
2. **A tarefa não é leve.** Até os 5% da memória, uma leve nunca espera outra dale.
3. **O fim de uma tarefa da outra dale abre espaço.** Ela segura mais de 5% da memória, e com o que ela devolve a conta da pergunta 3 fecha.
4. **Essa tarefa acaba logo.** Não conta um `spawn`, nem uma que já roda há mais de 1 minuto e de 3 vezes o tempo de costume. Um servidor como o `npm run dev` não tem histórico, porque a pessoa o para com Ctrl-C, e o minuto basta.

A espera acaba em 60 s e a tarefa começa, porque uma espera sem fim é pior que um computador lento.

Quando a memória falta e a tarefa começa assim mesmo, a dale avisa `low memory` só se a previsão passa da memória livre. Um aviso que mostra mais memória livre do que a tarefa pede parece um erro. O aviso sai uma vez por chamada, porque num contêiner de 512 MB cada tarefa grande o repetiria.

### 4.2 Regras em volta

- Quem espera há 60 s só é passada por uma tarefa pequena. As outras esperam a vez dela, e o motivo da espera diz o nome dela. Isso vale dentro de uma dale, e não entre duas, porque cada uma só conhece a própria fila.
- Dentro de uma dale, a espera por memória não tem o fim de 60 s. Ela já acaba com as tarefas que rodam, e duas grandes juntas podem deixar o computador sem memória.
- Sem histórico, nem o do mesmo `tasks.dale` em outra pasta, a vez segue as linhas dos `needs`, mas o sistema pode abrir antes o programa da seguinte.
- `on exit` nunca espera. O Ctrl-C sai da espera.
- Numa dale aberta por uma tarefa, a primeira tarefa nunca espera nem avisa que falta memória, porque a de fora já reservou. Sem isso, uma esperaria a outra para sempre.
- Um `spawn` é um pedido só, com a soma dos programas, e fica nas reservas até o fim. Ele não conta como "tarefa que acaba".
- Se a medição falha, a dale avisa uma vez e roda no máximo uma tarefa por núcleo, como com `DALE_RESOURCES=off`. O limite conta as tarefas que acabam desta dale.
- **Limite conhecido:** a dale não desfaz o que começou. Uma tarefa que cresce muito além das outras vezes ainda pode deixar a máquina lenta.

### 4.3 Medir

| | Linux | macOS | Windows |
|---|---|---|---|
| Memória do grupo | soma do `Pss` de `smaps_rollup` | soma de `phys_footprint` | soma da memória privada; o pico é `PeakJobMemoryUsed` |
| CPU | `wait4`, ou a soma do grupo se é maior | igual | tempo de usuário e de núcleo do Job |
| Livre | `MemAvailable`, ou o limite do cgroup se for menor | páginas livres + de arquivo + descartáveis | `ullAvailPhys` |
| Aperto | PSI: liga com a média de 5 s acima de 10, desliga com 5 s e 30 s abaixo de 5 | nível de pressão 4, o crítico; desliga após 10 s abaixo dele | aviso de pouca memória; desliga após 10 s normais |

- RSS não serve, porque conta a memória dividida uma vez por processo. Quatro processos com o mesmo arquivo de 300 MB somam 1.218 MB em RSS e 12 MB em `phys_footprint`.
- No macOS, `kern.memorystatus_level` não muda com 3 GB ocupados, e o nível de pressão avisa tarde. As "páginas livres" sozinhas parecem um computador cheio. Por isso a dale soma os três tipos de página.
- O nível de pressão 2 do macOS, o de aviso, não conta como aperto, porque um Mac que funciona bem pode ficar horas nele. Nesse nível, a pergunta 3 decide pela memória livre.
- O pico de memória do `wait4` é o do maior processo, e não a soma, então a memória vem das amostras. O tempo de CPU vem do `wait4`, porque o das amostras perde programas curtos.
- A média de 5 s do PSI sai do campo `total`, porque o Linux só dá as de 10, 60 e 300 s. São dois limites para o sinal não ligar e desligar sem parar.
- A medição não pede `sudo` nem cgo. No macOS, a CPU da máquina vem de `host_statistics`, uma função da biblioteca do sistema, chamada como o `golang.org/x/sys` chama as outras.
- **Limite conhecido:** no Linux, a dale só lê os limites do cgroup v2. Com o v1, ela vê a memória e a CPU da máquina inteira, e não as do contêiner.
- **Docker no Mac e no Windows** roda numa máquina virtual, e o cliente é leve. **Limite conhecido:** a dale não mede essa máquina virtual, então a previsão de um `docker build` fica baixa. A memória livre e o sinal de aperto ainda contam com ela.
- O Go lê o limite de CPU de um contêiner sozinho, mas não o de memória. Vale o menor limite, subindo pelos cgroups pais.

### 4.4 No disco

- **Lugar:** `os.UserCacheDir()`, em `dale/`. Só o usuário lê. Apagar a pasta é seguro.
- **Sem a pasta,** como num disco só de leitura, a dale roda do mesmo jeito. Cada rodada conta como a primeira, e uma dale não vê a outra. O aviso [warn-cache] sai uma vez por chamada, e só se duas tarefas dela podem rodar juntas, sem `DALE_RESOURCES=off`. Nas outras chamadas nada muda para a pessoa, e num contêiner com o disco só de leitura a linha sairia sempre.
- **Histórico:** um arquivo por projeto, com o hash da pasta no nome. A chave é a tarefa e as escolhas fechadas dos parâmetros. Guarda pico, CPU, tempo, se falhou, data e o tamanho da máquina. **Nunca guarda texto, número, `secret` nem comando.** Uma rodada que falhou só conta se o pico foi maior, e não ajuda a tornar a tarefa conhecida, porque ela pode parar muito antes do pico. O que tem 90 dias sai.
- **Sem rodada com essas escolhas,** a previsão usa as da tarefa. Sem nenhuma, usa as do mesmo `tasks.dale` em outra pasta, como desconhecida, porque agentes trabalham em cópias do projeto.
- **Outro tamanho de máquina:** com menos de 3 rodadas neste tamanho, a tarefa é desconhecida.
- **Ler e gravar em grupo:** cada chamada lê o histórico uma vez, no começo. Ela o grava no fim, e quando uma tarefa acaba 5 s ou mais depois da última gravação, porque uma gravação por tarefa pesa num disco lento, e uma só no fim perderia tudo num `kill -9`. Para gravar, ela lê o arquivo de novo com a trava curta, então duas dales não perdem rodadas uma da outra.
- **Gravar:** um arquivo ao lado e a troca do nome. A dale ignora um arquivo estragado, segue e o grava de novo. Ela não grava por cima do histórico de uma dale mais nova.
- **Reservas:** cada dale trava um arquivo próprio, com `flock` ou `LockFileEx`, e o sistema o solta se ela morre. Ela só grava esse arquivo quando uma tarefa começa ou acaba, na primeira medida, quando uma desconhecida começa ou para de crescer, ou quando o uso muda 1/16 da `margin` ou dos núcleos, porque menos que isso não muda a decisão de outra dale. Sem tarefa na fila nem mudança, ela nem abre a pasta. **Os programas filhos não podem herdar esse arquivo,** porque a reserva ficaria presa.
- **A trava curta** é uma para todas as dales do usuário. Com ela presa, a dale só usa o disco e nunca escreve na tela, porque uma tela parada, como em `dale | less`, pararia todas. Quem espera por ela desiste em 2 s, ou em 0,1 s depois de um Ctrl-C. A dale então avisa [warn-cache] uma vez, também com uma tarefa só, e segue como sem a pasta, pela memória livre e pelas tarefas dela. A cada decisão ela tenta de novo, sem esperar, até a trava abrir.
- **Trava da linguagem, `lock` (0.2):** outro arquivo, separado das reservas. O guardião também o segura, para a trava não abrir enquanto um programa órfão ainda vive. `schedule` já tem o arquivo, e nada o usa ainda.

## 5. A tela

A dale mostra **uma linha viva** embaixo da saída, e só enquanto nenhum programa é dono do terminal.

```text
⠋ lint, test           1 of 4 done  ━━━━━───────────────  3s
```

| Momento | O que aparece |
|---|---|
| o primeiro `run` ou `print` de uma tarefa, numa chamada com várias | `▸ publish  4 of 4`, e depois a saída, sem nada por cima. O número é a posição na ordem em que as tarefas começaram. Uma tarefa que não inicia programa também conta, e uma pulada não. Com uma tarefa só, nenhuma linha |
| o primeiro `run` ou `print` de um item de `for` | `▸ site  1 of 2`, e depois a saída. O número é a posição do item na lista. Um item sem `run` nem `print` não tem linha, porque um `for` que só calcula encheria a tela |
| `for` sobre um `glob` que não achou nada | `▸ migrations/*.sql: no files` |
| uma ação que criou as pastas do destino (0.2) | `▸ created the folder build/reports`, na hora. As regras estão em [Ações que mudam algo](language.md#29-actions-that-change-something) |
| `quiet run` | a linha viva: indicador, nomes, contador, barra e tempo |
| `nome = run` | nenhuma linha viva, porque o programa tem o teclado e pode perguntar no terminal |
| `check` | o tempo e o limite: `6s of 1m` |
| `download` (0.2) e `request` (0.3) | as linhas de [Pedidos pela rede](language.md#313-network-requests) |
| paralelo | cada linha com o nome da tarefa na frente, e a linha viva embaixo. As falhas esperam o fim, como diz [A tela](language.md#44-the-screen) |
| tarefa que falhou | `✗ test-api failed` na linha viva, também durante o `on exit` dela |
| `spawn` na espera | `⠋ dev  2 running, Ctrl-C stops them` |
| espera de `lock` | `waiting for lock database: migrate is using it, 40s, in another terminal` |
| espera de recurso | `test-api waiting for memory: needs 1.5 GB, 3.9 GB free (1.6 GB for the system, 1 GB for running tasks)`; `waiting for memory: the system has little left`; `waiting for cpu: needs 1.1 of 8 cores, 7.1 are taken`; `waiting: first run of test-api, starting a few at a time`; `waiting: build goes first, because it waits longer` |
| começou, mas pode não caber | `low memory: test-api starts anyway, needs about 9 GB, 4 GB free; if it gets slow, close other programs` |
| fim | `✓` ou `✗`, tarefa, parâmetros, `done` ou `failed`, falhas ignoradas, passos pulados, tempo e espera: `41s, waited 18s for memory`. O motivo só aparece se é `memory`, `cpu` ou `lock`; nos outros casos, fica `waited 2s`. Com várias, a lista e a linha `Total` |

Os números de uma espera são os das perguntas 3 e 4 de [Quantas tarefas ao mesmo tempo](#4-quantas-tarefas-ao-mesmo-tempo): a margem, `missing`, 0,6 da CPU prevista e `busy`. O que a tarefa pede sobe até o próximo décimo, e o que está livre desce. Assim, a conta que a pessoa faz nunca diz que a tarefa cabe. Se quem ocupa mais está em outra dale, a linha termina com `build is using 4.2 GB, in another terminal`.

1. Os símbolos são `✓ ✗ ·`, com o verde e o vermelho das 16 cores do terminal. O indicador é `⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏`, e a barra, `━━━───`. O comando não aparece ao lado da tarefa.
2. A barra só aparece com um total conhecido: tarefas, itens de `for` e o limite de um `check`.
3. A linha viva espera 0,5 s para aparecer, porque uma tarefa curta piscaria.
4. A linha tem no máximo 74 colunas. Num terminal estreito saem a barra, o contador e os nomes, nessa ordem: `lint, test-api +1  7s`. Abaixo de 60 colunas, o resumo não tem barras. O motivo de um passo pulado é cortado para a linha caber na janela, e uma linha do resumo que ainda passa dela quebra num espaço.
5. **Texto simples** tem as mesmas linhas, sem código de controle. A lista final não tem símbolo, barra nem `Total`, para um programa a ler. Uma tarefa que falha sozinha não tem linha final, porque o erro já diz. Uma espera escreve uma linha no começo e uma a cada 30 s. Um passo escondido escreve uma a cada 30 s e, com várias tarefas, uma no começo. Sem UTF-8, os símbolos viram ASCII. Quando ele liga está em [A tela](language.md#44-the-screen), na linguagem.
6. **GitHub Actions:** a saída de cada tarefa em paralelo sai junta, num `::group::`. A de uma tarefa que falhou vem no fim, fora de um grupo, porque um grupo fechado a esconderia. Se passa de 50 linhas, ela sai inteira num grupo, e o fim tem as últimas 50.
7. A língua da saída é o inglês.

### 5.1 Como desenhar

- A cada 50 ms, se algo mudou, a dale apaga a linha viva, escreve as linhas novas dos programas e desenha a linha viva de novo. Tudo sai entre os códigos de saída sincronizada.
- Uma linha sem fim, como uma pergunta, aparece dentro da área viva.
- Os códigos de controle saem antes de esconder os segredos, porque um código no meio parte o segredo. Num texto da dale, ela também procura o segredo sem os sinais invisíveis, como o U+202E, e o mostra como `***`. Só um valor sem segredo mostra esses sinais como `\u202e`. Cada linha de um segredo some sozinha, porque uma saída pode mostrar só uma linha de uma chave.
- Um valor dentro de uma mensagem da dale perde todos os códigos, porque um programa pode escrever por cima do texto. Antes de uma pergunta, a dale arruma o terminal e joga fora as teclas que a pessoa já digitou, porque elas responderiam sem ler.
- A fila tem 64 KB, e um programa rápido espera por ela.
- Uma goroutine por saída faz as escritas (`internal/terminal/outlet.go`), porque uma escrita num pipe que ninguém lê não acaba, e o Go não tem prazo para uma saída que a dale não abriu. Depois de um sinal, a dale larga uma escrita presa ([Ctrl-C](language.md#310-ctrl-c), item 9).
- A saída escondida de cada programa fica na memória até 256 KB, e o resto vai para um arquivo temporário. A de cada tarefa no GitHub Actions, que espera pelo grupo dela, também. O começo não se perde, porque o primeiro erro de um build costuma estar nele.
  - A soma das saídas não tem limite próprio, porque cada uma é de um programa que roda, e ele ocupa mais memória que isso. Um limite da soma mandaria ao disco também a saída curta de uma tarefa, por causa das outras.
  - De um programa que já aparece na tela, a dale guarda só as últimas 50 linhas, sem arquivo.
  - O arquivo é só do usuário, e recebe o texto já sem os segredos. No macOS e no Linux ele perde o nome logo depois de abrir, e some também com `kill -9`. **Limite conhecido, no Windows:** depois de uma morte forçada da dale, o arquivo `dale-output-…` fica na pasta temporária.
  - Se o disco está cheio ou só aceita leitura, a tarefa continua. A dale guarda o começo e o fim, apaga o arquivo, porque o programa pode precisar do espaço, e diz no lugar do corte que faltam linhas e por quê. No GitHub Actions nada se perde: a dale mostra na hora o que guardou e abre outro grupo para o resto, porque o log é o único registro de uma tarefa.
- O eco do teclado fica desligado durante a linha viva, e o Ctrl-C continua.
- Depois de cada programa, a dale volta a cor, o cursor e a coluna, porque um programa pode deixar os três errados.
- O indicador e a barra vêm do Bubbles, e as cores, o alinhamento e a tabela, do Lip Gloss. A dale escolhe o quadro do indicador com o relógio dela, porque o do Bubbles só anda com mensagens do Bubble Tea.
- A área viva é código próprio, porque as bibliotecas do Charm perdem saída dos programas:
  - O Bubble Tea 2 descarta a linha vazia de `Println("")` e escreve numa saída só: com o stdout num arquivo, o arquivo não recebe nada. Quando ele devolve o terminal a um programa com `ReleaseTerminal` e `RestoreTerminal`, pode apagar a última linha do programa.
  - O `ultraviolet` não tem versão estável, e o `InsertAbove` dele perde o último caractere de uma linha com a largura exata da janela.
- Numa janela que diminui, a dale conta de novo quantas linhas a área viva ocupa, porque o terminal a quebra. Num terminal que corta em vez de quebrar, como o xterm, ela pode apagar uma linha de um programa.

## 6. As medidas

Os limites não mudam depois de ver o resultado. Entre "passa" e "falha", o dono decide.

| Medida | Como | Passa | Falha |
|---|---|---|---|
| Parar | 50 cancelamentos por sistema, em momentos diferentes, e 20 mortes forçadas da dale | nenhum programa vivo | 1 vivo |
| Erros calados | falhas plantadas que a dale tem como saber: um programa que termina com erro, também no meio de um `\|`, um valor inválido ou que falta, uma tarefa que não rodou. Conta as que terminam com sucesso | nenhuma | 1 |
| Paralelo | 20 rodadas de tarefas reais contra um limite fixo de 4, já com histórico | nunca usa swap, e leva até 1,3 vez quando tudo cabe | usa swap mais vezes, ou passa de 2 vezes |
| Início | `dale --help` num Mac com Apple Silicon | até 50 ms | mais que 200 ms |
| Peso | memória da dale e do guardião enquanto um programa roda, CPU dela nesse tempo, e tamanho do binário | até 20 MB, menos de 1% de um núcleo, até 10 MB | o dobro de um deles |
| Máquina fraca | todos os testes num Linux com 256 MB e meio núcleo, e o binário de armv7 | passam | um falha |
| Velocidade | tarefa vazia, lista de 100 tarefas, 8 tarefas em paralelo e saída de 100 mil linhas, contra make, just, Taskfile, Bash e zx | não fica 20% mais lenta que na versão anterior | fica |
| Segredo | procurar o valor em toda a saída da dale, em todos os testes | nenhuma vez | 1 vez |
| Uma IA escreve | um modelo Claude e dois de outras empresas, 10 tarefas, só com a documentação, uma tentativa | 8 de 10 em cada um | menos de 6 em um |
| Uma IA corrige | os mesmos modelos recebem só a saída de 10 falhas | linha e causa certas em 27 de 30 | menos de 21 |
| Uma pessoa entende | 5 pessoas que não viram a dale: "o que roda, e o que acontece se falhar?" | mais acertos que no original, sem demorar mais | menos acertos |

- "Peso", "Máquina fraca" e "Velocidade" se medem no fim de cada versão do roadmap, com o computador sem mais nada rodando, porque outro programa muda o número. O website mostra o resultado com a máquina, as versões e o script, e também onde a dale perde.
- Os testes que rodam tarefas em paralelo dão à dale um computador fixo (`schedule.Fixed`), porque `DALE_RESOURCES=off` ainda limita a uma tarefa por núcleo. O teste do website constrói a dale com a tag `docstest` para isso.
- O teste do website (`internal/docstest`) roda só no macOS e no Linux. Ele copia a si mesmo com o nome de outros programas, como `kubectl.exe`, e por isso o Windows Defender põe o programa do teste em quarentena.
- Se "Parar" falha num sistema, esse sistema não sai na 0.1.
- Se "Paralelo" falha, volta um limite por núcleo.
- Se "Erros calados" falha, a versão não sai, porque não esconder uma falha é o motivo de a dale existir.
- "Erros calados" não conta um programa que diz que deu certo sem ter feito o trabalho, como um `curl` sem `--fail` que salva a página de erro. A dale não conhece as opções dos programas, porque essa lista não teria fim.
- As três últimas pedem uma dale que roda, então valem depois da 0.1.

## 7. Sintoma e onde olhar

Comece pelo arquivo da linha, e rode o teste dela com `go test ./<pacote> -run <teste>`.

| O que a pessoa vê | Onde olhar | O teste que prova a regra |
|---|---|---|
| um segredo na tela | `internal/terminal/mask.go`, que esconde, e `internal/terminal/lines.go`, que corta a saída em linhas | `TestSecretIsHiddenWhereverTheProgramCutsIt`, em `internal/terminal` |
| um programa vivo depois do fim da tarefa | `internal/engine/process/tree_unix.go`; no Windows, `internal/engine/process/job_windows.go` | `TestNoServerIsLeft`, em `internal/engine/process`; no Windows, `TestNoServerIsLeftAtTheEndOfTheTask` |
| um programa vivo depois de um `kill -9` na dale | `internal/engine/process/guardian_unix.go`; para um programa que nem rodou, `killPaused`, em `internal/engine/process/spawn_darwin.go`; no Windows, `internal/engine/process/job_windows.go` | `TestDaleKilledByForceLeavesNothing`, em `internal/engine/process` |
| uma tarefa paralela espera demais, ou começa sem caber | `Decide`, em `internal/engine/schedule/schedule.go` | `TestEachWaitSaysItsReason`, em `internal/engine/schedule` |
| `first run` em toda chamada, ou o aviso [warn-cache] | `openStore`, em `cmd/dale/project.go`, e `internal/engine/schedule/history.go` | `TestACallWithoutACacheFolderWorksAndSaysItOnceOnlyIfItChangesTheRun`, em `cmd/dale` |
| o `--dry-run` não mostra um passo, ou o erro [unknown-step] | `internal/engine/plan/show.go` e `internal/engine/plan/programs.go` | `TestEachStepThatAPersonApprovesInADryRunIsAStepThatRuns`, em `cmd/dale` |
| `is not installed` para um programa que existe | `LookPath`, em `internal/system/path_list.go`, e `Require`, em `internal/engine/plan/programs.go` | `TestAProgramIsFoundInPathAndNeverInTheCurrentFolder`, em `internal/system` |
| um erro da conferência que falta, sobra ou aponta o lugar errado | `internal/language/check`; o texto fica em `internal/diagnostic/table.go` | `TestEachMistakeHasItsErrorInItsPlace`, em `internal/language/check` |
| `did you mean` com a palavra errada | `internal/diagnostic/nearest.go` | `TestNearestFindsATypingMistakeAndNothingElse`, em `internal/diagnostic` |
| resto da linha viva na tela, ou uma linha cortada | `internal/terminal/live.go` | `TestNarrowerWindowLeavesNothingOfTheLiveLine` e `TestTwentyThousandFastLinesStayWholeAndInOrder`, em `internal/terminal` |
| o código de saída errado | `code`, em `internal/engine/run/run.go`; depois de um sinal, `stoppedBy`, em `cmd/dale/main.go` | `TestACleanupThatFailsGivesItsCodeOnlyWhenTheTaskWorked` e `TestTheResultNamesTheSignalThatStoppedDale`, em `cmd/dale` |
| o `on exit` não rodou, ou parou no meio | `cleanUp`, em `internal/engine/run/steps.go` | `TestACtrlCDuringOnExitDoesNotCutTheCleaning`, em `cmd/dale` |
| o `--check` lento num arquivo grande | `internal/language/check/state.go` | `TestAFileWithTwiceTheTasksCostsAboutTwiceTheMemory`, em `internal/language/check` |

## Fontes

- [ResourceManager.java](https://github.com/bazelbuild/bazel/blob/master/src/main/java/com/google/devtools/build/lib/actions/ResourceManager.java) da Bazel e [scheduler.rs](https://github.com/facebook/buck2/blob/main/app/buck2_resource_control/src/scheduler.rs) do Buck2, para os números da seção 4.
- [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects), para o Windows.
- [cgroup v2](https://docs.kernel.org/admin-guide/cgroup-v2.html) e [PSI](https://docs.kernel.org/accounting/psi.html), para o Linux.
