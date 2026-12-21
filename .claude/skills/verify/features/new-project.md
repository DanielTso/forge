# Create a project

`forge new <name>` creates `<name>/` under the current directory (or under `-o <dir>`). The project is
rendered from the chosen type's templates, with a LICENSE, and with `git init -b main` when not already
inside a repo. It prints the files, the git result and the next steps. It refuses to overwrite existing
files, and it refuses names that clash with the target language.

## Sub-features

- `new-dry-run` lists the files it would create and writes nothing.
- `new-create` writes the project, initializes git on `main`, and prints next steps and the `forge add agents` hint.
- `new-works` means the generated project passes its own checks.
- `new-conflict` refuses to overwrite with exit 1 unless `--force`.
- `new-bad-type` rejects an unknown `-t` and lists the valid types.
- `new-bad-name` rejects names that clash with the language (keywords, stdlib modules, dependencies).
- `new-in-repo` skips git init inside an existing repo.

## How to get to it (user POV)

- `forge new <name> -t <type> [-m <module>] [-d <desc>] [-a <author>] [-l <license>] [-o <dir>] [--no-git] [--force] [--dry-run] -y`
- The prompt flows (`forge new -i`, `forge new --guide`) are in [init-and-prompts.md](./init-and-prompts.md).
- The MCP tool `new_project` is in [mcp-server.md](./mcp-server.md).

## Driving it with forge-verify.sh

Preconditions:

- Baseline from [README.md](./README.md). `work/new/` does not exist.

- **Dry run.** Run `$S cli new-dry-run --cwd new -- new demo -t go-cli -m github.com/you/demo -a "Verify Bot" -y --dry-run`. Exit `0`. stdout starts with `Would create go-cli project "demo" in` and lists 18 paths, including `cmd/demo/main.go`, `go.mod`, `internal/app/app_test.go`. Run `$S snapshot new-dry-run-after new`. It reports `0 file(s)`.
- **Create.** Run `$S cli new-create --cwd new -- new demo -t go-cli -m github.com/you/demo -a "Verify Bot" -y`. Exit `0`. stdout has `Created go-cli project "demo"`, the same 18 paths, `Initialized a git repository (branch: main).`, `Next steps:` with `make test`, and `forge add agents -t go-cli --name demo -m github.com/you/demo`.
- **Files on disk.** Run `$S snapshot new-create-files new/demo`. It reports 18 files, the same list as the dry run, and `git repos: ./.git`. `LICENSE` contains `Verify Bot`, and `go.mod` starts with `module github.com/you/demo`.
- **Generated project works.** Run `(cd "$FORGE_VERIFY_RUN/work/new/demo" && go vet ./... && go test ./...) > "$FORGE_VERIFY_RUN/evidence/new-works.txt" 2>&1; echo "exit=$?" >> "$FORGE_VERIFY_RUN/evidence/new-works.txt"`. The file ends with `exit=0` and has `ok  github.com/you/demo/internal/app`. For a non-Go type, run `go test -v -run 'TestGeneratedNonGoProjectsWork/^<type>$' ./cmd` from the repo and save the output. A `SKIP` line means not verified.
- **Conflict.** Run `$S cli new-conflict --cwd new -- new demo -t go-cli -m github.com/you/demo -a "Verify Bot" -y`. Exit `1`. stderr is `Error: 18 file(s) already exist: ... (use --force to overwrite)`. Run `$S snapshot new-conflict-after new/demo`. The hashes are identical to `new-create-files`.
- **Unknown type.** Run `$S cli new-bad-type --cwd new -- new x -t nope -y`. Exit `1`. stderr is `Error: unknown project type "nope" (available: go-cli, ..., generic)`. `work/new/x` does not exist.
- **Clashing name.** Run `$S cli new-bad-name --cwd new -- new json -t python -y --no-git`. Exit `1`. stderr is `Error: invalid project name "json" for a Python project: package "json" is hidden by the standard library module of that name`. `work/new/json` does not exist.
- **Inside a repo.** Run `$S cli new-in-repo --cwd new/demo -- new sub -t generic -a "Verify Bot" -y`. Exit `0`. stdout has `Skipped git init: directory is already inside the git repository at`. Run `$S snapshot new-in-repo-files new/demo/sub`. It shows no `git repos:` line.

## Gotchas

- `forge new` creates `<name>/` relative to the cwd. Always pass `--cwd`, or it lands directly in `work/`.
- Without `-a`, the author is the machine's `git user.name`. Diffs between machines are then expected, not bugs.
- `--go-version` defaults to the Go version forge was built with. `go.mod` reflects the builder's toolchain.
- Name checks run only on `new`/`init`. `forge add` and `doctor` never apply them, so don't use `add` to prove a name rule.
- The `Next steps` mention `make`, which may be missing on Windows. That is the user's tool, not a forge failure.
