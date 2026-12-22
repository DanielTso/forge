# forge

[![CI](https://github.com/DanielTso/forge/actions/workflows/ci.yml/badge.svg)](https://github.com/DanielTso/forge/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/DanielTso/forge)](https://github.com/DanielTso/forge/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/DanielTso/forge.svg)](https://pkg.go.dev/github.com/DanielTso/forge)

`forge` scaffolds new projects using industry-standard structure — README, LICENSE, `.gitignore`,
`.editorconfig`, CHANGELOG, CONTRIBUTING, `docs/`, CI workflows, a Makefile and starter code with tests —
so every project starts from the same solid baseline. Go, Python, Node, TypeScript, Deno, Bun, Java, Rust, Gleam, Zig, Shell, Elixir, C#, C++, Ruby, PHP, Kotlin, Swift, Haskell, OCaml, Nim, Odin, Lua and OpenTofu, plus web apps (Next.js, Django, FastAPI, Go with htmx, Node.js).

**📖 [Read the wiki](https://github.com/DanielTso/forge/wiki)**: [Quick Start](https://github.com/DanielTso/forge/wiki/Quick-Start) · [Project Types](https://github.com/DanielTso/forge/wiki/Project-Types) · [Using forge with AI](https://github.com/DanielTso/forge/wiki/Using-forge-with-AI) · [Troubleshooting](https://github.com/DanielTso/forge/wiki/Troubleshooting-and-FAQ)

## Quick look

![forge CLI demo](docs/demo.gif)

*Recorded from [`docs/demo.tape`](docs/demo.tape) with [VHS](https://github.com/charmbracelet/vhs).*

### On your OS

Each reel installs forge with that OS's package manager, then runs `forge --version`, `forge new`, `go run` and
`go test`.

<details>
<summary>Windows (PowerShell)</summary>

![forge on Windows](docs/demo/windows.gif)

Installs with Scoop.

</details>

<details>
<summary>macOS (zsh)</summary>

![forge on macOS](docs/demo/macos.gif)

Installs with Homebrew.

</details>

<details>
<summary>Linux (bash)</summary>

![forge on Linux](docs/demo/linux.gif)

Installs the `.deb` with apt.

</details>

GitHub's runners record these with [`.github/workflows/demo.yml`](.github/workflows/demo.yml). Start it from the
Actions tab or run `gh workflow run demo.yml`.

```console
$ forge new todo-app -m github.com/you/todo-app
Created go-cli project "todo-app" in ./todo-app
  ...
Initialized a git repository (branch: main).

$ cd todo-app && tree
.
├── .github/              # CI workflow, issue + PR templates
├── cmd/todo-app/main.go  # entry point
├── docs/                 # README + architecture notes
├── internal/app/         # your code, with a passing test
├── .editorconfig  .gitignore  .golangci.yml
├── CHANGELOG.md  CONTRIBUTING.md  LICENSE  README.md
├── Makefile              # make help | test | run | lint | check
└── go.mod

$ make test
ok  	github.com/you/todo-app/internal/app	coverage: 100.0% of statements

$ forge add dockerfile    # add pieces later; never overwrites existing files
Added dockerfile to this go-cli project:
  .dockerignore
  Dockerfile
```

Every generated project is tested in CI with its own toolchain via `make test` (golangci-lint; ruff, mypy, pytest;
eslint and `node --test`; cargo fmt, clippy, test; plus TypeScript, Deno, Bun, Java, Gleam, Zig, Shell, Elixir, C#, C++, plus Ruby (`bundle exec rake test`, RuboCop), PHP (PHPUnit, PHPStan), Kotlin (`gradle check`, ktlint), Swift (`swift test`, `swift format`), Haskell (cabal, hspec, HLint, Ormolu), OCaml (dune, alcotest, ocamlformat, `opam lint`), Nim (`nimble test`, `nim check --styleCheck:error`, nimpretty), Odin (`odin test`, `odin check -vet -strict-style`, odinfmt), Lua (busted, luacheck, StyLua, `luarocks make`) and OpenTofu (`tofu test`, `tofu validate`)), and
`make test-docker` builds and runs every generated Dockerfile locally.

## Install

| You use | Install with |
| --- | --- |
| Debian, Ubuntu, Linux Mint, Pop!_OS | the [`.deb` package](#debian-ubuntu-and-derivatives) |
| Fedora, RHEL, Rocky, AlmaLinux, openSUSE | the [`.rpm` package](#fedora-rhel-and-opensuse) |
| Alpine | the [`.apk` package](#alpine) |
| Any Linux, without root | the [prebuilt binary in `~/.local/bin`](#any-linux-without-root) |
| macOS (or Linux with Homebrew) | [Homebrew](#macos-homebrew) |
| Windows | [Scoop](#windows-scoop) |
| Go 1.27+ | `go install github.com/DanielTso/forge@latest` |
| Docker | the [container image](#docker) |

The Linux packages exist for amd64 and arm64 (the commands below pick the right one), put `forge` in `/usr/bin`, and
install bash, zsh and fish completions. Each recipe checks the download against the release's `checksums.txt`, and
every step runs only if the one before it worked, so nothing is installed from a corrupted or tampered download.

### Debian, Ubuntu and derivatives

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
F=forge_linux_$(dpkg --print-architecture).deb    # amd64 or arm64
curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" &&
  grep " $F\$" checksums.txt | sha256sum -c - &&
  sudo apt install -y "./$F"
```

### Fedora, RHEL and openSUSE

The `.rpm` is signed; the first command trusts forge's signing key (once). The install only runs if `rpm -K` reports
`signatures OK` (older rpm versions, as on RHEL 9, would otherwise also pass a package that has no signature).

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
F=forge_linux_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/').rpm
sudo rpm --import https://raw.githubusercontent.com/DanielTso/forge/main/keys/forge-packages.asc
curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" &&
  grep " $F\$" checksums.txt | sha256sum -c - &&
  rpm -K "$F" | grep "signatures OK" && sudo rpm -Uvh "$F"
```

### Alpine

Run as root. The `.apk` is signed; the first command trusts forge's signing key (once), so `apk` verifies it.

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
F=forge_linux_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/').apk
wget -qO /etc/apk/keys/forge-packages.rsa.pub https://raw.githubusercontent.com/DanielTso/forge/main/keys/forge-packages.rsa.pub
wget -qO "$F" "$U/$F" && wget -qO checksums.txt "$U/checksums.txt" &&
  grep " $F\$" checksums.txt | sha256sum -c - &&
  apk add "./$F"
```

See [keys/README.md](keys/README.md) for the key fingerprints.

### Any Linux, without root

Puts the prebuilt binary in `~/.local/bin` (no `sudo`, works on any distribution):

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
V=$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/DanielTso/forge/releases/latest); V=${V##*/v}
F=forge_${V}_linux_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/').tar.gz
curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" &&
  grep " $F\$" checksums.txt | sha256sum -c - &&
  mkdir -p ~/.local/bin && tar -xzf "$F" -C ~/.local/bin forge &&
  ~/.local/bin/forge --version
```

Then check that `command -v forge` prints the new `~/.local/bin/forge`. If it prints nothing (or an older copy
elsewhere), put the folder first on your `PATH` by adding `export PATH="$HOME/.local/bin:$PATH"` to `~/.bashrc`
(bash) or `~/.zshrc` (zsh), and open a new terminal. The archive also holds
`completions/` for bash, zsh and fish (see [Shell completion](#shell-completion)).

### macOS: Homebrew

```sh
brew tap DanielTso/forge https://github.com/DanielTso/forge
brew install --cask DanielTso/forge/forge
```

Use the full name `DanielTso/forge/forge`: Homebrew's own `forge` is an unrelated program. This also works with
Homebrew on Linux.

Homebrew 7 asks once before it loads a cask from a tap outside Homebrew: press `y`. In a script or CI job, where
there is no one to answer and the install would stop, trust the cask first:

```sh
brew trust --cask DanielTso/forge/forge
```

### Windows: Scoop

```powershell
scoop bucket add forge https://github.com/DanielTso/forge
scoop install forge/forge
```

Or download `forge_<version>_windows_amd64.zip` (or `arm64`) from the
[latest release](https://github.com/DanielTso/forge/releases/latest), unzip it, and put `forge.exe` on your `PATH`.

### Go

```sh
go install github.com/DanielTso/forge@latest
```

This puts `forge` in `~/go/bin` (Windows: `%USERPROFILE%\go\bin`); add that folder to your `PATH` if needed.

### Docker

No local install needed; the current folder is mounted so the project lands in it:

```sh
docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/work" -w /work ghcr.io/danieltso/forge new my-app -t python
```

### Shell completion

```sh
forge completion bash > ~/.local/share/bash-completion/completions/forge   # bash
forge completion zsh  > "${fpath[1]}/_forge"                               # zsh
forge completion fish > ~/.config/fish/completions/forge.fish              # fish
```

## Usage

```sh
forge list                                   # project types and licenses
forge new                                    # interactive: asks for each option
forge new --guide                            # beginner wizard: picks a type from what you are building
forge new my-tool                            # Go CLI in ./my-tool (default type)
forge new my-api -t go-service -m github.com/me/my-api
forge new my-site -t node-web                # web app: HTML/CSS/JS frontend + Node backend
forge new my-shop -t nextjs                  # Next.js app (React, TypeScript, API route handlers)
forge new my-api -t fastapi                  # FastAPI web API with interactive docs at /docs
forge new my-site -t django                  # Django web app (pages, admin, JSON API)
forge new my-site -t go-web                  # Go web app: server-rendered pages + htmx, one binary
forge new my-app -t python                   # also: typescript, deno, bun, java, node, rust, gleam, zig, shell, elixir, csharp, cpp, ruby, php, kotlin, swift, haskell, ocaml, nim, odin, lua, opentofu, go-lib, generic
forge new my-lib -t go-lib -l Apache-2.0 --dry-run   # preview only
mkdir notes && cd notes && forge init -t generic     # scaffold in the current directory
forge add                                    # list components
forge add ci dockerfile                      # add pieces to an existing project
forge upgrade --dry-run                      # update GitHub Actions and Dockerfile base image versions
forge doctor                                 # audit missing components and outdated versions
forge check --all                            # list every structure problem (new ones fail, old ones never block)
forge mcp                                    # run as a stdio MCP server for AI coding assistants
```

### Interactive mode

A bare `forge new` or `forge init` in a terminal prompts for the project name, type, description,
Go, Java, Kotlin or PHP module (Go, Java, Kotlin and PHP types), author and license, offering sensible defaults (Enter accepts them).

- `-i, --interactive` prompts for every value you did **not** give as a flag (works with piped input too).
- `-y, --yes` never prompts; flags and defaults only (use in scripts).
- Passing any value flag (`-t`, `-m`, `-d`, `-a`, `-l`, ...) or a project name skips bare-invocation prompting.

### Flags for `new` / `init`

| Flag | Meaning |
| --- | --- |
| `-t, --type` | `go-cli` (default), `go-service`, `go-lib`, `python`, `node`, `typescript`, `deno`, `bun`, `java`, `rust`, `gleam`, `zig`, `shell`, `elixir`, `csharp`, `cpp`, `ruby`, `php`, `kotlin`, `swift`, `opentofu`, `node-web`, `nextjs`, `fastapi`, `django`, `go-web`, `lua`, `haskell`, `ocaml`, `nim`, `odin`, `generic` |
| `-m, --module` | Go, Java, Kotlin or PHP module path (default: project name); Java and Kotlin derive their package from it (`io.github.<user>`), PHP its namespace |
| `-d, --description` | one-line description |
| `-a, --author` | copyright holder (default: `git config user.name`) |
| `-l, --license` | `MIT` (default), `Apache-2.0`, `BSD-3-Clause`, `none` |
| `--go-version` | `go` directive for `go.mod` (default: toolchain forge was built with) |
| `-o, --output` | parent directory (`new` only) |
| `--name` | project name (`init` only; default: directory name) |
| `-i`, `-y` | interactive / never prompt (see above) |
| `--guide` | goal-based beginner wizard + file tour (`new` only) |
| `--no-git` | skip `git init` |
| `--force` | overwrite existing files |
| `--dry-run` | print the plan, write nothing |

Existing files are **never** overwritten unless `--force` is given; on any conflict nothing is written. A file where
forge needs a folder (say a file named `docs` when the project needs `docs/README.md`) also stops forge before it writes
anything, with or without `--force`.
When creating a project, forge refuses names that would clash with the language or its tooling: `ruby` (names whose module or gem is a Ruby core constant or a gem the project uses, such as `array`, `kernel`, `bundler`, `minitest`, `rake`, `rubocop`), `kotlin` (a package segment that is a Kotlin keyword, such as `fun` or `object`), `swift` (`Swift`, `Foundation`, `XCTest`, `Testing`, `Dispatch`), `csharp` (`xunit`, `system`, `mscorlib`, `netstandard`), `python`, `fastapi` and `django` (Python keywords such as `class`, standard-library modules such as `json`, `http`, `test`, and names ending in `-`, `.` or `_`), `fastapi` and `django` also any package the app installs (`fastapi`, `pydantic`, `rich`, `django`, `whitenoise`, `gunicorn`, `pytest`, ...), `django` also the built-in apps and project folders (`admin`, `auth`, `sessions`, `staticfiles`, `manage`, `tests`, `docs`, `media`, `venv`), `nextjs` (`next`, `react`, `react-dom` and its other npm dependencies), and `lua` (standard library modules such as `string` or `os`, which `require` would return instead of the project's module, and the rocks busted and luacheck use, such as `busted`, `say`, `penlight`), and `haskell` (a name with a part that has no letter, such as `tool-2`, which Cabal refuses; `Prelude`, `Main`, `Foreign` and `Numeric`; packages GHC ships or hspec uses, such as `base`, `text`, `hspec`, `QuickCheck`), and `ocaml` (standard library modules such as `list` or `string` and `main`, which the library's module would hide; opam packages the project's switch has, such as `dune`, `alcotest`, `fmt`, `ocamlformat`), and `nim` (Nim keywords such as `let` or `proc`, which cannot name a module, and standard library modules such as `strutils`, `os`, `unittest`, compared without underscores as Nim does, and `src`, `tests`, `docs`, which the command would be built over), and `odin` (Odin keywords such as `proc` or `context`, and the names of packages the project loads, such as `fmt`, `os`, `mem`, `testing`, `runtime`: the compiler refuses two packages of one name). `forge add` and `forge doctor` never apply this check.
`git init` is skipped when the target is already inside a repository.

### `forge add`

Adds individual components to the project in the current directory. The language is detected from
`go.mod` (a `cmd/` directory makes it a CLI, otherwise a library), a Django `manage.py` (django, also without a `pyproject.toml`; forge reads which package holds the settings, such as `config/`, so a new Dockerfile serves the right `wsgi` module), `pyproject.toml` (FastAPI when it has `[tool.fastapi]` or a `fastapi` dependency), `deno.json` / `deno.jsonc`,
`bun.lock` / `bunfig.toml`, `pom.xml`, `gleam.toml`, `build.zig`, `package.json` (with `tsconfig.json` for
TypeScript, with `src/server.js` and `public/index.html` for node-web, or with a `next.config.*` or a `next` dependency for nextjs), `Cargo.toml`, `mix.exs`, `*.csproj` / `*.sln` / `*.slnx`, `CMakeLists.txt`, `*.gemspec` (or a `Gemfile` with a `Rakefile`/`config.ru`), `composer.json`, `build.gradle.kts` / `build.gradle` applying the Kotlin plugin, `Package.swift`, a `*.cabal` or `cabal.project` (the name comes from the `name:` field, the command from the first `executable` section), a `dune-project` (the name comes from its `(name ...)` or the `*.opam` file, the command from the first public executable in the top-level or a first-level `dune` file), a `*.nimble` file (the name comes from its file name, the command from `namedBin` or the first `bin` entry, built into `binDir`), `.odin` files in `src/` or the project folder (Odin has no manifest; a `tests/` folder with `.odin` files is the test package, otherwise the tests run from the main package; a package without a `main` proc is a library, so nothing is built or run and no Dockerfile is offered; a top-level `*.tf` file beside them keeps the folder OpenTofu), a `*.rockspec` (or `.luacheckrc` / `.busted`), `.shellcheckrc` or a top-level `*.tf` / `*.tofu` file, so content is tailored (override with `--type`). The project name is read from the
manifest (or `cmd/<name>`), then falls back to the directory name (`--name` overrides).
A `composer.json`, a gemspec, or a `Gemfile` with a `Rakefile` or `config.ru` beats `package.json` (Laravel and Rails apps ship one for frontend tooling), `pom.xml` still wins over Gradle, and a `Gemfile` alone counts as Ruby only when no other manifest matches.

| Component | Adds |
| --- | --- |
| `ci` | GitHub Actions workflow for the language |
| `dockerfile` | multi-stage / slim `Dockerfile` + `.dockerignore` (not for `go-lib`, `gleam`, `zig`, `elixir`, `opentofu` or `generic`) |
| `license` | `LICENSE` (`--license`, `--author`) |
| `gitignore`, `editorconfig` | language-aware `.gitignore`, `.editorconfig` |
| `changelog`, `contributing` | `CHANGELOG.md`, `CONTRIBUTING.md` |
| `github` | issue and PR templates |
| `dependabot` | weekly dependency + GitHub Actions updates |
| `docs` | `docs/` index and architecture page |
| `makefile` | Makefile with `help/test/check/...` targets |
| `lint` | `.golangci.yml`, `rustfmt.toml`, `eslint.config.js`/`.mjs`, `.shellcheckrc`, `.clang-format`, `.rubocop.yml`, `phpstan.dist.neon`, `.swift-format`, `.luacheckrc`, `.stylua.toml` or `.hlint.yaml`, `.ocamlformat` |
| `agents` | `AGENTS.md` guide tailored to the project for AI coding agents, plus a `CLAUDE.md` that imports it (an existing `CLAUDE.md` is kept, also with `--force`) |
| `release` | tag-triggered release workflow: `.github/workflows/release.yml` plus a `.goreleaser.yaml` for `go-cli`, `go-service` and `go-web` (archives and checksums for Linux, macOS and Windows), or a build matrix that uploads archives and checksums for `rust`. Refused for other types, and also with `--force` when a GoReleaser config already exists as `.goreleaser.yml`, `.config/goreleaser.yml` or `.config/goreleaser.yaml`, since GoReleaser would keep reading that one. Push a `v*` tag to run it |
| `check` | structure rules for `forge check`: `.forge/check.json` and a `.github/workflows/forge-check.yml` that fails a PR on new violations |
| `demo` | per-OS demo reels: `docs/demo/{linux,macos,windows}.tape` (Windows/pwsh, macOS/zsh, Linux/bash), a `body.tape` that runs the project's own commands, an `expected` list of strings every reel must show, and a hand-started `.github/workflows/demo.yml` that records the reels with VHS, fails a reel that lacks an expected string, and commits the GIFs. Only for `go-cli` and `rust`. `forge add` prints the lines you add yourself (a README image, `docs/demo/*.txt` in `.gitignore`). Record with `gh workflow run demo.yml` |

Pass `-i, --interactive` to pick from the missing compatible components interactively (accepts comma- or space-separated numbers, `all`, or blank to cancel). All components are validated before anything is written, and `--dry-run` / `--force` behave as above.

### `forge upgrade`

Updates GitHub Actions pins in `.github/workflows/` and `FROM` base image versions in `Dockerfile` to the
versions forge's templates use today (for example `actions/checkout@v4` → `@v7` or `golang:1.22` → `golang:1.27`).
Works on any project, not only ones forge made.

- Only the version on each matched `uses:`, `with:`, or `FROM` line changes; comments, quotes, `--platform`, `AS` stages and everything else stay as written.
- Never downgrades; pins to a commit SHA, `@sha256:` digest, `:latest`, a branch, or mismatched image suffixes are left alone; unknown actions and images are left alone.
- `--dry-run` lists every change with its file and line. Running it twice changes nothing the second time.
- Workflow tool versions inside `with:` are handled too: `gleam-version`, `deno-version`, and `bun-version` are updated within the same major version; Go, Node, Python, Zig, Erlang/OTP, Elixir (`erlef/setup-beam` `elixir-version`), .NET (`actions/setup-dotnet` `dotnet-version`, wildcards like `10.0.x` keep their `.x`), Ruby (`ruby/setup-ruby` `ruby-version`), PHP (`shivammathur/setup-php` `php-version`), Gradle (`gradle/actions/setup-gradle` `gradle-version`), OpenTofu (`opentofu/setup-opentofu` `tofu_version`), Lua (`leafo/gh-actions-lua` `luaVersion`), StyLua (`JohnnyMorganz/stylua-action` `version`), HLint (`haskell-actions/hlint-setup` `version`), Ormolu (`haskell-actions/run-ormolu` `version`), OCaml (`ocaml/setup-ocaml` `ocaml-compiler`), Nim (`jiro4989/setup-nim-action` `nim-version`), and Java versions are reported as advisories (moving to them can need code changes). Odin's `laytan/setup-odin` `release` (a `dev-YYYY-MM` tag, not a version number) is left alone.
- Dockerfile `FROM` base images follow the same rule: `golang`, `denoland/deno`, and `oven/bun` are updated within the same major version; `python`, `node`, `eclipse-temurin`, `maven`, `alpine`, `debian` (including `-slim` and the `bookworm`/`trixie` codenames), `mcr.microsoft.com/dotnet/sdk` and `/runtime`, `ruby` (`-slim`), `php` (`-cli`), `gradle` (the `-jdkNN` part is kept), `swift` (with or without `-slim`) `haskell` (`-slim-bookworm`), `nimlang/nim` and `ocaml/opam` (the distro part, as in `debian-13-ocaml-`, is kept) are reported as advisories. `composer:2` and `rust:1` are floating tags and are not tracked.
- Suggests `forge add dependabot` (and `ci` for non-generic projects) when they're missing. Dependabot then keeps the versions current.

### `forge doctor`

Audits the current project directory without modifying any files:

- Detects the project type, name, module path, and Go version (override with `-t, --type`).
- Lists compatible components that are missing and prints the exact `forge add ...` command to add them.
- Reports outdated GitHub Actions, workflow tool versions, and Dockerfile base images alongside `forge upgrade` and any manual advisories.
- Pass `--json` for machine-readable output.

### `forge mcp`

Runs `forge` as a zero-dependency stdio [Model Context Protocol](https://modelcontextprotocol.io) server, so AI
coding agents can scaffold, audit, and upgrade projects with `forge`'s tested templates instead of improvising
shell commands. Tools: `list_types`, `doctor`, `new_project`, `add_components`, `upgrade`, `check`.

## Keep it clean while you build

`forge check` reads the rules in `.forge/check.json` and fails on new problems only: a file over 1000 lines that grew, code that imports a feature by a side door, or an import you forbade. Each feature folder (like `src/modules/trips`) exposes one entry file (`index.ts`, or `__init__.py` in Python), and code outside the folder should import only that file. By default only the files you changed are checked, and old problems show only with `--all` and never block. Files git ignores are never checked, nor are dependency and build folders such as `node_modules`, `vendor`, `.venv`, `target`, `dist` or `Pods`. `forge add check` adds the rules and a CI workflow, and `forge new` includes both.

In Claude Code, a plugin runs the check after each file edit Claude makes (Edit, Write, MultiEdit), so Claude hears about a new problem while it is small:

```text
/plugin marketplace add DanielTso/forge
/plugin install forge@forge
```

Run `forge check --all` to see what is already over the rules. On Windows the hook runs in Git Bash, so `forge` must be on Git Bash's `PATH`. For a winget install, add `%LOCALAPPDATA%\Microsoft\WinGet\Links` to your Windows user `PATH` (Settings, then "Edit environment variables for your account"), then reopen Git Bash. If forge is not on Git Bash's `PATH`, or is a release older than `forge check`, the hook does nothing and says nothing. The 1000-line rule comes from [pstack](https://github.com/michael-denyer/pstack-claude)'s thermo-nuclear code-quality rubric (MIT, Lauren Tan and Michael Denyer).

## Using forge with AI coding agents

forge works with terminal coding agents in three ways:

1. **The agent runs forge** through `forge mcp`: register it once (table below), then ask for "a FastAPI service
   called orders" and the agent calls `new_project` with the right flags.
2. **The agent understands the project**: `forge add agents` writes an `AGENTS.md` with the project's layout,
   exact build/test/lint commands and conventions, plus a `CLAUDE.md` that imports it (`@AGENTS.md`), because
   Claude Code reads `CLAUDE.md`. An existing `CLAUDE.md` is never overwritten; forge tells you the line to add.
   `forge new` and `forge init` remind you of this command after creating a project (unless it has an `AGENTS.md`).
3. **The agent knows forge's flags**: [`skills/forge/`](skills/forge/SKILL.md) is an Agent Skill.

| Agent | Register forge's MCP server | Reads `AGENTS.md` |
| --- | --- | --- |
| Claude Code | `claude mcp add --scope project forge -- forge mcp` (writes `.mcp.json`; `--scope user` for all projects) | through the generated `CLAUDE.md` |
| OpenAI Codex CLI | `codex mcp add forge -- forge mcp` | yes |
| OpenCode | `opencode mcp add forge -- forge mcp` (`--global` for all projects) | yes |
| Google Antigravity | `agy mcp add forge -- forge mcp` | yes |
| Gemini CLI | `gemini mcp add forge forge mcp` (`-s user` for all projects) | after adding `"context": {"fileName": ["AGENTS.md", "GEMINI.md"]}` to `.gemini/settings.json` |
| GitHub Copilot CLI | `copilot mcp add forge -- forge mcp` | yes |
| Cursor | the JSON below in `.cursor/mcp.json` (or `~/.cursor/mcp.json`) | yes |

Most agents also accept the server in a config file. In JSON (Claude Code `.mcp.json`, Cursor `.cursor/mcp.json`,
Antigravity `.agents/mcp_config.json`, Gemini CLI `.gemini/settings.json`):

```json
{
  "mcpServers": {
    "forge": { "command": "forge", "args": ["mcp"] }
  }
}
```

In Codex's TOML (`~/.codex/config.toml`, or `.codex/config.toml` in a trusted project):

```toml
[mcp_servers.forge]
command = "forge"
args = ["mcp"]
```

To install the skill in a project, copy or symlink `skills/forge/` to `.agents/skills/forge` (read by Codex,
OpenCode, Antigravity, Gemini CLI, Copilot CLI and Cursor) or `.claude/skills/forge` (Claude Code). For every
project, use the same folders under your home directory (`~/.agents/skills/forge`, `~/.claude/skills/forge`),
except Antigravity, whose global folder is `~/.gemini/config/skills/forge`. It covers non-interactive flags, all 32 project types and 15
components, and how to use `forge mcp`.

## Project types

| Type | Generates |
| --- | --- |
| `go-cli` | `cmd/<name>/`, `internal/app/`, tests, Makefile, golangci config, CI |
| `go-service` | HTTP server with `/healthz`, graceful shutdown, slog, Dockerfile, CI |
| `go-lib` | root package, godoc example, `examples/`, CI |
| `python` | `src/` layout, `pyproject.toml` (hatchling), pytest, ruff, mypy, Makefile, CI |
| `node` | ESM package, `bin/` entry point, `node:test`, ESLint, Makefile, CI |
| `node-web` | web app: plain HTML/CSS/JS frontend in `public/`, zero-dependency `node:http` backend in `src/` (`/healthz`, JSON API under `/api/`, safe static file serving, graceful shutdown), `node:test` HTTP tests, Dockerfile on port 3000, CI |
| `nextjs` | Next.js 16 App Router app: React Server Components plus a Client Component, route handlers (`/api/greeting`, `/healthz`), TypeScript 6, ESLint (`eslint-config-next`), Vitest with jsdom and Testing Library, `make dev`/`build`/`run`, standalone Dockerfile on port 3000, CI on Node 22 and 24 |
| `go-web` | Go web app with only the standard library: pages rendered with `html/template`, interactivity with [htmx](https://htmx.org) 2 (bundled, no JavaScript build step), forms that also work without JavaScript, templates/CSS/htmx embedded in the binary, a strict Content-Security-Policy, `/healthz`, graceful shutdown, `httptest` tests, golangci-lint, distroless Dockerfile on port 8080 |
| `django` | Django 6.1 web app: server-rendered templates, the admin site, a JSON API (`/api/greeting`) and `/healthz`, settings from `DJANGO_*` environment variables (the app refuses to serve with the development secret key), SQLite, WhiteNoise for static files, pytest-django, ruff, strict mypy (django-stubs), `make dev`/`migrate`/`superuser`, Dockerfile (collectstatic, migrate, gunicorn) on port 8000, CI on Python 3.12 and 3.13 checking for missing migrations |
| `fastapi` | FastAPI web API: `src/` layout, typed routes with pydantic models, interactive docs at `/docs`, `[tool.fastapi]` entrypoint for `fastapi dev`/`fastapi run`, pytest with `TestClient`, ruff, strict mypy (pydantic plugin), Dockerfile on port 8000, CI on Python 3.11 and 3.13 |
| `rust` | binary + library crate, integration test, rustfmt, clippy, Makefile, CI |
| `typescript` | strict TypeScript on Node (pinned to 6.x for language-server support), node:test, typescript-eslint, Dockerfile-ready |
| `deno` | Deno + TypeScript using its built-in fmt, lint, type-check and test; `deno compile` to a single binary |
| `gleam` | Gleam on the Erlang VM, gleeunit tests, formatter, CI with setup-beam |
| `zig` | Zig 0.17 executable + library module, `zig build test`, `zig fmt`, valid package fingerprint |
| `bun` | Bun + TypeScript, `bun:test`, built-in `bun check` type-checking, single-binary build |
| `java` | Java 25 with Maven, JUnit 6, runnable jar; package from the module path (`io.github.<user>`) |
| `shell` | Bash CLI in `bin/`, `bats` tests, `shellcheck`, `shfmt`, `.shellcheckrc`, Makefile, CI |
| `elixir` | Elixir Mix project with ExUnit tests, `mix format`, Makefile, CI with `setup-beam` |
| `csharp` | .NET 10 C# project with `xUnit` tests, `dotnet format`, Makefile, CI |
| `cpp` | C++20 CMake project (`CMakePresets.json`), CTest, `.clang-format`, Makefile, CI |
| `ruby` | Ruby 4.0 gem with Bundler, Minitest (`bundle exec rake test`), RuboCop, `exe/<name>` executable, Makefile, CI |
| `php` | PHP Composer package (PSR-4, PHPUnit 13, PHPStan level max; PHP 8.5 in CI, requires 8.4+); namespace from the module path (`github.com/you/x` gives `You\X`, otherwise `App\X`) |
| `kotlin` | Kotlin 2.4 on the JVM with Gradle 9.9 Kotlin DSL, JUnit 6, ktlint (`gradle check`), JDK 25; package from the module path like `java`. No Gradle wrapper is generated: install Gradle or run `gradle wrapper` |
| `swift` | Swift 6.4 package with an executable and a library, swift-testing, `swift-format`; CI runs in the `swift:6.4` container |
| `opentofu` | OpenTofu/Terraform module (`variables.tf` with validation, `main.tf`, `outputs.tf`, `versions.tf`), plan-only `tofu test` suite, `tofu fmt`/`validate`, CI on OpenTofu 1.13; no providers or cloud account needed; `make check TOFU=terraform` runs it with Terraform |
| `lua` | Lua module and command: LuaRocks rockspec (`luarocks make` installs both), busted specs, luacheck, StyLua, Makefile; the code stays portable (luacheck `std = "min"`) and CI tests it on Lua 5.4, 5.5 and LuaJIT; `forge add dockerfile` gives a small Alpine image |
| `haskell` | Haskell library (`src/<Pascal>.hs`) and command (`app/Main.hs`) in one Cabal package (`<name>.cabal`, GHC2021, `-Wall` and `-Wunused-packages`), hspec tests, HLint, Ormolu, `cabal check`, Makefile; CI builds and tests on GHC 9.10, 9.12 and 9.14 and caches the cabal store; `forge add dockerfile` builds with the official `haskell` image and runs on `debian:13-slim` as a non-root user |
| `ocaml` | OCaml library (`lib/<snake>.ml` with its `.mli` interface) and command (`bin/main.ml`) built with dune, an opam file (`<name>.opam`), alcotest tests, ocamlformat, `opam lint`, Makefile; dune's dev profile turns warnings into errors; CI builds and tests on OCaml 4.14, 5.4 and 5.5 and lints with setup-ocaml's lint-fmt and lint-opam; `forge add dockerfile` builds with `ocaml/opam` and runs on `debian:13-slim` as a non-root user |
| `nim` | Nim library and command in one module (`src/<snake>.nim`, the command under `when isMainModule`), a nimble package (`<snake>.nimble`), `std/unittest` tests, `nim check --styleCheck:error`, nimpretty, Makefile; CI builds and tests on Nim 2.2 and 2.4; `forge add dockerfile` builds with `nimlang/nim` and runs on `debian:13-slim` as a non-root user |
| `odin` | Odin command and package in `src/` (`greeting.odin` library code and `main.odin`, one package named after the snake_case name; the command is built to `bin/<name>`), `core:testing` tests in their own `tests/` package, `odin check -vet -strict-style`, odinfmt, Makefile; CI installs the pinned Odin release (`dev-2026-12`) with `laytan/setup-odin`; `forge add dockerfile` builds with clang on `debian:13-slim` from the checksum-verified Odin release and runs as a non-root user |
| `generic` | only the language-agnostic files below |

All types include: `README.md`, `LICENSE`, `CHANGELOG.md`, `CONTRIBUTING.md`, `.gitignore`, `.editorconfig`,
`docs/` (index + architecture), and GitHub issue/PR templates.

## Development

```sh
make check    # fmt, vet, lint (golangci-lint), test
make build
make install  # from a checkout (embeds version info)
make snapshot # build release archives locally with GoReleaser; nothing is published
```

Documentation sources:

- `scripts/wiki/gen-wiki.sh <dir>` regenerates the [wiki](https://github.com/DanielTso/forge/wiki) pages
  from real `forge` output; copy them into a clone of `forge.wiki.git` and push.
- `docs/forge-guide.html` is the source of the beginner's visual guide.

Releases: add the changes to `CHANGELOG.md`, then push a `vX.Y.Z` tag. The Release workflow builds
and publishes archives for 6 OS/arch targets.

Templates live in `internal/scaffold/templates/<set>/`, embedded into the binary with `go:embed`.

- Files ending in `.tmpl` are rendered with `text/template` using `<%` `%>` delimiters
  (so `${{ }}` and Go braces need no escaping); the suffix is stripped. Other files are copied verbatim.
- `__name__`, `__pkg__` (Go package), `__snake__` (Python package / Rust crate / Gleam module) and `__javapath__` (Java package directory) in paths are replaced.
- Files that start with a `#!` line are written executable.
- A project type is a list of template sets applied in order; later sets override earlier files.
- Optional pieces live in `templates/extras/<name>/<lang>/`; `forge add` renders them on demand.
- To add a type, create a template set and register it in `internal/scaffold/types.go`.
- To add a component for `forge add`, register it in `internal/scaffold/components.go`
  (either file patterns matched against a rendered project, or an extras set).

`make test` also generates real projects and runs their toolchains — `go` + `golangci-lint`, `node`,
`ruff` / `mypy` / `pytest`, `cargo fmt` / `clippy` / `test` — skipping any tool that is not installed.
`make test-docker` builds and runs every generated Dockerfile (needs Docker; opt-in because it pulls images).
