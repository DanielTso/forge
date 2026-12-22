---
name: forge
description: Scaffold new projects, audit existing repositories, add standard infrastructure components, and upgrade CI/Dockerfile pins using the forge CLI or MCP server. Use when creating a project, checking repo health, adding CI/Dockerfile/Makefile/lint/AGENTS.md, or updating workflow and base-image versions.
---

# forge

Use `forge` to scaffold projects from tested templates, audit existing repositories, add missing infrastructure, and update CI or Dockerfile version pins.

## When to Use

- **Create a new project**: `forge new <name> -t <type> -y` (or `forge init -t <type> -y` in the current directory).
- **Audit an existing repo (read-only)**: `forge doctor --json` to detect project type, missing components, and outdated CI/Dockerfile pins.
- **Add infrastructure to an existing repo**: `forge add <component...>` (auto-detects language and name; override with `-t` or `--name`).
- **Check structure rules**: `forge check [dir] [--base <ref>] [--all] [--json]` reads `.forge/check.json` and fails (exit 1) only on violations new since the base ref (default `HEAD`). An unknown `--base` is an error; a full SHA missing from the clone (a force-pushed `before`) falls back to `HEAD~1` and says so on stderr. `--all` also lists existing ones, which never block. `--hook` is for the Claude Code plugin (`/plugin marketplace add DanielTso/forge`, then `/plugin install forge@forge`).
- **Update workflow & Dockerfile pins**: `forge upgrade --dry-run` to preview GitHub Actions and safe base-image/tool updates, then `forge upgrade` to apply.

## Non-Interactive & Safe Execution

- **No prompts**: Pass `-y` (`--yes`) on `new`/`init`, pass explicit component names to `add` (never `-i`), and never pass `--guide`.
- **Preview first**: Pass `--dry-run` on `new`, `init`, `add`, and `upgrade` before writing files when conflicts or updates are uncertain.
- **Machine-readable audits**: Pass `--json` to `forge doctor`.
- **Skip git init when needed**: Pass `--no-git` on `new`/`init` when scaffolding inside an existing repo or managed workspace.
- **Never pass `--force` without explicit user approval**: Without `--force`, `forge` refuses to overwrite existing files and writes nothing on conflict. A file where forge needs a folder (`docs exists and is not a directory`) stops it before any write, also with `--force`: ask the user to rename or move that file.
- **Useful metadata flags**: `-m <module>` (Go module path, or `github.com/<user>/<repo>` for Java, Kotlin and PHP), `-d "<description>"`, `-a "<author>"`, `-l <MIT|Apache-2.0|BSD-3-Clause|none>`, `-o <parent-dir>` (`new` only).

## Project Types (32)

| Category | Types |
| --- | --- |
| Go | `go-cli` (default), `go-lib` |
| Web apps & APIs | `nextjs` (Next.js App Router, React, TypeScript), `node-web` (`public/` frontend + `node:http` backend), `fastapi` (Python web API), `django` (Django web app with admin), `go-web` (Go pages + htmx, one binary), `go-service` |
| JS / TS | `node`, `typescript`, `deno`, `bun` |
| Systems & Native | `rust`, `zig`, `cpp`, `csharp`, `swift`, `nim` (nimble, unittest, nimpretty), `odin` (odin test, odin check -vet, odinfmt) |
| JVM & BEAM | `java`, `kotlin`, `elixir`, `gleam` |
| Functional | `haskell` (Cabal, hspec, HLint, Ormolu), `ocaml` (dune, opam, alcotest, ocamlformat) |
| Scripting & Agnostic | `python`, `ruby`, `php`, `lua`, `shell`, `generic` |
| Infrastructure | `opentofu` (OpenTofu/Terraform module) |

- `java` and `kotlin` take the package from `-m github.com/<user>/<repo>` (`io.github.<user>`, else `com.example`); `php` takes its namespace from it (`You\Repo`, else `App\Repo`).
- `kotlin` generates no Gradle wrapper: Gradle must be installed (or run `gradle wrapper`).
- On create, forge refuses clashing names: `csharp` (`xunit`, `system`, `mscorlib`, `netstandard`), `ruby` (Ruby core or tooling names such as `array`, `kernel`, `bundler`, `minitest`, `rake`, `rubocop`), `kotlin` (package segments that are Kotlin keywords, such as `fun`, `object`), `swift` (`Swift`, `Foundation`, `XCTest`, `Testing`, `Dispatch`), `python`, `fastapi` and `django` (Python keywords like `class`, standard-library modules like `json`, `http`, `test`, names ending in `-`, `.`, `_`), `fastapi` and `django` also any package they install (`fastapi`, `pydantic`, `rich`, `django`, `whitenoise`, `gunicorn`, `pytest`, ...), `django` also `admin`, `auth`, `sessions`, `staticfiles`, `manage`, `tests`, `docs`, `media`, `venv`, `nextjs` (`next`, `react`, `react-dom` and its other npm dependencies), and `lua` (standard library modules like `string`, `os`, and the rocks busted/luacheck use, like `busted`, `say`, `penlight`), and `haskell` (names with a letterless part like `tool-2`, `Prelude`, `Main`, `Foreign`, `Numeric`, and packages GHC ships or hspec uses like `base`, `text`, `hspec`), `ocaml` (standard library modules like `list`, `string`, `main`, and opam packages the switch has like `dune`, `alcotest`, `fmt`), `nim` (Nim keywords like `let`, `proc` and standard library modules like `strutils`, `os`, `unittest`, ignoring underscores, and `src`, `tests`, `docs`), `odin` (Odin keywords like `proc`, `context` and packages the project loads like `fmt`, `os`, `mem`, `testing`). Pick another name. `forge add` and `doctor` never apply this check.

## Addable Components (16)

`ci`, `dockerfile`, `license`, `gitignore`, `editorconfig`, `changelog`, `contributing`, `dependabot`, `github`, `docs`, `makefile`, `lint`, `agents`, `release`, `demo`, `check`

- `agents` generates a project-tailored `AGENTS.md` guide for AI coding agents, plus a `CLAUDE.md` that imports it. An existing `CLAUDE.md` is kept (also with `--force`) and reported as `kept` by `add_components`; suggest adding `@AGENTS.md` to it.
- `release` writes a tag-triggered release workflow: GoReleaser (`.goreleaser.yaml` + `.github/workflows/release.yml`) for `go-cli`, `go-service` and `go-web`, a cross-build matrix workflow for `rust`. It is refused for every other type, and `forge new` never writes it. The Go main package is `./cmd/<name>` or `.` (a root `main.go`), as found in the repo.
- `demo` writes per-OS VHS reels (`docs/demo/{linux,macos,windows}.tape`, `body.tape`, `expected`) and a hand-started `.github/workflows/demo.yml` that records them, fails a reel that lacks a line of `docs/demo/expected`, and commits the GIFs. It is for `go-cli` and `rust` only, and `forge new` never writes it. `forge add` never edits a file, so it prints next steps (a README image line, `docs/demo/*.txt` in `.gitignore`, `gh workflow run demo.yml`); `add_components` returns them as `next_steps`. Show them to the user.
- `check` writes `.forge/check.json` (rules: `maxLines`, `features`, `forbid`, `ignore`) and `.github/workflows/forge-check.yml`, which runs `forge check` against the PR base through the `DanielTso/forge` action. `forge new` and `init` include it. Only new violations fail. `forge add` prints next steps (install the plugin, run `forge check --all`); `add_components` returns them as `next_steps`.
- `dockerfile` is excluded for `go-lib`, `gleam`, `zig`, `elixir`, `opentofu`, and `generic`.
- `lint` generates the language's linter/formatter config (`.golangci.yml`, `rustfmt.toml`, `eslint.config.js`, `.shellcheckrc`, `.clang-format`, `.rubocop.yml`, `phpstan.dist.neon`, `.swift-format`, `.luacheckrc` + `.stylua.toml`, `.hlint.yaml`, `.ocamlformat`) where applicable.

## Using `forge mcp`

When `forge` is configured as an MCP server (`forge mcp`), prefer its native JSON tools over shelling out:

1. `list_types` — list all 32 project types, 16 components, and bundled licenses.
2. `doctor` — read-only audit of `dir` (optional `type` override).
3. `new_project` — scaffold into `dir` (`dir`, `name`, `type`; optional `module`, `description`, `author`, `license`, `dry_run`, `force`).
4. `add_components` — add `components[]` to `dir` (optional `type`, `name`, `module`, `author`, `license`, `dry_run`, `force`).
5. `upgrade` — inspect or update workflow and Dockerfile pins in `dir` (`dir`, `dry_run`).
6. `check` — run the structure rules on `dir` (optional `base` ref, `all` to include existing violations). Read-only.

Always call `new_project`, `add_components`, and `upgrade` with `dry_run: true` first when modifying an existing workspace, and never set `force: true` without user approval.
