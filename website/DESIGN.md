# The message and the look of the website

This page says what the website tells people and why it looks as it does. How to change it is in
[README.md](README.md#change-the-look). The values of the colors, the borders and the times are in
`src/styles/tokens.css`.

## The message

- **For whom:** a developer who keeps the commands of a project with several heavy steps, on computers that differ.
- **What they use today:** a Makefile, shell scripts, `package.json` scripts, just or Task.
- **The one reason:** dale runs the tasks that fit in the free memory and CPU now, without a number to adjust.
  Beside a measured time, say the condition: dale knows the memory of a task only after it ran before.
- **After it:** it checks before the first command, it ends the programs of a task, it hides secrets, and it shows
  all the failures together.
- **Category:** a small language and a task runner. Do not invent a new category.

The pages answer these objections: "I already have make", "another language to learn", "can I trust the numbers?",
"can I use it now?" and "what if I give up?".

## Limits to write beside a claim

- dale cannot hide a secret that a program prints in a plain `run`.
- A program that leaves its group continues after `kill -9`. So never write "leaves nothing running".
- The website shows also the cases where dale loses. Do not change an example to make dale look better.

| Fact | Where its proof is |
|---|---|
| what dale does | `../docs/language.md`, `../docs/architecture.md`, or a run of dale |
| the simulator | `src/simulator.json`, from the rules of dale. Say "simulated", not "measured" |
| a number | `../bench/`, with its condition |
| another tool | `src/comparison.mjs`, with the link of the source |

## The logo

The logo is chosen: the word DALE as a carrot, with three green leaves. It comes from the carrot that makes the donkey
walk. Do not redraw it.

| File | What it has |
|---|---|
| `public/logo.svg` | the whole logo |
| `public/favicon.svg` | the letter D with two leaves, for small sizes |
| `public/apple-touch-icon.png` | the same letter on yellow, for the home screen of a phone |
| `public/preview.png` | the logo beside a `.dale` file, for a shared link |
| `../internal/terminal/logo.go` | the logo in the terminal, for `dale --version` |
| `../editors/vscode/images/` | the icons of the VS Code extension |

Keep the flat letters, the orange `#FF6412`, the green `#8FCF6A`, the black outline and the white outer edge.

## The look: neobrutalism with a meaning

- The structure shows: thick lines, hard shadows without blur, flat colors, large type and empty space.
- **Each element has one job.** A block is a task, and its height is its memory. A dashed line is something without a
  place yet, or the output of a terminal. A hard shadow is something to press, or a box that
  carries the message of its part, such as the two boxes of the simulator.
- **Each color has one job:** yellow is dale and the choice, orange is the action, blue is running, green is done, and
  red is failed. A state always has a sign and a word too. The one exception is the line that offers another language: it
  is blue, because yellow disappears beside the yellow top of the home.
- The palette comes from the logo. Do not use fluorescent colors, gradients, pink, tilted cards, loose stars or an
  icon above each text.
- In dark mode, each border stays visible: a light line everywhere, and deep fills with light text.
- A motion that starts alone plays once and ends in less than 5 seconds. After it, a button plays it again
  ([WCAG 2.2.2](https://www.w3.org/WAI/WCAG22/Understanding/pause-stop-hide.html)). The page does not change its height
  while something moves.
- The home is strong. The pages of the docs stay calm, because people read them for a long time.
- The side menu of the docs stays visible.
- The simulator opens with the most free memory, because with less, people understood that `make` was better.
