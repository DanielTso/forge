# forge verification map

This directory is the maintained source for verifying forge's user-facing behaviour. Read this index
before driving forge, then use the matching feature file as the recipe. Every command below runs the
binary built by `forge-verify.sh start` from this checkout.

## Baseline preconditions

- `eval "$(.claude/skills/verify/scripts/forge-verify.sh start)"` succeeded, and `FORGE_VERIFY_RUN` is
  exported in the current shell call.
- `forge-verify.sh doctor` exits 0. Each run gets a fresh, empty `work/` outside any git repo.
- `S=.claude/skills/verify/scripts/forge-verify.sh` (all recipes use `$S`).
- Pass `-a "Verify Bot"` when creating projects, so LICENSE and manifests don't depend on the machine's
  `git user.name`.
- Sanity: `$S cli list -- list` prints a `TYPE  DESCRIPTION` table ending in `generic` and
  `Licenses: Apache-2.0, BSD-3-Clause, MIT, none`.

## Driving conventions

- Start each feature from an empty `work/` subdirectory named after the feature, unless its
  preconditions say otherwise.
- Every forge call goes through `$S cli <label> [--cwd <dir>] [--stdin <file>] -- <args>`. Never call a
  `forge` from PATH.
- Treat every command as literal. Keep quoted names and flags unchanged.
- Prompts are driven with `--stdin <answers file>`, one answer per line. An empty line takes the default.
- MCP is driven with `$S mcp <label> <requests.jsonl>`.

## Proof and skip reporting

- CLI proof is `cmd.txt`, `stdout.txt`, `stderr.txt` and `exit.txt` from `evidence/<label>/`.
- Write proof adds a `$S snapshot` of the target directory after the write (and before it, for dry-run
  and refusal checks).
- Record the feature ID and entry point (flag, prompt, MCP tool) with every artifact.
- If a generated project's toolchain is missing, report that type as not verified, with the
  `go test -run ...` skip line. Do not substitute another type.
- Do not report a skipped entry point as verified through a different path. `new_project` over MCP does
  not prove `forge new`, and the reverse is also true.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behaviour. It then
uses exactly four H2 sections in this order: `Sub-features`, `How to get to it (user POV)`,
`Driving it with forge-verify.sh`, and `Gotchas`.

## Features

- [Create a project](./new-project.md): `forge new` with dry-run, git init, conflict refusal, name
  checks, and the generated project passing its own tests.
- [Init and prompts](./init-and-prompts.md): `forge init` in an existing directory, and the `-i` and
  `--guide` prompt flows.
- [Add components](./add-components.md): `forge add` for missing pieces, with dry-run, conflict refusal,
  excluded types, and the CLAUDE.md keep rule.
- [Audit with doctor](./doctor.md): `forge doctor` text and `--json`, missing components and outdated
  pins.
- [Upgrade pins](./upgrade.md): `forge upgrade` dry-run, apply, and idempotence.
- [MCP server](./mcp-server.md): `forge mcp` handshake, `tools/list`, and the five tools.
