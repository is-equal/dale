# dale no VS Code

Colore os arquivos `.dale`, dobra os blocos `{ }`, comenta com `#` e alinha o texto dentro das
chaves. Também completa as palavras da linguagem. A extensão só tem arquivos de configuração: não roda código e não tem dependências.

## Testar sem instalar

Na raiz do projeto:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" .
```

Uma janela nova do VS Code abre com a extensão ligada. Abra um arquivo `.dale` nela.

## Completar palavras

Digite o começo de uma palavra, como `task` ou `file`, e escolha na lista. O texto entra com o
formato pronto, e a tecla Tab passa de um campo para o outro. Se a lista não abrir, use
Ctrl+Espaço.

A lista é fixa: ela não conhece os nomes das suas tarefas e entradas, e não esconde o que não cabe
naquele lugar do arquivo.

## Quando a linguagem mudar

As cores ficam em `syntaxes/dale.tmLanguage.json`, e as palavras para completar, em
`snippets/dale.json`. Mude os dois junto com a documentação, porque uma palavra que falta neles
aparece sem cor ou não aparece na lista.
