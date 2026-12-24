# O trabalho de cada versão

O que falta para lançar cada versão. A meta e o que chega em cada uma estão em [versions.mjs](../../website/src/versions.mjs).

| Versão | O que falta |
|---|---|
| 0.1 | [0.1.md](0.1.md) |
| 0.2 | [0.2.md](0.2.md) |
| 0.3 | [0.3.md](0.3.md) |
| 0.4 | [0.4.md](0.4.md) |

O que foi feito sai do arquivo, no mesmo commit do código. O arquivo sai no commit que lança a versão, porque um plano sem fim envelhece.

Quem faz um pedaço lê três coisas: o pedaço, as regras que ele cita em [linguagem.md](../linguagem.md) e a parte do código em [arquitetura.md](../arquitetura.md).

## Regras para todos os pedaços

1. Código, nomes, testes e mensagens em inglês. Siga `.claude/rules/`.
2. Escreva o teste antes, pela interface pública. O nome do teste é a regra, numa frase. Nenhum teste usa `sleep`, porque o relógio vem de fora.
3. As dependências aprovadas estão nas partes do projeto, em [CLAUDE.md](../../CLAUDE.md#project). Qualquer outra pede o dono.
4. Os programas dos testes são de mentira: o próprio binário de teste, com outro nome e um argumento interno.
5. **Pronto** quer dizer: os comandos de verificação do [CLAUDE.md](../../CLAUDE.md#checks) passam, e a página do website continua certa.
6. Uma palavra de outra versão dá o erro [too-early], e nunca um comportamento pela metade.

## Quando uma versão fecha

O [tasks.dale](../../tasks.dale) da raiz roda os comandos deste projeto, porque quem constrói a dale precisa sentir o que falta nela.

1. Uma versão só fecha depois que o `tasks.dale` usa as palavras novas dela onde elas deixam o arquivo melhor.
2. Uma palavra que falta no `tasks.dale` é candidata ao roadmap.

## Os três sistemas

Prove no macOS, no Linux e no Windows cada pedaço que toca processos, arquivos ou terminal. Enquanto falta um sistema:

1. O pedaço compila para os três: `GOOS=linux go vet ./...` e `GOOS=windows go vet ./...`.
2. Ele fica em "Falta provar", no arquivo da versão. A versão não sai com essa marca.
