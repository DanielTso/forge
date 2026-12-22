"""Builds the forge GitHub wiki pages. Run via scripts/wiki/gen-wiki.sh, which supplies the generated trees."""
import os, subprocess, sys
W, GEN = sys.argv[1], sys.argv[2]
def tree(t): return open(os.path.join(GEN, t + ".tree")).read().rstrip()
def helptext(*args):
    env = dict(os.environ, PATH=os.environ["PATH"] + ":" + os.path.expanduser("~/go/bin"))
    out = subprocess.run(["forge", *args], capture_output=True, text=True, cwd="/tmp", env=env)
    return "\n".join(l.rstrip() for l in (out.stdout + out.stderr).rstrip().splitlines())
P = {}

P["Home"] = """# forge wiki

**forge** builds the skeleton of a new software project in about a second: folder layout, starter code with a passing test, README, LICENSE, CHANGELOG, docs, a Makefile and GitHub CI. Every project starts from the same professional baseline, whether you write the code yourself or an AI writes it for you.

```console
$ forge new todo-app
Created go-cli project "todo-app" in ./todo-app
$ cd todo-app && make test
ok   github.com/you/todo-app/internal/app   coverage: 100.0% of statements
```

## Start here

| If you want to… | Read |
|---|---|
| Install forge | [Installation](Installation) |
| Make your first project in 5 minutes | [Quick Start](Quick-Start) |
| Choose between 32 project types (Go, Go web apps with htmx, Python, FastAPI, Django, TypeScript, Next.js, Node web apps, Deno, Bun, Java, Rust, Gleam, Zig, Shell, Elixir, C#, C++, Ruby, PHP, Kotlin, Swift, Haskell, OCaml, Nim, Odin, Lua, OpenTofu…) | [Project Types](Project-Types) |
| Add CI, Dockerfile, `AGENTS.md` or a license to an existing project | [Adding Components](Adding-Components) |
| Check structure rules (`forge check`) or the Claude Code plugin | [Using forge with AI](Using-forge-with-AI) |
| Audit a project (`forge doctor`) or update CI and Dockerfiles (`forge upgrade`) | [Upgrading Projects](Upgrading-Projects) |
| Build with Claude Code, Codex, OpenCode, Antigravity, Gemini CLI, Copilot or Cursor (`forge mcp`, `AGENTS.md`) | [Using forge with AI](Using-forge-with-AI) |
| Look up a flag | [Command Reference](Command-Reference) |
| Understand what forge will and won't touch | [How forge Keeps You Safe](How-forge-Keeps-You-Safe) |
| Fix a problem | [Troubleshooting and FAQ](Troubleshooting-and-FAQ) |
| Add your own templates or contribute | [Customizing Templates](Customizing-Templates) |

## What you get, every time

- **Starter code with a passing test**, so you have a working baseline before writing anything.
- **A Makefile** with the same commands in every language: `make test`, `make run`, `make check`, `make help`.
- **GitHub CI** that runs your tests and linters on every push.
- **Dependabot**, which opens weekly pull requests to keep dependencies and CI up to date.
- **Docs and housekeeping**: README, LICENSE (MIT, Apache-2.0 or BSD-3-Clause), CHANGELOG, CONTRIBUTING, `.gitignore`, `.editorconfig`, issue and PR templates.

All of this is tested: forge's test suite generates all 32 project types and runs each language's real tools on it (golangci-lint, ruff, mypy, pytest, `node --test`, cargo fmt, clippy, shellcheck, bats, mix test, dotnet test, ctest, `bundle exec rake test`, RuboCop, PHPUnit, PHPStan, `gradle check` (ktlint), `swift test`, `swift format`, busted, luacheck, StyLua, `cabal test` (hspec), HLint, Ormolu, `dune test` (alcotest), ocamlformat, `opam lint`, `nimble test`, nimpretty, `odin test`, odinfmt, `tofu test`, and more). A separate Docker test builds and runs every generated Dockerfile.
"""

P["Installation"] = """# Installation

## Option 1: with Go

If you have [Go](https://go.dev/dl/) 1.27 or newer:

```sh
go install github.com/DanielTso/forge@latest
forge --version
```

`go install` puts the program in `~/go/bin` (Windows: `%USERPROFILE%\\go\\bin`). If your shell says `forge: command not found`, add that folder to your `PATH`, or open a new terminal.

## Option 2: Homebrew (macOS or Linux)

```sh
brew tap DanielTso/forge https://github.com/DanielTso/forge
brew install --cask DanielTso/forge/forge
```

Use the full name `DanielTso/forge/forge`: Homebrew's own `forge` is an unrelated program.

Update later with `brew upgrade --cask DanielTso/forge/forge`.

## Option 3: Scoop (Windows)

```powershell
scoop bucket add forge https://github.com/DanielTso/forge
scoop install forge/forge
```

Update later with `scoop update forge`.

## Option 4: Linux package (.deb, .rpm, .apk)

Each release has packages for amd64 and arm64; the commands below pick the right one. They put `forge` in `/usr/bin` and install bash, zsh and fish completions, so you can skip the shell-completion step below. Each recipe checks the download against `checksums.txt`, and every step runs only if the one before it worked, so nothing is installed from a corrupted or tampered download.

### Debian, Ubuntu, Linux Mint, Pop!_OS

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
F=forge_linux_$(dpkg --print-architecture).deb    # amd64 or arm64
curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" &&
  grep " $F\\$" checksums.txt | sha256sum -c - &&
  sudo apt install -y "./$F"
```

### Fedora, RHEL, Rocky, AlmaLinux, openSUSE

The `.rpm` is signed: the first command trusts forge's signing key (once). The install only runs if `rpm -K` reports `signatures OK` (older rpm versions, as on RHEL 9, would otherwise also pass a package that has no signature).

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
F=forge_linux_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/').rpm
sudo rpm --import https://raw.githubusercontent.com/DanielTso/forge/main/keys/forge-packages.asc
curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" &&
  grep " $F\\$" checksums.txt | sha256sum -c - &&
  rpm -K "$F" | grep "signatures OK" && sudo rpm -Uvh "$F"
```

### Alpine

Run as root. The `.apk` is signed: the first command trusts forge's signing key (once), so `apk` verifies it.

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
F=forge_linux_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/').apk
wget -qO /etc/apk/keys/forge-packages.rsa.pub https://raw.githubusercontent.com/DanielTso/forge/main/keys/forge-packages.rsa.pub
wget -qO "$F" "$U/$F" && wget -qO checksums.txt "$U/checksums.txt" &&
  grep " $F\\$" checksums.txt | sha256sum -c - &&
  apk add "./$F"
```

The key fingerprints are in [keys/README.md](https://github.com/DanielTso/forge/blob/main/keys/README.md).

To update, run the same commands again: `apt install`, `rpm -U` and `apk add` upgrade in place.

### Any Linux, without root

Puts the prebuilt binary in `~/.local/bin` (no `sudo`, any distribution):

```sh
U=https://github.com/DanielTso/forge/releases/latest/download
V=$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/DanielTso/forge/releases/latest); V=${V##*/v}
F=forge_${V}_linux_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/').tar.gz
curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" &&
  grep " $F\\$" checksums.txt | sha256sum -c - &&
  mkdir -p ~/.local/bin && tar -xzf "$F" -C ~/.local/bin forge &&
  ~/.local/bin/forge --version
```

Then check that `command -v forge` prints the new `~/.local/bin/forge`. If it prints nothing (or an older copy elsewhere), put the folder first on your `PATH` by adding `export PATH="$HOME/.local/bin:$PATH"` to `~/.bashrc` (bash) or `~/.zshrc` (zsh), and open a new terminal.

## Option 5: download a ready-made binary (no Go needed)

1. Open the [latest release](https://github.com/DanielTso/forge/releases/latest).
2. Download the file for your system:

   | System | File |
   |---|---|
   | Windows (most PCs) | `forge_<version>_windows_amd64.zip` |
   | Mac with Apple chip (M1–M4) | `forge_<version>_darwin_arm64.tar.gz` |
   | Mac with Intel chip | `forge_<version>_darwin_amd64.tar.gz` |
   | Linux / WSL | `forge_<version>_linux_amd64.tar.gz` |

3. Unpack it and move `forge` (or `forge.exe`) into a folder on your `PATH`, e.g. `~/.local/bin` or `/usr/local/bin`.

To check the download wasn't corrupted, compare it against `checksums.txt` from the same release:

```sh
sha256sum -c --ignore-missing checksums.txt
```

## Option 6: Docker (no local install needed)

Run the multi-arch container image (`ghcr.io/danieltso/forge`, Alpine + `git`, non-root `65534:65534`) directly against your current folder:

```sh
docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/work" -w /work ghcr.io/danieltso/forge new my-app -t python
```

## Shell completion (optional)

Lets you press <kbd>Tab</kbd> to complete commands, project types and licenses.

```sh
forge completion bash > ~/.local/share/bash-completion/completions/forge   # bash
forge completion zsh  > "${fpath[1]}/_forge"                               # zsh
forge completion fish > ~/.config/fish/completions/forge.fish              # fish
```

Open a new terminal, then try `forge new --type <Tab>`.

## Tools for the projects you generate

forge itself needs nothing else. To *run* the projects it creates you need that language's tools:

| Project type | Needs |
|---|---|
| `go-cli`, `go-service`, `go-web`, `go-lib` | Go; optionally [golangci-lint](https://golangci-lint.run) for `make lint` |
| `python` | Python 3.10+ (the Makefile creates a private `.venv`) |
| `fastapi` | Python 3.11+ (the Makefile creates a private `.venv`) |
| `django` | Python 3.12+ (the Makefile creates a private `.venv`) |
| `node`, `node-web` | Node.js 22+ |
| `typescript`, `nextjs` | Node.js 22+ |
| `deno` | [Deno](https://deno.com) 2.x |
| `bun` | [Bun](https://bun.sh) 1.4 |
| `java` | a JDK 25 (e.g. [Temurin](https://adoptium.net)) and [Maven](https://maven.apache.org) |
| `rust` | Rust via [rustup](https://rustup.rs) |
| `gleam` | [Gleam](https://gleam.run) and Erlang/OTP |
| `zig` | [Zig](https://ziglang.org) 0.17.1 |
| `shell` | Bash, [ShellCheck](https://www.shellcheck.net), [shfmt](https://github.com/mvdan/sh), and [bats-core](https://github.com/bats-core/bats-core) |
| `elixir` | [Elixir](https://elixir-lang.org) 1.20+ and Erlang/OTP 28 |
| `csharp` | [.NET 10 SDK](https://dotnet.microsoft.com) |
| `cpp` | C++20 compiler, [CMake](https://cmake.org) (with CTest), and `clang-format` |
| `ruby` | [Ruby](https://www.ruby-lang.org) 3.2+ (CI uses 4.0) and Bundler |
| `php` | [PHP](https://www.php.net) 8.4+ (CI uses 8.5) and [Composer](https://getcomposer.org) |
| `kotlin` | a JDK 25 and [Gradle](https://gradle.org) 9.9 (forge does not generate a Gradle wrapper; install Gradle or run `gradle wrapper`) |
| `swift` | [Swift](https://www.swift.org) 6.4 (includes SwiftPM, swift-testing and `swift-format`) |
| `opentofu` | [OpenTofu](https://opentofu.org) 1.6+ (CI uses 1.13), or Terraform |
| `haskell` | [GHC](https://www.haskell.org/ghc/) 9.10+ and [cabal](https://www.haskell.org/cabal/) (both from [GHCup](https://www.haskell.org/ghcup/)); [HLint](https://github.com/ndmitchell/hlint) and [Ormolu](https://github.com/tweag/ormolu) for `make check` |
| `ocaml` | OCaml 4.14+ and [opam](https://opam.ocaml.org/doc/Install.html) with an active switch (`eval $(opam env)`); `make install` adds dune, alcotest and ocamlformat |
| `nim` | [Nim](https://nim-lang.org/install.html) 2.2+ with nimble (nimpretty comes with Nim) |
| `odin` | The [Odin compiler](https://odin-lang.org/docs/install/) and clang (its linker); `make lint` also needs `odinfmt` from [ols](https://github.com/DanielGavin/ols) |
| `lua` | [Lua](https://www.lua.org) 5.1+ or LuaJIT, [LuaRocks](https://luarocks.org) (`make install` adds busted and luacheck) and [StyLua](https://github.com/JohnnyMorganz/StyLua) |
| Any `Dockerfile` | Docker |

Next: [Quick Start](Quick-Start)
"""

P["Quick-Start"] = """# Quick Start

This walkthrough builds a small to-do app skeleton. Every block of output below was recorded from a real run.

## 1. See what you can make

```console
$ forge list
""" + helptext("list") + """
```

## 2. Preview first (optional)

`--dry-run` shows what would be created without writing anything:

```console
$ forge new todo-app --dry-run
Would create go-cli project "todo-app" in ./todo-app:
  .editorconfig
  .github/ISSUE_TEMPLATE/bug_report.md
  .github/dependabot.yml
  ...
```

## 3. Create it

Run `forge new` with no arguments and answer the questions. Press <kbd>Enter</kbd> to accept the default shown in `[brackets]`.

```console
$ forge new
Let's set up your project (press Enter to accept the default).
Project name: todo-app
Project type:
  1) go-cli      Go command-line application (cmd/, internal/, Makefile, CI)
  2) go-service  Go HTTP service with health check, graceful shutdown, Dockerfile
  ...
Choose [1]: 1
Description: A tiny to-do list app
Go module path [todo-app]: github.com/you/todo-app
Author [Your Name]:
License (Apache-2.0, BSD-3-Clause, MIT, none) [MIT]:

Created go-cli project "todo-app" in ./todo-app
  ...
Initialized a git repository (branch: main).

Next steps:
  cd todo-app
  make test
  make run

Using an AI coding agent (Claude Code, Codex, Gemini CLI, ...)? In the project, run
  forge add agents -t go-cli --name todo-app -m github.com/you/todo-app
for an AGENTS.md (and a CLAUDE.md that imports it) describing its commands and layout.
```

Prefer one line? This does the same with defaults:

```sh
forge new todo-app -d "A tiny to-do list app" -m github.com/you/todo-app
```

Not sure which language or stack to pick? Run `forge new --guide` for a goal-based beginner wizard ("What are you building?" → matching stack → scaffold) followed by a tour of the files it created.

## 4. Look around

```text
""" + tree("go-cli").replace("my-go-cli", "todo-app") + """
```

The file you'll edit first is `internal/app/app.go`. The rest is scaffolding that keeps the project healthy; see [Project Types](Project-Types) for what each file does.

## 5. Run it

```console
$ cd todo-app
$ make test
go test -race -cover ./...
ok   github.com/you/todo-app/internal/app   1.023s   coverage: 100.0% of statements
$ make run
Hello from todo-app!
$ make help        # lists every shortcut
```

## 6. Publish it (optional)

forge already ran `git init`. To put the project on GitHub with the [GitHub CLI](https://cli.github.com):

```sh
git add -A && git commit -m "Initial scaffold from forge"
gh repo create todo-app --public --source . --push
```

The included CI workflow runs your tests on GitHub straight away. You can also run `forge doctor` anytime to check for missing components or outdated CI/Dockerfile versions.

Next: [Adding Components](Adding-Components) · [Using forge with AI](Using-forge-with-AI)
"""

notes = {
 "go-cli": ("A command-line program in Go.", "`internal/app/app.go` is your code; `cmd/<name>/main.go` only wires it up (flags, exit codes, version info). Smallest Docker image: about 3.6 MB.", "make test · make run · make build · make lint · make check"),
 "go-web": ("A web app in Go: pages rendered on the server, made interactive with htmx.", "`internal/web/web.go` registers the routes: `/` renders the whole page from `internal/web/templates/index.html` (`html/template` escapes what it inserts), `/greeting` renders just an HTML fragment, and htmx (bundled in `internal/web/static/`, no JavaScript build step) fetches that fragment when the form is sent and swaps it into the page. Without JavaScript the same form loads the whole page, so it still works. Templates, CSS and htmx are embedded in the binary; a strict Content-Security-Policy allows scripts and styles only from the app. Logic without HTTP lives in `internal/greeting/`. Tests use `httptest`. The distroless Dockerfile serves on port 8080 as a non-root user. `make run`, then open http://localhost:8080.", "make test · make run · make lint · make check · make docker"),
 "go-service": ("An HTTP API / web service in Go.", "`internal/server/server.go` holds the routes; `GET /healthz` returns `{\"status\":\"ok\"}`. The server logs JSON, reads `ADDR` (default `:8080`) and shuts down cleanly on Ctrl-C or SIGTERM. Includes a Dockerfile that builds a non-root image of about 9 MB.", "make test · make run · make docker · make check"),
 "go-lib": ("A reusable Go package for other programs to import.", "The package lives at the project root; `example_test.go` doubles as documentation on pkg.go.dev, and `examples/basic` is a runnable demo.", "make test · make lint · make check"),
 "python": ("A Python package with a command-line entry point.", "Code lives in `src/<name>/` (the *src layout*, which makes tests run against the installed package). Tests use pytest, style uses ruff, types use mypy (strict). Run `make install` first; it creates a private `.venv`.", "make install · make test · make run · make check"),
 "fastapi": ("A Python web API with FastAPI.", "`src/<name>/main.py` holds the FastAPI `app`: each route has typed parameters and returns a pydantic model, so FastAPI validates requests and publishes interactive docs at `/docs`. Logic without HTTP lives in `greeting.py`. `tests/test_api.py` calls the app through `TestClient` (no server needed). `[tool.fastapi]` in `pyproject.toml` tells `fastapi dev` and `fastapi run` where the app is. ruff and strict mypy (with the pydantic plugin) check the code. The Dockerfile serves it on port 8000 as `nobody`. Run `make install`, then `make dev` and open http://localhost:8000/docs.", "make install · make dev · make test · make check · make run · make docker"),
 "django": ("A Django web app: server-rendered pages, the admin site and a JSON API.", "`manage.py` is Django's command-line tool. `<name>/settings.py` reads what differs in production from `DJANGO_*` environment variables (secret key, debug, allowed hosts); `urls.py` maps `/`, `/api/greeting`, `/healthz` and `/admin/` to the views in `views.py`, and the page is a template in `<name>/templates/`. Logic without HTTP lives in `greeting.py`. WhiteNoise serves the CSS in `<name>/static/`. `tests/test_app.py` uses pytest-django's test client; ruff and strict mypy (django-stubs) check the code, and `make check` also runs Django's system check and fails on missing migrations. The Dockerfile collects static files, migrates the SQLite database and serves with gunicorn on port 8000 as `nobody`; it needs `DJANGO_SECRET_KEY`. Run `make install`, then `make dev` and open http://localhost:8000 (`make superuser` creates an admin login).", "make install · make dev · make test · make check · make migrations · make migrate · make superuser · make docker"),
 "node-web": ("A web app: HTML/CSS/JS frontend plus a Node.js backend.", "`public/` holds the page the browser loads (`index.html`, `css/styles.css`, `js/app.js`, no build step). `src/server.js` is a zero-dependency `node:http` server that serves `public/`, answers `/healthz` and a JSON API under `/api/`, refuses paths that leave `public/`, and shuts down cleanly. Logic without HTTP lives in `src/lib/`. `test/server.test.js` starts the real server and checks the page, the API and the path-traversal guard. A Dockerfile (port 3000, non-root) is included. `make run`, then open http://localhost:3000.", "make install · make run · make dev · make test · make check · make docker"),
 "nextjs": ("A Next.js web app: React pages plus API routes, in TypeScript.", "`app/` is the App Router: `layout.tsx` and `page.tsx` are React Server Components rendered on the server, `greeter.tsx` is a Client Component (`\"use client\"`) with the interactive form, and `app/api/greeting/route.ts` and `app/healthz/route.ts` are route handlers that answer JSON. Logic without React lives in `lib/`. `tests/` runs Vitest with jsdom and Testing Library. ESLint uses Next.js's rules, `make typecheck` runs `next typegen` then `tsc`, and TypeScript is pinned to 6.x for language-server support. The Dockerfile builds Next's standalone server (port 3000, non-root). Run `make install`, then `make dev` and open http://localhost:3000.", "make install · make dev · make check · make build · make run · make docker"),
 "node": ("A Node.js command-line tool or library (ES modules).", "`src/index.js` is the library, `bin/<name>.js` the command. Tests use Node's built-in runner, so `npm test` works with no downloads; ESLint checks style after `npm install`.", "make install · make test · make lint · make run"),
 "rust": ("A Rust program with its logic in a library crate.", "`src/lib.rs` holds the logic (easy to unit-test); `src/main.rs` is a thin binary; `tests/cli.rs` runs the real compiled program. `make check` runs rustfmt, clippy (warnings are errors) and the tests.", "make test · make run · make check"),
 "typescript": ("TypeScript on Node.js, for CLIs, APIs and libraries.", "`src/` holds the code and `test/` the tests; `tsc` compiles both into `dist/` and Node's built-in test runner runs them. Strict compiler settings catch mistakes early, and ESLint uses typescript-eslint. TypeScript is pinned to 6.x because TypeScript 7 removed `tsserver`, which code-intelligence tools (including Claude's language server) still need. Run `make install` first.", "make install · make test · make check · make run"),
 "deno": ("TypeScript with Deno, the all-in-one runtime.", "No config to maintain: Deno has its own formatter, linter, type checker and test runner (`make check` runs all four). `main.ts` is the entry point and `src/` holds the code, with `*_test.ts` files beside it. `make build` compiles a single standalone binary.", "make run · make test · make check · make build"),
 "bun": ("TypeScript with Bun, the fast all-in-one runtime.", "Bun runs TypeScript directly, so there is no build step: `src/cli.ts` is the program and `src/index.ts` the library, with `bun:test` tests beside them. Type-checking is built in (`bun check`), and `make build` compiles a single standalone binary. The Bun version is pinned in `package.json` (`packageManager`), which CI installs.", "make install · make test · make check · make run · make build"),
 "java": ("Java 25 with Maven.", "`App.java` holds the program and JUnit 6 tests live under `src/test/java`. `make run` builds a runnable jar. The Java package comes from the module path: `-m github.com/<user>/<repo>` gives `io.github.<user>.<name>`, otherwise `com.example.<name>`.", "make test · make check · make run"),
 "gleam": ("Gleam, a friendly type-safe language that runs on the Erlang VM.", "`src/<name>.gleam` holds the code, and tests in `test/` use gleeunit (public functions ending in `_test`). The formatter is part of the compiler, and dependencies come from Hex. Needs Gleam and Erlang/OTP installed.", "make run · make test · make check"),
 "zig": ("Zig, a fast systems language and a modern alternative to C.", "`src/root.zig` is the library (with its tests inline) and `src/main.zig` is the program. `build.zig` defines `zig build`, `zig build run` and `zig build test`. `build.zig.zon` holds the package name and a generated fingerprint that Zig requires. Targets Zig 0.17.1; Zig is pre-1.0, so expect template updates as it changes.", "make run · make test · make check · make build"),
 "shell": ("A POSIX/Bash command-line script with tests and linting.", "`bin/<name>` is the CLI script (strict mode with `set -euo pipefail` applies only when it is executed, so tests can source it); `tests/<name>.bats` runs automated Bats tests. `make lint` runs ShellCheck and `shfmt -d`.", "make run · make test · make lint · make fmt · make check"),
 "elixir": ("An Elixir Mix project with ExUnit tests.", "`lib/<snake>.ex` defines the `<Pascal>` module and `test/<snake>_test.exs` runs ExUnit tests. `mix format` checks formatting, and CI runs via `erlef/setup-beam`.", "make run · make test · make fmt · make check"),
 "csharp": ("A .NET 10 C# project with xUnit tests.", "`src/<Pascal>/` holds `Program.cs` and `Greeter.cs`, `tests/<Pascal>.Tests/` runs xUnit tests, and `<Pascal>.slnx` ties the solution together. Includes NuGet Dependabot; `make check` runs `dotnet format --verify-no-changes` and then the tests.", "make build · make run · make test · make fmt · make check"),
 "cpp": ("A C++20 CMake project with CTest and clang-format.", "`include/<snake>/greeter.hpp` and `src/` hold the library and executable, `tests/greeter_test.cpp` runs via CTest, and `CMakePresets.json` configures the `default` (Debug) preset. `make check` verifies formatting with `clang-format` and then runs the tests.", "make build · make run · make test · make fmt · make check"),
 "ruby": ("A Ruby gem with Bundler, Minitest and RuboCop.", "`lib/<snake>.rb` defines the `<Pascal>` module, `exe/<name>` is the command, and `test/<snake>_test.rb` runs Minitest through `bundle exec rake test`. RuboCop (`.rubocop.yml`) checks style. Targets Ruby 4.0 (the gemspec allows 3.2+). Run `make install` first. Names that clash with Ruby core or its tooling (`array`, `kernel`, `bundler`, `minitest`, `rake`, `rubocop`) are refused when creating a project.", "make install · make run · make test · make lint · make fmt · make check"),
 "php": ("A PHP Composer package with PHPUnit and PHPStan.", "`src/Greeter.php` is the library (PSR-4 autoloaded), `bin/<name>` is the command, and `tests/GreeterTest.php` runs PHPUnit 13. PHPStan runs at level max, and `composer validate --strict` checks `composer.json`. CI uses PHP 8.5; the package requires 8.4 or newer. The namespace is `<Vendor>\\<Pascal>`: the vendor comes from a `github.com` module path (`-m github.com/you/x` gives `You\\X`), otherwise it is `App`. Run `make install` first.", "make install · make run · make test · make lint · make check"),
 "kotlin": ("A Kotlin/JVM app with Gradle Kotlin DSL, JUnit and ktlint.", "`src/main/kotlin/<package>/App.kt` holds the code and `src/test/kotlin/<package>/AppTest.kt` the JUnit 6 tests. `build.gradle.kts` uses Kotlin 2.4 on JDK 25 with the `application` plugin and ktlint, and `make check` runs `gradle check`. forge does not generate a Gradle wrapper (Gradle 9.9 must be installed, or run `gradle wrapper`). The package comes from the module path like `java`: `-m github.com/<user>/<repo>` gives `io.github.<user>.<name>`, otherwise `com.example.<name>`. Package segments that are Kotlin keywords (`fun`, `object`, …) are refused when creating a project.", "make build · make run · make test · make fmt · make lint · make check"),
 "swift": ("A Swift package with an executable, a library, swift-testing and swift-format.", "`Sources/<Pascal>/` is the library, `Sources/<Pascal>CLI/main.swift` the executable, and `Tests/<Pascal>Tests/` runs swift-testing. `.swift-format` configures the formatter, and `make lint` fails on any warning. Targets Swift 6.4; CI runs inside the `swift:6.4` container. Module names that clash with the toolchain (`Swift`, `Foundation`, `XCTest`, `Testing`, `Dispatch`) are refused when creating a project.", "make build · make run · make test · make fmt · make lint · make check"),
 "opentofu": ("An OpenTofu/Terraform module with tofu test.", "`variables.tf` declares the inputs (with validation), `main.tf` holds the logic, `outputs.tf` the outputs and `versions.tf` the required OpenTofu version. `tests/greeting.tftest.hcl` runs plan-only `tofu test` checks, so no providers or cloud account are needed. `make check` runs `tofu fmt -check`, `tofu validate` and the tests. With Terraform instead of OpenTofu, run `make check TOFU=terraform`. Careful: `tofu test` applies (creates real resources for) any run without `command = plan`, so keep test runs plan-only unless you mean it. There is no Dockerfile for this type.", "make init · make fmt · make lint · make test · make check"),
 "lua": ("A Lua module and command, packaged with LuaRocks.", "`src/<snake>.lua` is the module, `bin/<name>.lua` the command, and `spec/` holds the busted specs (`.busted` puts `src/` on the module path). `<name>-dev-1.rockspec` (lowercase, as LuaRocks requires) lists the module, the command and the dependencies, so `luarocks make` installs both. luacheck uses the `min` standard, so the code keeps running on Lua 5.1 through 5.5 and LuaJIT; CI tests 5.4, 5.5 and LuaJIT, and lints on 5.4 (luacheck 1.2 does not run on 5.5 yet; on 5.5 `make install` takes luacheck's development version, which does). StyLua formats the code. `forge add dockerfile` builds the rock on Alpine into a ~10 MB image.", "`make install`, `make test`, `make run`, `make check`, `make rock`"),
 "haskell": ("A Haskell library and command in one Cabal package.", "`src/<Pascal>.hs` is the library module, `app/Main.hs` the command and `test/Main.hs` the hspec tests. `<name>.cabal` (with `.`/`_` turned into `-`, as Cabal requires) describes all three, uses the GHC2021 language edition and turns on `-Wall` and `-Wunused-packages`; `cabal.project` builds the tests too. HLint (CI fails on any hint) and Ormolu check the code, `cabal check` the package description. CI builds and tests on GHC 9.10, 9.12 and 9.14 and caches the cabal store. `forge add dockerfile` builds with the official `haskell` image and runs the binary on `debian:13-slim`.", "`make install`, `make test`, `make run`, `make check`"),
 "ocaml": ("An OCaml library and command built with dune.", "`lib/<snake>.ml` is the library (dune wraps it as module `<Snake>`), `lib/<snake>.mli` its interface, `bin/main.ml` the command and `test/test_<snake>.ml` the alcotest tests. `<name>.opam` (lowercase, with `.` turned into `-`, as opam requires) lists the dependencies; `dune-project` sets the dune version and formats only OCaml code. dune's default dev profile turns warnings into errors, ocamlformat (version in `.ocamlformat`) checks the formatting and `opam lint` the opam file. CI builds and tests on OCaml 4.14, 5.4 and 5.5 and lints with setup-ocaml's lint-fmt and lint-opam. `forge add dockerfile` builds with `ocaml/opam` and runs the binary on `debian:13-slim`.", "`make install`, `make test`, `make run`, `make check`"),
 "nim": ("A Nim library and command in one module, packaged with nimble.", "`src/<snake>.nim` holds the library (exported procs end in `*`) and, under `when isMainModule`, the command; `tests/test_<snake>.nim` has the `std/unittest` tests (`tests/config.nims` puts `src/` on the path) and `<snake>.nimble` describes the package (Nim modules are identifiers, so the package, module and command use the snake_case name). `nim check --styleCheck:error` checks every module and refuses an identifier spelled two ways; nimpretty checks the formatting. CI builds and tests on Nim 2.2 and 2.4. `forge add dockerfile` builds with `nimlang/nim` and runs the binary on `debian:13-slim`.", "`make test`, `make run`, `make check`"),
 "odin": ("An Odin command and its library code in one package.", "`src/greeting.odin` holds the library code and `src/main.odin` the command, one package named after the snake_case name (an Odin package is a folder); the command is built to `bin/<name>`. `tests/greeting_test.odin` is a `core:testing` package of its own that imports `src` as `lib`. `make lint` runs `odin check -vet -strict-style` (an unused import or variable is an error) and compares every file with odinfmt's output. Odin has no package manager and tags a release every month (`dev-YYYY-MM`): CI installs the pinned release with `laytan/setup-odin`. `forge add dockerfile` downloads that release (checksum-verified), builds with clang on `debian:13-slim` and runs the binary as a non-root user.", "`make test`, `make run`, `make check`"),
 "generic": ("Any language, or docs-only projects.", "Only the shared, language-neutral files. Use it for documentation repos, or languages forge has no template for yet.", "(no Makefile)"),
}
pt = ["# Project Types\n\nforge v0.21.0 supports 32 project types. Pick the type with `-t` / `--type` (default `go-cli`), choose from the menu in `forge new`, or run `forge new --guide` to pick by goal.\n\n| Type | Best for |\n|---|---|\n"]
for t,(best,_,_) in notes.items(): pt.append(f"| [`{t}`](#{t}) | {best} |\n")
pt.append("""
## Files every type gets

| File | What it's for |
|---|---|
| `README.md` | The project's front page, with how-to-run instructions for its language |
| `LICENSE` | MIT, Apache-2.0 or BSD-3-Clause (or none), with your name and the year |
| `CHANGELOG.md` | What changed in each version ([Keep a Changelog](https://keepachangelog.com) format) |
| `CONTRIBUTING.md` | How others can help |
| `.gitignore` | Files git should never save: OS junk, secrets (`.env`), and the language's build output |
| `.editorconfig` | Consistent spacing and line endings in any editor |
| `docs/README.md`, `docs/architecture.md` | Documentation index and a map of the code layout |
| `.github/workflows/ci.yml` | GitHub runs your tests and linters on every push and pull request |
| `.github/dependabot.yml` | Weekly pull requests that update dependencies and CI actions |
| `.github/ISSUE_TEMPLATE/`, `pull_request_template.md` | Structured bug reports and PR checklists |

""")
for t,(best,detail,cmds) in notes.items():
    pt.append(f"## {t}\n\n{best} {detail}\n\n```sh\nforge new my-{t} -t {t}\n```\n\n```text\n{tree(t)}\n```\n\n**Common commands:** {cmds}\n\n")
pt.append("To add a Dockerfile to `go-cli`, `python`, `node`, `typescript`, `deno`, `bun`, `java`, `rust`, `shell`, `csharp`, `cpp`, `ruby`, `php`, `kotlin`, `swift`, `haskell`, `ocaml`, `nim`, `odin` or `lua` projects: `forge add dockerfile` (`go-service`, `go-web`, `node-web`, `nextjs`, `fastapi` and `django` already include one). See [Adding Components](Adding-Components).\n")
P["Project-Types"] = "".join(pt)

P["Adding-Components"] = """# Adding Components

`forge add` drops any of 16 individual pieces into a project that **already exists**, whether forge made it or not. Run it from the project folder.

```console
$ forge add
""" + helptext("add") + """
```

## How it tailors the files

forge looks at the folder to work out the language:

| Found | Treated as |
|---|---|
| `go.mod` and a `cmd/` folder (or root `main.go`) | `go-cli` (the project name comes from `cmd/<name>` if there's one, or module base) |
| `go.mod`, no `cmd/` or root `main.go` | `go-lib` |
| `manage.py` that sets `DJANGO_SETTINGS_MODULE` | `django` (name from `[project]` in `pyproject.toml`, else the settings package; forge also reads the settings package, such as `config`, for the Dockerfile) |
| `pyproject.toml` with `[tool.fastapi]` or a `fastapi` dependency | `fastapi` (name read from `[project]`) |
| `pyproject.toml` | `python` (name read from `[project]`) |
| `deno.json` or `deno.jsonc` | `deno` (name read from `"name"`) |
| `bun.lock`, `bun.lockb`, `bunfig.toml`, or `"packageManager": "bun@…"` / `@types/bun` in `package.json` | `bun` (name read from `"name"`) |
| `pom.xml` | `java` (name read from `<artifactId>`) |
| `gleam.toml` | `gleam` (name read from top-level `name`) |
| `build.zig` | `zig` (name read from `build.zig.zon`) |
| `*.gemspec`, or `Gemfile` with a `Rakefile` or `config.ru` | `ruby` (name read from `exe/` or the gemspec; wins over `package.json`) |
| `composer.json` | `php` (name read from `"name"`; wins over `package.json`) |
| `package.json` with a `next.config.*` file or a `next` dependency | `nextjs` (name read from `"name"`) |
| `package.json` and `tsconfig.json` | `typescript` (name read from `"name"`) |
| `package.json` with `src/server.js` and `public/index.html` | `node-web` (name read from `"name"`) |
| `package.json` | `node` (name read from `"name"`) |
| `Cargo.toml` | `rust` (name read from `[package]`) |
| `mix.exs` | `elixir` (app name read from `mix.exs`) |
| `*.csproj`, `*.sln` or `*.slnx` | `csharp` |
| `CMakeLists.txt` | `cpp` (name read from `project(...)`) |
| `build.gradle.kts` or `build.gradle` that applies the Kotlin plugin | `kotlin` (name read from `settings.gradle.kts`; `pom.xml` still wins and means `java`) |
| `Package.swift` | `swift` (name read from the manifest) |
| `Gemfile` alone | `ruby`, only when no other manifest matches (React Native and fastlane repos carry a root `Gemfile` too) |
| a top-level `*.cabal` or `cabal.project` | `haskell`, also beside a `Gemfile`. The name comes from the top-level cabal file's `name:` field (else its file name, else the first package `cabal.project` lists, else the folder name: pass `--name` to choose); the executable from the first `executable` section of the local packages `cabal.project` lists in `packages` and `optional-packages` (default: the top-level `*.cabal` files; remote packages, paths outside the project and entries with four or more `/` are ignored). A library gets no run step and no Dockerfile; `cabal check` runs in each package folder whose name uses only letters, digits, `.`, `_`, `-` and `/` (others are left out), except with `--license none`, which leaves it out |
| `dune-project` | `ocaml`, also beside a `Gemfile`. The name comes from dune-project's top-level `(name ...)`, else the first top-level `*.opam` file, else the folder name; the command from the first public executable (`public_name`, or the first entry of `public_names` that is not `-`; quoted names and indented stanzas count, comments do not; a stanza with `enabled_if` only when no other has a public name) in the top-level `dune` file, then the `dune` files one folder down in name order (at most 64). A library gets no run step and no Dockerfile |
| a top-level `*.nimble` file | `nim`, also beside a `Gemfile`. The name comes from the nimble file's name; the command from `namedBin` (its first output name), else the first `bin` entry, built into `binDir` (a plain folder inside the project; else the project folder). A library gets no run step and no Dockerfile |
| `.odin` files in `src/` (or the project folder) | `odin`, also beside a `Gemfile`. Odin has no manifest: the main package is `src/` (else the project folder), a `tests/` folder with `.odin` files is the test package, otherwise the tests run from the main package; the command is `bin/<folder name>`. Without a `main` proc the package is a library: nothing is built or run and no Dockerfile is offered. A top-level `*.tf` file keeps the folder `opentofu` |
| a top-level `*.rockspec`, `.luacheckrc` or `.busted` | `lua` (name read from the rockspec's file name, spelled like the command in `bin/`); beats a lone `Gemfile`, `CMakeLists.txt` and `.shellcheckrc` |
| `.shellcheckrc` | `shell` |
| a top-level `*.tf` or `*.tofu` file | `opentofu`, only when nothing above matches (`*.tfvars` alone does not count) |
| none of these | `generic` |

So `forge add ci` gives a Python project a workflow that runs ruff, mypy and pytest, and a Rust project one that runs rustfmt, clippy and cargo test. Override detection with `--type`, and the name with `--name`.

## Interactive picker (`forge add -i`)

Run `forge add -i` (or `--interactive`) to pick from the missing compatible components for the current project interactively:

```console
$ forge add -i
  1) dependabot    Dependabot config: weekly dependency and CI action updates
  2) agents        AGENTS.md guide for AI coding agents (+ CLAUDE.md importing it)
Choose components (comma-separated numbers, "all", or blank to cancel): 1,2
```

Accepts comma- or space-separated numbers, `all`, or blank to cancel. (`-i` cannot be combined with explicit component arguments.)

## Examples

```console
$ forge add dockerfile ci --dry-run          # preview
Would add dockerfile, ci to this python project:
  .dockerignore
  Dockerfile
  .github/workflows/ci.yml  (exists: would need --force)

$ forge add dockerfile
Added dockerfile to this python project:
  .dockerignore
  Dockerfile

$ forge add agents                           # tailored AGENTS.md for AI assistants
$ forge add license --license Apache-2.0 --author "Jane Doe"
$ forge add dependabot github                # keep deps current + issue/PR templates
```

## Rules

- **Nothing is overwritten** unless you pass `--force`. If even one file already exists, forge writes nothing and lists the conflicts.
- **All-or-nothing:** a typo in any component name (`forge add docs nope`) aborts before anything is written.
- **Some pieces don't fit some types:** `release` works only for `go-cli`, `go-service`, `go-web` and `rust` (GoReleaser for Go, a build matrix for Rust); `demo` works only for `go-cli` and `rust`; `dockerfile` is refused for `go-lib`, `gleam`, `zig`, `elixir`, `opentofu` and `generic` projects; `ci` and `makefile` need a language (not `generic`); `lint` applies to languages with a separate linter config (`go-*`, `rust`, `node`, `typescript`, `shell`, `cpp`, `ruby`, `php`, `swift`; `kotlin` runs ktlint from Gradle and has no separate file).
"""

P["Upgrading-Projects"] = """# Upgrading Projects

GitHub Actions, workflow runtimes, and Docker base images publish new versions regularly (`actions/checkout@v4` → `@v7`, `golang:1.22` → `golang:1.27`). Old pins keep working for a while, then start printing deprecation warnings or miss security fixes. `forge upgrade` moves an existing project's workflows and `Dockerfile` to the versions forge's templates use today, and `forge doctor` audits the whole project read-only.

```console
$ forge upgrade --dry-run
Would update 3 version(s):
  .github/workflows/ci.yml:18  actions/checkout  v4 -> v7
  .github/workflows/ci.yml:19  actions/setup-python  v5 -> v7
  Dockerfile:2  python  3.11-slim -> 3.13-slim (advisory)

Suggested: forge add dependabot

$ forge upgrade
Updated 2 version(s):
  ...
```

## What it changes, and what it never touches

| Changes | Leaves alone |
|---|---|
| The version after `@` on a `uses:` line, when it's an older major version (`@v4`, `@v5.0.1`) of an action forge's templates use | Everything else in the file: steps, comments, quotes, indentation, `--platform`, `AS` stage names |
| Compatible workflow tool versions (`deno-version`, `bun-version`, `gleam-version`) within the same major version | Pins that are already as new or newer (it never downgrades) |
| Compatible `Dockerfile` `FROM` base images (`golang`, `denoland/deno`, `oven/bun`) within the same major version | Pins to a commit SHA (`@0123abc…`), `@sha256:` digest, `:latest`, a branch, or mismatched image suffixes |
| | Unknown actions and base images, local actions (`./my-action`) |

It works on **any** project with `.github/workflows/` or a `Dockerfile`, whether or not forge made it. Run it twice and the second run reports *Everything in N file(s) is up to date.*

## Tool versions

Some actions take a tool version in their `with:` block (or a strategy `matrix`). `forge upgrade` treats them by how safe the update is:

| Setting | Action | What upgrade does |
|---|---|---|
| `gleam-version` | `erlef/setup-beam` | Updates within the same major version (1.x) |
| `deno-version` | `denoland/setup-deno` | Updates within the same major version |
| `bun-version` | `oven-sh/setup-bun` | Updates within the same major version |
| `go-version` | `actions/setup-go` | Reports the newer version as an advisory only |
| `node-version` | `actions/setup-node` | Reports the newer version as an advisory only |
| `python-version` | `actions/setup-python` | Reports the newer version as an advisory only |
| `otp-version` | `erlef/setup-beam` | Reports the newer version as an advisory only |
| `elixir-version` | `erlef/setup-beam` | Reports the newer version as an advisory only |
| `dotnet-version` | `actions/setup-dotnet` | Reports the newer version as an advisory only (wildcards such as `10.0.x` are understood and keep their `.x`) |
| `version` | `mlugg/setup-zig` | Reports the newer version as an advisory only: Zig's stdlib changes every release |
| `java-version` | `actions/setup-java` | Reports the newer version as an advisory only |
| `ruby-version` | `ruby/setup-ruby` | Reports the newer version as an advisory only |
| `php-version` | `shivammathur/setup-php` | Reports the newer version as an advisory only |
| `gradle-version` | `gradle/actions/setup-gradle` | Reports the newer version as an advisory only |
| `tofu_version` | `opentofu/setup-opentofu` | Reports the newer version as an advisory only (wildcards like `1.13.x` keep their `.x`) |
| `luaVersion` | `leafo/gh-actions-lua` | Reports the newer version as an advisory only (a matrix expression is left alone) |
| `version` | `JohnnyMorganz/stylua-action` | Reports the newer version as an advisory only: a new StyLua can reformat code |
| `version` | `haskell-actions/hlint-setup` | Reports the newer version as an advisory only: a new HLint can add hints |
| `version` | `haskell-actions/run-ormolu` | Reports the newer version as an advisory only: a new Ormolu can format differently |
| `ocaml-compiler` | `ocaml/setup-ocaml` | Reports the newer version as an advisory only: a new OCaml can need code changes |
| `nim-version` | `jiro4989/setup-nim-action` | Reports the newer version as an advisory only: a new Nim can change or deprecate APIs |

```console
Newer versions available (not changed):
  .github/workflows/ci.yml:12  mlugg/setup-zig version 0.16.0 -> 0.17.1 is available; update it by hand (it can need code changes)
```

## Dockerfile base images

`forge upgrade` applies the same safe-update policy to `FROM` lines in `Dockerfile`:

| Image | Policy |
|---|---|
| `golang`, `denoland/deno`, `oven/bun` | Updated within the same major version |
| `python`, `node`, `eclipse-temurin`, `maven` | Reported as advisories only (major/minor bumps can need code or dependency changes) |
| `alpine`, `debian` (`-slim`; codenames such as `bookworm` and `trixie` are understood), `mcr.microsoft.com/dotnet/sdk`, `mcr.microsoft.com/dotnet/runtime` | Reported as advisories only |
| `ruby` (`-slim`), `php` (`-cli`), `swift` (with or without `-slim`), `haskell` (`-slim-bookworm`), `nimlang/nim`, `ocaml/opam` (the distro part, as in `debian-13-ocaml-`, is kept) | Reported as advisories only |
| `gradle` (tags like `9.9.3-jdk25`: the Gradle version is tracked and the `-jdkNN` part is kept) | Reported as advisories only |

`composer:2`, `rust:1` and `gcr.io/distroless/*` are not tracked (floating major tag, or the Debian version is in the image name).

Digests (`@sha256:...`), `:latest`, non-numeric tags, and mismatched suffixes (such as `-alpine` when forge uses `-slim`) are never modified.

## Auditing with `forge doctor`

Before upgrading or adding components, run `forge doctor` for a read-only report of the current directory:

```console
$ forge doctor
Project type: go-cli
Name:         my-tool
Module:       github.com/you/my-tool
Go version:   1.27

Components (11/12 present):
  Missing: agents
  Run:     forge add agents
```

- Pass `--type <type>` (`-t`) to override project detection.
- Pass `--json` for machine-readable output (suitable for scripts and AI tools).
- `forge doctor` never modifies any files.

## Keeping current afterwards

If the project has no `.github/dependabot.yml`, `forge upgrade` suggests `forge add dependabot` (and `ci` for non-generic projects with no workflows). Dependabot then opens a pull request whenever an action (or a dependency) has a new version, so you rarely need `forge upgrade` again. Each forge release also updates its own templates, so `forge upgrade` with a newer forge brings newer pins.
"""

P["Interactive-Mode"] = """# Interactive Mode

forge can ask you questions instead of making you remember flags.

## When it asks

| You run | What happens |
|---|---|
| `forge new` or `forge init` in a terminal, with no project name and no value flags | Asks for **every** option |
| `forge new --guide` | Beginner goal-based wizard ("What are you building?") + file tour after creation |
| any `new` / `init` command with `-i` / `--interactive` | Asks only for what you **didn't** give as a flag |
| `forge add -i` / `--interactive` | Numbered multi-select picker over missing compatible components |
| any command with `-y` / `--yes` | Never asks; uses flags and defaults (use this in scripts) |
| input piped from a file or another program | Never asks unless you pass `-i` |

Behaviour-only flags like `--no-git`, `--force` and `--dry-run` don't stop it asking; flags that set values (`-t`, `-m`, `-d`, `-a`, `-l`, `--name`, `-o`) do. (`--guide` and `-y` are mutually exclusive.)

## The questions

1. **Project name**: letters, digits, `.`, `_`, `-`; must start with a letter. (`forge init` suggests the folder name.)
2. **Project type**: type the number or the name.
3. **Description**: one line; goes into the README, package metadata and code comments.
4. **Module path** (Go, Java, Kotlin and PHP types only), e.g. `github.com/you/my-app`.
5. **Author**: defaults to your `git config user.name`.
6. **License**: `MIT`, `Apache-2.0`, `BSD-3-Clause` or `none` (not case-sensitive).

Wrong answers are explained and asked again:

```console
Project name: 1bad
  invalid project name "1bad": must start with a letter and contain only letters, digits, '.', '_' or '-'
Project name: good-name
Choose [1]: 99
  enter a number between 1 and 23, or a type name
```

## Example: mix flags and questions

```sh
forge new my-api -t go-service -i
```

Asks only for the description, module path, author and license.
"""

P["Command-Reference"] = "# Command Reference\n\nOutput of each command's `--help`, from forge v0.21.0 (32 project types, 16 components).\n\n" + "".join(
    f"## `forge {c}`\n\n```text\n{helptext(*([c] if c else []), '--help')}\n```\n\n" for c in ["", "new", "init", "add", "upgrade", "doctor", "check", "mcp"]
) + """## `forge list`

Prints all 32 project types and supported licenses. No flags.

## `forge completion`

Prints a shell completion script: `forge completion bash|zsh|fish|powershell`. See [Installation](Installation#shell-completion-optional).

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Success (including `--dry-run`) |
| `1` | Any error: invalid name or type, file conflicts, unknown component, bad flags |
"""

P["Using-forge-with-AI"] = """# Using forge with AI (vibe coding)

AI assistants write better code into a good structure. Without one, an AI invents a new layout every time, skips tests, and nothing catches it when a change breaks something. Starting with forge gives the AI:

- **A known layout** to follow, described in `docs/architecture.md` and `AGENTS.md`.
- **A working test to copy**, so new code comes with tests in the same style.
- **One command to check everything**, `make check`, which the AI can run after each change.
- **CI on GitHub** as a safety net for anything that slips through.

## Generate `AGENTS.md` for an existing project

Run `forge add agents` inside any project to write a project-tailored `AGENTS.md` (the exact build, test, lint and format commands, the layout and the conventions), read by Codex, OpenCode, Antigravity, Copilot and Cursor. It also writes a `CLAUDE.md` containing `@AGENTS.md`, because Claude Code reads `CLAUDE.md` (and skips `AGENTS.md` when one exists). If you already have a `CLAUDE.md`, forge keeps it, also with `--force`, and tells you to add the `@AGENTS.md` line. Gemini CLI reads `AGENTS.md` after you add `\"context\": {\"fileName\": [\"AGENTS.md\", \"GEMINI.md\"]}` to `.gemini/settings.json`.

## Run as an MCP server (`forge mcp`)

`forge mcp` runs `forge` as a zero-dependency stdio [Model Context Protocol](https://modelcontextprotocol.io) server (JSON-RPC 2.0) exposing six native tools:

| Tool | What it does |
|---|---|
| `list_types` | Lists all 32 project types, descriptions, and supported licenses |
| `doctor` | Audits a project directory for missing components and outdated CI/Docker pins |
| `new_project` | Scaffolds a new project with the same validation and safety checks as `forge new` |
| `add_components` | Adds components (e.g. `ci`, `dockerfile`, `agents`, `release`, `demo`, `check`) to an existing directory |
| `upgrade` | Checks or upgrades GitHub Actions, workflow tool versions, and Dockerfile base images |
| `check` | Runs the `.forge/check.json` structure rules and reports new violations (`dir`, `base`, `all`) |

Register it once in your agent:

| Agent | Command |
|---|---|
| Claude Code | `claude mcp add --scope project forge -- forge mcp` (writes `.mcp.json`; `--scope user` for all projects) |
| OpenAI Codex CLI | `codex mcp add forge -- forge mcp` |
| OpenCode | `opencode mcp add forge -- forge mcp` (`--global` for all projects) |
| Google Antigravity | `agy mcp add forge -- forge mcp` |
| Gemini CLI | `gemini mcp add forge forge mcp` (`-s user` for all projects) |
| GitHub Copilot CLI | `copilot mcp add forge -- forge mcp` |
| Cursor | put the JSON below in `.cursor/mcp.json` (or `~/.cursor/mcp.json`) |

Or add it to a config file. JSON (Claude Code `.mcp.json`, Cursor `.cursor/mcp.json`, Antigravity `.agents/mcp_config.json`, Gemini CLI `.gemini/settings.json`):

```json
{
  "mcpServers": {
    "forge": { "command": "forge", "args": ["mcp"] }
  }
}
```

Codex (`~/.codex/config.toml`, or `.codex/config.toml` in a trusted project):

```toml
[mcp_servers.forge]
command = "forge"
args = ["mcp"]
```

## Install the forge skill

[`skills/forge/`](https://github.com/DanielTso/forge/tree/main/skills/forge) teaches an agent forge's flags and habits (preview with `--dry-run`, never `--force` without asking). Copy or symlink it to `.agents/skills/forge` (Codex, OpenCode, Antigravity, Gemini CLI, Copilot CLI, Cursor) or `.claude/skills/forge` (Claude Code). For every project, use the same folders under your home directory (`~/.agents/skills/forge`, `~/.claude/skills/forge`), except Antigravity, whose global folder is `~/.gemini/config/skills/forge`.

## Prompts you can paste into Claude Code

Replace the words in CAPITALS.

**Start a new project**

> Use forge to create a new python project called MY-APP with the description "WHAT IT DOES". Read docs/architecture.md, then build that feature inside src/, add tests in tests/ for every function you write, and run make check until it passes.

**Fix up an existing folder**

> In this folder, run `forge add --dry-run` with ci, gitignore, license, dependabot and docs, show me what it would create, then add the ones that don't already exist.

**Add a feature safely**

> Add FEATURE. Follow the existing layout, write tests next to the existing ones, and run make check. Don't change files outside the source and test folders unless you tell me why.

**Ship it**

> Run make check. If anything fails, fix it. Then update CHANGELOG.md under "Unreleased" with what we built, commit everything, and show me the command to push to GitHub.

## Keep it clean while you build

`forge check` reads `.forge/check.json` and fails only on new problems: a file over 1000 lines that grew, code that imports a feature by a side door, or an import you forbade. Each feature folder (like `src/modules/trips`) exposes one entry file (`index.ts`, or `__init__.py` in Python), and code outside the folder should import only that file. By default only the files you changed are checked, and old problems show only with `forge check --all` and never block. `forge add check` adds the rules and a CI workflow.

In Claude Code, a plugin runs the check after each file edit Claude makes (Edit, Write, MultiEdit), so Claude hears about a new problem while it is small:

```text
/plugin marketplace add DanielTso/forge
/plugin install forge@forge
```

On Windows the hook runs in Git Bash, so `forge` must be on Git Bash's `PATH`. For a winget install, add `%LOCALAPPDATA%\\Microsoft\\WinGet\\Links` to your Windows user `PATH` (Settings, then "Edit environment variables for your account"), then reopen Git Bash. If forge is not on Git Bash's `PATH`, the hook does nothing and says nothing. The 1000-line rule comes from [pstack](https://github.com/michael-denyer/pstack-claude)'s thermo-nuclear code-quality rubric (MIT, Lauren Tan and Michael Denyer).

## Tips

- **Keep `make check` green.** Ask the AI to run it after every change; it's the fastest way to catch a broken edit.
- **Let CI be the referee.** If CI fails on GitHub, paste the failing log into the chat and ask for a fix.
- **Read the Dependabot PRs.** Each one updates a single dependency; if CI passes on the PR, it's usually safe to merge.
- **Use `--dry-run`** whenever you're unsure what a forge command will do, or run **`forge doctor --json`** for a structured audit of a repo.
"""

P["How-forge-Keeps-You-Safe"] = """# How forge Keeps You Safe

forge is designed so it's hard to lose work.

| Guarantee | Details |
|---|---|
| **Never overwrites** | If any file it wants to write already exists, `new`, `init` and `add` stop **before writing anything** and list the conflicts. Use `--force` only when you mean it. They also stop before writing anything when a file sits where forge needs a folder. |
| **Atomic & symlink-safe writes** | `new`, `init`, `add` and `upgrade` write via temporary files and refuse to write through symlinks or, on Windows, junctions. |
| **Read-only audit** | `forge doctor` never modifies any files. |
| **Preview everything** | `--dry-run` prints the full plan and marks files that already exist. |
| **No half-finished results** | Inputs are all checked first (name, type, license, component names), so a typo never leaves half a project behind. |
| **Careful with git** | `git init` runs only for a folder that isn't already inside a git repository (if it is, forge names that repository), and never commits for you. Skip it with `--no-git`. |
| **Works offline** | All templates are built into the program. forge never downloads anything or sends anything anywhere. |
| **Safe names** | Project names can't contain `/` or start with `.`, so a project can't be written outside its folder. |
| **Conservative upgrades** | `forge upgrade` never downgrades and never touches commit SHAs, `@sha256:` digests, `:latest`, branches, or mismatched image suffixes. |

## What the generated projects do for safety

- `.gitignore` excludes `.env` files and secrets, plus WSL/Windows `:Zone.Identifier` files.
- Dockerfiles (and forge's own `ghcr.io/danieltso/forge` container image) run as a **non-root** user (`65534:65534` in the forge image), and the Go service shuts down cleanly on SIGTERM.
- CI workflows run with read-only repository permissions (`contents: read`).
- Dependabot keeps dependencies patched.
"""

P["Troubleshooting-and-FAQ"] = """# Troubleshooting and FAQ

### `forge: command not found`
Go installs programs into `~/go/bin`. Add it to your PATH (`export PATH="$PATH:$HOME/go/bin"` in `~/.bashrc`), then open a new terminal.

### `Error: N file(s) already exist: … (use --force to overwrite)`
forge refused to overwrite your files, and nothing was written. Either pick a new project name or folder, remove or rename those files, or re-run with `--force` if you really want forge's versions.

### `Error: docs exists and is not a directory`
forge needs a folder there (here `docs/`, for `docs/README.md`), but your project has a file with that name, so forge stopped before writing anything. Rename or move that file, or pick another folder. `--force` doesn't help: forge never replaces a file with a folder.

### `Error: refusing to write through symlink or junction "…"`
A folder or file forge would write is a symbolic link, or on Windows a junction (`mklink /J`), so writing there could land outside your project. forge stopped before writing anything. Replace the link with a real folder or file, or pick another folder.

### `Error: README.md exists and is not a regular file`
forge writes a file at that path, but your project has a folder (or another special file) there, so forge stopped before writing anything, also with `--force`. Rename or move it.

### `invalid project name "…"`
Names must start with a letter and use only letters, digits, `.`, `_`, `-`. Rust projects can't use `.`. With `forge init` or `forge add`, the folder name is used by default; pass `--name` if the folder name isn't valid (e.g. `001`).

### `component "dockerfile" does not apply to project type "go-lib"`
Libraries and certain runtimes (`go-lib`, `gleam`, `zig`, `elixir`, `generic`) don't get a Dockerfile. If forge guessed the type wrong (e.g. a Go program without a `cmd/` folder), pass `--type go-cli`.

### `a project name is required`
You ran `forge new` without a name somewhere it can't ask questions (a script or a pipe). Give a name (`forge new my-app`) or force questions with `-i`.

### `make: command not found` (Windows)
Use WSL, or install make (e.g. `winget install GnuWin32.Make`), or run the underlying commands shown in the Makefile directly.

### Python: `No module named pytest`
Run `make install` first; it creates `.venv` and installs the dev tools there.

### `forge --version` shows no commit
Builds from `go install` include the version but not the commit. Release downloads show both, e.g. `forge v0.13.0 (b877ce6)`.

### Can I use forge on an existing project?
Yes: `forge doctor` audits what's missing or outdated, `forge init` fills the current folder (never overwriting), and `forge add` (or `forge add -i`) adds single pieces.

### Can I run forge without installing Go or Homebrew?
Yes: use Scoop on Windows, a `.deb`/`.rpm`/`.apk` package on Linux (see [Installation](Installation)), the official Docker image (`docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/work" -w /work ghcr.io/danieltso/forge ...`) or download a prebuilt binary from [Releases](https://github.com/DanielTso/forge/releases/latest).

### Does forge need internet?
No. The generated projects' tools (npm, pip, cargo, Docker) may download dependencies when you use them.
"""

P["Customizing-Templates"] = """# Customizing Templates

For contributors: how forge's templates work and how to add a project type or component.

## Layout

```text
internal/scaffold/
├── templates/
│   ├── common/            # files every project type gets
│   ├── go-common/         # shared by all Go types (go.mod, CI, golangci config)
│   ├── go-cli/  go-service/  go-lib/  python/  node/  typescript/  deno/  bun/
│   ├── java/  rust/  gleam/  zig/  shell/  elixir/  csharp/  cpp/
│   ├── ruby/  php/  kotlin/  swift/  opentofu/  lua/  haskell/  ocaml/  nim/  odin/
│   ├── node-web/  nextjs/  fastapi/  django/  go-web/
│   ├── extras/
│   │   ├── agents/common/ # AGENTS.md template for `forge add agents`
│   │   └── dockerfile/<lang>/   # optional Dockerfiles rendered on demand
│   └── licenses/          # MIT, Apache-2.0, BSD-3-Clause
├── types.go               # registry of all 32 project types
├── components.go          # registry of all 16 `forge add` components
├── detect.go              # language detection for `forge add` / `forge doctor`
├── doctor.go              # read-only project health diagnostics
├── upgrade.go             # GitHub Actions, workflow tool, and Dockerfile upgrades
└── scaffold.go            # rendering and safe atomic writing
```

Templates are compiled into the binary with `go:embed`.

## Template rules

- Files ending in `.tmpl` are rendered with Go's `text/template` using **`<%` `%>`** delimiters (so GitHub's `${{ }}` and code braces need no escaping); the suffix is removed. Other files are copied as-is.
- In paths, `__name__` becomes the project name, `__pkg__` the Go package name, `__snake__` the snake_case identifier, `__pascal__` the PascalCase identifier, `__javapath__` the Java package directory, `__rock__` the lowercase LuaRocks package name, `__hspkg__` the Cabal package name, and `__opampkg__` the opam package name.
- `.sh` files and files starting with `#!` are written executable (`0755`).
- Available values: `.Name .Pkg .Snake .Pascal .Module .Description .Author .License .Type .GoVersion .Year`, plus language predicates (`.IsGo`, `.IsPython`, `.IsNode`, `.IsTypeScript`, `.IsDeno`, `.IsBun`, `.IsJava`, `.IsRust`, `.IsGleam`, `.IsZig`, `.IsShell`, `.IsElixir`, `.IsCSharp`, `.IsCPP`, `.IsRuby`, `.IsPHP`, `.IsKotlin`, `.IsSwift`, `.IsOpenTofu`, `.IsLua`, `.IsHaskell`, `.IsOCaml`, `.IsNim`, `.IsOdin`, `.IsNodeWeb`) and `.HasMakefile .NpmName .JavaGroup .JavaPackage .JavaPath .LuaRock .HaskellPackage .OCamlPackage .OCamlModule .NimBin .NimBinPath .OdinBinPath .RepoURL`.
- **Whitespace:** `-%>` also removes the *next line's indentation*. In YAML or indented JSON, put the dash on the left (`<%- if … %>`) instead.

## Add a project type

1. Create `internal/scaffold/templates/<your-type>/` with its files.
2. Register it in `types.go` with its `Lang`, `Sets` (e.g. `{"common", "<your-type>"}`) and `NextSteps`.
3. Add expected files to `TestRenderAllTypes`, and a toolchain run to `cmd/integration_test.go`.

## Add a component for `forge add`

Add an entry to `components.go`, either:

- **Patterns** that select files from a fully rendered project (e.g. `.github/workflows/*`), or
- **Extra**: a template set under `templates/extras/<name>/<lang>/` for pieces not generated by default.

## Testing

```sh
make check         # gofmt, vet, golangci-lint, tests (incl. generating every type and running its toolchain)
make test-docker   # builds and runs every generated Dockerfile (needs Docker)
```

Missing language tools are skipped and logged, never silently passed.

See also: [Releasing](Releasing)
"""

P["Releasing"] = """# Releasing

Releases are automated with [GoReleaser](https://goreleaser.com) and GitHub Actions.

1. Make sure `main` is green: `make check` locally, CI on GitHub.
2. In `CHANGELOG.md`, rename `## [Unreleased]` entries to `## [X.Y.Z] - YYYY-MM-DD`, keep an empty `[Unreleased]` heading, and update the compare links at the bottom.
3. Commit, then tag and push:

```sh
git commit -am "Prepare vX.Y.Z changelog"
git push origin main
git tag -a vX.Y.Z -m "forge vX.Y.Z"
git push origin vX.Y.Z
```

The **Release** workflow builds archives for Linux, macOS and Windows (amd64 and arm64) and `.deb`/`.rpm`/`.apk` packages for Linux, writes `checksums.txt`, publishes the GitHub release and the multi-arch Docker image, and commits the Homebrew cask (`Casks/forge.rb`) and Scoop manifest (`bucket/forge.json`) to `main` (so `git pull` before more work). `go install github.com/DanielTso/forge@vX.Y.Z` works as soon as the tag is pushed.

## Checking a release

```sh
go install github.com/DanielTso/forge@vX.Y.Z && forge --version     # forge vX.Y.Z
gh release download vX.Y.Z -p 'forge_X.Y.Z_linux_amd64.tar.gz' -p checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

## Dry run

`make snapshot` builds the full set of archives and packages locally into `dist/` without publishing anything.

## Versioning

[Semantic Versioning](https://semver.org): bug fixes bump the patch (`0.1.2 → 0.1.3`); new features bump the minor; breaking changes to commands or flags bump the major (minor while below 1.0).
"""

P["_Sidebar"] = """**[Home](Home)**

**Using forge**
- [Installation](Installation)
- [Quick Start](Quick-Start)
- [Project Types](Project-Types)
- [Adding Components](Adding-Components)
- [Upgrading Projects](Upgrading-Projects)
- [Interactive Mode](Interactive-Mode)
- [Command Reference](Command-Reference)

**Guides**
- [Using forge with AI](Using-forge-with-AI)
- [How forge Keeps You Safe](How-forge-Keeps-You-Safe)
- [Troubleshooting and FAQ](Troubleshooting-and-FAQ)

**Contributing**
- [Customizing Templates](Customizing-Templates)
- [Releasing](Releasing)
"""
P["_Footer"] = "forge · [Repository](https://github.com/DanielTso/forge) · [Releases](https://github.com/DanielTso/forge/releases) · [Report an issue](https://github.com/DanielTso/forge/issues/new/choose)\n"

for name, body in P.items():
    with open(os.path.join(W, name + ".md"), "w") as f:
        f.write(body if body.endswith("\n") else body + "\n")
print(len(P), "pages")
