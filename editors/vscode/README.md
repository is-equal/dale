# dale no VS Code

Colore os arquivos `.dale`, dobra os blocos `{ }`, comenta com `#`, completa as palavras da
linguagem, abre o arquivo de um `include` e vai até a definição de uma
tarefa, função ou variável. Não tem dependências.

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
| Fluxo e execução | `if`, `for`, `needs`, `run`, `fail`, `on error`, `is` |
| Ação pronta | `file … exists`, `text … find`, `list … add`, `print` |
| Nome de tarefa ou função | `publish` |
| Tipo | `text`, `number`, `list of` |
| Opção | `staging or production`, `yes or no` |
| Valor | `target`, `${target}` |
| Valor pronto | `root`, `args`, `output`, `exit_code` |
| Comando de fora | `docker push --tag`, sem cor |

O nome depois de `run` só ganha cor se o projeto tem uma `function` com esse nome. Sem a cor, o nome
é de um programa ou está errado.

As opções de uma entrada, como `staging or production`, têm cor própria. Numa pergunta, como em
`env is production`, a palavra só ganha essa cor se está na lista da entrada. Sem a cor, confira se
o nome está certo.

## Valores prontos

A dale já entrega quatro valores, e os nomes deles são reservados. Pare o mouse sobre um deles para
ler a explicação.

| Nome | O que é | Onde existe |
|---|---|---|
| `root` | o caminho da pasta principal do projeto | em todo lugar |
| `args` | o que a pessoa escreve depois de `--` | numa tarefa ou função |
| `output` | a resposta do comando | no bloco desse comando |
| `exit_code` | o código de saída da tarefa | em `on exit` |

## Completar palavras

Digite o começo de uma palavra, como `task` ou `file`, e escolha na lista. O texto entra com o
formato pronto, e a tecla Tab passa de um campo para o outro. Se a lista não abrir, use
Ctrl+Espaço.

A lista é fixa: ela não conhece os nomes das suas tarefas e entradas, e não esconde o que não cabe
naquele lugar do arquivo.

## Abrir o arquivo de um include

Segure Cmd (Ctrl no Windows e no Linux) e clique no caminho. A extensão procura o arquivo na pasta
do arquivo aberto e nas pastas acima, até a raiz do projeto. Um caminho sem link é um arquivo que
não existe ou que está fora do projeto.

## Ir até a definição

Segure Cmd (Ctrl no Windows e no Linux) e clique no nome depois de `run` ou de `needs`, ou numa linha
de `needs parallel`. A extensão procura primeiro no arquivo aberto e depois nos outros arquivos
`.dale` do projeto. Se o nome é de um programa, como `docker`, nada acontece.

Uma variável também tem link: `${env}` num texto ou num comando, e o nome sozinho no resto, como em
`if watch`. A extensão procura na mesma tarefa, depois no topo do arquivo e por último no topo dos
outros arquivos.

## Quando a linguagem mudar

As cores ficam em `syntaxes/dale.tmLanguage.json`, e as palavras para completar, em
`snippets/dale.json`. Mude os dois junto com a documentação, porque uma palavra que falta neles
aparece sem cor ou não aparece na lista.
