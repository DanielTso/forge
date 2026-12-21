---
name: verify
description: Drive the real forge CLI (built from this checkout) the way a user does and capture proof that a change works — forge new/init/add/doctor/upgrade/list, the interactive and --guide prompts, and the `forge mcp` stdio server. Use after changing a command, template, detection rule, component, or MCP tool, before claiming the change works.
---

# Verify forge

forge is a short-lived CLI with no server, no network and no config: each command reads flags, the
current directory and `git config user.name`, writes files, and exits. Verification means building the
binary from this checkout once, then running it in disposable directories and recording the command,
stdout, stderr, exit code and the files it wrote. The MCP server is the same binary reading
newline-delimited JSON-RPC 2.0 on stdin.

Everything goes through [`scripts/forge-verify.sh`](scripts/forge-verify.sh) (bash; git bash on Windows).
It always runs the binary it built, never a `forge` on PATH, which may be an older release from
Scoop/Homebrew. Read [`features/README.md`](features/README.md) for the conventions, then the feature file
for what you changed.

## Launch

Run from anywhere inside the repo:

```sh
eval "$(.claude/skills/verify/scripts/forge-verify.sh start)"
```

This builds `forge` from the working tree, including uncommitted edits, with version `verify` and commit
`<sha>[-dirty]`. It creates a run directory and prints `export FORGE_VERIFY_RUN='<run>'`. The run directory
is `C:/tmp/forge-verify/<timestamp>-<pid>` on Windows and `$TMPDIR/forge-verify/...` elsewhere, or
`$FORGE_VERIFY_ROOT/...` if you set that. The run directory contains:

- `bin/forge[.exe]`: the binary under test.
- `work/`: the directories forge runs in.
- `evidence/`: the proof.
- `meta.txt`: commit, source digest, Go version.

The binary is ready when `start` prints the export line with exit 0. A compile error means the checkout is
broken: report it, there is nothing to drive.

Shell state does not carry between Bash tool calls. Start every later call with
`export FORGE_VERIFY_RUN='<run>'` (the line `start` printed). Rebuild with `start` after every source edit.
That gives you a new run directory; doctor catches a stale binary.

## Doctor

```sh
.claude/skills/verify/scripts/forge-verify.sh doctor
```

Read-only. Exit 0 means the run is worth driving. It checks:

- The binary exists and reports `forge verify (<sha>)`.
- The checkout's source (HEAD + diff + untracked files) still matches what was built.
- `work/` is outside any git repo, or `forge new` would print `Skipped git init` instead of
  `Initialized a git repository (branch: main).`
- Which `git user.name` forge will use as the default author.

Run it first, and again whenever output surprises you.

## Drive

All forge invocations go through `cli`. It runs in `work/<cwd>` (created if missing), with stdin from
`/dev/null` unless `--stdin` is given, so a forgotten `-y` fails instead of hanging:

```sh
S=.claude/skills/verify/scripts/forge-verify.sh
$S cli new-create -- new demo -t go-cli -m github.com/you/demo -a "Verify Bot" -y
$S cli add-docker --cwd demo -- add dockerfile --dry-run
printf 'idemo\ngeneric\n\n\n\n\n' > "$FORGE_VERIFY_RUN/answers.txt"
$S cli new-interactive --stdin "$FORGE_VERIFY_RUN/answers.txt" -- new -i --no-git
```

- `add`, `doctor` and `upgrade` have no directory flag: they act on the current directory, so pass
  `--cwd <project>`.
- `--stdin <file>` drives prompts. `-i` and `--guide` read answers line by line from piped stdin, so no
  PTY is needed. A bare `forge new` prompts only on a real terminal.
- MCP: write one JSON-RPC message per line, then
  `$S mcp <label> <requests.jsonl>`. Tool `dir` arguments must be absolute native paths: use
  `$S native "$FORGE_VERIFY_RUN/work/x"` (gives `C:/...` on Windows).
- Side effects: `$S snapshot <label> <dir-under-work>` records every file and its sha256, plus any `.git`
  directories, so you can prove what was and wasn't written.
- To prove a generated project really works, run its own toolchain inside it, as the integration tests
  do. Go is always available here (`go vet ./... && go test ./...` inside `work/demo`). `make` may not be
  installed on Windows, so run the commands the generated Makefile would run. For other languages, run
  the integration subtest instead: `go test -v -run 'TestGeneratedNonGoProjectsWork/^<type>$' ./cmd`
  (it skips when the toolchain is missing; skipped is not verified).

Features and their exact journeys: [`features/README.md`](features/README.md).

## Evidence

`evidence/<label>/` holds:

- `cmd.txt`: cwd and the exact argv.
- `stdout.txt`, `stderr.txt`, `exit.txt`.
- `stdin.txt`, when stdin was given.
- `requests.jsonl` / `responses.jsonl` for MCP runs.
- `files.sha256` / `git-dirs.txt` for snapshots.

Use one label per step, named `<feature-id>-<step>`.

Proof standards:

- Drive the real binary through its user entry points (flags, prompts, MCP tools), not
  `internal/scaffold` from a test or a hand-built `Options`.
- Capture the action and the resulting state. For any write, take a `snapshot` (or re-run `doctor`)
  after it; forge's own "Created"/"Added" lines are claims, not proof.
- For `--dry-run`, prove nothing was written: snapshot before and after and show the lists are identical
  (or that the target directory does not exist). forge does no network I/O; the only subprocess is `git`
  (`rev-parse`, `init`, `config --get`).
- For refusals (conflicts, bad names, excluded components), record the exit code (1), the stderr line,
  and a snapshot showing the files are unchanged.
- `doctor` exits 0 even when components are missing or pins are outdated. Assert on its output, never on
  its exit code.
- A generated project counts as working only when its own checks ran and passed. "forge exited 0" is not
  that proof.

## Cleanup

```sh
cd <repo>   # cleanup refuses to run from inside the run dir
.claude/skills/verify/scripts/forge-verify.sh cleanup
```

Deletes `bin/` and `work/` of this run only, including every project and git repo forge generated there.
It keeps `evidence/` and `meta.txt` at `<run>/evidence`, which is the location to cite in your report.
Remove old runs under the verify root yourself when the user no longer needs the proof. Never run forge
from inside this repository's checkout: `forge new`/`add` would write into it.

## Helpers

- `scripts/forge-verify.sh`: subcommands `start`, `doctor`, `cli`, `mcp`, `snapshot`, `cleanup`,
  `native`. Run it with no arguments for usage. Requires bash, go and git, plus `sha256sum` or `shasum`.
