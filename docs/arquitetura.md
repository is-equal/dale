# Arquitetura da dale

Como o código se divide, como a dale inicia e para programas, como decide quantas tarefas rodam e como escreve na tela. As regras da linguagem estão em [linguagem.md](linguagem.md). A dale é um programa só, em Go, sem serviço de fundo.

## 1. As partes

![As partes do código: o arquivo passa por syntax, check e plan até run, que pergunta ao sched e usa o proc; screen escreve no terminal](diagrams/partes.svg)

| Pacote | O que faz | Não faz |
|---|---|---|
| `cmd/dale` | lê a linha de comando e devolve o código de saída | nenhuma regra |
| `internal/diag` | a tabela de erros e avisos, e o desenho deles com linha, coluna e `^^^` | não decide quando há erro |
| `internal/lang` | a tabela das palavras, dos valores prontos e da versão de cada forma | |
| `internal/syntax` | lê o texto e dá a árvore, com lugar e comentários | não conhece tipos |
| `internal/check` | nomes, tipos, usos, lugares, ciclos, `nil` | não lê o ambiente nem procura programas |
| `internal/plan` | o que vai rodar, com valores, perguntas e efeitos | não inicia nada |
| `internal/value` | os valores e as ações de texto, lista, número, JSON e versão | não toca no disco |
| `internal/jsondoc` | lê um JSON por caminho e muda só um trecho | não conhece a linguagem |
| `internal/version` | lê, ordena e aumenta versões | não conhece a linguagem |
| `internal/host` | o computador: arquivos, ambiente, `PATH`, pastas do usuário, sistema | |
| `internal/run` | a ordem das tarefas, os passos, `on error`, `on exit`, `lock` | não chama `os/exec` |
| `internal/proc` | **o único lugar que inicia e para programas** | |
| `internal/sched` | decide quem começa, a partir de números | nenhum relógio, nenhum arquivo |
| `internal/state` | histórico, reservas e travas no disco | |
| `internal/screen` | **o único lugar que escreve no terminal** | |
| `internal/sitetest` | os exemplos do site, como testes da dale | não entra no binário |

O módulo fica na raiz do repositório, `github.com/is-equal/dale`. O binário é `dale`.

## 2. Os limites entre as partes

1. **Um lugar só inicia programas.** O Job Object, a marca no ambiente e a medição precisam entrar antes de o programa começar.
2. **A árvore guarda arquivo, linha, coluna e comentários.** O arquivo faz parte do lugar, por causa do `include`. Sem os comentários, o `--fmt` pediria outro parser.
3. **O plano vem antes da execução.** Cada passo diz seu efeito: `reads`, `writes`, `deletes`, `runs`. `--dry-run`, `confirm`, `--check` e o MCP leem o mesmo plano.
4. **Um lugar só escreve na tela.** Os segredos somem ali, e uma pergunta no meio da tarefa não se mistura com nada.
5. **A decisão de começar é só conta.** Trocar um número não mexe em quem roda, e o teste não espera.
6. **O tipo de um valor diz se ele pode faltar,** porque `nil`, `number` e `version` entram na mesma conferência.
7. **O motivo de uma espera é um dado,** e não um texto. A tela escreve a frase.
8. **O relógio vem de fora em todas as partes,** para testar sem `sleep`.
9. **O `proc` recebe tudo pronto:** o caminho do programa, os argumentos, a pasta e o ambiente inteiro. Ele não procura nada.
10. **Tudo o que vai para o disco leva um número de versão,** porque duas versões da dale podem rodar juntas.

## 3. Iniciar e parar programas

A promessa: **quando a dale termina, nenhum programa que ela abriu, nem um que eles abriram, continua vivo.** Vale para sucesso, falha, `timeout`, Ctrl-C e também se alguém mata a dale.

![Enquanto a tarefa roda, a dale mede o programa e segura o cano do guardião. Para encerrar, ela pede, espera 5 s, força e procura a marca. Se alguém a mata, o cano fecha e o guardião encerra tudo](diagrams/parar.svg)

### 3.1 Com e sem teclado

| | Com teclado | Sem teclado |
|---|---|---|
| Usada em | `run`, `nome = run`, `run` com `output` ou `stdout file` | `quiet`, `check`, paralelo, `spawn`, e com `stdin` |
| Entrada | a da dale | vazia, ou o texto de `stdin` |
| Terminal | o mesmo da dale | nenhum: sessão própria |
| Ctrl-C | o terminal manda aos dois | só a dale recebe, e ela repassa |
| Quem espera | a dale espera sem limite; três toques em 2 s forçam o fim | 5 s, e depois a dale encerra |

- Um `run` com `stdin` numa tarefa sozinha escreve direto no terminal, mas não tem teclado.
- Sem teclado, a sessão é própria, e não só o grupo. Assim, um programa que abre `/dev/tty` falha na hora. Só com um grupo próprio, o sistema o congela, e a dale espera para sempre.
- **Quando as duas saídas vão para o mesmo lugar, o programa recebe um cano só,** porque com dois canos as linhas trocam de ordem. Com destinos diferentes, ficam separadas.
- Depois que o programa termina, a dale lê o que falta por no máximo 1 s, porque um filho esquecido pode segurar a saída aberta.
- A dale não usa um pseudoterminal, porque ele junta a saída padrão com a de erro, e o Ctrl-C não chega à dale.
- Uma goroutine escreve o `stdin`, ao mesmo tempo que a dale lê a saída, porque um texto grande travaria os dois lados.

### 3.2 Em cada sistema

| | macOS | Linux | Windows |
|---|---|---|---|
| Sessão sem teclado | `Setsid` | `Setsid` | `CREATE_NEW_PROCESS_GROUP` e sem console de entrada |
| Pedir para parar | `SIGINT` ao grupo | `SIGINT` ao grupo | `CTRL_BREAK_EVENT` ao grupo |
| Forçar | `SIGKILL` ao grupo e a cada programa achado pela marca | igual, ou `cgroup.kill` | `TerminateJobObject` |
| Achar os filhos | pai e filho, já vistos antes, e a marca | cgroup próprio se a sessão deixa; senão `/proc`, com `PR_SET_CHILD_SUBREAPER` | Job Object, um por tarefa |
| Se a dale é morta à força | o guardião | o guardião | `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` |

- **A marca** é uma variável de ambiente, `DALE_RUN=<id>`, em todo programa que a dale abre. Os filhos a herdam, então ela acha um programa que saiu da árvore e virou serviço. A dale a procura no fim da tarefa e a cada 5 s, porque uma busca lê todos os processos e leva uns 20 ms.
- **O guardião** é a própria dale, aberta com um argumento interno, numa sessão própria. Ele segura a ponta de um cano. Se a dale morre, o cano fecha, e ele encerra os grupos registrados e o que tem a marca. No fim normal, a dale o dispensa.
- **No `run` com teclado**, o programa fica no grupo da dale. Por isso a dale não manda o sinal ao grupo: ela encerra cada programa da árvore, um por um.
- **No Windows**, o programa entra no Job antes da primeira linha dele. A dale o cria com `CreateProcess` e a lista de atributos `PROC_THREAD_ATTRIBUTE_JOB_LIST`, porque o `os/exec` não tem essa opção. Um Job dentro de outro vale desde o Windows 8.
- **Um `.cmd` ou `.bat` no Windows** passa pelo `cmd.exe`, que lê os argumentos de outro jeito. A dale monta as aspas dele. Se não dá para proteger um sinal, como uma quebra de linha, é erro [cannot-start], e nunca um argumento trocado.
- `SIGTERM` e `SIGHUP` na dale fazem o mesmo que o Ctrl-C.
- Um Ctrl-Z limpa a linha viva antes de parar e a desenha de novo depois do `fg`.

### 3.3 O arquivo de `stdout file`

A dale abre um arquivo ao lado, com um nome único, e dá o descritor ao programa. Os bytes não passam por ela, então o tamanho não importa. Quando ela troca o nome e quando apaga o arquivo está em [Um comando](linguagem.md#36-um-comando).

## 4. Quantas tarefas ao mesmo tempo

Uma tarefa começa se sobra memória e CPU depois de contar o que as outras ainda vão pedir. A dale decide a cada 0,5 s e quando uma tarefa acaba, com uma trava curta que vale na máquina inteira. Ela começa pela tarefa com o maior tempo até o fim do plano.

![Cinco perguntas em ordem: se nada roda, começa; com aperto, sem memória, sem CPU ou na primeira rodada, espera; senão, começa](diagrams/decidir.svg)

| Pergunta | Conta exata |
|---|---|
| 1 | nenhuma tarefa que acaba está rodando em nenhuma dale deste usuário |
| 2 | o sinal de aperto de [Medir](#42-medir) |
| 3 | `free - missing - forecast < margin` |
| 4 | a tarefa não é pequena, e `busy + 0.6 * cpu forecast > cores` |
| 5 | é desconhecida, duas desconhecidas rodam, e uma delas tem menos de 2 s ou cresceu 5% no último segundo |

```text
margin  = clamp(10% of memory, 512 MB, 4 GB)
cores   = min(cores of the machine, limit of the container)
missing = sum(max(0, forecast - used now)) of the running tasks
busy    = sum(max(cpu forecast, cpu now)) of the running tasks + cpu of other programs
small   = known, memory <= 5% of memory and cpu <= 1
```

`missing` evita contar duas vezes: o que uma tarefa já usa já saiu do que a máquina diz que está livre. `free` é um sinal vivo, então inclui o docker, o navegador e o resto.

A previsão vem das últimas 20 rodadas:

| Rodadas | Memória | CPU e tempo |
|---|---|---|
| 3 ou mais | maior pico × 1,1 | mediana |
| 1 ou 2 | maior pico × 1,5, e conta como desconhecida | mediana |
| nenhuma | menor entre 1 GB e um quinto do livre; desconhecida | 1 núcleo |

A memória usa o maior pico, porque a mediana erra para menos em 19% a 46% das vezes. O 0,6 é o número da Bazel. O 1 GB ou um quinto vem do Buck2.

### 4.1 Regras em volta

- Quem espera há 60 s só é passada por uma tarefa pequena. As outras esperam a vez dela, e o motivo da espera diz o nome dela. Isso vale dentro de uma dale, e não entre duas, porque cada uma só conhece a própria fila.
- Sem histórico, a ordem é a do arquivo.
- `on exit` nunca espera. O Ctrl-C sai da espera.
- Numa dale aberta por uma tarefa, a primeira tarefa nunca espera nem avisa que falta memória, porque a de fora já reservou. Sem isso, uma esperaria a outra para sempre.
- Um `spawn` é um pedido só, com a soma dos programas, e fica nas reservas até o fim. Ele não conta como "tarefa que acaba".
- Se a medição falha, a dale avisa uma vez e roda no máximo uma tarefa por núcleo, como com `DALE_RESOURCES=off`. O limite conta as tarefas que acabam desta dale.
- **Limite conhecido:** a dale não desfaz o que começou. Uma tarefa que cresce muito além das outras vezes ainda pode deixar a máquina lenta.

### 4.2 Medir

| | Linux | macOS | Windows |
|---|---|---|---|
| Memória da árvore | `memory.current` menos `inactive_file` do cgroup; sem ele, `Pss` de `smaps_rollup` | soma de `phys_footprint` | `PeakJobMemoryUsed` |
| CPU | `cpu.stat`, ou o `wait4` | `wait4` | tempo de usuário e de núcleo do Job |
| Livre | `MemAvailable`, ou o limite do cgroup se for menor | páginas livres + de arquivo + descartáveis | `ullAvailPhys` |
| Aperto | PSI: liga com a média de 5 s acima de 10, desliga com 5 s e 30 s abaixo de 5 | nível de pressão diferente de 1; desliga após 10 s normais | aviso de pouca memória |

- RSS não serve, porque conta a memória dividida uma vez por processo. Quatro processos com o mesmo arquivo de 300 MB somam 1.218 MB em RSS e 12 MB em `phys_footprint`.
- No macOS, `kern.memorystatus_level` não muda com 3 GB ocupados, e o nível de pressão avisa tarde. As "páginas livres" sozinhas parecem um computador cheio. Por isso a dale soma os três tipos de página.
- O pico de memória do `wait4` é o do maior processo, e não a soma, então a memória vem das amostras. O tempo de CPU vem do `wait4`, porque o das amostras perde programas curtos.
- A média de 5 s do PSI sai do campo `total`, porque o Linux só dá as de 10, 60 e 300 s. São dois limites para o sinal não ligar e desligar sem parar.
- A medição não pede `sudo` nem cgo. No macOS, a CPU da máquina vem de `host_statistics`, uma função da biblioteca do sistema, chamada como o `golang.org/x/sys` chama as outras.
- **Limite conhecido:** no Linux, a dale só lê os limites do cgroup v2. Com o v1, ela vê a memória e a CPU da máquina inteira, e não as do contêiner.
- **Docker no Mac e no Windows** roda numa máquina virtual, e o cliente é leve. A dale soma ao pico da tarefa o crescimento do processo dessa máquina virtual, se só uma tarefa chamou o docker naquele tempo.
- O Go lê o limite de CPU de um contêiner sozinho, mas não o de memória. Vale o menor limite, subindo pelos cgroups pais.

### 4.3 No disco

- **Lugar:** `os.UserCacheDir()`, em `dale/`. Só o usuário lê. Apagar a pasta é seguro.
- **Histórico:** um arquivo por projeto, com o hash da pasta no nome. A chave é a tarefa e as escolhas fechadas dos parâmetros. Guarda pico, CPU, tempo, se falhou, data e o tamanho da máquina. **Nunca guarda texto, número, `secret` nem comando.** Uma rodada que falhou só conta se o pico foi maior, e não ajuda a tornar a tarefa conhecida, porque ela pode parar muito antes do pico. O que tem 90 dias sai.
- **Sem rodada com essas escolhas,** a previsão usa as da tarefa. Sem nenhuma, usa as do mesmo `tasks.dale` em outra pasta, como desconhecida, porque agentes trabalham em cópias do projeto.
- **Outro tamanho de máquina:** com menos de 3 rodadas neste tamanho, a tarefa é desconhecida.
- **Gravar:** um arquivo ao lado e a troca do nome. A dale ignora um arquivo estragado, segue e o grava de novo. Ela não grava por cima do histórico de uma dale mais nova.
- **Reservas:** cada dale trava um arquivo próprio, com `flock` ou `LockFileEx`, e o sistema o solta se ela morre. **Os programas filhos não podem herdar esse arquivo,** porque a reserva ficaria presa.
- **Trava da linguagem, `lock`:** outro arquivo, separado das reservas. O guardião também o segura, para a trava não abrir enquanto um programa órfão ainda vive.

## 5. A tela

A dale mostra **uma linha viva** embaixo da saída, e só enquanto nenhum programa é dono do terminal.

```text
⠋ lint, test           1 of 4 done  ━━━━━───────────────  3s
```

| Momento | O que aparece |
|---|---|
| `run` numa chamada com várias tarefas | `▸ publish  4 of 4`, e depois o programa, sem nada por cima. Com uma tarefa só, sem contador |
| `for` com `run` | `▸ site  1 of 2` antes de cada item |
| `quiet run`, `nome = run` | a linha viva: indicador, nomes, contador, barra e tempo |
| `check` | o tempo e o limite: `6s of 1m` |
| paralelo | cada linha com o nome da tarefa na frente, e a linha viva embaixo |
| tarefa que falhou | `✗ test-api failed` na linha viva, também durante o `on exit` dela |
| `spawn` na espera | `⠋ dev  2 running, Ctrl-C stops them` |
| espera de `lock` | `waiting for lock database: migrate is using it, 40s, in another terminal` |
| espera de recurso | `test-api waiting for memory: needs about 3.1 GB, 1.9 GB free, build is using 4.2 GB`; `waiting for cpu: …`; `waiting: first run of test-api, starting a few at a time` |
| começou sem espaço | `low memory: test-api needs about 9 GB, 4 GB free` |
| fim | `✓` ou `✗`, tarefa, parâmetros, `done` ou `failed`, tempo e espera: `41s, waited 18s for memory`. Com várias, a lista e a linha `Total` |

1. Os símbolos são `✓ ✗ ·`, com o verde e o vermelho das 16 cores do terminal. O indicador é `⠋ ⠙ ⠹ ⠸`, e a barra, `━━━───`. O comando não aparece ao lado da tarefa.
2. A barra só aparece com um total conhecido: tarefas, itens de `for` e o limite de um `check`.
3. A linha viva espera 0,5 s para aparecer, porque uma tarefa curta piscaria.
4. A linha tem no máximo 74 colunas. Num terminal estreito saem a barra, o contador e os nomes, nessa ordem: `lint, test-api +1  7s`. Abaixo de 60 colunas, o resumo não tem barras.
5. **Texto simples** tem as mesmas linhas, sem código de controle. Uma espera, ou um passo escondido, escreve uma linha no começo e uma a cada 30 s. Sem UTF-8, os símbolos viram ASCII. Quando ele liga está em [A tela](linguagem.md#44-a-tela), na linguagem.
6. **GitHub Actions:** a saída de cada tarefa em paralelo sai junta, num `::group::`. A de uma tarefa que falhou fica fora do grupo, porque um grupo fechado a esconderia.
7. A língua da saída é o inglês.

### 5.1 Como desenhar

- A cada 50 ms, se algo mudou, a dale apaga a linha viva, escreve as linhas novas dos programas e desenha a linha viva de novo. Tudo sai entre os códigos de saída sincronizada.
- Uma linha sem fim, como uma pergunta, aparece dentro da área viva.
- A fila tem 64 KB, e um programa rápido espera por ela.
- O eco do teclado fica desligado durante a linha viva, e o Ctrl-C continua.
- Depois de cada programa, a dale volta a cor, o cursor e a coluna, porque um programa pode deixar os três errados.
- A área viva é código próprio. O Bubble Tea não serve, porque toma o Ctrl-C dos programas, engole linhas vazias e tem uma saída só. O Lip Gloss e o Bubbles só dão o desenho.

## 6. As medidas

Os limites não mudam depois de ver o resultado. Entre "passa" e "falha", o dono decide.

| Medida | Como | Passa | Falha |
|---|---|---|---|
| Parar | 50 cancelamentos por sistema, em momentos diferentes, e 20 mortes forçadas da dale | nenhum programa vivo | 1 vivo |
| Erros calados | 20 erros plantados, os mesmos em make com Bash e na dale. Conta os que terminam com sucesso | até 2, e no máximo metade do outro | mais que 4 |
| Paralelo | 20 rodadas de tarefas reais contra um limite fixo de 4, já com histórico | nunca usa swap, e leva até 1,3 vez quando tudo cabe | usa swap mais vezes, ou passa de 2 vezes |
| Início | `dale --help` num Mac com Apple Silicon | até 50 ms | mais que 200 ms |
| Segredo | procurar o valor em toda a saída da dale, em todos os testes | nenhuma vez | 1 vez |
| Uma IA escreve | um modelo Claude e dois de outras empresas, 10 tarefas, só com a documentação, uma tentativa | 8 de 10 em cada um | menos de 6 em um |
| Uma IA corrige | os mesmos modelos recebem só a saída de 10 falhas | linha e causa certas em 27 de 30 | menos de 21 |
| Uma pessoa entende | 5 pessoas que não viram a dale: "o que roda, e o que acontece se falhar?" | mais acertos que no original, sem demorar mais | menos acertos |

- Se "Parar" falha num sistema, esse sistema não sai na 0.1.
- Se "Paralelo" falha, volta um limite por núcleo.
- Se "Erros calados" falha, o projeto para, porque é o motivo de ele existir.
- As três últimas pedem uma dale que roda, então valem depois da 0.1.

## Fontes

- [ResourceManager.java](https://github.com/bazelbuild/bazel/blob/master/src/main/java/com/google/devtools/build/lib/actions/ResourceManager.java) da Bazel e [scheduler.rs](https://github.com/facebook/buck2/blob/main/app/buck2_resource_control/src/scheduler.rs) do Buck2, para os números da seção 4.
- [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects), para o Windows.
- [cgroup v2](https://docs.kernel.org/admin-guide/cgroup-v2.html) e [PSI](https://docs.kernel.org/accounting/psi.html), para o Linux.
