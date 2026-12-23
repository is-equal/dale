# Docs da dale

Para quem constrói a dale: pessoas e agentes de IA. Para usar a dale, abra o site, em [website/](../website/README.md).

| Pergunta | Página |
|---|---|
| Qual é a regra exata, e por quê? | [linguagem.md](linguagem.md) |
| Como o código se divide e funciona? | [arquitetura.md](arquitetura.md) |
| O que falta para lançar cada versão? | [0.1](roadmap/0.1.md), [0.2](roadmap/0.2.md), [0.3](roadmap/0.3.md), [0.4](roadmap/0.4.md) |

Cada fato tem um lugar só. A tabela completa, com o site e o código, está em [CLAUDE.md](../CLAUDE.md#where-each-fact-lives).

## Por onde começar

1. Leia [As partes](arquitetura.md#1-as-partes), para saber que pacote faz o quê.
2. Escolha um pedaço em [roadmap/0.1.md](roadmap/0.1.md). Ele diz que seções ler.
3. Rode os comandos de verificação do [CLAUDE.md](../CLAUDE.md#checks).

## Como manter

- Uma página diz como as coisas são hoje. O git guarda o que mudou.
- O motivo de uma regra é uma frase ao lado dela. Mude os dois juntos.
- Mude a página no mesmo commit do código.
- Não explique uma palavra da linguagem aqui: aponte para a página dela no site.
- Um diagrama é um SVG escrito à mão, em `diagrams/`. Confira com `nudge explain check-svg`, e os links com `nudge explain check-links`.
