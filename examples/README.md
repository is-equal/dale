# Exemplos

Arquivos `.dale` com os exemplos da documentação. Eles servem para ler a linguagem e testar a extensão
do VS Code.

A dale 0.1 está em construção neste repositório. `go test ./internal/docstest`, na raiz do projeto,
roda os exemplos do website na `dale` de verdade, com programas falsos. Ele também confere os arquivos
`.dale` desta pasta com `dale --check`. Um arquivo com uma palavra de uma versão posterior fica sem
essa conferência.

| Pasta | O que tem |
|---|---|
| `tutorial.dale` | o arquivo que o passo a passo monta |
| `recipes/` | as receitas |
| `words/` | um arquivo por palavra da linguagem, com os exemplos da página dela |

Num arquivo de `words/`, um nome com `-2`, como `publish-2`, evita repetir o nome de outro exemplo.

## Testar a extensão

Na raiz do projeto:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" examples
```

| Teste | Arquivo | O que acontece |
|---|---|---|
| Cores | `tutorial.dale` | toda palavra da linguagem tem cor |
| Cor das opções | `words/and-or.dale` | `production` tem a mesma cor no `param` e no `if` |
| Cor do nome depois de `run` | `recipes/helper-function.dale` | `compose` tem cor em `run compose`, e `docker` não tem |
| Valores prontos | `words/exit-code.dale` | `@exit_code` tem cor própria e mostra uma explicação com o mouse em cima |
| Clicar no `include` | `recipes/split-file/tasks.dale` | abre `tasks/api.dale` |
| Clicar numa tarefa de outro arquivo | `recipes/split-file/tasks.dale` | `check-api` abre `tasks/api.dale` |
| Clicar numa função | `recipes/helper-function.dale` | `compose` vai para `function compose` |
| Clicar numa variável | `recipes/build-arguments.dale` | `pieces` vai para onde a lista é criada |
| Completar | qualquer um | `task`, `param` e `file` aparecem na lista |

Para clicar, segure Cmd (Ctrl no Windows e no Linux).
