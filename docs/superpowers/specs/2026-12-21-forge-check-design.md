# `forge check`: the structure inspector — design

Date: 2026-12-21. Status: implemented (unreleased). Approved by Daniel ("yes, approved, write the plan").

## Intent

Daniel builds his own tools with Claude (in the terminal and in VS Code) and is learning software as he goes.
His bar: an engineer with 30 years' experience reads the code and says "this is clean, I can work with it".

forge today sets a project up well and audits that the standard files are there (`doctor`). It does nothing
once features start piling in. motorlog shows what happens then: a good layout (one folder per feature under
`src/modules/`, logic kept apart from screens) whose rules lived only as prose in a brief. Claude read the
brief once; nothing checked it again. Result: `app/garage.tsx` at ~2,000 lines, about ten files over 800,
and feature screens importing other features' internals.

`forge check` is the inspector who keeps coming back. A project's structure rules become checks that run
**after every edit Claude makes**, and Claude is told right away what broke and how to fix it, while the
change is small. CI runs the same check as a backstop.

This is the first piece of a larger aim (forge as a buddy that works ahead of you across every trade:
architecture, database, back end, front end, UI/UX, DevOps). The rest is listed under Later, not built here.

## Goals

- `forge check` (CLI) and a `check` MCP tool report structure-rule violations in a project.
- `forge check --hook` reads a Claude Code PostToolUse event on stdin, checks only what that edit touched,
  and, on a violation, exits 2 with a message Claude acts on. No violation: exit 0, no output.
- A Claude Code plugin shipped in the forge repo wires that hook. Installed once, it works in every project,
  terminal and VS Code alike.
- `forge add check` turns the inspector on for a project: it writes the rules file and a separate CI
  workflow. `forge new` includes it by default.
- Three rule kinds in v1 (below). Size rules work for all 32 types; import rules for TypeScript/JavaScript,
  Go and Python.
- Every message names the file, the rule, the numbers, how to fix it, and one line on why the rule exists
  (Daniel is learning; the message teaches).

## Non-goals (v1)

- AI review of the code's logic (that is `/code-review`'s job; see Later).
- Trade guides / role agents per project, environment setup (`.venv` etc.), evals. Later projects.
- forge fixing the code itself. forge reports; Claude fixes.
- Import rules for the other 29 languages. Their projects get size rules only, and import rules are added
  language by language.
- Editing any existing file. forge's write rule stands: no merging into an existing `.claude/settings.json`,
  `ci.yml` or ESLint config. That is why the hook ships as a plugin and CI as its own workflow file.

## Anti-goals (what would make this a failure even if it works)

- **Working against you.** A false positive that blocks Claude, or a nag on every edit to a file that was
  already big before forge arrived. Existing debt must not block work; only making it worse does.
- **A slow edit loop.** The hook runs after every edit; it must feel instant.
- **Noise in projects that never asked for it.** The hook stays silent where the inspector is not turned on.

## Approaches considered

1. **forge does the checking itself (`forge check`) — chosen.** One rules file, read the same way in every
   language; size and folder rules work for all 32 types at once; messages are written by forge to tell
   Claude exactly how to fix it; fast because it reads only the edited file. Cost: forge must read imports
   itself, so import rules start with three languages.
2. **forge configures each language's standard linter** (ESLint `max-lines` + a boundaries plugin, Go's
   depguard, Python's import-linter) and the hook runs the linter. Familiar tools a senior engineer knows,
   CI runs them anyway. Rejected: a different setup per language, slower per edit, and adding rules to an
   existing ESLint config breaks forge's never-edit rule.
3. **Rules written into CLAUDE.md / AGENTS.md.** Rejected: that is what motorlog had, and it drifted.
4. **Claude calls `forge doctor` over MCP.** Rejected: runs only when Claude remembers to.

Daniel chose: tell Claude right away while it is working (over failing the PR, or reporting on request),
and approach 1.

## Design

### Every rule is a ratchet: only new violations fail

Existing debt never blocks work; making it worse does (anti-goal "working against you"). This applies to
all three rule kinds, not only size. *(Builder-check answer; my call.)*

- **Baseline = the same file at a git ref.** forge runs the rules on the file's content at the baseline
  (`git show <ref>:<path>`) and on the content now; a violation counts only if it is not in the baseline.
  Size: over `maxLines` now *and* longer than at the baseline. Imports: matched by (rule, import target),
  not line number, so moving an old import does not make it new. A file absent at the baseline (new,
  untracked, or no git at all) has an empty baseline: every violation in it is new.
- **Baseline ref:** the hook and plain `forge check` use `HEAD`. CI uses `--base <ref>`: the PR's
  merge-base on pull requests, `github.event.before` on pushes (the workflow checks out with
  `fetch-depth: 0`). No committed baseline file, so no new file format.
- **Seeing the debt:** `forge check --all` lists existing violations too, marked as existing, exit 0 unless
  something is new. This is the report-only view for a project like motorlog.
- Reading one file at `HEAD` is one `git` call; it counts against the 200 ms hook budget. The hook asks
  that one call (`git cat-file --batch`) for the file at `HEAD` and in the index, so a new untracked file
  also costs one call (ruling L); only a staged file absent at `HEAD` adds a rename lookup (the same
  work-tree `git diff -M` that `forge check` uses, so the two agree). A clean edit runs no git at all.

### Rule kinds (v1)

1. **File size.** A file may not grow past `maxLines` (default 1000); a file already over it may not get
   longer. Borrowed from pstack's thermo-nuclear code-quality rubric ("do not let a PR push a file from
   under 1k lines to over 1k lines"), MIT, Lauren Tan / Michael Denyer — attribute in the code and docs.
2. **Feature front doors.** A set of folders is declared as features (a glob, e.g. `src/modules/*`). Any
   code *outside* a feature — another feature, or a screen in `app/` — may import it only through its front
   door (TS/JS: the folder's `index.ts`/`index.tsx`/`index.js`; Go: the package itself — Go already
   enforces this, so the rule is about `internal/`-style sub-packages; Python: the package's
   `__init__.py`). Code inside a feature imports its own files freely. Importing `modules/trips/logic` from
   `modules/payments/ui.tsx` or from `app/garage.tsx` is a violation; importing `modules/trips` is not.
   *(Builder-check answer, my call: motorlog's screens in `app/` are part of the motivating case.)*
   Test files are exempt (ruling K): a file matching `**/*.test.*`, `**/*.spec.*`, `**/__tests__/**`,
   `**/tests/**`, `**/test/**`, `**/*_test.go`, `**/test_*.py` or `**/*_test.py` may import a feature's
   internals, since unit tests reach into what they test and motorlog keeps them in `tests/<module>.test.ts`.
   Forbid rules and the size rule still apply to test files.
3. **Forbidden imports.** `from` glob must not import `to` glob, e.g. `**/logic.ts` must not import
   `**/ui.tsx` ("business rules never import screens"), or `src/db/**` imported only from `src/server/**`.

### Rules file

`.forge/check.json` in the project root. JSON so forge keeps its zero-dependency footprint (stdlib only,
cobra aside) and editors validate it. Shape:

```json
{
  "maxLines": 1000,
  "features": ["src/modules/*"],
  "forbid": [
    { "from": "**/logic.ts", "to": "**/ui.tsx", "why": "business rules never import screens" }
  ],
  "ignore": ["**/*.generated.*", "drizzle/**"]
}
```

`forge add check` writes this file with defaults chosen from the project type: JS/TS types get
`features: ["src/modules/*", "src/features/*"]`, Go types `internal/*`, others none; a glob that matches no
folder simply does nothing. *(Plan-time change: static defaults, no folder probing, so templates stay pure.)* The presence
of `.forge/check.json` is what turns the inspector on for the project (see Hook).

### Imports: how forge reads them

Line-based, per language, no full parser: TS/JS `import … from '…'`, `export … from '…'`, `require('…')`,
dynamic `import('…')`; Go `import` blocks; Python `import x` / `from x import y`. Resolve relative paths
and the project's path aliases (TS `tsconfig.json` `paths`, e.g. motorlog's `@/`; Go module path from
`go.mod`; Python package roots). An import forge cannot resolve is skipped, never reported — no false
positives from guessing. Reads go through the existing `os.Root`-confined helpers in `detect.go`.

### Hook

- Plugin files in the forge repo: `.claude-plugin/plugin.json` (and a marketplace entry so it installs
  with `/plugin`), `hooks/hooks.json` with a `PostToolUse` hook on `Edit|Write|MultiEdit` running
  `forge check --hook`.
- `--hook` reads the event JSON from stdin, takes the edited file path, finds the project root (nearest
  `.forge/check.json` upward). No rules file → exit 0 silently. forge not on PATH → the hook command
  exits 0 silently (the plugin must not break sessions on machines without forge).
- Checks run only for the edited file: its size, and its imports against the rules. Violation → stderr
  message, exit 2 (Claude Code feeds stderr back to Claude). The builder must confirm current Claude Code
  hook semantics (event JSON fields, exit-2 behaviour, plugin hook paths) against the docs before coding.
- Budget: under 200 ms for a typical edit on Windows, measured, not assumed.

### Message shape

```
forge check: src/modules/payments/ui.tsx imports another feature's internals
  line 12: import { quote } from "@/src/modules/trips/logic"
  fix: import from "@/src/modules/trips" and export what you need from src/modules/trips/index.ts
  why: features talk through a front door, so one can change inside without breaking the others
```

### CLI and MCP

- `forge check [dir]` checks the whole project, prints all violations, exits 1 if any. `--hook` as above.
  Without a rules file, `forge check` runs with type defaults and says so (report-only use on a project
  like motorlog, changing nothing).
- MCP: a `check` tool returning the same violations as structured data (CLAUDE.md: behaviour changes need
  the CLI and MCP paths both).
- `doctor` lists `check` among missing components, like the others.

### `forge add check` writes

- `.forge/check.json` (defaults by type).
- `.github/workflows/forge-check.yml`: runs on `ubuntu-latest` for every project type, downloads a
  **pinned** forge release archive (checksum-verified against the release's `checksums.txt`) — no
  `setup-go`, so it works the same for all 32 types — and runs `forge check --base <ref>`. A separate
  file, so no existing `ci.yml` is edited. The pinned forge version is bumped by `forge upgrade` like the
  action pins, and covered by the template sync tests, so a new forge release never turns a project's CI
  red on its own. *(Builder-check answer; my call.)*
- Next steps printed: install the plugin (`/plugin` command), run `forge check` once to see today's state.

## Resources borrowed from other repos

- pstack (MIT): the 1k-line ratchet rule and the "decompose first" fix wording; the plugin + hooks layout
  (`.claude-plugin/plugin.json`, `hooks.json`) as the packaging model. Attribute in code comments and docs.
- Prior art for rule design only (ideas, no code): dependency-cruiser (JS), import-linter (Python),
  depguard (Go), ArchUnit (Java) — forbidden-import and layer contracts.
- `/code-review` is a built-in Claude Code skill, not a repo to copy from; it fits under Later as the
  "inspection of logic" layer at PR time.

## Verification gate

- Unit tests per rule kind and per language's import reader (table tests, including aliases, relative
  paths, unresolvable imports skipped, ratchet with and without git).
- An end-to-end test: a generated Next.js-style fixture with a deliberate violation; `forge check` reports
  it, `--hook` with a recorded event exits 2 with the message, a clean edit exits 0.
- The hook measured under 200 ms on Windows.
- Real run: Claude Code with the plugin installed in a throwaway project, an edit that breaks a rule, and
  Claude seen fixing it. Then, only with Daniel's go-ahead, `forge check` report-only on motorlog.
- `make check` clean; sync/readme tests updated; CHANGELOG, README, `skills/forge/SKILL.md`, wiki, guide.

## Left to the builder

Package layout inside `internal/` (a new `internal/check` is the likely home), exact default rules per type,
the plugin's marketplace wiring, how `--hook` locates the forge binary on Windows, test fixtures.

## Later (not this project)

- `/code-review`-style AI inspection at PR time.
- Trade crews: stack-tuned guides/agents per project (architecture, database, back end, front end, UI/UX,
  DevOps), building on Daniel's my-pstack agents.
- Environment setup (`forge new` running `make install`, `.venv`), evals, import rules for more languages.
- **Language servers** (pyright, typescript-language-server, gopls, rust-analyzer, clangd, ...): Claude Code
  can use them for live type errors and code navigation. forge already knows each project's language, so
  `doctor` could report a missing server and say how to install it. Not used by `forge check` itself:
  starting a server per edit would break the 200 ms budget, and structure rules need no type checker.
- **Adopt an existing repo** (suggested by a friend of Daniel's): `forge new` / `forge init` run inside an
  existing project notice it (via `Detect`) instead of nesting a new project or stopping on conflicts,
  and offer to bring it up to forge standard: show the `doctor` report, add the missing components, and
  turn on `forge check`. Next project after this one.

## Changes during implementation

- Test files (`internal/check` `TestFilePatterns`) are exempt from the front-door rule (ruling K). Forbid and
  size rules still apply to them.
- Every rule ratchets. `Base` is a literal: "" means no baseline, and callers use `ResolveBase` to pick a ref.
- Hook budget: 200 ms applies to the typical (clean) edit. An edit with a new violation targets 250 ms or
  less. Measured on Windows (median of 20): clean edit 65 to 115 ms, violating edit about 155 ms.
- Default features are static per language.
- The hook reads its baseline with one `git cat-file --batch` call and follows `git mv` and staged renames.
- `--all` (and a check with no usable base) lists files with `git ls-files --cached --others
  --exclude-standard`, so git-ignored files are never checked; it walks the disk only without git.
  `DefaultIgnore` also covers common dependency and build folders (`.venv`, `target`, `deps`, `_build`,
  `.build`, `Pods`, `.expo`, `coverage`, `dist-newstyle`, zig caches).
- `ResolveBase` returns an error for a `--base` git does not know, instead of checking with no baseline.
  A full SHA missing from the clone (a force-pushed `github.event.before`) falls back to `HEAD~1`, or no
  baseline, with a note on stderr and in the report's `note`.
- The plugin hook exits 2 only when `forge check --hook` does and 0 otherwise, so an older forge on `PATH`
  (no `check` command) is silent.
- The action reads its version from `github.action_ref`, or from the folder the runner checked it out to.
- `.forge/check.json` may hold a top-level `"$schema"` string, which is ignored (ruling M); any other
  unknown key is still an error.
