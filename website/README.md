# Website of dale

The documentation of dale, made with Astro and Starlight. The website is at
<https://is-equal.github.io/dale/>.

## Run

In the folder `website/`:

```sh
nvm use
npm ci --ignore-scripts
npm run dev
```

Open <http://localhost:4321/dale/>. The page changes when you save a file. The search works only on the
built website: run `npm run build` and then `npm run preview`.

The `overrides` of `package.json` fix known vulnerabilities; remove them when `svgo` asks for `css-select` 7 or later
and `css-what` 8.1.0 or later.

`typescript` stays in version 6 while `@astrojs/check` does not accept version 7.

| Command | What it does |
|---|---|
| `npm run dev` | opens the website for writing |
| `npm run build` | builds the website in `dist/` |
| `npm run preview` | opens the built website, with the search |
| `npm run examples` | checks that a page names each file of `../examples/`, and that each name of a page is a file |
| `npm test` | tests the checks |
| `npm run check` | runs the tests, checks the types, builds the website and checks the links, the three languages, the text versions and the examples |

The first `build` needs the internet, because it downloads the fonts from Google.

`astro check` reads the types of the components, and `tsc` with `tsconfig.mjs.json` reads those of the `.mjs` files, which
are in their comments. The tests are not in it, because they give wrong data on purpose. The scripts with `is:inline` are
not in it either, because their names come from another script.

## Where each thing is

| Folder or file | What it has |
|---|---|
| `src/content/docs/` | the pages in English, the default language; `pt-br/` and `es/` have the translations |
| `src/content/docs/learn/` | the tutorial, with one exercise for each page. The tutorial, `from-bash-or-make`, `compare` and `recipes/` form the part "Learn" |
| `src/content/docs/reference/` | one page for each word of the language, plus the command `dale`, the rules and the cheat sheet |
| `src/content/docs/recipes/` | one page for each goal |
| `src/content/docs/blog/` | the posts: the plan of the versions and the releases |
| `src/sidebar.mjs` | the order of the pages in the menu, with the names in the three languages; each group is a link of the top bar, and `src/plugins/section-menu.ts` shows only the menu of the group of the page |
| `src/comparison.mjs` | the facts of the comparison table of `compare.mdx`, with the link of each one, in the three languages. `shortRows` names the rows of `<Comparison short />` |
| `src/versions.mjs` | the plan of the versions: what comes in each one, in the three languages |
| `src/simulator.json` | what dale and `make -j4` do in the simulator of the home page, every 0.5 s. The terminal at the top of that page plays its first case. `dale simulator` writes it from the rules of dale, so do not write it by hand; `internal/terminal/simulator_test.go` describes its fields and fails if it is old |
| `src/components/home/simulator-texts.mjs` | the texts of the simulator, in the three languages, with a name such as `{by}` in the place of each number |
| `src/bench.mjs` | the [measured numbers](#measured-numbers): their form for the pages. `src/bench-data.mjs` reads the files of `../bench/`, `src/bench-html.mjs` writes the tables and the sentences, and `src/bench-texts.mjs` has their words in the three languages |
| `src/version-changes.mjs` | compares two versions of dale, on the page `speed` and in the browser |
| `src/release.mjs` | the number of the newest version, which the top bar shows beside the logo. It opens the post of that version |
| `src/notice.mjs` | the notice that the language can still change, for the banner of the home page and of `install`, and for each text version |
| `src/address.mjs` | the public address of the website and the folder `/dale` |
| `src/components/` | the components of the pages |
| `src/components/overrides/Search.astro` | the search, with the list of the links that it shows while the field is empty. The title and the first sentence come from each page |
| `src/styles/tokens.css` | the design system: colors of the three modes, font sizes, lines, shadows and times |
| `src/styles/content.css` | the look of what comes from Markdown and from Starlight |
| `ec.config.mjs` | the code blocks |
| `src/markdown/` | the text versions for AI models |
| `scripts/` | the checks |

## Change the look

The message of the website and the job of each color and shape are in [DESIGN.md](DESIGN.md).
The website uses Tailwind with the names of `src/styles/tokens.css`.

1. In a component, use the classes: `bg-yellow`, `p-4`, `text-note`. A space is always a step of the
   Tailwind scale, in steps of 4px.
2. Use `content.css` only for what does not accept a class: text from Markdown and parts of Starlight.
3. If a color or a size is missing, create the name in `tokens.css`. Do not write the value in the component.
4. For a button or a link that looks like a button, use `src/components/Button.astro`.
5. The keyboard focus has only one color, `--dale-focus`, and its ring stays outside a control. If the box around
   a new control cuts the ring, put the selector of the control in the rule for this, at the start of `content.css`.
6. Below 50rem, the phone form applies: the top bar has only the logo, the search and the menu button, and
   `src/components/overrides/Sidebar.astro` puts the rest in the menu, on all the pages.

## Write a page

1. Create the `.mdx` file with the same English name in the three folders: the main one, `pt-br/` and `es/`.
2. Put the page in `src/sidebar.mjs`.
3. Run `npm run check`.

The start of the file gives the title and the opening sentence:

```mdx
---
title: "folder glob"
description: "Finds files and folders by name, with a pattern."
---
```

### The dale code is in `../examples/`

A dale block of a page has no code. It names a file of `../examples/`, and the build puts the code of the file there:

````mdx
```dale file="words/folder-glob/basic-example.dale"
```
````

- The three languages name the same files in the same order, because the code is the same in the three.
- To change the code, change the file. To add a block, create the file in the folder that
  [`../examples/README.md`](../examples/README.md) gives for its kind, and name it in the three pages.
- `src/plugins/example-files.mjs` puts the code in the block before it becomes HTML. So Expressive Code,
  `LineByLine` and the text versions read it as if the page had it.
- `npm run dev` does not see a change of a file of `../examples/`. Save the page, or start the server again.
- `npm run check` refuses a block with code in the page, a name of a file that does not exist, two blocks with the
  same file, and a file that no page names.

### Code explained line by line

The number of each item is the number of the line of the code:

````mdx
<LineByLine>

```dale file="words/task/basic-example.dale"
```

- **1** Defines the task `test`.
- **2** Calls `npm` to run the tests.

</LineByLine>
````

### Code blocks

| Block | When to use it |
|---|---|
| `dale` | a complete example; its file is in a folder of complete examples of `../examples/`, or in `pieces/` when it needs a task of an earlier lesson |
| `dale fragment` | a part, a wrong example or a call of dale; its file is in `pieces/`, `wrong/` or `calls/` of `../examples/` |
| `terminal` | what appears in the terminal; the button copies only the lines that start with `$ `, and without them there is no button |
| `bash`, `make`, `json` | code of another language |

dale code uses two spaces for each level, never a tab, and 80 columns at most. `npm run check` refuses
what goes over this.

Inside the text, write the word of the language between backticks. In the rules (`rules`), the example
name stays in English on the three pages, as in the form of the word: `NAME =`, `--name=value`. The same
is true for the titles and for the text: `env NAME: type`, `${name}`.

### The examples are tests

`go test -v ./internal/docstest/`, at the root of the project, runs the commands of the English pages in the
real `dale`, with fake programs, and compares the whole output. If the test does not find on the page what the
example uses, put one of these comments before the `terminal` block, only on the English page. The reader does
not see them:

````mdx
{/* dale
task test {
  run npm test
}
*/}

{/* answer: git describe --tags -> v1.2.0 */}
````

The first one is the file behind the outputs that come after it. The second one is what a program answers in the
next block. Use them only when a change of the page does not solve it, because a complete example also helps the reader.

### Two columns

`<Columns>` puts each `<Column title="…">` side by side. On a phone, one column goes below the other.

## Measured numbers

`../bench/` is the only source of the measured numbers, and [`../bench/README.md`](../bench/README.md) says how they
are measured. The website reads `measures.json` and `results/*.json` at build time. So do not write a number of a
measure in a page or in a component.

- A page shows a part with `<Bench part="…" />`. The names of the parts are in `src/bench-html.mjs`.
- A new version of dale appears when its file, such as `0.1.3.json`, is in `results/`. The tables show the newest one.
- A new measure of `measures.json` needs a name in the three languages in `src/bench-texts.mjs`, or the build stops.
- The reasons of "Where dale loses" and of a change between versions are also in `src/bench-texts.mjs`. A person writes
  them.
- A sentence around a number must stay true with any number, because the next measurement changes it.

## Versions

Version 0.1 is released. The website has only one copy of the pages, with everything that is planned too.
The plan is in `src/versions.mjs`. The post `blog/roadmap` and the tags of the reference and of the recipes
come from it:

- A word that no version lists comes in the first one.
- To move a word to another version, move its address to the `words` of that version.
- A recipe gets the tag of the newest version among the words of the line "Words used:" of the English
  page. This line is required.
- A link to a word that comes after the page gets the number of the version, through
  `src/later-words.mjs`. So put the link of the word near the example that uses it.
- The main example of a page of 0.1 uses only words of 0.1.
- To tell in a sentence the version of something that is not a word, use `<FeatureVersion of="/ai/" />`. The
  number comes from the last version that has an item with a link to this address in English.
- If an example of a page that works uses later words, write `<LaterWords of="number math" />` before it. The names are
  the pages of the words. The notice goes away with the release, and then the test of the examples asks you to remove it.
- `npm test` fails if an address does not exist or if a text is missing in one of the languages.

A version that only fixes, such as 0.1.1, has no entry in `src/versions.mjs`, because it brings no word. The pages say what
the newest version does, and [its post](#write-a-post) says what changed. To release it, follow the steps below without the
`status`. In step 2, change `src/release.mjs`, and look for the number with three parts, such as `dale 0.1.0`, in the pages
`install` and `command` and in `src/comparison.mjs`.

To release a version:

1. Change its `status` in `src/versions.mjs` to `released`, and write [its post](#write-a-post).
2. Put its number, with three parts, in `src/release.mjs`. `npm test` fails if it is older than the newest post of a release.
   Then look for its number in the texts, because some name the version: `src/components/overrides/Footer.astro`,
   `src/comparison.mjs`, `src/markdown/text-files.mjs` and the cheat sheet. Measure it, as `../bench/README.md` says, and publish its file in `../bench/results/`.
3. Put its number in `editors/vscode/package.json` and `editors/zed/extension.toml`, because the release has the extensions.
4. Commit, and create the git tag with the three numbers, such as `v0.1.0`. The pipeline refuses a tag that is
   not the version that `dale --version` shows.
5. Push the tag alone, and push `main` after the release exists, because `main` publishes the pages that download it.

To freeze the docs of a version, build the website from its tag, with the base `/dale/0.1`, and publish it beside
the current one. This way, no page is copied in the repository.

## Write a post

1. Create the file in `blog/`, in the three folders, with `title`, `description` and `date`:

   ```mdx
   ---
   title: "What comes in each version"
   description: "One sentence, which the list of posts shows."
   date: 2026-12-23
   ---
   ```

2. Put the address at the end of `src/sidebar.mjs`, as `'blog/roadmap'`.
3. Run `npm run check`.

The list in `/blog/` builds itself, from the newest to the oldest.

The post of a release has these parts, in this order. If a part has nothing, remove it:

| Part | What it has |
|---|---|
| What breaks | each change that makes a file stop working, with the code before and after |
| New | the words and the options that arrived, with the link to the page of each one |
| Changed | what works in another way |
| Fixed | the errors that do not happen anymore |
| Known limits | what does not work yet, and what we did not test |

## Translate

The text of the three pages says the same thing. The code and the terminal outputs are the same in the three, in
English. The links of a translated page start with `/pt-br/` or
`/es/`. The Spanish is that of Latin America, with neutral words.

## Language of the visitor

Each page opens in the language of its address. If the browser asks for Portuguese or Spanish, the English home page
shows a line that offers it (`src/components/LanguageOffer.astro`). It does not change the page by itself, because
Google advises against a redirect by a guess. After a choice, in this line or in the selector, the line does not come
back, and the home page opens in the chosen language (`src/components/HomeLanguage.astro`). Who comes to it through a
link of the website itself stays in English.

## Page that does not exist

`src/pages/404.astro` is one page for the three languages. The address tells the language, and without JavaScript
the three texts appear. `src/missing-page.mjs` looks for the right address when it differs in up to two
letters. In `npm run dev`, an address without the final slash shows a page of Astro, and not this one.

## Publish

A push to `main` publishes the website on GitHub Pages, after all the jobs of
`../.github/workflows/ci.yml` pass. The job `deploy` uses the website that the job `website` already built. A pull
request never publishes.

- On GitHub, **Settings → Pages → Source** must be "GitHub Actions".
- The public address is in `src/address.mjs`. The links, the sitemap and `llms.txt` come from it.
- The website has no `robots.txt`, because search engines read only the one at the root of the domain, which does
  not belong to this repository. Without it, search engines can read everything.
- Search engines find the sitemap through the `<link rel="sitemap">` of the pages, or through Search Console.

### What search engines and link previews read

- The title and the description of a page come from the start of its file. `src/plugins/page-head.ts` writes the
  locale, the type and the image text of the link preview, and `astro.config.mjs` names the images.
- `scripts/head-problems.mjs` refuses a missing, repeated or wrong tag, and two pages of a language with the same title
  or description.
- `public/preview.png` is the image of a shared link, and `public/apple-touch-icon.png` is the icon on a phone.

## Text versions, for AI

The `build` reads the HTML of each page and writes these files. Do not write any of them by hand:

| Address | What it has |
|---|---|
| `/dale/llms.txt`, `/dale/pt-br/llms.txt` and `/dale/es/llms.txt` | the index of the pages of each language, in the form of <https://llmstxt.org> |
| `/dale/reference/run/index.md` | the page `/dale/reference/run/` in Markdown |
| `/dale/llms-full.txt` | all the English pages, in the order of the menu, without those that only join texts of the others |

- The text comes from the final HTML, so a new component comes in by itself if it uses the usual tags. A tag
  without a rule stops the `build` with its name. Say in `src/markdown/to-markdown.mjs` what it becomes.
- What only the look tells, such as a column beside another, is lost in the text. Read the `index.md` of the page
  after you create a component.
- The files also open with `npm run dev`. `llms-full.txt` takes some seconds, because the server
  builds all the pages. After a change in `src/markdown/`, start the server again.
- They stay out of the sitemap, because they repeat the pages. Each page points to its own file with
  `<link rel="alternate">`, and to the `llms.txt` of its language with `<link rel="describedby">`.
- The line `Base URL:` of each `llms.txt` gives the public address of its folder, also in `npm run dev`.

## Colors of the code

The colors come from `../editors/vscode/syntaxes/dale.tmLanguage.json`, the same file as the VS
Code extension. So a new word gets a color in both places. The theme is Catppuccin. `ec.config.mjs` darkens
or lightens a color of the theme that does not have enough contrast to read.

`src/plugins/dale-meaning.mjs` covers the cases that the extension solves by reading the project: the name of a
function after `run` or `check`, the values that the call gives to it, such as `target=staging`, and the option
of a `param` or `env` after `is`.
