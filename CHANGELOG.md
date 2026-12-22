# Changelog

All notable changes to this project are documented here.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.22.0] - 2026-12-21

### Added

- `forge check [dir]` inspects a project's structure against the rules in `.forge/check.json` and reports
  only violations that are new since a git ref (`--base`, default `HEAD`; an unknown ref is an error, and a
  full SHA missing from the clone, as after a force-push, falls back to `HEAD~1` with a note). `--all` lists every file's
  violations, existing ones included, and they never block. `--json` prints the report as JSON. The rules:
  `maxLines` (default 1000; a file already over it may not grow), `features` (each feature folder has one front door, its `index.ts`, `__init__.py` or Go package; code outside
  the folder imports only that), `forbid` (`from`, `to`,
  `why`) and `ignore`. Files git ignores are skipped, and so are dependency, build and generated
  paths (`node_modules`, `vendor`, `.venv`, `target`, `deps`, `_build`, `Pods`, `coverage`, `*.pb.go`, ...)
  even without git. A top-level `"$schema"` key is allowed; any other unknown key is an error. Import rules cover TypeScript, JavaScript, Go and Python; the size rule covers source files
  (about 45 common code and markup extensions). Test files may reach into the features they test. The MCP server has a matching `check` tool.
- The 1000-line rule comes from [pstack](https://github.com/michael-denyer/pstack-claude)'s thermo-nuclear code-quality rubric (MIT, Lauren Tan and Michael
  Denyer). Thank you.
- `forge add check` writes `.forge/check.json` and `.github/workflows/forge-check.yml`. It is the 16th
  component, and `forge new` and `forge init` include it. The workflow runs `forge check` against the PR
  base, or the commit before a push. `forge upgrade` moves its pin.
- A Claude Code plugin in `plugins/forge`, with a marketplace in `.claude-plugin/marketplace.json`. A
  PostToolUse hook on `Edit`, `Write` and `MultiEdit` runs `forge check --hook`, so Claude hears about a new
  violation while the change is small. It stays silent when forge is not on `PATH`, and when the forge on
  `PATH` is too old to have `check`. Install it with
  `/plugin marketplace add DanielTso/forge`, then `/plugin install forge@forge`.
- `DanielTso/forge`, a composite GitHub Action (`action.yml`). It downloads the pinned Linux release,
  verifies it against `checksums.txt` and puts `forge` on `PATH`. The `check` workflow uses it.

## [0.21.0] - 2026-12-21

### Added

- A `Demo` workflow records a short reel per OS on GitHub's runners and commits the GIFs. Each reel installs
  forge with the OS's package manager (Scoop on Windows, Homebrew on macOS, the `.deb` on Linux), then runs
  `forge new` and the new project. The README shows them under "Quick look". Start it with
  `gh workflow run demo.yml`.
- `forge add demo` gives a `go-cli` or `rust` project per-OS demo reels (Windows/pwsh, macOS/zsh, Linux/bash)
  under `docs/demo/` and a hand-started `demo.yml` workflow. The workflow records each reel with VHS on a
  GitHub runner, fails a reel whose text lacks a line of `docs/demo/expected`, and commits the GIFs. The reels
  run the project from the checkout, so a project needs no release first. Other types are refused. It is
  opt-in and `forge new` does not write it.
- `forge add` prints a component's next steps (the lines you add by hand, since it never edits a file), and
  `add_components` returns them as `next_steps`.
- `forge add release` writes a tag-triggered release pipeline. For `go-cli`, `go-service` and `go-web` it adds
  a `.goreleaser.yaml` and a `release.yml` workflow that builds archives and checksums for Linux, macOS and
  Windows. For `rust` it adds a workflow that builds on three runners and uploads archives and checksums to the
  release. Other types are refused. It is opt-in and `forge new` does not write it.
- `forge add` reads where a Go repo's main package lives (`./cmd/<name>` or a root `main.go`), so the
  GoReleaser config builds the right package.

### Fixed

- The Homebrew cask installs again on Homebrew 7, which refused to read it (`staged_path` is undefined).
  Its quarantine step now uses the install-steps form GoReleaser documents. The README says Homebrew 7 asks
  once to trust the cask, and that scripts should run `brew trust --cask DanielTso/forge/forge` first (#27).
- `forge doctor` lists `ci` as missing when the only workflow is one another forge component writes, such as the
  `release.yml` from `forge add release`. Any other workflow, such as `test.yml`, still counts as CI (#26).
- `forge add release` refuses when a GoReleaser config already exists as `.goreleaser.yml`,
  `.config/goreleaser.yml` or `.config/goreleaser.yaml`, also with `--force`. GoReleaser reads those before
  `.goreleaser.yaml`, so the file forge wrote was never used. `forge doctor` counts any of them as `release`
  present (#26).

## [0.20.2] - 2026-12-20

### Fixed

- Windows junctions (`mklink /J`) are now treated like symlinks: `forge new`, `init`, `add` and `upgrade` refuse
  to write through one, before writing anything, with `refusing to write through symlink or junction "…"`. A
  junction at a file forge writes used to fail mid-write with `Access is denied` after other files were written,
  and a junction used as a folder was refused as `exists and is not a directory`.
- `forge new`, `init` and `add` now refuse before writing anything also with `--force`. A folder (or on Linux
  and macOS a FIFO, socket or device) where forge writes a file is refused up front with
  `README.md exists and is not a regular file`, instead of failing after other files were overwritten.
  `--dry-run` reports a symlink or junction on the way, as the real run does.
- `forge upgrade` no longer prints `Updated N version(s)` when it then refuses to write (for example through a
  symlinked or junctioned `.github`); it lists the changes only after the files are written.

## [0.20.1] - 2026-12-20

### Fixed

- `forge new`, `init` and `add` (and the MCP `new_project` and `add_components` tools) no longer write part of a
  project when a file sits where forge needs a folder, for example a file named `docs` when the project needs
  `docs/README.md`. On Windows forge wrote the files that came before that path and then failed with
  `mkdir ...: The system cannot find the path specified`; on Linux and macOS it failed with a raw `lstat` error.
  Now every OS refuses before writing anything, also with `--force` and `--dry-run`, with
  `docs exists and is not a directory`.

## [0.20.0] - 2026-12-06

### Added

- `odin` project type (32 types): an Odin command and its library code in one package (`src/greeting.odin`,
  `src/main.odin`; the package takes the snake_case name, the command is built to `bin/<name>`), `core:testing`
  tests in their own `tests/` package (importing `src` as `lib`), and a Makefile (`build`, `run`, `test`, `lint`,
  `fmt`, `check`, `clean`). `make lint` runs `odin check -vet -strict-style` on both packages and compares every file
  with odinfmt's output (odinfmt has no check mode and exits 0 on a parse error). CI installs the pinned Odin
  release (`dev-2026-12`) with `laytan/setup-odin` and a checksum-verified odinfmt from ols. `forge add dockerfile`
  downloads the same release (checksum-verified, amd64 and arm64), builds with clang on `debian:13-slim` and runs
  the binary as a non-root user.
- On create, forge refuses Odin names that are keywords (`proc`, `context`, ...) or packages the project loads
  (`fmt`, `os`, `mem`, `testing`, `runtime`, ...): the compiler refuses two packages of one name.
- Detection: `.odin` files in `src/` (or the project folder) make an Odin project (also beside a lone `Gemfile`);
  a `tests/` folder with `.odin` files is the test package, otherwise the tests run from the main package. A main
  package without a `main` proc is a library: its Makefile and CI build and run nothing and check it with
  `-no-entry-point`, and `forge add dockerfile` is refused. A top-level `*.tf` file keeps the folder OpenTofu.
- `forge new --guide` offers `odin` for command-line tools and libraries, with a file tour.

## [0.19.0] - 2026-12-06

### Added

- `nim` project type (31 types): a Nim library and command in one module (`src/<snake>.nim`, the command under
  `when isMainModule`), a nimble package (`<snake>.nimble`; Nim modules are identifiers, so the package, module
  and command use the snake_case name), `std/unittest` tests (`tests/test_<snake>.nim`), and a Makefile
  (`install`, `build`, `run`, `test`, `lint`, `fmt`, `check`). `make lint` runs `nimble check`, `nim check
  --styleCheck:error` on every module (an identifier spelled two ways fails) and a nimpretty check. CI builds
  and tests on Nim 2.2 and 2.4 with `jiro4989/setup-nim-action`. `forge add dockerfile` builds with
  `nimlang/nim:2.4` and runs the binary on `debian:13-slim` as a non-root user.
- On create, forge refuses Nim names that are keywords (`let`, `proc`, ...) or standard library modules
  (`strutils`, `os`, `unittest`, ...), compared without underscores as Nim does, and `src`, `tests` and `docs`,
  which the command would be built over. Free text in the nimble file is written as one escaped string. Without a
  license (`--license none`) the nimble file says `Proprietary`, since nimble requires the field.
- Detection: a top-level `*.nimble` file is a Nim project (also beside a lone `Gemfile`). The name comes from
  the file name, the command from `namedBin` or the first `bin` entry, built into `binDir`, so `forge add ci`,
  `makefile`, `gitignore` and `dockerfile` use the right command; a library gets no run step and no Dockerfile.
- `forge upgrade` reports newer `jiro4989/setup-nim-action` `nim-version` values and `nimlang/nim` base images as
  advisories.
- `forge new --guide` offers `nim` for command-line tools and libraries, with a file tour.

## [0.18.0] - 2026-12-06

### Added

- `ocaml` project type (30 types): an OCaml library (`lib/<snake>.ml` with its `lib/<snake>.mli` interface)
  and command (`bin/main.ml`) built with dune, an opam file (`<name>.opam`, lowercase with `.` turned into `-`,
  as opam requires), alcotest tests (`test/test_<snake>.ml`), ocamlformat (`.ocamlformat`), `opam lint`, and a
  Makefile (`install`, `build`, `run`, `test`, `lint`, `fmt`, `check`). dune's dev profile turns warnings into
  errors. CI builds and tests on OCaml 4.14, 5.4 and 5.5 with `ocaml/setup-ocaml` and lints with its lint-fmt
  and lint-opam actions. `forge add dockerfile` builds with `ocaml/opam:debian-13-ocaml-5.5` and runs the
  binary on `debian:13-slim` as a non-root user.
- On create, forge refuses OCaml names whose library would hide a standard library module (`list`, `string`,
  `unix`, `main`, ...) or whose package the switch already has (`dune`, `alcotest`, `fmt`, `ocamlformat`,
  ...). Free text in the opam file is written as one escaped string per field.
- Detection: a `dune-project` file is an OCaml project (also beside a lone `Gemfile`). The name comes from its
  top-level `(name ...)`, else the first `*.opam` file, and the command from the first public executable in
  the top-level `dune` file or one a folder down, so `forge add ci`, `makefile` and `dockerfile` run the right
  command; a library gets no run step and no Dockerfile.
- `forge upgrade` reports newer `ocaml/setup-ocaml` `ocaml-compiler` versions and `ocaml/opam` base images
  (keeping the distro part of the tag) as advisories.
- `forge new --guide` offers `ocaml` for command-line tools and libraries, with a file tour.

## [0.17.0] - 2026-12-06

### Added

- `haskell` project type (29 types): a Haskell library (`src/<Pascal>.hs`) and command (`app/Main.hs`) in one
  Cabal package (`<name>.cabal`; `.` and `_` in the name become `-`, as Cabal requires), GHC2021, `-Wall` and
  `-Wunused-packages`, hspec tests (`test/Main.hs`), HLint (`.hlint.yaml`), Ormolu, `cabal check`, and a Makefile
  (`install`, `build`, `run`, `test`, `lint`, `fmt`, `check`). CI builds and tests on GHC 9.10, 9.12 and 9.14,
  caches the cabal store, and fails on any HLint hint. `forge add dockerfile` builds with the official
  `haskell:9.12-slim-bookworm` image and runs the binary on `debian:13-slim` as a non-root user.
- On create, forge refuses Haskell names Cabal or GHC cannot build: a name with a part that has no letter
  (`tool-2`), the modules `Prelude`, `Main`, `Foreign` and `Numeric`, and packages GHC ships or hspec uses
  (`base`, `text`, `hspec`, `QuickCheck`, ...). Free text in the cabal file is made safe for Cabal, which has no
  escapes (line breaks and control characters become spaces, a leading `{` is dropped).
- Detection: a top-level `*.cabal` or `cabal.project` is a Haskell project (also beside a lone `Gemfile`, which
  now loses to Lua projects too). The name comes from the top-level cabal file's `name:` field (else the first
  package `cabal.project` lists), and the executable from the first `executable` section of the local packages
  `cabal.project` lists in `packages` and `optional-packages` (directories, `.cabal` files, globs with `{a,b}`;
  default: the top-level `*.cabal` files; the search is bounded), so `forge add ci`, `makefile` and `dockerfile`
  run the right command; a library gets no run step and no Dockerfile, and `cabal check` runs in each package's
  folder. The Dockerfile copies the whole project and caches cabal's packages in BuildKit cache mounts, so
  any package layout builds. Without a license (`--license none`), `make lint` and CI skip `cabal check`, which
  requires one.
- `forge upgrade` reports newer `haskell-actions/hlint-setup` and `haskell-actions/run-ormolu` versions and
  `haskell` base images as advisories.
- `forge new --guide` offers `haskell` for command-line tools and libraries, with a file tour.

## [0.16.0] - 2026-12-06

### Added

- `lua` project type (28 types): a Lua module (`src/<snake>.lua`) and command (`bin/<name>.lua`) packaged as a
  LuaRocks rock (`<name>-dev-1.rockspec`, lowercase as LuaRocks requires), so `luarocks make` installs both.
  busted specs, luacheck with the `min` standard (the code keeps running on Lua 5.1 through 5.5 and LuaJIT),
  StyLua, `luarocks lint`, and a Makefile (`install`, `test`, `run`, `lint`, `fmt`, `check`, `rock`). CI tests on
  Lua 5.4, 5.5 and LuaJIT and lints on 5.4, because luacheck 1.2 does not run on Lua 5.5 yet (on 5.5,
  `make install` installs luacheck's development version, which does).
  `forge add dockerfile` builds the rock on Alpine into a ~10 MB image that runs as a non-root user. New
  projects may not be named like a standard library module (`string`, `os`, ...) or a rock busted and
  luacheck use (`busted`, `say`, `penlight`, ...).
- Detection: a top-level `*.rockspec`, `.luacheckrc` or `.busted` is a Lua project (the name comes from the
  rockspec, spelled like the command in `bin/`; the Makefile, CI and Dockerfile build the project's own
  rockspec, its dev rockspec if it has one, else the newest release).
- `forge upgrade` reports newer `leafo/gh-actions-lua` `luaVersion` and `JohnnyMorganz/stylua-action` `version`
  pins (advisories only). Camel-case `with:` keys are now recognised.
- `forge new --guide` offers `lua` for command-line tools, libraries and scripts, with a file tour.
- After creating a project, `forge new` and `forge init` suggest `forge add agents` for people using an AI coding
  agent (an `AGENTS.md`, plus a `CLAUDE.md` that imports it); skipped when the folder already has an `AGENTS.md`.

### Fixed

- `rust`: the generated README said `make build` runs `cargo build`; it runs `cargo build --release`. A new test
  checks that every `make` target a generated README or AGENTS.md mentions exists in that project's Makefile.

## [0.15.0] - 2026-12-06

### Added

- `go-web` project type (27 types): a Go web app using only the standard library. Pages are rendered with
  `html/template`; [htmx](https://htmx.org) 2.0.11 (bundled unmodified, 0BSD) fetches HTML fragments so parts of
  the page update without a reload, with no JavaScript build step, and the form also works without JavaScript.
  Templates, CSS, a favicon and htmx are embedded in the binary. A strict Content-Security-Policy
  (`default-src 'self'`, htmx's inline indicator styles turned off), `nosniff` and a referrer policy are set on
  every response. `/healthz`, structured logging and graceful shutdown as in `go-service`; `httptest` tests,
  golangci-lint, and a distroless Dockerfile on port 8080. Checked in a real headless Chromium: the greeting is
  swapped in without navigation, escaped, with no console errors or CSP violations.
- `forge new --guide`: "Website or web app" offers `go-web`, with a file tour.

### Fixed

- `go-service` (and `go-web`): a server that cannot start, for example on an invalid `ADDR`, now exits with
  status 1 instead of 0, so supervisors see the failure; a requested stop still exits 0. `make docker` tags the
  image with the Docker-safe name (`MyService` → `myservice`), which Docker accepts.

## [0.14.0] - 2026-12-06

### Added

- `django` project type (26 types): a Django 6.1 web app with a server-rendered page (`/`), the admin site
  (`/admin/`), a JSON API (`/api/greeting`) and `/healthz` (answered before the host check, so Docker and
  Kubernetes health checks by IP address work with any `DJANGO_ALLOWED_HOSTS`). Settings come from `DJANGO_*` environment variables
  (secret key, debug, allowed hosts, CSRF origins, database path); `wsgi.py` and `asgi.py` refuse to serve with
  the development secret key unless `DJANGO_DEBUG=1`. SQLite, WhiteNoise for static files (hashed names, long
  cache), pytest-django (8 tests), ruff with the flake8-django rules, strict mypy with django-stubs. The Makefile
  has `dev` (migrate + runserver), `migrate`, `migrations`, `superuser`; `make check` and CI also run
  `manage.py check` and fail on missing migrations (CI on Python 3.12 and 3.13). The Dockerfile collects static
  files at build time, then migrates and serves with gunicorn as `nobody` on port 8000.
- Detection: a `manage.py` that sets `DJANGO_SETTINGS_MODULE` (with `os.environ.setdefault` or an assignment;
  comments do not count) is a `django` project, also without a `pyproject.toml` (`startproject` +
  `requirements.txt`). forge reads where the settings live (such as `config/` for `config.settings.production`),
  so `forge add dockerfile` serves the right `wsgi` module (`forge doctor --json` reports it as `djangoWsgi`).
  The Dockerfile installs `requirements.txt` or the project, plus gunicorn either way, explains what to add when
  `STATIC_ROOT` is missing, and counts the container healthy while the server answers without a server error,
  so projects without forge's `/healthz` are not reported unhealthy. Existing projects must keep SQLite
  somewhere writable (forge's settings read `DJANGO_DB_PATH`, which the image sets to `/data/db.sqlite3`).
- On create, `django` refuses names of the packages it installs (`django`, `whitenoise`, `gunicorn`,
  `pytest-django`, ...), of Django's built-in apps (`admin`, `auth`, `sessions`, `staticfiles`, ...), and
  `manage`, `tests`, `docs`, `media` and `venv` (folders the project or its Docker image uses), besides the
  Python checks.
- `forge new --guide`: "Website or web app" offers `django`, with a file tour.

### Fixed

- Every generated `.dockerignore` leaves out `.env`, `.env.*` and `.envrc` at any depth (keeping `.env.example`), so secrets in local
  environment files never end up in an image built with `COPY . .`.

## [0.13.0] - 2026-12-05

### Added

- New project type `nextjs` (24 total): a Next.js 16.5 App Router app with React 19 and TypeScript 6. It includes a Server Component page with a Client Component form, route handlers for `/api/greeting` and `/healthz`, and ESLint with `eslint-config-next`. Vitest runs with jsdom and Testing Library, and `typecheck` runs `next typegen` and then `tsc`. There are `make dev`/`build`/`run`/`docker` targets, CI on Node 22 and 24 (lint, typecheck, test, build), and a Dockerfile that builds Next's standalone server (`node:24-slim`, port 3000, non-root, health check). `forge add`, `forge doctor` and `forge mcp` detect it from a `next.config.*` file or a `next` dependency.
- New project type `fastapi` (25 total): a FastAPI 0.165 web API in the `src/` layout, with typed routes returning pydantic models and interactive docs at `/docs`. `[tool.fastapi]` in `pyproject.toml` tells `fastapi dev`/`fastapi run` where the app is. Tests use pytest with `TestClient`; checks are ruff and strict mypy with the pydantic plugin. It includes a Dockerfile (`python:3.13-slim`, port 8000, runs as `nobody`, health check) and CI on Python 3.11 and 3.13. `forge add`, `forge doctor` and `forge mcp` detect it from `[tool.fastapi]` or a `fastapi` dependency in `pyproject.toml`.
- `forge new --guide` has a new "Website or web app" goal (`nextjs`, `node-web`); FastAPI is offered under "Web API or service".
- `forge add agents` also writes a `CLAUDE.md` that imports `AGENTS.md` (`@AGENTS.md`), because Claude Code reads `CLAUDE.md` and skips `AGENTS.md` when a `CLAUDE.md` exists. An existing `CLAUDE.md` is never overwritten, also with `--force`; forge prints the line to add. `forge mcp`'s `add_components` reports such files as `kept`.
- README: a "Using forge with AI coding agents" section with the command that registers `forge mcp` in Claude Code, Codex CLI, OpenCode, Antigravity, Gemini CLI, Copilot CLI and Cursor, the matching config-file formats, and where each agent looks for skills.

### Changed

- `forge new` refuses names that would give a broken project:
  - for `python` and `fastapi`, names that end in `-`, `.` or `_` (invalid Python project names), and names whose package would be a Python keyword (`class`, `import`) or a standard-library module (`json`, `http`, `typing`, `test`; the standard library would be imported instead);
  - for `fastapi`, names of any package the app installs, or of a module one installs (`fastapi`, `pydantic`, `rich`, `typer`, `pytest`, `yaml`, `dotenv` and the rest of `fastapi[standard]` and the dev tools);
  - for `nextjs`, `next`, `react` and the template's other npm dependencies.
- `forge add lint` also recognises `eslint.config.mjs`.
- `make check` in forge's own repo allows the test run 30 minutes (the suite now builds 25 project types with their real toolchains).
- The node-web architecture doc describes the shutdown timing correctly: open requests get 5 seconds, and the process exits before Docker's 10-second stop timeout.

## [0.12.0] - 2026-12-05

### Added

- New project type `node-web` (23 total): a web app with a plain HTML/CSS/JavaScript frontend in `public/` and a zero-dependency Node.js backend in `src/server.js` (`node:http`). The server answers `/healthz` and a JSON API under `/api/` (sample `/api/greeting?name=`), serves the files in `public/` (refusing paths that leave it, including through symlinks), returns 405 for methods other than GET/HEAD, and shuts down cleanly on SIGTERM. `node:test` HTTP tests start the real server. Includes a Dockerfile (`node:24-slim`, port 3000, non-root, health check), `make run`/`make dev`/`make docker`, and CI on Node 22 and 24. `forge add`, `forge doctor` and `forge mcp` detect it from `package.json` with `src/server.js` and `public/index.html`. `forge new --guide` offers it under "Web API or service".

### Changed

- The `node` template requires Node.js 22 or newer and tests on Node 22 and 24 (Node 20 reached end of life in April 2026).
- `forge add <extra>` prefers a set made for the project type over the language's, so `forge add dockerfile` on `node-web` gives the web Dockerfile.

## [0.11.0] - 2026-12-05

### Added

- New project type `opentofu` (22 total): an OpenTofu/Terraform module (`versions.tf`, `variables.tf` with validation, `main.tf`, `outputs.tf`) with a plan-only `tofu test` suite, `tofu fmt`/`tofu validate`, a Makefile and CI via `opentofu/setup-opentofu` (OpenTofu 1.13). It needs no providers or cloud account; use `make check TOFU=terraform` with Terraform. `forge add`, `forge doctor` and `forge mcp` detect a folder with a top-level `*.tf` or `*.tofu` file as `opentofu` (a language manifest such as `go.mod`, or a `.shellcheckrc`, still wins). `forge add dockerfile` does not apply to it. `forge new --guide` has a new "Infrastructure as code" goal.
- Signed Linux packages: the `.rpm` and `.apk` packages (and `.deb`) are now signed. Import `keys/forge-packages.asc` (rpm) or install `keys/forge-packages.rsa.pub` into `/etc/apk/keys/` (Alpine), then install without `--nosignature` / `--allow-untrusted`. See `keys/README.md`.
- winget manifests: each release commits them to `winget/` for submission to the Windows Package Manager catalogue (`winget install DanielTso.forge` once accepted there).

### Changed

- The shell template's Dockerfile and forge's own Docker image use Alpine 3.25.
- `forge upgrade` also reports newer OpenTofu versions in `opentofu/setup-opentofu`'s `tofu_version` (it now reads `with:` keys that contain underscores).
- The README says to install with the full Homebrew name `DanielTso/forge/forge`: Homebrew's own `forge` is an unrelated program.

## [0.10.0] - 2026-12-05

### Added

- Linux packages: every release now has `.deb`, `.rpm` and `.apk` packages for amd64 and arm64 (`forge_linux_<arch>.<ext>`, so `releases/latest/download/…` links stay stable). They install `forge` to `/usr/bin` with bash, zsh and fish completions. The packages are unsigned: check them against `checksums.txt` first, then use `rpm -U --nosignature` or `apk add --allow-untrusted`.
- Scoop (Windows): `scoop bucket add forge https://github.com/DanielTso/forge` then `scoop install forge/forge`. The release commits the manifest to `bucket/forge.json`.

### Fixed

- `forge upgrade` no longer treats the text of YAML block scalars (`run: |` scripts and the like) as workflow steps or tool pins. Before, a `- uses: owner/repo@v3` line inside a heredoc was rewritten.
- Project detection (`forge add`, `forge init`, `forge doctor`, MCP) reads files only inside the project folder: a symlink that points outside it (e.g. `go.mod`, `package.json` or `exe/`) is treated as absent, both for choosing the project type and for reading names and versions. Detection also never opens a FIFO, even one named like a folder it scans.
- `forge add ci` and `forge add makefile` on a C# project without exactly one root solution or project file now pass the detected one to `dotnet format` (e.g. `dotnet format src/App/App.csproj`), where a bare `dotnet format` failed. For safety only plain paths (letters, digits, `.`, `_`, `-`, `/`) are written; with spaces or other characters the command stays bare, so add the path by hand. `forge doctor --json` reports it as `dotnetWorkspace`.

## [0.9.0] - 2026-12-05

### Added

- Four new project types (21 total):
  - `ruby`: Ruby 4.0 gem (`<snake>.gemspec`, `lib/`, `exe/<name>`, Bundler, Minitest via `bundle exec rake test`, RuboCop, Dockerfile on `ruby:4.0-slim`, CI via `ruby/setup-ruby`).
  - `php`: Composer package (PSR-4 autoloading, PHPUnit 13, PHPStan level max, `composer validate --strict`; CI on PHP 8.5, requires PHP 8.4 or newer; Dockerfile `composer:2` to `php:8.5-cli`). The namespace is `<VendorPascal>\<Pascal>`, with the vendor taken from a `github.com` module path (`-m github.com/you/x`), otherwise `App`.
  - `kotlin`: Kotlin/JVM app (Kotlin 2.4.21, Gradle 9.9.3 Kotlin DSL, JUnit 6, ktlint, JDK 25, `gradle check`; Dockerfile `gradle:9.9.3-jdk25` to `eclipse-temurin:25-jre`). The package comes from `-m` like `java`. No Gradle wrapper is generated: install Gradle or run `gradle wrapper`.
  - `swift`: Swift 6.4 package with an executable and a library, swift-testing and swift-format (CI runs in the `swift:6.4` container; Dockerfile `swift:6.4` to `swift:6.4-slim`).
- Project detection (`forge add`, `forge init`, `forge doctor`) for the new types: `ruby` from a root `*.gemspec`, or a `Gemfile` with a `Rakefile` or `config.ru`, or a lone `Gemfile` when no other manifest matches; `php` from `composer.json`; `kotlin` from a `build.gradle.kts` or `build.gradle` that applies the Kotlin plugin; `swift` from `Package.swift`.
- `forge upgrade` and `forge doctor` now also report (advise only, never rewrite) newer versions of `ruby/setup-ruby` `ruby-version`, `shivammathur/setup-php` `php-version`, `gradle/actions/setup-gradle` `gradle-version`, and the Docker images `ruby` (`-slim`), `php` (`-cli`), `gradle` (the `-jdkNN` part is kept) and `swift` (with or without `-slim`).
- `forge add lint` generates `.rubocop.yml`, `phpstan.dist.neon` and `.swift-format` for the new types.
- When creating a project, `ruby` refuses names whose module or gem would clash with Ruby core or its tooling (such as `array`, `kernel`, `bundler`, `minitest`, `rake`, `rubocop`), `kotlin` refuses package segments that are Kotlin keywords (such as `fun` or `object`), and `swift` refuses `Swift`, `Foundation`, `XCTest`, `Testing` and `Dispatch`. `forge add` and `forge doctor` never apply these checks.
- `forge new --guide` offers the new types under the goals they fit: `ruby`, `php`, `kotlin` and `swift` for command-line tools (and `ruby`, `php`, `kotlin` for web services), `ruby`, `php`, `kotlin` and `swift` for libraries, and `ruby` and `php` for quick scripts.

### Changed

- Detection order: a `composer.json`, and a strong Ruby project (a gemspec, or a `Gemfile` with a `Rakefile` or `config.ru`), now win over `package.json`, so Laravel and Rails apps with frontend tooling are detected as `php` and `ruby`. `pom.xml` still wins over Gradle, so Maven projects stay `java`.
- Generated `.gitignore`, `.editorconfig`, Dependabot config (new `bundler`, `composer`, `gradle` and `swift` ecosystems), README and `AGENTS.md` (`forge add agents`) cover the new types.
- The README, wiki generator and beginner guide list all 21 project types; `forge mcp` `list_types` reports them.

### Fixed

- A `--description` or `--author` with quotes, backslashes or markup no longer breaks the generated manifest. They are now encoded for each file format: `package.json`, `composer.json`, `pyproject.toml`, `Cargo.toml`, `gleam.toml`, `pom.xml` and the Ruby gemspec.
- `--license` accepts only the exact IDs `forge list` shows. Before, a path such as `x/../MIT` found the template, and the raw value went into manifests.

## [0.8.1] - 2026-12-04

### Changed

- `csharp` projects now target .NET 10: the solution file is `<Pascal>.slnx` (was `.sln`), the Dockerfile uses `mcr.microsoft.com/dotnet/sdk:10.0` / `runtime:10.0`, and CI uses `actions/setup-dotnet@v6`. `make fmt` runs `dotnet format`; `make check` runs `dotnet format --verify-no-changes` and then the tests, and CI runs the same format check.
- `cpp` projects: `make check` and CI now run `clang-format --dry-run --Werror` before the tests, the tests no longer use `assert`, and the CMake presets build Debug.
- `shell` projects: `make lint` runs `shellcheck` and `shfmt -d -i 2 -ci`; strict mode (`set -euo pipefail`) applies only when the script is executed, so tests can source it.
- Generated Dockerfile base images moved forward: `alpine:3.24` (shell, and forge's own Dockerfile), `debian:13-slim` (cpp), and `gcr.io/distroless/static-debian13:nonroot` / `cc-debian13:nonroot` for the Go and Rust runtime stages (were Debian 12).
- `elixir` CI pins `elixir-version: "1.20.5"` (was 1.18.4).
- `forge upgrade` and `forge doctor` now also report (advise only, never rewrite) newer versions of `erlef/setup-beam` `elixir-version`, `actions/setup-dotnet` `dotnet-version` (wildcards such as `10.0.x` are understood and keep their `.x`), and the Docker images `alpine`, `debian` (`-slim`; `bookworm` and `trixie` codenames are understood), `mcr.microsoft.com/dotnet/sdk` and `mcr.microsoft.com/dotnet/runtime`.
- The `forge add agents` and generated README command lists match the new `csharp`, `cpp` and `shell` commands.

### Fixed

- Generated `.gitignore` files no longer end with stray blank lines.
- `csharp` project names such as `greeter`, `console` and `program` now compile. Names that clash with a package or framework assembly the project uses (`xunit`, `system`, `mscorlib`, `netstandard`) are rejected with a clear error instead of producing a project that cannot build.
- `csharp` solutions no longer carry placeholder project GUIDs (the `.slnx` format has none), and the test project uses `Microsoft.NET.Test.Sdk` 18.12.0 and `xunit.runner.visualstudio` 4.0.2.
- `cpp` tests now fail when the greeting is wrong in every build type (`assert` was compiled out under `NDEBUG`), and the presets set a configuration so `ctest --preset default` works with multi-config generators such as Visual Studio. `cmake_minimum_required` is 3.21, which the presets need.
- Sourcing a generated `shell` script no longer turns on `set -euo pipefail` in the caller's shell.
- `forge init` and `forge doctor` detect a C# project from a `*.slnx` solution file.
- `forge add dockerfile` in an existing C# project uses the .NET version its `.csproj` targets (for example `sdk:9.0` / `runtime:9.0` for a `net9.0` project), so the app can start in the image; new projects target .NET 10.

## [0.8.0] - 2026-12-03

### Added

- Four new project types (17 total):
  - `shell`: POSIX/Bash CLI (`bin/<name>` with `set -euo pipefail`, `shellcheck`, `shfmt`, Bats tests, Dockerfile, CI).
  - `elixir`: Mix project (`lib/`, ExUnit tests, `mix format`, CI via `erlef/setup-beam`).
  - `csharp`: .NET 9 SDK solution (`<Pascal>.sln`, `src/` + `tests/` with xUnit, `dotnet format`, NuGet Dependabot, multi-stage Dockerfile, CI).
  - `cpp`: C++20 CMake project (`CMakeLists.txt`, `CMakePresets.json`, `include/` + `src/` + `tests/` with CTest, `.clang-format`, Dockerfile, CI).
- `Options.Pascal` and `__pascal__` path placeholder for PascalCase project layouts.
- Project detection, `forge doctor`, `forge add agents`, and `forge new --guide` support for all four new types.

## [0.7.0] - 2026-12-03

### Added

- `forge add agents`: generates a language-tailored `AGENTS.md` guide (exact build, test, lint, and format commands plus project layout) for AI coding assistants across all 13 project types.
- `forge new --guide`: goal-based beginner wizard ("What are you building?" -> matching language -> scaffold) with a "What was created" file tour.
- `forge mcp`: zero-dependency stdio Model Context Protocol (MCP) server exposing `list_types`, `doctor`, `new_project`, `add_components`, and `upgrade` as native tools for AI coding assistants.
- Official multi-arch Docker image (`ghcr.io/danieltso/forge`, Alpine + `git`, non-root `65534:65534`) built and published automatically on `v*` release tags.

## [0.6.0] - 2026-12-03

### Added

- `forge doctor`: read-only repository audit that reports detected project type and metadata, missing compatible components with an exact `forge add` command, and outdated workflow actions, tool versions, or Dockerfile base images (`-t/--type` override and `--json` output supported).
- Interactive `forge add -i` / `--interactive`: numbered multi-select picker over missing compatible components (`1,3,5`, `all`, or blank to cancel).
- Release archives and the Homebrew cask now bundle shell completion scripts (`bash`, `zsh`, `fish`).
- CI now runs unit tests across `ubuntu-latest`, `macos-latest`, and `windows-latest`, splits integration tests into parallel `integration-core` and `integration-runtimes` jobs, and adds a weekly and manual Docker workflow (`.github/workflows/docker.yml`).

## [0.5.0] - 2026-12-03

### Added

- `forge upgrade` now upgrades and advises on `Dockerfile` `FROM` base images (`golang`, `denoland/deno`, and `oven/bun` bumped within the same major version; `python`, `node`, `eclipse-temurin`, and `maven` reported as advisories; `@sha256:` digests, `:latest`, and mismatched suffixes left untouched).
- `forge upgrade` now tracks workflow tool versions for Go (`setup-go`), Node (`setup-node`), Python (`setup-python`), Deno (`setup-deno`), and Bun (`setup-bun`) in addition to Gleam, Zig, Erlang/OTP, and Java.
- `TestTemplateAndCIVersionsInSync` locks `.github/workflows/ci.yml` action pins and runtime versions against the embedded templates.

### Changed

- Interactive `forge new` / `forge init` now prompts for the module path on `java` projects (so Maven `groupId` can be derived interactively) and aligns type menu rows 10–13.
- `forge add` now registers shell completion for `--license` and documents all detected manifest files.
- `Next steps` `cd` hints quote paths containing spaces or shell metacharacters safely across POSIX and Windows.
- `Write` and `ApplyUpgrade` now write files atomically via temp files and refuse to write through symlinks.

### Fixed

- Go `Dockerfile` now copies `go.sum*` before `go mod download` and only emits `EXPOSE 8080` for `go-service` (not `go-cli`).
- Java `Dockerfile` and `Makefile` resolve the built JAR dynamically instead of hardcoding `-0.1.0.jar`.
- `.editorconfig` now sets `indent_size = 4` for `*.py`, `*.rs`, `*.java`, and `*.zig`.
- `Render` returns an error instead of panicking on an unnormalized invalid license.
- `Detect` ignores directories named like manifests (e.g. `go.mod/`), detects root `main.go` Go CLIs, parses `<artifactId>` from `pom.xml`, strips inline `#` comments in TOML, and strips comments/trailing commas in `deno.jsonc`.
- `forge upgrade` preserves step scope across nested YAML lists under `with:`, checks tool versions on SHA-pinned actions, and no longer suggests `forge add ci` on `generic` projects.

## [0.4.1] - 2026-11-30

### Changed

- When `forge new` or `forge init` skips `git init` because the folder is already inside a git repository,
  it now says which repository it found (for example `...inside the git repository at /home/me`).

## [0.4.0] - 2026-11-19

### Added

- `bun` project type: Bun + TypeScript, `bun:test`, built-in `bun check`, `bun build --compile`, Dockerfile.
- `java` project type: Java 25 + Maven, JUnit 6, runnable jar, Dockerfile (non-root JRE image); the package
  comes from the module path (`github.com/<user>/…` → `io.github.<user>`), else `com.example`.
- Homebrew: releases publish a cask to this repository
  (`brew tap DanielTso/forge https://github.com/DanielTso/forge && brew install --cask DanielTso/forge/forge`).
- `forge upgrade` also handles tool versions inside a step's `with:` block: `gleam-version` is updated within
  the same major version; Zig, Erlang/OTP and Java versions are reported as advice, not changed.

### Fixed

- `forge add` detects a new Bun project (before `bun install` creates `bun.lock`) from `package.json`'s
  `packageManager` or a `@types/bun` dependency, instead of treating it as TypeScript.

## [0.3.0] - 2026-11-19

### Added

- `forge upgrade`: updates an existing project's GitHub Actions pins (`uses: owner/action@vN`) to the
  versions forge's templates use, changing only the version text. It never downgrades, leaves SHA and
  branch pins and unknown actions alone, supports `--dry-run`, and suggests `forge add dependabot` / `ci`
  when missing. A test guarantees freshly generated projects never need an upgrade.

## [0.2.1] - 2026-11-19

### Changed

- `forge add` / `forge init` detection: a repo with both `package.json` and `tsconfig.json` is now
  detected as `typescript` (it was `node` before 0.2.0), so `forge add` writes TypeScript-aware files there.

### Fixed

- A Python project that also has a TypeScript or Deno frontend was detected as `typescript`/`deno` in 0.2.0;
  Python is detected first again, as in 0.1.x.
- Scoped package names (`@me/tool`) in `package.json` and `deno.json` now give the project name `tool`,
  and Deno projects get their name from `deno.json`.
- Zig packages named in quoted form (`.name = .@"my-lib"`) are detected with their full name.
- README: `dockerfile` is unavailable for `go-lib`, `gleam`, `zig` and `generic`, not only libraries.

## [0.2.0] - 2026-11-19

### Added

- Four new project types: `typescript` (strict TypeScript on Node, pinned to 6.x so language servers work,
  node:test, typescript-eslint), `deno` (built-in fmt/lint/check/test), `gleam` (Erlang VM, gleeunit) and
  `zig` (0.17, executable + library module, generated package fingerprint).
- `forge add` detects these projects (`tsconfig.json`, `deno.json`, `gleam.toml`, `build.zig`); `dockerfile`
  is available for `typescript` and `deno`.
- forge's CI installs Python tools, Deno, Gleam/Erlang and Zig so every template is exercised on each push.

## [0.1.3] - 2026-11-19

### Added

- Generated projects include `.github/dependabot.yml` (language ecosystem + GitHub Actions,
  weekly); `forge add dependabot` adds it to existing projects.

### Changed

- Generated CI workflows use current action versions: checkout v7, setup-go v7, setup-node v7,
  setup-python v7, golangci-lint-action v9.

### Fixed

- Generated `package.json` had its `"license"` line mis-indented (template whitespace trimming).

## [0.1.2] - 2026-11-18

### Changed

- `forge --version` omits the commit when it is unknown (e.g. `go install` builds now print
  `forge v0.1.1` instead of `forge v0.1.1 (none)`), and marks local builds with uncommitted
  changes as `-dirty`.

## [0.1.1] - 2026-11-18

### Fixed

- `forge --version` showed `dev (none)` when installed with `go install`; it now reports the
  module version from Go's embedded build info (and the commit, for local builds).

## [0.1.0] - 2026-11-18

### Added

- `forge new`, `forge init`, `forge add` and `forge list` commands.
- Project types: `go-cli`, `go-service`, `go-lib`, `python`, `node`, `rust`, `generic`.
- Components for `forge add`: ci, dockerfile, license, gitignore, editorconfig, changelog,
  contributing, github, docs, makefile, lint.
- Interactive prompts for a bare `forge new` / `forge init`.
- MIT, Apache-2.0 and BSD-3-Clause licenses.
- Go Dockerfile accepts `VERSION` / `COMMIT` build args and stamps them into the binary;
  the go-service `make docker` target passes them.
- `make test-docker`: opt-in test that builds and runs every generated Dockerfile and checks
  the image does not run as root.
- Integration tests run each generated project's own toolchain (golangci-lint; ruff, mypy and
  pytest; node --test; cargo fmt, clippy and test).

[Unreleased]: https://github.com/DanielTso/forge/compare/v0.22.0...HEAD
[0.22.0]: https://github.com/DanielTso/forge/compare/v0.21.0...v0.22.0
[0.21.0]: https://github.com/DanielTso/forge/compare/v0.20.2...v0.21.0
[0.20.2]: https://github.com/DanielTso/forge/compare/v0.20.1...v0.20.2
[0.20.1]: https://github.com/DanielTso/forge/compare/v0.20.0...v0.20.1
[0.20.0]: https://github.com/DanielTso/forge/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/DanielTso/forge/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/DanielTso/forge/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/DanielTso/forge/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/DanielTso/forge/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/DanielTso/forge/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/DanielTso/forge/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/DanielTso/forge/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/DanielTso/forge/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/DanielTso/forge/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/DanielTso/forge/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/DanielTso/forge/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/DanielTso/forge/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/DanielTso/forge/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/DanielTso/forge/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/DanielTso/forge/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/DanielTso/forge/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/DanielTso/forge/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/DanielTso/forge/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/DanielTso/forge/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/DanielTso/forge/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/DanielTso/forge/compare/v0.1.3...v0.2.0
[0.1.3]: https://github.com/DanielTso/forge/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/DanielTso/forge/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/DanielTso/forge/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/DanielTso/forge/releases/tag/v0.1.0
