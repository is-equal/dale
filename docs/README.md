# Docs da dale

Para quem constrói a dale: pessoas e agentes de IA. Para usar a dale, abra o site, em [website/](../website/README.md).

| Pergunta | Página |
|---|---|
| Qual é a regra exata, e por quê? | [linguagem.md](linguagem.md) |
| Como o código se divide e funciona? | [arquitetura.md](arquitetura.md) |
| O que falta para lançar cada versão? | [roadmap/](roadmap/README.md) |

Cada fato tem um lugar só. A tabela completa, com o site e o código, está em [CLAUDE.md](../CLAUDE.md#where-each-fact-lives).

## Por onde começar

1. Leia [As partes](arquitetura.md#1-as-partes), para saber que pacote faz o quê.
2. Escolha um pedaço em [roadmap/](roadmap/README.md). Leia lá as regras para todos os pedaços.
3. Rode os comandos de verificação do [CLAUDE.md](../CLAUDE.md#checks).

## Como manter

- Uma página diz como as coisas são hoje. O git guarda o que mudou.
- O motivo de uma regra é uma frase ao lado dela. Mude os dois juntos.
- Mude a página no mesmo commit do código.
- Não explique uma palavra da linguagem aqui: aponte para a página dela no site.
- Um diagrama é um SVG escrito à mão, em `diagrams/`. Confira com `nudge explain check-svg`, e os links com `nudge explain check-links`.
