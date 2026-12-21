# Audit with doctor

`forge doctor` audits the project in the current directory without writing anything. It reports:

- The detected type, name, module and toolchain version.
- Which compatible components are present or missing, with the `forge add` line to fix them.
- Which workflow actions, tool versions and Dockerfile base images are older than forge's templates.

`--json` gives the same report as one JSON object.

## Sub-features

- `doctor-detect` reports the detected `Project type`, `Name`, `Module`, `Go version` (or other toolchain fields).
- `doctor-missing` reports `Components (N/13 present):`, the `Missing:` list and the `Run: forge add ...` line.
- `doctor-outdated` reports `Outdated versions (N):` with `file:line  action  from -> to` and `Run: forge upgrade`.
- `doctor-json` gives the same facts as `detected`, `compatible[]`, `missing[]` and `upgrade.changes[]`.
- `doctor-type` lets `-t` override detection.

## How to get to it (user POV)

- `cd <project> && forge doctor`
- `forge doctor --json`
- `forge doctor --type go-service`
- The MCP tool `doctor` is in [mcp-server.md](./mcp-server.md).

## Driving it with forge-verify.sh

Preconditions:

- Baseline from [README.md](./README.md).
- Run `$S cli doc-setup --cwd doc -- new demo -t go-cli -m github.com/you/demo -a "Verify Bot" -y`.

- **Fresh project.** Run `$S cli doctor-fresh --cwd doc/demo -- doctor`. Exit `0`. stdout has `Project type: go-cli`, `Name:         demo`, `Module:       github.com/you/demo`, `Components (11/13 present):`, `Missing: dockerfile, agents`, `Run:     forge add dockerfile agents`, `All workflow actions, tool versions, and Dockerfile base images are up to date.`
- **JSON.** Run `$S cli doctor-json --cwd doc/demo -- doctor --json`. Exit `0`. stdout parses as JSON with `"type": "go-cli"`, `"missing": ["dockerfile", "agents"]`, and `"upgrade": {"changes": [], ...}`.
- **Outdated pin.** Run `sed -i 's#actions/checkout@v7#actions/checkout@v4#' "$FORGE_VERIFY_RUN/work/doc/demo/.github/workflows/ci.yml"`, then `$S cli doctor-outdated --cwd doc/demo -- doctor`. Exit `0`. stdout has `Outdated versions (2):`, `.github/workflows/ci.yml:15  actions/checkout  v4 -> v7`, the same at `:24`, and `Run:     forge upgrade`.
- **Read-only.** Run `$S snapshot doctor-before doc/demo` before and `$S snapshot doctor-after doc/demo` after a doctor run. They are identical.
- **Type override.** Run `$S cli doctor-type --cwd doc/demo -- doctor -t go-service`. stdout reports `Project type: go-service (detected: go-cli)` and audits components against go-service.

## Gotchas

- Exit code is `0` with missing components and outdated pins alike. Assert on output, never on exit status.
- The `v7` in the outdated recipe is the current template pin. If templates move to a new major, read the target from `forge upgrade --dry-run` instead of hard-coding it.
- The Go version shown is from `go.mod` (`1.27`), not the full toolchain version.
- Line numbers in outdated entries are the workflow's real lines. Editing the workflow shifts them.
