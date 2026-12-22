# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

`forge` is a Go CLI (cobra, Go 1.27+) that scaffolds projects in 32 project types from embedded templates,
adds standard components (CI, Dockerfile, lint config, AGENTS.md, ...) to existing repos, audits them
(`doctor`), checks structure rules (`check`), bumps CI/Dockerfile pins (`upgrade`), and serves the same operations over MCP (`forge mcp`).

## Commands

```sh
make build         # ./bin/forge, version/commit injected via -ldflags into cmd.version / cmd.commit
make test-short    # go test -short ./...  — fast; skips the generated-project integration tests
make test          # go test -race -cover -timeout 30m ./...  — includes integration tests
make check         # fmt + vet + lint + test (the full gate)
make lint          # golangci-lint v2 (.golangci.yml); goimports keeps github.com/DanielTso/forge imports in their own group
make test-docker   # FORGE_DOCKER_TESTS=1: builds and runs every generated Dockerfile (needs Docker)
make snapshot      # goreleaser build, nothing published
```

On Windows without `make`, run the underlying `go` commands. `-race` needs cgo, so CI's Windows job runs
`go test -short -cover ./...` without it.

Single tests:

```sh
go test -run TestDocumentedMakeTargetsMatchMakefile ./internal/scaffold
go test -v -run 'TestGeneratedNonGoProjectsWork/^odin$' ./cmd      # one project type end to end
go test -v -run TestGeneratedGoProjectsBuildAndPass ./cmd
```

Integration tests (`cmd/integration*_test.go`) generate a project and run its own toolchain (`make check`
etc.). A missing tool makes the subtest **skip**; set `FORGE_REQUIRE_TOOLCHAINS=1` to make it fail instead
(CI does, so a green CI run means every template was exercised). A local pass with skips proves little for
those types.

## Architecture

- `main.go` → `cmd/` (cobra commands: `new`, `init`, `add`, `doctor`, `check`, `upgrade`, `list`, `mcp`). `cmd/` is
  thin: flag parsing, interactive prompts (`prompt.go`), the `--guide` walkthrough (`guide.go`), and output.
  `generate.go` holds the flags shared by `new` and `init`.
- `internal/scaffold/` is the engine; `internal/mcp/server.go` exposes the same operations as MCP tools
  (`list_types`, `doctor`, `new_project`, `add_components`, `upgrade`, `check`). Behaviour changes usually
  need both the CLI and the MCP path checked.
- `internal/check/` is the structure inspector behind `forge check` (`cmd/check.go`). `rules.go` reads
  `.forge/check.json` (`maxLines`, `features`, `forbid`, `ignore`); `imports.go` reads TypeScript/JavaScript,
  Go and Python imports and `resolve.go` maps each to a file; `baseline.go` reads the git base (`--base`) so
  only new violations fail and every rule ratchets (a `Base` of "" means no baseline, callers use
  `ResolveBase`); `hook.go` is `--hook`, the Claude Code PostToolUse entry (exit 2 feeds the message to
  Claude; one `git cat-file --batch` call for the baseline, follows `git mv`).
- The Claude Code plugin is `plugins/forge` (a PostToolUse hook running `forge check --hook`), listed by
  `.claude-plugin/marketplace.json`. `action.yml` at the repo root is the composite GitHub Action
  `DanielTso/forge` that the `check` component's workflow uses. At each release bump `ForgeActionVersion`,
  the `version` in `plugins/forge/.claude-plugin/plugin.json` and the template pin together;
  `TestPluginFilesAgree` ties the plugin to the constant.

### Rendering pipeline (`internal/scaffold`)

- `types.go`: `//go:embed all:templates`. Each `ProjectType` lists template **Sets** (directories under
  `templates/`) applied in order; a later set's file overrides an earlier one at the same path
  (e.g. `common` → `go-common` → `go-cli`). `Lang` groups types sharing a language (`IsGo()`, `Lang()`...).
- `scaffold.go`: `Options` (+ `Normalize()` for defaults, `CheckNewProject()` for refusing names that clash
  with keywords/stdlib/dependencies — only on `new`/`init`, never `add`/`doctor`). `Render` walks the sets:
  - path placeholders `__name__`, `__pkg__`, `__snake__`, `__pascal__`, `__javapath__`, `__rock__`,
    `__hspkg__`, `__opampkg__` are replaced in file paths;
  - only `*.tmpl` files go through `text/template` (with `Options` as data); other files are copied verbatim;
  - free text (description, author) must go through the escaping funcs (`quote`, `rubystr`, `luastr`,
    `cabaltext`, `opamstr`, `nimstr`, `xml`) for the manifest it lands in — never interpolate it raw;
  - `.sh` files or files starting with `#!` get mode 0755; `LICENSE` comes from `templates/licenses/`.
- `RenderExtra` renders optional sets under `templates/extras/<name>/`, choosing `<type>` → `<lang>` → `common`.
  Used by the `dockerfile` and `agents` components.
- `components.go`: a component either filters a full `Render` by path `Patterns` or renders an `Extra`.
  `ExcludeTypes` and per-language checks (e.g. no Dockerfile for a library with no executable) refuse it.
- `detect.go` (largest file): `Detect(dir)` infers type, name, module and toolchain versions from an existing
  repo's manifests, so `add`/`doctor`/`upgrade` work without `-t`. Reads go through `os.Root`-confined
  helpers (`readProjectFile`, `projectIsFile`, `projectGlob`, ...) that never leave the project dir and
  skip FIFOs, devices and oversized files so detection can't block or be steered — keep using them.
- `Write`: refuses to overwrite (returns `*ConflictError`) unless `force`; writes atomically and rejects
  symlinked paths. `CLAUDE.md` is `KeepExisting` — never overwritten, even with `--force`.
- `upgrade.go`: the templates' own workflow files are the source of truth for versions — `ActionPins()`
  scans them, and `forge upgrade` moves a project's pins to those. Some base-image/tool bumps are reported
  only as advisories.

### Tests that keep things in sync

- `sync_test.go`: this repo's `.github/workflows/ci.yml` toolchain versions and action majors must match the
  templates'. Bumping a version in a template means bumping it in `ci.yml` too (and vice versa).
- `readme_make_test.go`: every `make <target>  # ...` line in a generated README/AGENTS.md must name a real
  target in that type's Makefile.
- Per-language unit tests live in `internal/scaffold/<lang>_test.go`; end-to-end in
  `cmd/integration_<lang>_test.go`.

## Proving a change works

- `/verify` (`.claude/skills/verify/`) builds forge from the working tree and drives the real CLI and
  `forge mcp` in throwaway folders, recording each command, its output and the files it wrote. Use it
  before claiming that a command, template, detection rule or MCP tool change works.
- `/write-safety` (`.claude/skills/write-safety/`) checks `scaffold.Write` against every pre-existing
  filesystem state in a bounded set. Run its `scripts/check.sh` after any change to `Write`, `Conflicts`,
  `checkParentDirs`, `rejectSymlinksUnder` or `writeFileAtomic`. On Windows its Linux leg runs in WSL.

## Adding a project type

The odin commit (`git show --stat 9687b63`) is the reference checklist. A new type touches: `types.go`,
`templates/<type>/` (+ `common/README.md.tmpl`, `common/.gitignore.tmpl`,
`extras/agents/common/AGENTS.md.tmpl`, `extras/dockerfile/<type>/`), `scaffold.go` (`Is<Lang>()`, name
checks), `detect.go`, `doctor.go`, `components.go`, `upgrade.go`, `internal/mcp/server.go`, `cmd/add.go`,
`cmd/guide.go`, tests (`<lang>_test.go`, `sync_test.go`, `components_test.go`, `cmd/cmd_test.go`,
`cmd/docker_test.go`, `cmd/integration_test.go` + `integration_<lang>_test.go`), a CI job in `ci.yml`, and
the docs that state the type count: `README.md`, `CHANGELOG.md`, `skills/forge/SKILL.md`,
`docs/forge-guide.html`, `scripts/wiki/gen-wiki.sh` + `mkwiki.py`.

## Release and repo housekeeping

- Pushing a `v*` tag runs goreleaser (`.goreleaser.yaml`), which publishes archives and signed packages
  (`keys/README.md`) and commits Homebrew (`Casks/`), Scoop (`bucket/`) and winget (`winget/`) manifests back to `main` —
  those directories are generated; pull before committing after a release.
- `CHANGELOG.md` follows Keep a Changelog; add entries under `## [Unreleased]`.
- `skills/forge/SKILL.md` is the agent-facing usage doc shipped with forge; keep it in step with CLI flags,
  types and components.
