# Docs of dale

For those who build dale: people and AI agents. To use dale, open the website, in [website/](../website/README.md).

| Question | Page |
|---|---|
| What is the exact rule, and why? | [language.md](language.md) |
| How is the code divided, and how does it work? | [architecture.md](architecture.md) |
| What is left before the release of each version? | [roadmap/](roadmap/README.md) |

Each fact has only one place. The full table, with the website and the code, is in [AGENTS.md](../AGENTS.md#where-each-fact-lives).

## Where to start

1. Read [The parts](architecture.md#1-the-parts), to know which package does what.
2. Choose a piece of work in [roadmap/](roadmap/README.md). Read there the rules for every piece.
3. Run the check commands of [AGENTS.md](../AGENTS.md#checks).

## How to maintain

- A page says how things are today. Git keeps what changed.
- The reason of a rule is a sentence beside it. Change the two together.
- Change the page in the same commit as the code.
- Do not explain a word of the language here: link to its page on the website.
- A diagram is an SVG written by hand, in `diagrams/`. Check it as [AGENTS.md](../AGENTS.md#checks) says.
