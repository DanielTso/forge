# Add components

`forge add <component...>` adds standard pieces to an existing project in the current directory. The
type, name and module are detected from the project's files, or set with `-t`/`--name`/`-m`. It refuses
to overwrite files unless `--force`. It refuses components that don't apply to the type. It never
overwrites an existing `CLAUDE.md`, even with `--force`.

## Sub-features

- `add-dry-run` lists the files it would add and writes nothing.
- `add-write` writes the component files and lists them.
- `add-conflict` refuses with exit 1 if any file exists, and writes none of them.
- `add-excluded` refuses a component that doesn't apply to the type (e.g. `dockerfile` for `go-lib`).
- `add-keep-claude` keeps an existing `CLAUDE.md` and prints how to import `AGENTS.md`.

## How to get to it (user POV)

- `cd <project> && forge add dockerfile agents`
- `forge add license --license Apache-2.0 --author "Jane Doe"`
- `forge add -i` (interactive picker of missing components)
- The MCP tool `add_components` is in [mcp-server.md](./mcp-server.md).

## Driving it with forge-verify.sh

Preconditions:

- Baseline from [README.md](./README.md).
- Run `$S cli add-setup --cwd add -- new demo -t go-cli -m github.com/you/demo -a "Verify Bot" -y` and `$S cli add-setup-generic --cwd add -- new gen -t generic -a "Verify Bot" -y --no-git`.

- **Dry run.** Run `$S snapshot add-before add/demo`, then `$S cli add-dry-run --cwd add/demo -- add dockerfile agents --dry-run`. Exit `0`. stdout is `Would add dockerfile, agents to this go-cli project:` with `.dockerignore`, `Dockerfile`, `AGENTS.md`, `CLAUDE.md`. Run `$S snapshot add-dry-run-after add/demo`. It is identical to `add-before`.
- **Add.** Run `$S cli add-write --cwd add/demo -- add dockerfile agents`. Exit `0`. stdout is `Added dockerfile, agents to this go-cli project:` with the same 4 paths. Run `$S snapshot add-write-after add/demo`. It shows those 4 new files. `CLAUDE.md` contains `@AGENTS.md`.
- **Second view.** Run `$S cli add-doctor --cwd add/demo -- doctor`. stdout has `All 13 compatible components are present.`
- **Conflict.** Run `$S cli add-conflict --cwd add/demo -- add dockerfile`. Exit `1`. stderr is `Error: 2 file(s) already exist: .dockerignore, Dockerfile (use --force to overwrite)`.
- **Excluded type.** Run `$S cli add-excluded --cwd add/demo -- add dockerfile -t go-lib --dry-run`. Exit `1`. stderr is `Error: component "dockerfile" does not apply to project type "go-lib"`.
- **Keep CLAUDE.md.** Run `printf '# mine\n' > "$FORGE_VERIFY_RUN/work/add/gen/CLAUDE.md"`, then `$S cli add-keep-claude --cwd add/gen -- add agents --force`. Exit `0`. stdout lists `AGENTS.md` only, then `Kept your existing CLAUDE.md: add a line @AGENTS.md to CLAUDE.md so Claude Code also reads AGENTS.md`. `work/add/gen/CLAUDE.md` still reads `# mine`.

## Gotchas

- `add` acts on the cwd only. Without `--cwd`, it audits `work/` itself and detects nothing useful.
- Detection drives everything. If `add` picks the wrong type, check `forge doctor`'s `Project type:` before blaming the component.
- Component availability is per type. `dockerfile` is excluded for `go-lib`, `gleam`, `zig`, `elixir`, `opentofu`, `generic`, and refused for Haskell/OCaml/Nim/Odin projects with no executable.
- A conflict writes nothing, not even the non-conflicting files of the same call. Prove that with a snapshot.
