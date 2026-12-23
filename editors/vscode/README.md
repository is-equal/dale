# dale no VS Code

Colore os arquivos `.dale`, dobra os blocos `{ }`, comenta com `#` e alinha o texto dentro das
chaves. A extensão só tem arquivos de configuração: não roda código e não tem dependências.

## Testar sem instalar

Na raiz do projeto:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" .
```

Uma janela nova do VS Code abre com a extensão ligada. Abra um arquivo `.dale` nela.

## Quando a linguagem mudar

As palavras ficam em `syntaxes/dale.tmLanguage.json`. Mude esse arquivo junto com a
documentação, porque uma palavra que falta nele aparece sem cor.
