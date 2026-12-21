# Init and prompts

`forge init` scaffolds into the current directory, with the name taken from the directory unless
`--name` is given. `forge new -i` asks for each value not given as a flag. `forge new --guide` asks what
you're building, offers fitting types, then asks for name, description and module, and prints a tour of
the created files. Both prompt flows read answers line by line, so piped stdin drives them.

## Sub-features

- `init-here` writes into the cwd and names the project after the directory.
- `init-name` makes `--name` override the directory name.
- `prompt-interactive` makes `forge new -i` prompt for name, type, description, author and license.
- `prompt-guide` makes `forge new --guide` ask goal → stack → name → description → module.
- `prompt-reask` makes an invalid answer print the error and ask again; at EOF, the last error is returned with exit 1.

## How to get to it (user POV)

- `mkdir my-tool && cd my-tool && forge init -t <type> -y`
- `forge init --type generic --name acme-docs`
- `forge new -i`. A bare `forge new` also prompts, but only on a real terminal.
- `forge new --guide`

## Driving it with forge-verify.sh

Preconditions:

- Baseline from [README.md](./README.md). `work/init/` does not exist.

- **Init here.** Run `$S cli init-here --cwd init/acme -- init -t generic -a "Verify Bot" -y --no-git`. Exit `0`. stdout has `Created generic project "acme" in` and 11 paths (`.editorconfig` … `docs/architecture.md`) and `Next steps:` / `edit README.md and docs/`. Run `$S snapshot init-here-files init/acme`. It shows 11 files and no `git repos:` line.
- **Name override.** Run `$S cli init-name --cwd init/dir1 -- init -t generic --name acme-docs -a "Verify Bot" -y --no-git --dry-run`. stdout has `Would create generic project "acme-docs"`.
- **Interactive.** Write answers `printf 'idemo\ngeneric\n\n\n\n\n' > "$FORGE_VERIFY_RUN/answers-i.txt"`, then run `$S cli prompt-interactive --cwd init --stdin "$FORGE_VERIFY_RUN/answers-i.txt" -- new -i --no-git --dry-run`. Exit `0`. stdout shows the numbered type menu ending ` 32) generic`, then the prompts `Choose [1]: Description: Author: License (Apache-2.0, BSD-3-Clause, MIT, none) [MIT]:`, then `Would create generic project "idemo"`.
- **Guide.** Write `printf '1\n1\ngdemo\n\n\n' > "$FORGE_VERIFY_RUN/answers-g.txt"`, which picks Command-line tool, go-cli, name `gdemo`, and defaults for the rest. Run `$S cli prompt-guide --cwd init --stdin "$FORGE_VERIFY_RUN/answers-g.txt" -- new --guide --no-git --dry-run`. Exit `0`. stdout shows `What are you building?` with 7 goals, `Which language or stack fits best?`, `Project name:`, `Go module path (e.g. github.com/you/gdemo) [gdemo]:`, and `Would create go-cli project "gdemo"` with 18 paths.
- **Re-ask then EOF.** Write `printf '\n\n\n\n\n\n\n\n' > "$FORGE_VERIFY_RUN/answers-empty.txt"` and run `$S cli prompt-reask --cwd init --stdin "$FORGE_VERIFY_RUN/answers-empty.txt" -- new --guide --no-git --dry-run`. Exit `1`. stdout repeats `Project name:   invalid project name "": must start with a letter ...`. stderr is `Error: invalid project name ""...`.

## Gotchas

- Prompts and menus go to stdout, interleaved on one line per answer, because piped answers aren't echoed. Assert on prompt substrings, not on line layout.
- `--stdin` is required for prompt flows. Without it, stdin is `/dev/null` and every prompt reads EOF.
- A non-`--dry-run` guide run writes a real project and prints the file tour. Use `--dry-run` unless the tour itself is under test.
- The guide's stack menu depends on the goal answer. Changing a type's goal in `cmd/guide.go` renumbers the menu, so update the answer file.
