# Upgrade pins

`forge upgrade` moves a project's GitHub Actions `uses:` pins, and safe tool versions and Dockerfile base
images, to the versions forge's own templates pin. `--dry-run` shows the same list without writing. Some
bumps are only reported as advisories. Running it again on an up-to-date project changes nothing.

## Sub-features

- `upgrade-dry-run` prints `Would update N version(s):` with `file:line  action  from -> to` and writes nothing.
- `upgrade-apply` prints `Updated N version(s):` and rewrites only those lines.
- `upgrade-idempotent` makes a second run print `Everything in N file(s) is up to date.`
- `upgrade-scope` leaves commit-SHA pins, branches and local `./` actions alone.

## How to get to it (user POV)

- `cd <project> && forge upgrade --dry-run`
- `forge upgrade`
- The MCP tool `upgrade` is in [mcp-server.md](./mcp-server.md).

## Driving it with forge-verify.sh

Preconditions:

- Baseline from [README.md](./README.md).
- Run `$S cli up-setup --cwd up -- new demo -t go-cli -m github.com/you/demo -a "Verify Bot" -y`.
- Make two pins outdated: `sed -i 's#actions/checkout@v7#actions/checkout@v4#' "$FORGE_VERIFY_RUN/work/up/demo/.github/workflows/ci.yml"`.

- **Dry run.** Run `$S snapshot upgrade-before up/demo`, then `$S cli upgrade-dry-run --cwd up/demo -- upgrade --dry-run`. Exit `0`. stdout is `Would update 2 version(s):` with `.github/workflows/ci.yml:15  actions/checkout  v4 -> v7` and `:24`. Run `$S snapshot upgrade-dry-run-after up/demo`. It is identical to `upgrade-before`.
- **Apply.** Run `$S cli upgrade-apply --cwd up/demo -- upgrade`. Exit `0`. stdout is `Updated 2 version(s):` with the same two lines. Run `$S snapshot upgrade-apply-after up/demo`. Only `.github/workflows/ci.yml` changed hash. `grep -n 'checkout@' .../ci.yml` shows `@v7` on lines 15 and 24.
- **Idempotent.** Run `$S cli upgrade-again --cwd up/demo -- upgrade`. Exit `0`. stdout is `Everything in 1 file(s) is up to date.` The setup project has one workflow and no Dockerfile. After `forge add dockerfile` it reads `2 file(s)`.
- **Scope.** Run `sed -i '0,/actions\/checkout@v7/s##actions/checkout@0123456789abcdef0123456789abcdef01234567#' "$FORGE_VERIFY_RUN/work/up/demo/.github/workflows/ci.yml"` and `$S cli upgrade-scope --cwd up/demo -- upgrade --dry-run`. Line 15, the SHA pin, is not listed.

## Gotchas

- Target versions come from the templates in this checkout, not from the network. A "missing upgrade" usually means the template pin itself wasn't bumped. `sync_test.go` ties those pins to the repo's own `ci.yml`.
- Only major-version tags (`@vN`, `@vN.N`) are rewritten. A SHA pin staying put is correct behaviour.
- The file count in the up-to-date message counts every workflow and Dockerfile scanned, not only changed ones.
