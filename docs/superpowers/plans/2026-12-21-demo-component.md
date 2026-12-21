# `demo` component Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `forge add demo` gives a `go-cli` or `rust` project per-OS VHS reels recorded and checked by a hand-started GitHub workflow, the setup forge's own `docs/demo/` uses.

**Architecture:** A new extra, `templates/extras/demo/`, with shared per-OS tapes in `common/` and a per-language body, expected-output list and workflow in `go/` and `rust/`. `RenderExtra` learns to layer `common/` under the type or language set. The component registry entry, a new `NextSteps` field printed by `forge add` and returned over MCP, tests, CI and docs follow the `release` component (`6cd8227`, `e621941`, `307902c`).

**Tech Stack:** Go 1.27, cobra, `text/template` with `<% %>` delimiters, VHS v2.0.1, `charmbracelet/vhs-action@v3`, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-21-demo-component-design.md`

## Global Constraints

- Component name `demo`; `Types: []string{"go-cli", "rust"}`; `Extra: "demo"`; opt-in (not in `forge new`).
- Written files, exactly: `docs/demo/settings.tape`, `docs/demo/linux.tape`, `docs/demo/macos.tape`, `docs/demo/windows.tape`, `docs/demo/body.tape`, `docs/demo/expected`, `.github/workflows/demo.yml`.
- Tapes and workflow mirror forge's own `docs/demo/*.tape` and `.github/workflows/demo.yml` (read them): same settings, prompts (`$ `, `% `, `PS> `), `Set WaitPattern /[$%>]$/`, `Set WaitTimeout 5m`, PSReadLine `-PredictionSource None`, matrix `{os: linux, runner: ubuntu-latest}`, `{macos, macos-latest}`, `{windows, windows-latest}`, `fail-fast: false`, `publish` job gated on `inputs.commit`, commit message `docs: re-record the per-OS demo GIFs`.
- No install step in the generated per-OS tapes: reels run from the repo root of the checkout.
- Go body: hidden `go build ./...`, then visible `go run <% .GoMain %> -version`, `go run <% .GoMain %>`, `go test ./...`. `expected`: `Hello from <% .Name %>!`.
- Rust body: hidden `cargo build --quiet`, then visible `cargo run --quiet -- --version`, `cargo run --quiet`, `cargo test --quiet`. `expected`: `Hello, world!`.
- Workflow toolchain: Go `actions/setup-go@v7` with `go-version-file: go.mod`; Rust `dtolnay/rust-toolchain@stable` (as `templates/rust/.github/workflows/ci.yml`). Other actions: `actions/checkout@v7`, `charmbracelet/vhs-action@v3`, `actions/upload-artifact@v7`, `actions/download-artifact@v8`.
- `forge add` never edits existing files; it prints next steps instead.
- Conventional Commits; every commit ends with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

- `forge add demo` in an existing Go repo whose main package is a root `main.go`: body must use `go run .`, not `./cmd/<name>` (Task 2 test).
- `forge add demo` run twice, or over a hand-edited `docs/demo/expected`: refused per file like every component, never overwritten without `--force` (Task 3 test).
- A Go project with only `.github/workflows/demo.yml` and no `ci.yml`: `forge doctor` must still list `ci` missing (Task 2 test).
- `expected` with comment and blank lines: the check must skip them and require every other line (Task 2 test on the rendered workflow's script text, Task 6 real run).
- `RenderExtra` for every existing extra and every type: byte-identical output before and after the layering change (Task 1 test).

---

### Task 1: Layer `extras/<name>/common` under the type or language set

**Files:**
- Modify: `internal/scaffold/scaffold.go` (`RenderExtra`, ~line 965)
- Test: `internal/scaffold/components_test.go`

**Interfaces:**
- Produces: `RenderExtra(opts Options, name string) ([]File, error)`, same signature; now returns `common/` files overlaid by the first existing of `extras/<name>/<type>`, `extras/<name>/<lang>` (same path → the specific set wins). Errors as today when neither `common/` nor a specific set exists.

- [ ] **Step 1: Write the failing tests**
  - `TestRenderExtraLayersCommonUnderLanguage` (done in Task 2 as `TestRenderExtraLayersCommonUnderTypeOrLanguageSet`, because `templateFS` is an `embed.FS` and cannot be swapped): uses a test-only `fstest.MapFS` swapped into `templateFS` (or, if `templateFS` can't be swapped, the real `demo` extra once Task 2 lands — then move this step to Task 2) with `extras/x/common/a`, `extras/x/common/b`, `extras/x/go/b`; for a `go-cli` project expect paths `{a, b}` with `b` from `go/`.
  - `TestRenderExtraUnchangedForExistingExtras`: for every type in `Types()` and each of `dockerfile`, `agents`, `release`, the rendered paths and contents equal a golden computed by the old algorithm (copy the old function into the test as `renderExtraSingleSet` and compare).
- [ ] **Step 2: Run** `go test -run 'TestRenderExtra' ./internal/scaffold` — expect the layering test to FAIL.
- [ ] **Step 3: Implement** the overlay in `RenderExtra` (render `common` if present, then the specific set, merge by `File.Path` keeping order stable: common order, then new specific paths).
- [ ] **Step 4: Run** `go test -short ./internal/scaffold/...` — PASS.
- [ ] **Step 5: Commit** `refactor(scaffold): layer an extra's common set under its type or language set`

### Task 2: The `demo` component and its templates

**Files:**
- Create: `internal/scaffold/templates/extras/demo/common/docs/demo/{settings,linux,macos,windows}.tape`
- Create: `internal/scaffold/templates/extras/demo/go/docs/demo/body.tape.tmpl`, `.../go/docs/demo/expected.tmpl`, `.../go/.github/workflows/demo.yml`
- Create: the same three under `.../demo/rust/`
- Modify: `internal/scaffold/components.go` (registry entry, `NextSteps` field)
- Test: `internal/scaffold/components_test.go`, `internal/scaffold/doctor_test.go`

**Interfaces:**
- Consumes: `RenderExtra` overlay (Task 1); `Options.GoMain`, `Options.Name`.
- Produces: `Component.NextSteps []string` (lines printed after a successful add; empty for other components). The demo entry's lines: add `![demo](docs/demo/linux.gif)` (or a per-OS `<details>` block) to the README; run `gh workflow run demo.yml` after pushing; ignore `docs/demo/*.txt` (VHS writes it on local runs); edit `docs/demo/expected` when the tool's output changes.

- [ ] **Step 1: Write the failing tests**
  - `TestDemoComponent` (table: `go-cli` new, `go-cli` with `GoMain: "."`, `rust`): `RenderComponent` returns exactly the seven Global Constraints paths; `body.tape` contains `go run ./cmd/<name> -version` / `go run . -version` / `cargo run --quiet -- --version`; `expected` contains `Hello from <name>!` / `Hello, world!`; `demo.yml` contains `vhs-action@v3` and `docs/demo/expected`.
  - `TestDemoComponentRefusedForOtherTypes`: `go-lib`, `go-service`, `python` → error `does not apply to project type`.
  - `TestDoctorDemoWorkflowDoesNotCountAsCI` (mirror `TestDoctorReleaseWorkflowDoesNotCountAsCI`): go-cli dir with only `.github/workflows/demo.yml` → `Missing` contains `ci`.
  - `TestDoctorListsDemoMissingForGoCLI`: fresh go-cli project → `Missing` contains `demo`; after writing the demo files → not.
- [ ] **Step 2: Run** `go test -run 'Demo' ./internal/scaffold` — FAIL.
- [ ] **Step 3: Write the templates** per Global Constraints, copying structure and comments from forge's own `docs/demo/*.tape` and `.github/workflows/demo.yml` minus the install steps; the check step reads `docs/demo/expected`, skips blank and `#` lines, requires each remaining line as a fixed string (`grep -qF -- "$line"`), and prints `tail -n 40` of the reel text on failure. Tape header comments say how to re-record locally (`vhs docs/demo/<os>.tape` from the repo root) and that the `.txt` output is scratch.
- [ ] **Step 4: Add** the registry entry `{Name: "demo", Description: "Per-OS VHS demo reels recorded and checked by a hand-started workflow", Extra: "demo", Types: []string{"go-cli", "rust"}, NextSteps: [...]}`.
- [ ] **Step 5: Run** `go test -short ./internal/scaffold/...` — PASS (includes `TestEveryComponentRendersForSomeType`, `TestTemplateAndCIVersionsInSync`).
- [ ] **Step 6: Commit** `feat(add): add a demo component with per-OS VHS reels`

### Task 3: CLI and MCP surface

**Files:**
- Modify: `cmd/add.go` (long help, example `forge add demo`, print `NextSteps` after "Added ..." and after "Would add ..." in dry-run), `cmd/guide.go` only if it enumerates components
- Modify: `internal/mcp/server.go` (`add_components` result gains `next_steps []string` when non-empty, snake_case like `list_types`' `next_steps`; tool description lists `demo`)
- Test: `cmd/cmd_test.go`, `internal/mcp/server_test.go`

**Interfaces:**
- Consumes: `Component.NextSteps` (Task 2).

- [ ] **Step 1: Write the failing tests**
  - `TestAddDemoWritesTapesAndPrintsNextSteps`: `forge new x -t go-cli --no-git` then `forge add demo` in it → the seven files exist, output contains `gh workflow run demo.yml` and `docs/demo/*.txt`.
  - `TestAddDemoTwiceRefusesWithoutForce`: second `forge add demo` after editing `docs/demo/expected` → conflict error, file unchanged.
  - `TestAddDemoRefusedForPython` (mirror `TestAddReleaseRefusedForPython`).
  - `TestDemoComponentOverMCP` (mirror `TestReleaseComponentOverMCP`): `list_types` shows `demo` with types `[go-cli rust]`; `add_components` writes the files and returns `next_steps`.
- [ ] **Step 2: Run** `go test -run 'Demo' ./cmd ./internal/mcp` — FAIL.
- [ ] **Step 3: Implement** the printing and the MCP field.
- [ ] **Step 4: Run** `go test -short ./...` — PASS.
- [ ] **Step 5: Commit** `feat(add): print a component's next steps and return them over MCP`

### Task 4: Keep forge's demo and the template's in step; validate tapes in CI

**Files:**
- Modify: `internal/scaffold/sync_test.go` (add `.github/workflows/demo.yml` to the workflows whose action majors must match `ActionPins()`)
- Create test: `cmd/integration_demo_test.go` — `TestGeneratedDemoTapesValidate`: for `go-cli` and `rust`, `forge new` + `forge add demo`, then `vhs validate docs/demo/linux.tape docs/demo/macos.tape docs/demo/windows.tape` from the project root; `missingTool(t, "vhs not installed")` when absent (fails under `FORGE_REQUIRE_TOOLCHAINS=1`).
- Modify: `.github/workflows/ci.yml` — in the job that runs `integration-core` (or whichever runs `cmd` integration tests with `FORGE_REQUIRE_TOOLCHAINS=1` on ubuntu), add `charmbracelet/vhs-action@v3` with no `path` (installs only).

- [ ] **Step 1: Write** the integration test and the sync-test change.
- [ ] **Step 2: Run** `go test -run TestGeneratedDemoTapesValidate -v ./cmd` with `go run charm.land/vhs/v2@v2.0.1` on PATH as `vhs` (or skip locally and rely on CI) and `go test -run TestTemplateAndCIVersionsInSync ./internal/scaffold` — PASS.
- [ ] **Step 3: Run** `go run github.com/rhysd/actionlint/cmd/actionlint@latest .github/workflows/ci.yml` plus on both rendered `demo.yml` files from a scratch `forge new` — no output.
- [ ] **Step 4: Commit** `test(add): validate generated demo tapes with VHS in CI`

### Task 5: Docs

**Files:** `README.md` (components table/list), `skills/forge/SKILL.md`, `docs/forge-guide.html`, `scripts/wiki/mkwiki.py`, `CHANGELOG.md` (`### Added` under `## [Unreleased]`) — follow `307902c`.

- [ ] **Step 1: Edit** each, using the unslop and technical-writing skills for prose.
- [ ] **Step 2: Run** `go test -short ./...` (readme_make_test and friends) — PASS.
- [ ] **Step 3: Commit** `docs: document the demo component`

### Task 6: Prove it on real recordings

- [ ] **Step 1:** Build forge from the branch. In `C:\tmp`, `forge new demo-go -t go-cli -m github.com/me/demo-go --no-git` and `forge new demo-rs -t rust --no-git`; `forge add demo` in each.
- [ ] **Step 2:** Record each project's `docs/demo/linux.tape` with VHS v2.0.1 in Docker (image from `ghcr.io/charmbracelet/vhs:v2.0.1` plus Go 1.27 or Rust), run the workflow's check script against `docs/demo/linux.txt`, and inspect frames. Expected: check passes, reel shows the three commands working.
- [ ] **Step 3:** Break `expected` (add a line the tool never prints) and rerun the check — expected: fails with the reel's last frame printed.
- [ ] **Step 4 (needs Daniel's OK):** push the generated go-cli project to a private scratch repo, run `gh workflow run demo.yml`, confirm all three reels pass and `publish` commits three GIFs; then delete the scratch repo.
