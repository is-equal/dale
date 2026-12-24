# Website da dale

A documentação da dale, feita com Astro e Starlight. O website fica em
<https://is-equal.github.io/dale/>.

## Rodar

Na pasta `website/`:

```sh
nvm use
npm ci --ignore-scripts
npm run dev
```

Abra <http://localhost:4321/dale/>. A página muda quando você salva um arquivo. A busca só funciona no
website montado: rode `npm run build` e depois `npm run preview`.

| Comando | O que faz |
|---|---|
| `npm run dev` | abre o website para escrever |
| `npm run build` | monta o website em `dist/` |
| `npm run preview` | abre o website montado, com a busca |
| `npm run examples` | grava os exemplos das páginas em `../examples/` |
| `npm test` | testa as conferências |
| `npm run check` | roda os testes, monta o website e confere os links, os três idiomas, as versões em texto e os exemplos |

O primeiro `build` precisa da internet, porque baixa as fontes do Google.

## Onde fica cada coisa

| Pasta ou arquivo | O que tem |
|---|---|
| `src/content/docs/` | as páginas em inglês, o idioma padrão; `pt-br/` e `es/` têm as traduções |
| `src/content/docs/learn/` | o passo a passo, com um exercício por página. Ele, `from-bash-or-make` e `recipes/` formam a parte "Aprender" |
| `src/content/docs/reference/` | uma página por palavra da linguagem, mais o comando `dale`, as regras e a consulta rápida |
| `src/content/docs/recipes/` | uma página por objetivo |
| `src/content/docs/blog/` | os posts: o plano das versões e, depois, os lançamentos |
| `src/sidebar.mjs` | a ordem das páginas no menu, com os nomes nos três idiomas; cada grupo é um link do topo, e `src/plugins/section-menu.ts` mostra só o menu do grupo da página |
| `src/comparison.mjs` | os fatos da tabela de comparação da página inicial, com o link de cada um, nos três idiomas |
| `src/versions.mjs` | o plano das versões: o que chega em cada uma, nos três idiomas |
| `src/address.mjs` | o endereço público do website e a pasta `/dale` |
| `src/components/` | as peças das páginas |
| `src/styles/tokens.css` | o design system: cores dos três modos, tamanhos de letra, raio e sombra |
| `src/styles/content.css` | o visual do que vem do Markdown e do Starlight |
| `ec.config.mjs` | os blocos de código |
| `src/markdown/` | as versões em texto para os modelos de IA |
| `scripts/` | as conferências |

## Mudar o visual

O website usa Tailwind com os nomes de `src/styles/tokens.css`.

1. Num componente, use as classes: `bg-yellow`, `p-4`, `text-note`. Um espaço é sempre um passo da
   escala do Tailwind, de 4 em 4px.
2. Use `content.css` só para o que não aceita classe: texto do Markdown e partes do Starlight.
3. Se faltar uma cor ou um tamanho, crie o nome em `tokens.css`. Não escreva o valor no componente.
4. Para um botão ou um link com cara de botão, use `src/components/Button.astro`.
5. O foco do teclado tem uma cor só, `--dale-focus`. Numa caixa, o anel cobre a borda. Se criar uma
   caixa nova que recebe foco, ponha o seletor dela na regra do anel, no começo de `content.css`.
6. Abaixo de 50rem, vale a forma do celular: o topo tem só o logo, a busca e o botão do menu, e
   `src/components/overrides/Sidebar.astro` põe o resto no menu, em todas as páginas.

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

O código dale usa dois espaços por nível, nunca tab, e no máximo 80 colunas. `npm run check` recusa o
que passar disso.

Dentro do texto, escreva a palavra da linguagem entre crases. Nas regras (`rules`), o nome de
exemplo fica em inglês nas três páginas, como na forma da palavra: `NAME =`, `--name=value`. O mesmo
vale para os títulos e para o texto: `env NAME: type`, `${name}`.

### Os exemplos são testes

`go test -v ./internal/docstest/`, na raiz do projeto, roda os comandos das páginas em inglês na `dale` de
verdade, com programas falsos, e compara a saída inteira. Se o teste não acha na página o que o exemplo
usa, ponha um destes comentários antes do bloco `terminal`, só na página em inglês. Quem lê não os vê:

````mdx
{/* dale
task test {
  run npm test
}
*/}

{/* answer: git describe --tags -> v1.2.0 */}
````

O primeiro é o arquivo por trás das saídas que vêm depois dele. O segundo é o que um programa responde no
próximo bloco. Use só quando mudar a página não resolve, porque um exemplo completo também ajuda quem lê.

### Duas colunas

`<Columns>` põe lado a lado cada `<Column title="…">`. No celular, uma coluna fica embaixo da outra.

## Versões

Nenhuma versão foi lançada ainda, então o website tem uma cópia só das páginas, com tudo o que está planejado.
O plano fica em `src/versions.mjs`. O post `blog/roadmap` e as etiquetas da referência e das receitas
saem dele:

- Uma palavra que nenhuma versão lista chega na primeira.
- Para levar uma palavra a outra versão, mova o endereço dela para o `words` dessa versão.
- Para marcar uma palavra como obsoleta, ponha na versão
  `deprecated: [{ word: 'reference/antiga', replacement: 'reference/nova' }]`. A página dela mostra um
  aviso com o link da nova, e o menu, o índice e a consulta rápida mostram uma etiqueta.
- Uma receita ganha a etiqueta da versão mais nova entre as palavras da linha "Words used:" da página
  em inglês. Essa linha é obrigatória.
- Um link para uma palavra que chega depois da página ganha o número da versão, pelo
  `src/later-words.mjs`. Então, ponha o link da palavra perto do exemplo que a usa.
- O exemplo principal de uma página da 0.1 só usa palavras da 0.1.
- Para dizer numa frase a versão de algo que não é uma palavra, use `<FeatureVersion of="/ai/" />`. O
  número vem da última versão que tem um item com um link para esse endereço em inglês.
- `npm test` falha se um endereço não existe ou se falta um texto num dos idiomas.

Quando uma versão sair, crie uma tag do git, como `v0.1`, e troque o `status` dela por um novo, que
você cria em `statuses` com os textos dos três idiomas. Depois, escreva o post. Para congelar os
docs dessa versão, monte o website a partir da tag, com a base `/dale/0.1`, e publique ao lado do atual.
Assim, nenhuma página é copiada no repositório.

## Escrever um post

1. Crie o arquivo em `blog/`, nas três pastas, com `title`, `description` e `date`:

   ```mdx
   ---
   title: "What comes in each version"
   description: "One sentence, which the list of posts shows."
   date: 2026-12-23
   ---
   ```

2. Ponha o endereço no fim de `src/sidebar.mjs`, como `'blog/roadmap'`.
3. Rode `npm run check`.

A lista em `/blog/` se monta sozinha, do mais novo para o mais antigo.

O post de um lançamento tem estas partes, nesta ordem. Se uma parte não tem nada, tire-a:

| Parte | O que tem |
|---|---|
| O que quebra | cada mudança que faz um arquivo parar de funcionar, com o código antes e depois |
| Novo | as palavras e as opções que chegaram, com o link da página de cada uma |
| Mudou | o que funciona de outro jeito, e as palavras que ficaram obsoletas |
| Corrigido | os erros que não acontecem mais |

## Traduzir

O texto das três páginas diz a mesma coisa. O código e as saídas de terminal são iguais nas três, em
inglês. Os links de uma página traduzida começam com `/pt-br/` ou
`/es/`. O espanhol é o da América Latina, com palavras neutras.

## Idioma de quem visita

A página inicial em inglês abre no idioma escolhido no seletor ou, sem escolha, no idioma do navegador.
Quem chega a ela por um link do próprio website continua em inglês. As outras páginas abrem no idioma do
endereço. O código está em `src/components/HomeLanguage.astro`.

## Página que não existe

`src/pages/404.astro` é uma página só para os três idiomas. O endereço diz o idioma, e sem JavaScript os
três textos aparecem. `src/missing-page.mjs` procura o endereço certo quando ele difere em até duas
letras. Em `npm run dev`, um endereço sem a barra final mostra uma página do Astro, e não esta.

## Publicar

Um push na `main` publica o website no GitHub Pages, depois que todos os jobs de
`../.github/workflows/ci.yml` passam. O job `deploy` usa o website que o job `website` já montou. Um pull
request nunca publica.

- No GitHub, **Settings → Pages → Source** precisa ser "GitHub Actions".
- O endereço público fica em `src/address.mjs`. Os links, o sitemap e o `llms.txt` saem dele.
- O website não tem `robots.txt`, porque os buscadores só leem o da raiz do domínio, que não é deste
  repositório. Sem ele, os buscadores podem ler tudo.
- Os buscadores acham o sitemap pelo `<link rel="sitemap">` das páginas, ou pelo Search Console.

## Versões em texto, para IA

O `build` lê o HTML de cada página e escreve estes arquivos. Não escreva nenhum deles à mão:

| Endereço | O que tem |
|---|---|
| `/dale/llms.txt`, `/dale/pt-br/llms.txt` e `/dale/es/llms.txt` | o índice das páginas de cada idioma, na forma de <https://llmstxt.org> |
| `/dale/reference/run/index.md` | a página `/dale/reference/run/` em Markdown |
| `/dale/llms-full.txt` | todas as páginas em inglês, na ordem do menu, sem as que só juntam textos das outras |

- O texto vem do HTML pronto, então um componente novo entra sozinho se usa as tags de sempre. Uma tag
  sem regra para o `build` com o nome dela. Diga em `src/markdown/to-markdown.mjs` o que ela vira.
- O que só o visual diz, como uma coluna ao lado da outra, se perde no texto. Leia o `index.md` da página
  depois de criar um componente.
- Os arquivos também abrem com `npm run dev`. `llms-full.txt` demora alguns segundos, porque o servidor
  monta todas as páginas. Depois de uma mudança em `src/markdown/`, abra o servidor de novo.
- Eles ficam fora do sitemap, porque repetem as páginas. Cada página aponta para o seu com
  `<link rel="alternate">`, e para o `llms.txt` do idioma dela com `<link rel="describedby">`.
- A linha `Base URL:` de cada `llms.txt` dá o endereço público da pasta dele, também em `npm run dev`.

## Cores do código

As cores vêm de `../editors/vscode/syntaxes/dale.tmLanguage.json`, o mesmo arquivo da extensão do VS
Code. Por isso, uma palavra nova ganha cor nos dois lugares. O tema é o Catppuccin. `ec.config.mjs` escurece
ou clareia uma cor do tema que não tem contraste para ler.

`src/plugins/dale-meaning.mjs` cobre os casos que a extensão resolve lendo o projeto: o nome de uma
função depois de `run` ou de `check`, os valores que a chamada dá a ela, como `target=staging`, e a opção
de um `param` ou `env` depois de `is`.
