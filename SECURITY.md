# Security

## Report a vulnerability

Do not open an issue, because everybody can read it. Report it in private on GitHub:
[Report a vulnerability](https://github.com/is-equal/dale/security/advisories/new).

Write these, if you have them:

- the version, from `dale --version`, and the system;
- the smallest `tasks.dale` and the command that show the problem;
- what happens, and what somebody can do with it.

Do not put a real secret in the report. We answer there, fix the problem in private, and publish an advisory with the
release that has the fix. If you want, the advisory has your name.

## Versions with fixes

Only the latest release gets fixes. To update, [install dale](https://is-equal.github.io/dale/install/) again.

## What counts

dale runs the programs that a `tasks.dale` names, with your permissions, as `make` does. So read the file of a project
before you run a task of it. A task that does harm by itself is no vulnerability of dale.

These are examples of a vulnerability:

- dale runs a step below a `confirm` without a yes.
- dale shows a secret in a place where [the docs say that it hides it](https://is-equal.github.io/dale/reference/secret/#what-dale-hides).
- `dale --help`, `--check` or `--dry-run` runs a program of the file.
- A value from outside, such as a parameter or the name of a file, becomes a command or an option.
- dale uses a `tasks.dale` of another user in a folder above.
- The install script or a package of a release is not what this repository made.

The page about secrets also says [what dale does not hide](https://is-equal.github.io/dale/reference/secret/#what-dale-does-not-hide).
