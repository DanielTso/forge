# `demo` component: design

Date: 2026-12-21. Status: approved to build ("just do as you did before").

## Intent

Daniel writes a VHS demo tape by hand in each tool repo (forge, ccdeck, burrow, devbox, my-pstack).
`forge add demo` gives a project the setup forge itself now uses: a short terminal reel per OS
(Windows/pwsh, macOS/zsh, Linux/bash), recorded on GitHub's runners by a workflow started by hand, which
checks each reel shows the tool working and commits the GIFs.

## Goals

- `forge add demo` in a `go-cli` or `rust` project (generated or detected) writes a working setup:
  `gh workflow run demo.yml` records three GIFs and commits them, with no local VHS install.
- Each reel runs the project's real command from the checkout and its tests.
- A reel that shows a failure fails the workflow (forge's lesson: VHS only waits for the prompt).
- The same component is available over MCP (`add_components`, `list_types`).

## Non-goals

- Other types in v1. Servers (`go-service`, `go-web`, web apps) and libraries have no terminal demo worth
  recording; the other CLI languages each need their own toolchain setup on three OSes, to be added type by
  type once proven. Same scoping as `release`.
- Editing existing files. `forge add` only writes new files, so no Makefile target and no README line;
  `forge add demo` prints those as next steps.
- An install-from-package-manager step (forge's own reels have one). A generated project has no release yet;
  its reels run from the checkout.
- Part of `forge new` by default. Opt-in, like `release`.

## Anti-goals

- A reel that passes while showing an error.
- A setup that needs Docker or a local VHS to record.

## Design

### Files `forge add demo` writes

| File | From | Notes |
| --- | --- | --- |
| `docs/demo/settings.tape` | `extras/demo/common` | Look, `WaitTimeout`, `WaitPattern /[$%>]$/` (same as forge's) |
| `docs/demo/linux.tape`, `macos.tape`, `windows.tape` | `extras/demo/common` | `Output docs/demo/<os>.gif` and `.txt`, `Set Shell`, `Source settings.tape`, hidden prompt setup (`$ `, `% `, `PS> ` with PSReadLine predictions off), `Source body.tape` |
| `docs/demo/body.tape` | `extras/demo/<lang>` | Hidden warm-up build, then the visible commands below; each followed by `Wait` |
| `docs/demo/expected` | `extras/demo/<lang>` | Fixed strings, one per line (`#` comments), that every reel's text must contain |
| `.github/workflows/demo.yml` | `extras/demo/<lang>` | `workflow_dispatch` (input `commit`, default true); matrix `{os, runner}`; toolchain setup; `charmbracelet/vhs-action@v3`; upload GIF; check; `publish` job commits `docs/demo/*.gif` to the run's branch |

Visible commands, all shell-neutral (pwsh, bash, zsh), run from the repo root:

- Go (`go-cli`): `go run <GoMain> -version`, `go run <GoMain>`, `go test ./...`. Expected: `Hello from <name>!`.
- Rust: `cargo run --quiet -- --version`, `cargo run --quiet`, `cargo test --quiet`. Expected: `Hello, world!`.

`GoMain` is already detected for existing repos (`./cmd/<name>` or `.`), as `release` uses it.

### The check

After upload, a bash step fails the job unless `docs/demo/<os>.txt` contains every non-comment line of
`docs/demo/expected` (fixed-string match), printing the reel's last frame on failure. Users edit `expected`
when they change what the tool prints.

### Code changes

- `RenderExtra` renders `extras/<name>/common` first, then overlays the type set, else the language set (a
  later file at the same path wins), like project template sets. No existing extra has both, so their output is
  unchanged; a test pins that.
- `components.go`: `{Name: "demo", Extra: "demo", Types: go-cli, rust}`.
- `doctor`, `cmd/add.go` (next-steps text: the README image line, `gh workflow run demo.yml`, ignoring
  `docs/demo/*.txt`), `internal/mcp/server.go`, `cmd/guide.go` if it lists components: follow what `release`
  did in `6cd8227`.
- Action majors in the demo templates must satisfy `sync_test.go` and `forge upgrade`'s pin scan.
- Docs: README, `skills/forge/SKILL.md`, `docs/forge-guide.html`, `scripts/wiki/mkwiki.py`, CHANGELOG
  (follow `307902c`).

## Verification gate

1. `gofmt`, `go vet ./...`, golangci-lint, `go test -short ./...` pass.
2. Unit tests: rendering for `go-cli` and `rust` (file list, GoMain substitution), refusal for other types,
   `RenderExtra` output unchanged for every existing extra and type, doctor, MCP.
3. Rendered tapes pass `vhs validate` (VHS v2.0.1); rendered `demo.yml` passes actionlint.
4. Real recording: a generated `go-cli` project and a `rust` project, each with `forge add demo`, record their
   Linux reel with VHS v2.0.1 (Docker) and the check passes; frames inspected.
5. The per-OS workflow runs on GitHub for a generated project (needs a scratch repo; ask first).

## Risks

- Toolchain setup on Windows/macOS runners for Rust (MSVC linker) and Go: covered by gate 5.
- `go run` / `cargo run` first-build time inside the reel: the hidden warm-up build absorbs it.
- `docs/demo/<os>.txt` left behind by local runs: next-steps text says to ignore it.

## Definition of done

Gate 1-4 pass and are committed on local `main`; gate 5 run with permission; CHANGELOG updated.
