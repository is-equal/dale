# Site da dale

A documentação da dale, feita com Astro e Starlight. O site roda só na sua máquina e não é publicado.

## Rodar

Na pasta `site/`:

```sh
nvm use
npm ci --ignore-scripts
npm run dev
```

Abra <http://localhost:4321/dale/>. A página muda quando você salva um arquivo. A busca só funciona no
site montado: rode `npm run build` e depois `npm run preview`.

| Comando | O que faz |
|---|---|
| `npm run dev` | abre o site para escrever |
| `npm run build` | monta o site em `dist/` |
| `npm run preview` | abre o site montado, com a busca |
| `npm run examples` | grava os exemplos das páginas em `../examples/` |
| `npm test` | testa as conferências |
| `npm run check` | roda os testes, monta o site e confere os links, os três idiomas e os exemplos |

O primeiro `build` precisa da internet, porque baixa as fontes do Google.

## Onde fica cada coisa

| Pasta ou arquivo | O que tem |
|---|---|
| `src/content/docs/` | as páginas em inglês, o idioma padrão; `pt-br/` e `es/` têm as traduções |
| `src/content/docs/learn/` | o passo a passo, com um exercício por página |
| `src/content/docs/reference/` | uma página por palavra da linguagem, mais o comando `dale`, as regras e a consulta rápida |
| `src/content/docs/recipes/` | uma página por objetivo |
| `src/sidebar.mjs` | a ordem das páginas no menu, com os nomes nos três idiomas; `src/plugins/section-menu.ts` mostra só a seção da página |
| `src/comparison.mjs` | os fatos da tabela de comparação, com o link de cada um, nos três idiomas |
| `src/versions.mjs` | o plano das versões: o que chega em cada uma, nos três idiomas |
| `src/address.mjs` | o endereço público do site e a pasta `/dale` |
| `src/components/` | as peças das páginas |
| `src/styles/tokens.css` | o design system: cores dos três modos, tamanhos de letra, raio e sombra |
| `src/styles/content.css` | o visual do que vem do Markdown e do Starlight |
| `ec.config.mjs` | os blocos de código |
| `scripts/` | as conferências |

## Mudar o visual

O site usa Tailwind com os nomes de `src/styles/tokens.css`.

1. Num componente, use as classes: `bg-yellow`, `p-4`, `text-note`. Um espaço é sempre um passo da
   escala do Tailwind, de 4 em 4px.
2. Use `content.css` só para o que não aceita classe: texto do Markdown e partes do Starlight.
3. Se faltar uma cor ou um tamanho, crie o nome em `tokens.css`. Não escreva o valor no componente.
4. Para um botão ou um link com cara de botão, use `src/components/Button.astro`.

## Escrever uma página

1. Crie o arquivo `.mdx` com o mesmo nome em inglês nas três pastas: a principal, `pt-br/` e `es/`.
2. Ponha a página em `src/sidebar.mjs`.
3. Rode `npm run check`.

O começo do arquivo diz o título e a frase de abertura:

```mdx
---
title: "folder glob"
description: "Finds files and folders by name, with a pattern."
example: "words/folder-glob.dale"
---
```

`example` só existe na página em inglês. Ele dá o nome do arquivo em `../examples/`.

### Código explicado linha a linha

O número de cada item é o número da linha do código:

````mdx
<LineByLine>

```dale
task test {
  run npm test
}
```

- **1** Define a tarefa `test`.
- **2** Chama `npm` para rodar os testes.

</LineByLine>
````

### Blocos de código

| Bloco | Quando usar |
|---|---|
| `dale` | um exemplo completo, que vai para `../examples/` |
| `dale fragment` | um pedaço, ou um exemplo errado, que não vai para `../examples/` |
| `terminal` | o que aparece no terminal; o botão copia só as linhas que começam com `$ `, e sem elas não há botão |
| `bash`, `make`, `json` | código de outra linguagem |

Dentro do texto, escreva a palavra da linguagem entre crases.

### Duas colunas

`<Columns>` põe lado a lado cada `<Column title="…">`. No celular, uma coluna fica embaixo da outra.

## Versões

Nenhuma versão existe ainda, então o site tem uma cópia só das páginas, com tudo o que está planejado.
Para mudar o plano, edite `src/versions.mjs`:

- Uma palavra que nenhuma versão lista chega na primeira.
- Para levar uma palavra a outra versão, mova o endereço dela para o `words` dessa versão.
- `npm test` falha se um endereço não existe ou se falta um texto num dos idiomas.

O seletor guarda a escolha no navegador e só marca o que chega depois dela. Ele não esconde nada.

Quando uma versão sair, crie uma tag do git, como `v0.1`, e troque o `status` dela. Para congelar os
docs dessa versão, monte o site a partir da tag, com a base `/dale/0.1`, e publique ao lado do atual.
Assim, nenhuma página é copiada no repositório.

## Traduzir

O texto das três páginas diz a mesma coisa. O código e as saídas de terminal são iguais nas três, em
inglês. Os links de uma página traduzida começam com `/pt-br/` ou
`/es/`. O espanhol é o da América Latina, com palavras neutras.

## Idioma de quem visita

A página inicial em inglês abre no idioma escolhido no seletor ou, sem escolha, no idioma do navegador.
Quem chega a ela por um link do próprio site continua em inglês. As outras páginas abrem no idioma do
endereço. O código está em `src/components/HomeLanguage.astro`.

## Cores do código

As cores vêm de `../editors/vscode/syntaxes/dale.tmLanguage.json`, o mesmo arquivo da extensão do VS
Code. Por isso, uma palavra nova ganha cor nos dois lugares. O tema é o Catppuccin.

`src/plugins/dale-meaning.mjs` cobre dois casos que a extensão resolve lendo o projeto: o nome de uma
função depois de `run`, e a opção de um parâmetro depois de `is`.
