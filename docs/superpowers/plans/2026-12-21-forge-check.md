# `forge check` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `forge check` keeps a project's structure clean as features pile up: after every edit Claude makes, a hook tells Claude about any new file-size, front-door or forbidden-import violation and how to fix it; CI runs the same check as a backstop.

**Architecture:** A new `internal/check` package (rules file, `**` glob matcher, per-language import readers, import resolver, ratchet engine against a git baseline, hook mode). `cmd/check.go` and an MCP `check` tool are thin wrappers. A new `check` component (extra template set) writes `.forge/check.json` and a `forge-check.yml` workflow; `forge new`/`init` include it. A Claude Code plugin under `plugins/forge/` wires the PostToolUse hook; a composite action `action.yml` at the repo root installs a pinned forge in CI.

**Tech Stack:** Go 1.27 stdlib + cobra (no new dependencies), `git` CLI for baselines, Claude Code plugin JSON, GitHub composite action (bash).

**Spec:** `docs/superpowers/specs/2026-12-21-forge-check-design.md`

## Global Constraints

- No new Go module dependencies. JSON via `encoding/json`.
- `internal/check` must not import `internal/scaffold` (scaffold imports check for default rules; avoid the cycle).
- Every file read under a project goes through `os.Root` (`os.OpenRoot`), regular files only, at most 1 MiB (`1 << 20`), the same guarantees as `scaffold.readProjectFile`. Larger or non-regular files are skipped, never errors.
- `forge add` never edits an existing file; `CLAUDE.md` stays `KeepExisting`.
- Only **new** violations fail (ratchet). Baseline = the file at a git ref; no ref/no git/untracked → empty baseline.
- `maxLines` default **1000**. Size rule credit: pstack thermo-nuclear code-quality rubric, MIT, Lauren Tan / Michael Denyer — cite in the code comment and docs.
- Import rules only for TS/JS (`.ts .tsx .js .jsx .mjs .cjs .mts .cts`), Go (`.go`), Python (`.py`). An import that cannot be resolved to a project file is skipped, never reported.
- Hook: silent exit 0 when there is no `.forge/check.json` above the edited file, or forge is not on PATH; exit 2 with the message on stderr for new violations. Budget under 200 ms per edit on Windows, measured.
- Message shape (exact, four lines): `forge check: <file> <problem>` / `  line N: <source line>` (omit for size) / `  fix: …` / `  why: …`.
- Conventional Commits; commits carry `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit locally; never push or tag without Daniel's approval.
- Templates use `<% %>` delimiters.

## Review Focus

1. **Windows paths in the hook event** (`C:\dev\app\src\a.ts`, a relative path, mixed slashes): the edited file must still map to the right project and root-relative path; otherwise the inspector silently never fires. Pinned by `TestRunHookWindowsAndRelativePaths` (Task 5).
2. **A real-world `tsconfig.json`** with comments, trailing commas, `extends` and `baseUrl`: aliases must still resolve (motorlog's `@/`), and an unparseable file must disable alias resolution, not crash. Pinned by `TestResolverTSConfigJSONC` (Task 3).
3. **No git, git missing, or a repo with no commits**: everything counts as new, no crash, no hang. Pinned by `TestCheckFileWithoutGit` and `TestBaselineNoCommits` (Task 4).
4. **Big or generated files** (`package-lock.json`, a minified bundle, >1 MiB): skipped by the size rule's extension list and the 1 MiB cap, never read whole. Pinned by `TestSizeRuleSkipsNonSourceAndHugeFiles` (Task 4).
5. **A broken `.forge/check.json`**: the hook says so once per edit with exit 2 naming the parse error (Claude can fix it), and the CLI exits 1 with the same message; never a panic. Pinned by `TestRunHookBadRulesFile` (Task 5).

---

### Task 1: Rules file and glob matcher

**Files:**
- Create: `internal/check/rules.go`, `internal/check/glob.go`
- Test: `internal/check/rules_test.go`, `internal/check/glob_test.go`

**Interfaces:**
- Produces:
  - `type Rules struct { MaxLines int \`json:"maxLines"\`; Features []string \`json:"features,omitempty"\`; Forbid []Forbid \`json:"forbid,omitempty"\`; Ignore []string \`json:"ignore,omitempty"\` }`
  - `type Forbid struct { From string \`json:"from"\`; To string \`json:"to"\`; Why string \`json:"why,omitempty"\` }`
  - `const RulesPath = ".forge/check.json"`
  - `func LoadRules(root *os.Root) (r Rules, found bool, err error)` — missing file → `DefaultRules("")`, false, nil; bad JSON or unknown field (`DisallowUnknownFields`) → error naming `.forge/check.json` and the JSON error; `MaxLines <= 0` → 1000.
  - `func DefaultRules(projectType string) Rules` — every type: `MaxLines: 1000`, `Ignore: DefaultIgnore`. JS/TS types (`node`, `typescript`, `nextjs`, `node-web`, `bun`, `deno`): `Features: ["src/modules/*", "src/features/*"]`. Go types (`go-*`): `Features: ["internal/*"]`. Others: no features. No default `Forbid`.
  - `var DefaultIgnore = []string{"**/node_modules/**", "**/vendor/**", "**/dist/**", "**/build/**", "**/.next/**", "**/*.min.js", "**/*.generated.*", "**/*_gen.go", "**/*.pb.go"}`
  - `func MarshalRules(r Rules) []byte` — indented 2 spaces, trailing newline (used by the template in Task 7).
  - `func Match(pattern, rel string) bool` — slash paths; `**` matches zero or more whole segments, `*` and `?` within one segment (as `path.Match`).

- [ ] **Step 1: Write the failing tests**

```go
func TestMatch(t *testing.T) {
	cases := []struct{ pat, rel string; want bool }{
		{"**/logic.ts", "src/modules/trips/logic.ts", true},
		{"**/logic.ts", "logic.ts", true},
		{"src/modules/*", "src/modules/trips", true},
		{"src/modules/*", "src/modules/trips/ui.tsx", false},
		{"src/db/**", "src/db/schema/users.ts", true},
		{"src/db/**", "src/dbx/a.ts", false},
		{"**/node_modules/**", "web/node_modules/x/y.js", true},
	}
	for _, c := range cases { if got := Match(c.pat, c.rel); got != c.want { t.Errorf("Match(%q,%q)=%v", c.pat, c.rel, got) } }
}

func TestLoadRules(t *testing.T) // table: missing file → defaults,false; valid → parsed,true;
// {"maxLines":0} → 1000; `{"maxline":5}` (typo) → error containing ".forge/check.json"; `{` → error.
func TestDefaultRulesByType(t *testing.T) // nextjs → Features has "src/modules/*"; go-cli → ["internal/*"]; python → nil; all MaxLines 1000.
```

- [ ] **Step 2: Run** `go test ./internal/check -run 'TestMatch|TestLoadRules|TestDefaultRules'` — Expected: FAIL (package does not exist).
- [ ] **Step 3: Implement** `rules.go` and `glob.go` per the Interfaces block. `Match` splits both on `/` and recurses segment by segment; `**` tries consuming 0..n segments.
- [ ] **Step 4: Run** the same command — Expected: PASS.
- [ ] **Step 5: Commit** `feat(check): add the rules file and glob matcher`

---

### Task 2: Import readers for TS/JS, Go and Python

**Files:**
- Create: `internal/check/imports.go`
- Test: `internal/check/imports_test.go`

**Interfaces:**
- Produces:
  - `type Import struct { Line int; Spec string; Text string }` — 1-based line, the module specifier as written, the trimmed source line (for the message).
  - `func LangOf(rel string) string` — `"js"`, `"go"`, `"python"` or `""` by extension (list in Global Constraints).
  - `func ParseImports(lang string, src []byte) []Import`

Line-based, no full parser. JS: `import … from '…'`, `import '…'`, `export … from '…'`, `require('…')`, `import('…')`, multi-line `import {\n a,\n} from '…'` (report the line holding `from`); skip `import type` (types do not couple runtime). Go: single `import "x"` and `import ( … )` blocks with optional alias/`_`/`.`. Python: `import a.b`, `import a.b as c`, `from a.b import c`, relative `from .x import y` / `from .. import y` (Spec keeps the dots). Ignore anything inside `//`, `/* */`, `#` comments and string literals that are not import statements.

- [ ] **Step 1: Write the failing tests** — `TestParseImportsJS`, `TestParseImportsGo`, `TestParseImportsPython`, table-driven; each case gives source text and the exact `[]Import{{Line, Spec}}` expected. Must include: the multi-line JS import (line of `from`), `import type { X } from "a"` → none, a commented-out import → none, Go grouped block with alias, Python `from ..shared import x` → Spec `..shared`.
- [ ] **Step 2: Run** `go test ./internal/check -run TestParseImports` — Expected: FAIL.
- [ ] **Step 3: Implement** `ParseImports` and `LangOf`.
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(check): read imports from TypeScript, Go and Python files`

---

### Task 3: Import resolver

**Files:**
- Create: `internal/check/resolve.go`, `internal/check/jsonc.go`
- Test: `internal/check/resolve_test.go`

**Interfaces:**
- Consumes: `Import`, `LangOf` (Task 2).
- Produces:
  - `type Resolver struct { /* root, tsconfig aliases, go module, python roots */ }`
  - `func NewResolver(root *os.Root) *Resolver` — reads lazily and caches: `tsconfig.json` (`compilerOptions.baseUrl` + `paths`, following a relative `extends` up to 5 levels), `go.mod` `module` line, Python roots `.` and `src`.
  - `func (r *Resolver) Resolve(fromRel, spec string) (rel string, ok bool)` — a root-relative slash path to an existing **file**, or to a **directory** for a Go package import; `ok=false` for anything outside the project (npm packages, stdlib, unresolvable).
  - `func stripJSONC(b []byte) []byte` — removes `//` and `/* */` comments outside strings and trailing commas before `}`/`]`.

JS resolution order for a candidate path P: `P`, `P.{ts,tsx,mts,cts,js,jsx,mjs,cjs}`, `P/index.{ts,tsx,js,jsx,mjs}`. Candidates: relative specs from `path.Dir(fromRel)`; alias specs via `paths` patterns (`"@/*": ["./*"]` → replace the `*`); bare specs against `baseUrl` if set. Go: spec with the module prefix → the directory after the prefix. Python: dotted name → `a/b.py` or `a/b/__init__.py` under each root; leading dots resolve from the importing file's package.

- [ ] **Step 1: Write the failing tests** — build fixtures in `t.TempDir()` and open with `os.OpenRoot`:
  - `TestResolverJS`: `src/modules/trips/logic.ts`, `src/modules/trips/index.ts`; from `app/garage.tsx`: `@/src/modules/trips/logic` → `src/modules/trips/logic.ts`; `@/src/modules/trips` → `src/modules/trips/index.ts`; `../src/modules/trips` → same; `react` → ok=false.
  - `TestResolverTSConfigJSONC`: tsconfig with `// comment`, `/* block */`, trailing commas and `"extends": "./tsconfig.base.json"` holding the `paths` → alias still resolves; a tsconfig of `{{{` → alias specs return ok=false and nothing panics.
  - `TestResolverGo`: `go.mod` `module example.com/app`; `example.com/app/internal/billing/store` → `internal/billing/store` (dir); `fmt` → ok=false.
  - `TestResolverPython`: `src/app/billing/__init__.py`, `src/app/billing/store.py`; `app.billing.store` → `src/app/billing/store.py`; from `src/app/trips/x.py`, `..billing` → `src/app/billing/__init__.py`.
- [ ] **Step 2: Run** `go test ./internal/check -run TestResolver` — Expected: FAIL.
- [ ] **Step 3: Implement** per the Interfaces block. All reads via the `os.Root` with the 1 MiB / regular-file rule.
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(check): resolve imports to project files`

---

### Task 4: Rule engine, git baseline and project check

**Files:**
- Create: `internal/check/check.go`, `internal/check/baseline.go`, `internal/check/message.go`
- Test: `internal/check/check_test.go`, `internal/check/baseline_test.go`

**Interfaces:**
- Consumes: `Rules`, `Match` (Task 1); `ParseImports`, `LangOf` (Task 2); `Resolver` (Task 3).
- Produces:
  - `type Violation struct { Rule string \`json:"rule"\`; File string \`json:"file"\`; Line int \`json:"line,omitempty"\`; Text string \`json:"text,omitempty"\`; Target string \`json:"target,omitempty"\`; Problem string \`json:"problem"\`; Fix string \`json:"fix"\`; Why string \`json:"why"\`; Existing bool \`json:"existing"\` }` — `Rule` is `"size"`, `"front-door"` or `"forbid"`.
  - `type Project struct { Dir string; Root *os.Root; Rules Rules; RulesFound bool; Resolver *Resolver }` and `func OpenProject(dir string) (*Project, error)` (`Close()` too).
  - `func (p *Project) CheckFile(rel string, now, base []byte, baseFound bool) []Violation` — all violations of `now`, each marked `Existing` or new. Size: a violation iff `lines(now) > MaxLines`; **new** iff `!baseFound || lines(now) > lines(base)`, else Existing. Imports: key `(rule, Target)`; Existing iff the base content yields a violation with the same key.
  - `func lines(b []byte) int` — count of `\n`, +1 if the last byte is not `\n` and len>0.
  - `func Baseline(dir, ref, rel string) (content []byte, found bool, err error)` — `git -C dir show <ref>:<rel>`; not a repo / no git / unknown ref / path not at ref → `nil, false, nil`. Content capped at 1 MiB.
  - `func ResolveBase(dir, ref string) string` — `""` → `"HEAD"`; an all-zero SHA → `"HEAD~1"` if it exists else `""` (empty baseline); otherwise `git merge-base <ref> HEAD`, falling back to `ref`.
  - `func ChangedFiles(dir, base string) ([]string, bool)` — `git diff --name-only <base>` plus `git ls-files --others --exclude-standard`; `false` when git is unavailable (caller then walks every file).
  - `type Report struct { Root string \`json:"root"\`; Base string \`json:"base"\`; RulesFound bool \`json:"rulesFound"\`; Violations []Violation \`json:"violations"\` }` and `func (r Report) New() []Violation`
  - `func CheckProject(dir string, opts Options) (Report, error)` with `type Options struct { Base string; All bool }` — without `All`, checks only `ChangedFiles` (or every file when git is unavailable); with `All`, walks every non-ignored file and includes existing violations.
  - `func Format(v Violation) string` — the four-line message from the spec (Global Constraints).

Size rule scope: only source files, by extension: the three import languages plus `.rs .java .kt .kts .cs .cpp .cc .cxx .hpp .h .c .swift .rb .php .ex .exs .gleam .zig .hs .ml .mli .lua .nim .odin .tf .sh .bash .vue .svelte .css .scss .html .templ .sql`. Files over 1 MiB are skipped. `Rules.Ignore` applies to every rule.

Front door: target T is inside feature D when `D` is a directory matched by a `Features` glob and T has prefix `D/` (or equals `D` for a Go package dir); the importer F is outside D. Allowed T: `D` itself, `D/index.{ts,tsx,js,jsx,mjs}`, `D/__init__.py`. Anything else in D → violation. Message fix: `import from "<D as the spec would spell it>" and export what you need from <D>/index.ts` (Python: `<D>/__init__.py`; Go: `move what you need into package <D>`); why: `features talk through a front door, so one can change inside without breaking the others`.

Forbid: F matches `From` and T matches `To` → violation; why = `Forbid.Why` or `this import is forbidden by .forge/check.json`; fix: `remove this import; if <F> needs it, move the shared part somewhere both may import`.

Size fix: `split <file> before adding more: move a self-contained part (a component, a group of helpers) into its own file next to it`; why: `files past <N> lines are hard to read and review (pstack's 1k-line rule)`.

- [ ] **Step 1: Write the failing tests**
  - `TestSizeRatchet`: maxLines 10; base 12 lines, now 12 → existing; now 13 → new; base 5, now 11 → new; no base, now 11 → new; now 10 → none.
  - `TestFrontDoor`: features `src/modules/*`; `app/garage.tsx` importing `@/src/modules/trips/logic` → one new `front-door` violation with Line, Text and Target `src/modules/trips/logic.ts`; importing `@/src/modules/trips` → none; `src/modules/trips/ui.tsx` importing `./logic` → none; same bad import present in base → Existing.
  - `TestForbid`: `{"from":"**/logic.ts","to":"**/ui.tsx","why":"business rules never import screens"}` → violation whose Why is that text.
  - `TestSizeRuleSkipsNonSourceAndHugeFiles`: a 5,000-line `package-lock.json` and a 2 MiB `.ts` → no violations, no error.
  - `TestCheckFileWithoutGit`: project not under git → `Baseline` returns found=false; a 1,200-line new file → new violation.
  - `TestBaselineNoCommits`: `git init` with no commits → `Baseline(dir,"HEAD",…)` = nil,false,nil; `ResolveBase(dir, "0000000000000000000000000000000000000000")` = `""`.
  - `TestCheckProjectOnlyChangedFiles`: commit a 1,200-line file, then add a new 1,100-line file → default report has only the new file; `All:true` also lists the old one with Existing=true and `len(r.New())==1`.
  - `TestFormat`: the front-door violation formats exactly as the spec's message block.
  (Tests that need git call `t.Skip` when `exec.LookPath("git")` fails.)
- [ ] **Step 2: Run** `go test ./internal/check` — Expected: FAIL on the new tests.
- [ ] **Step 3: Implement** per the Interfaces block.
- [ ] **Step 4: Run** `go test ./internal/check` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(check): check files against the rules with a git baseline`

---

### Task 5: Hook mode

**Files:**
- Create: `internal/check/hook.go`
- Test: `internal/check/hook_test.go`, `internal/check/testdata/hook-edit.json`, `internal/check/testdata/hook-write.json`

**Interfaces:**
- Consumes: `OpenProject`, `CheckFile`, `Baseline`, `Format`, `RulesPath` (Tasks 1, 4).
- Produces: `func RunHook(stdin io.Reader, stderr io.Writer) int` — returns the exit code.

Behaviour: decode `{"cwd": …, "tool_name": …, "tool_input": {"file_path": …}}` (ignore other fields; missing `file_path` → 0). Make the path absolute against `cwd` if relative, `filepath.Clean` it. Walk up from its directory to the nearest dir containing `.forge/check.json`; none → 0. File missing (deleted), outside root, or ignored → 0. Bad rules file → stderr `forge check: .forge/check.json: <error>` and 2. Otherwise read the file, `Baseline(projectDir, "HEAD", rel)`, `CheckFile`; for each new violation write `Format(v)` separated by a blank line, return 2; none → 0, nothing written. Never return any other code; recover panics into 0 (a hook must not break a session).

- [ ] **Step 1: Write the failing tests**
  - `TestRunHookNewViolation`: fixture project with `.forge/check.json` `{"maxLines":5}` and a 6-line `a.ts` not in git; event from `testdata/hook-write.json` with the path substituted → code 2, stderr starts `forge check: a.ts`.
  - `TestRunHookClean` → 0 and empty stderr.
  - `TestRunHookNoRulesFile` → 0, empty.
  - `TestRunHookWindowsAndRelativePaths`: the same file given as a relative path plus `cwd`, and (on Windows) with backslashes and a lower-case drive letter → same result as the absolute path.
  - `TestRunHookBadRulesFile`: rules file `{` → 2, stderr contains `.forge/check.json`.
  - `TestRunHookGarbageInput`: stdin `not json` → 0.
- [ ] **Step 2: Run** `go test ./internal/check -run TestRunHook` — Expected: FAIL.
- [ ] **Step 3: Implement** `RunHook`.
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(check): report new violations from a Claude Code hook`

---

### Task 6: `forge check` command and MCP `check` tool

**Files:**
- Create: `cmd/check.go`
- Modify: `cmd/root.go:32` (register `newCheckCmd()`), `internal/mcp/server.go` (tool definition, `dispatchTool` case, `toolCheck`)
- Test: `cmd/cmd_test.go` (new tests), `internal/mcp/server_test.go` (new test)

**Interfaces:**
- Consumes: `CheckProject`, `Options`, `Report`, `Format`, `RunHook` (Tasks 4–5).
- Produces: CLI `forge check [dir] [--hook] [--base <ref>] [--all] [--json]`; MCP tool `check` with args `{dir (required), base, all}` returning `Report` JSON.

CLI behaviour: `--hook` → `os.Exit(check.RunHook(os.Stdin, os.Stderr))` (other flags ignored). Otherwise `CheckProject(dir or ".", Options{Base: ResolveBase(dir, base), All})`. Without a rules file, first print `No .forge/check.json here: using the defaults for <type> (forge add check turns the inspector on).` (type from `scaffold.Detect`, defaults from `check.DefaultRules(type)` — `OpenProject` takes the rules as loaded; the cmd layer substitutes defaults when `RulesFound` is false). Print each violation with `Format`, existing ones under a `Existing (not blocking):` heading. Summary line `N new, M existing`. New > 0 → set `cmd.SilenceErrors = true` and return `errViolations` (exit 1, no `Error:` line). `--json` prints the `Report`.

- [ ] **Step 1: Write the failing tests**
  - `TestCheckCommandReportsNewViolation` (cmd): temp project with rules `{"maxLines":3}` and a 4-line `main.go` → error returned, output contains `forge check: main.go` and `1 new, 0 existing`.
  - `TestCheckCommandClean` → nil error, `0 new, 0 existing`.
  - `TestCheckCommandNoRulesUsesDefaults` → output contains `No .forge/check.json here`.
  - `TestMCPCheckTool` (mcp): `tools/list` includes `check`; `tools/call check {"dir": <fixture>}` returns JSON with `"violations"` holding one entry with `"rule":"size"`.
- [ ] **Step 2: Run** `go test ./cmd ./internal/mcp -run 'Check'` — Expected: FAIL.
- [ ] **Step 3: Implement** `cmd/check.go`, the registration, and `toolCheck` (decode args, `CheckProject`, `toolJSON(report)`).
- [ ] **Step 4: Run** the same — Expected: PASS. Also `go run . check --help` shows the four flags.
- [ ] **Step 5: Commit** `feat: add the forge check command and MCP tool`

---

### Task 7: The `check` component, CI workflow and pinned action

**Files:**
- Create: `internal/scaffold/templates/extras/check/common/.forge/check.json.tmpl`, `internal/scaffold/templates/extras/check/common/.github/workflows/forge-check.yml.tmpl`, `action.yml` (repo root)
- Modify: `internal/scaffold/components.go` (new component), `internal/scaffold/scaffold.go` (`templateFuncs` gains `checkRules`; `Options.ForgeVersion`, set in `Normalize`; `const ForgeActionVersion = "0.22.0"`), `internal/scaffold/upgrade.go:433` (`templateVersionVars` maps `<% .ForgeVersion %>`), `cmd/generate.go` (`forge new`/`init` also render the `check` extra), `internal/mcp/server.go` (`new_project` likewise)
- Test: `internal/scaffold/components_test.go`, `internal/scaffold/upgrade_test.go`, `internal/scaffold/sync_test.go`, `cmd/cmd_test.go`

**Interfaces:**
- Consumes: `check.DefaultRules`, `check.MarshalRules` (Task 1).
- Produces: component `{Name: "check", Description: "Structure inspector: .forge/check.json rules and a CI workflow (forge check)", Extra: "check", NextSteps: [...]}` applying to every type; `scaffold.ForgeActionVersion`.

`check.json.tmpl` is exactly `<% checkRules .Type %>` (`checkRules` = `string(check.MarshalRules(check.DefaultRules(t)))`). `forge-check.yml.tmpl`:

```yaml
name: forge check
on:
  push:
    branches: [main]
  pull_request:
permissions:
  contents: read
jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
      - uses: DanielTso/forge@v<% .ForgeVersion %>
      - run: forge check --base "${{ github.event_name == 'pull_request' && github.event.pull_request.base.sha || github.event.before }}"
```

`action.yml` (composite, `name: forge`, no inputs): one bash step that takes the version from `${{ github.action_ref }}` (strip a leading `v`; fail with a clear message if it is not `X.Y.Z`), maps `runner.arch` X64→amd64, ARM64→arm64 (Linux only; other OS → fail with "forge's action runs on Linux runners"), downloads `forge_<ver>_linux_<arch>.tar.gz` and `checksums.txt` from `https://github.com/DanielTso/forge/releases/download/v<ver>/`, verifies with `sha256sum --ignore-missing -c checksums.txt`, extracts into `$RUNNER_TEMP/forge`, appends that dir to `$GITHUB_PATH`.

NextSteps (exact):
- `Install the Claude Code plugin once, so Claude hears about problems as it edits: /plugin marketplace add DanielTso/forge, then /plugin install forge@forge`
- `Run forge check --all to see what is already over the rules (existing problems never block).`

- [ ] **Step 1: Write the failing tests**
  - `TestCheckComponentRendersForEveryType` (components_test): for each type in `Types()`, `RenderComponent(opts, check)` yields `.forge/check.json` (valid JSON, `maxLines` 1000) and `.github/workflows/forge-check.yml` containing `DanielTso/forge@v` + `ForgeActionVersion`.
  - `TestNewIncludesCheck` (cmd): `forge new demo-app -t nextjs` writes `.forge/check.json` whose `features` include `src/modules/*`.
  - `TestDoctorListsMissingCheck`: an existing project without `.forge/check.json` → doctor's missing list includes `check`; `forge-check.yml` does not count as CI.
  - `TestUpgradeBumpsForgeAction` (upgrade_test): a project workflow pinned `DanielTso/forge@v0.21.0` → `PlanUpgrade` changes it to `v` + `ForgeActionVersion`.
  - `sync_test`: `TestTemplateAndCIVersionsInSync` still passes; if it requires every template action in forge's own workflows, exempt `DanielTso/forge` with a comment saying the template pins forge's own release.
- [ ] **Step 2: Run** `go test ./internal/scaffold ./cmd -run 'Check|NewIncludesCheck|Doctor|Upgrade|Sync'` — Expected: the new tests FAIL.
- [ ] **Step 3: Implement** the files and modifications above. Verify `compareVersions` orders `0.21.0` < `0.22.0` for a three-part `uses:` ref; extend it if not.
- [ ] **Step 4: Run** `go test -short ./...` — Expected: PASS. `actionlint` on a rendered `forge-check.yml` and on `action.yml` → no findings.
- [ ] **Step 5: Commit** `feat: add the check component, its CI workflow and the forge action`

---

### Task 8: Claude Code plugin

**Files:**
- Create: `.claude-plugin/marketplace.json`, `plugins/forge/.claude-plugin/plugin.json`, `plugins/forge/hooks/hooks.json`
- Test: `internal/check/plugin_test.go`

`marketplace.json`: `{"name":"forge","owner":{"name":"DanielTso"},"plugins":[{"name":"forge","source":"./plugins/forge","description":"forge check after every edit: Claude hears about new structure problems while the change is small."}]}`. `plugin.json`: `name "forge"`, `description` as above, `version` = `ForgeActionVersion`, `license "MIT"`, `repository`. `hooks.json`:

```json
{
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "Edit|Write|MultiEdit",
        "hooks": [
          { "type": "command", "shell": "bash",
            "command": "command -v forge >/dev/null 2>&1 || exit 0; exec forge check --hook" }
        ]
      }
    ]
  }
}
```

- [ ] **Step 1: Write the failing test** `TestPluginFilesAgree`: all three files parse; marketplace plugin name == plugin.json name == `"forge"`; `source` dir exists; hooks.json command contains `forge check --hook`; plugin.json `version` == `scaffold.ForgeActionVersion` (keeps the plugin and the CI pin released together).
- [ ] **Step 2: Run** `go test ./internal/check -run TestPluginFilesAgree` — Expected: FAIL.
- [ ] **Step 3: Create** the three files.
- [ ] **Step 4: Run** — Expected: PASS. Then `claude plugin validate plugins/forge` if that command exists in the installed Claude Code; record the output.
- [ ] **Step 5: Commit** `feat: ship forge as a Claude Code plugin with the check hook`

---

### Task 9: Prove it on the real thing, then docs

**Files:**
- Modify: `README.md`, `skills/forge/SKILL.md`, `docs/forge-guide.html`, `scripts/wiki/mkwiki.py`, `CHANGELOG.md` (`## [Unreleased]` → Added), `CLAUDE.md` (architecture: `internal/check`, plugin, action), the spec (status → implemented)

- [ ] **Step 1: Hook speed.** Build forge; in a throwaway Next.js-style project with a committed 900-line file and `.forge/check.json`, pipe a recorded Edit event to `forge check --hook` 20 times on Windows (`Measure-Command`). Expected: median under 200 ms. Record the numbers in the CHANGELOG entry's PR notes, not the CHANGELOG.
- [ ] **Step 2: Real Claude session.** Install the plugin from the local checkout (`/plugin marketplace add C:\dev\forge\forge`, `/plugin install forge@forge`), open Claude Code in the throwaway project, ask it to add a screen in `app/` that imports `src/modules/trips/logic`. Expected: the hook's message appears to Claude and Claude rewrites the import through `src/modules/trips/index.ts`. Save the transcript excerpt.
- [ ] **Step 3: `/verify`.** Run the project's verify skill over `forge check`, `forge check --all`, `forge add check`, `forge new -t nextjs` and the MCP `check` tool. Expected: recorded outputs match the spec's messages.
- [ ] **Step 4: Ask Daniel** before running `forge check --all` read-only on motorlog. Only with his yes; it writes nothing.
- [ ] **Step 5: Docs.** CHANGELOG under `[Unreleased]` → Added: `forge check`, the `check` component, the Claude Code plugin, the `DanielTso/forge` action (credit pstack for the 1k-line rule). README: a short "Keep it clean while you build" section with the plugin install lines. SKILL.md: the command, flags, MCP tool and component. Guide and wiki: the new command and component count 16.
- [ ] **Step 6: Gate.** `go vet ./...`, `go test -short ./...`, `golangci-lint run` (or `make check` where `make` exists). Expected: clean.
- [ ] **Step 7: Commit** `docs: document forge check, the plugin and the action`. Then stop: releasing v0.22.0 (CHANGELOG version, tag, wiki, winget PR, reels) is Daniel's call, done with the usual release steps after he approves.
