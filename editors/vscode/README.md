# dale no VS Code

Colore os arquivos `.dale`, dobra os blocos `{ }`, comenta com `#`, completa palavras e nomes,
explica o que está sob o mouse, abre o arquivo de um `include` e vai até a definição de uma tarefa,
função ou variável. Não tem dependências.

## Testar sem instalar

Na raiz do projeto:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" .
```

Uma janela nova do VS Code abre com a extensão ligada. Abra um arquivo `.dale` nela.

## Cores

A extensão diz o papel de cada palavra, e o tema do VS Code escolhe a cor. Alguns temas usam a mesma
cor para dois papéis.

| Papel | Exemplo |
|---|---|
| Estrutura | `task`, `function`, `param`, `env`, `include`, `help` |
| Fluxo e execução | `if`, `for`, `skip`, `needs`, `lock`, `run`, `check`, `spawn`, `wait`, `stdin`, `stdout`, `fail`, `on error`, `is`, `<`, `>=`, `download`, `request` e as linhas do bloco deles, como `header` e `retry` |
| Ação pronta | `file … exists`, `text … find`, `list … add`, `json … get`, `version … bump`, `response … status`, `print` |
| Nome de tarefa ou função | `publish` |
| Tipo | `text`, `number`, `version`, `json`, `secret`, `list of` |
| Opção e nome de uma trava | `staging or production`, `yes or no`, `lock database`, `nil`, o método em `request GET` |
| Conta | `+`, `-`, `*`, `/`, `%`, `^` depois de `name =` ou numa comparação |
| Texto e padrão | `"texto"`, `"""várias linhas"""`, `/^v[0-9]+/` depois de `find`, `extract`, `matches` ou `replace` |
| Erro | `'texto'`, porque a dale não tem aspas simples, e um nome na forma errada, como `param webPort`, `task Build` ou `@x = 1`, e uma palavra da dale como nome de um valor, como `param env` ou `version = 1`, e um método que não existe, como `request get` |
| Valor | `target`, `${target}` |
| Campo de `json { }`, `form { }`, `query { }` e `header { }` | `port` em `port = 3000`, com a cor das chaves de um arquivo JSON |
| Valor pronto | todo nome com `@`, como `@root`, `@args` e `${@output}` |
| Comando de fora | `docker push --tag`, sem cor |

A ação `delete` fica em negrito, porque apaga, e um erro fica sublinhado. Se você tem as suas próprias
`textMateRules` nas configurações do VS Code, elas ficam no lugar destas.

O nome depois de `run` ou de `check` só ganha cor se o projeto tem uma `function` com esse nome. Sem a cor, o nome
é de um programa ou está errado. Os valores da chamada, como `target=staging`, seguem a mesma regra.

As opções de uma entrada, como `staging or production`, têm cor própria. Numa pergunta, como em
`env is production`, a palavra só ganha essa cor se está na lista da entrada. Em `@system is macos`, a
lista é `macos`, `linux` e `windows`. Em `@system_arch is amd64`, é a lista das arquiteturas. Depois de
`@system_name is`, qualquer nome ganha a cor, porque essa lista é aberta. Sem a cor, confira se o nome está certo.

## Valores prontos

O que começa com `@` vem da dale, e um nome sem `@` é seu. Pare o mouse sobre um valor
pronto para ler a explicação.

| Nome | O que é | Onde existe |
|---|---|---|
| `@root` | o caminho da pasta principal do projeto | em todo lugar |
| `@home` | o caminho da pasta do usuário | em todo lugar |
| `@system_temp` | o caminho da pasta temporária do computador | em todo lugar |
| `@system_cache` | o caminho da pasta em que os programas guardam o cache | em todo lugar |
| `@system` | o sistema em que a tarefa roda: `macos`, `linux` ou `windows` | em todo lugar |
| `@system_arch` | o tipo de processador, como `amd64` ou `arm64` | em todo lugar |
| `@system_name` | o nome do sistema, como `ubuntu` ou `alpine` | em todo lugar |
| `@system_version` | a versão do sistema, como `24.04` | em todo lugar |
| `@args` | o que a pessoa escreve depois de `--` | numa tarefa ou função |
| `@output` | a resposta do comando | no bloco desse comando |
| `@pipe` | o que outro programa ou um arquivo entrega à dale | em `stdin` ou depois de `nome =`, numa tarefa ou função |
| `@exit_code` | o código de saída da tarefa, ou do comando que falhou | em `on exit`, ou em `on error` |
| `@status` | o código que o servidor respondeu | no `on error` de um `download` ou de um `request` |

## Completar palavras

Digite o começo de uma palavra, como `task` ou `file`, e escolha na lista. O texto entra com o
formato pronto, e a tecla Tab passa de um campo para o outro. Se a lista não abrir, use
Ctrl+Espaço.

Depois de `needs`, a lista também mostra as tarefas do projeto, e depois de `run` ou de `check`, as
funções. As do arquivo aberto vêm primeiro. Depois de `request` ou de `method`, ela mostra os métodos.

Um valor pronto entra na forma que o lugar pede: `${@root}` num comando ou num texto, e `@root` no
resto. Digite `@` para ver todos. Dentro de aspas, a lista só abre com `@`, `${` ou
Ctrl+Espaço.

As palavras da linguagem aparecem em qualquer lugar do arquivo, mesmo onde não cabem. A lista não
conhece os nomes das suas entradas e variáveis.

## Ver as tarefas e as explicações

O painel Outline (Estrutura do Código) e o caminho no topo do editor mostram as tarefas e funções do
arquivo, com a frase do `help`.

Pare o mouse sobre o nome de uma tarefa ou função para ver o `help` e as entradas dela. Sobre uma
palavra da linguagem, sobre o `=` ou sobre `${name}`, aparece uma frase que diz o que ela faz.

## Abrir o arquivo de um include

Segure Cmd (Ctrl no Windows e no Linux) e clique no caminho. O caminho parte da raiz do projeto, e
não da pasta do arquivo aberto. A raiz é a pasta mais próxima, daí para cima, que tem um
`tasks.dale`. Se nenhuma tem, a raiz é a pasta aberta no VS Code. O caminho usa `/`, também no
Windows. Um caminho sem link tem `\`, não existe ou está fora do projeto.

## Ir até a definição

Segure Cmd (Ctrl no Windows e no Linux) e clique no nome depois de `run`, de `check` ou de `needs`, ou
numa linha de `needs parallel`. A extensão procura primeiro no arquivo aberto e depois nos outros
arquivos `.dale` do projeto. Depois de `run` ou de `check`, ela só procura funções: em `run test`, `test` é um programa,
mesmo que exista uma tarefa com esse nome.

Uma variável também tem link: `${target}` num texto ou num comando, e o nome sozinho no resto, como em
`if watch`. A extensão procura na mesma tarefa, depois no topo do arquivo e por último no topo dos
outros arquivos. Se a tarefa muda o valor, o link vai para a última mudança antes daquele ponto.

## Limites

- A extensão lê até 2000 arquivos `.dale` por pasta aberta e pula os que passam de 1 MB, porque ela
  procura nomes em todos eles.
- Ela não acha todos os usos de um nome nem muda um nome em todos os lugares. Sem ler a linguagem
  inteira, ela não sabe quais arquivos formam um projeto, e a troca poderia mudar o arquivo errado.

## Testar o código

Na pasta `editors/vscode`, com o Node de `website/.nvmrc`:

```sh
node --test
```

Não precisa instalar nada. Os testes das cores usam os pacotes de `website/` e são pulados sem eles.

## Quando a linguagem mudar

Mude estes arquivos junto com a documentação:

| Arquivo | O que tem |
|---|---|
| `syntaxes/dale.tmLanguage.json` | as cores |
| `snippets/dale.json` | as palavras para completar |
| `src/words.js` | a frase de cada palavra, tirada da `description` da página em inglês |
| `src/built-ins.js` | a explicação dos valores prontos |
