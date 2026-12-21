---
name: write-safety
description: Exhaustively checks forge's file-writing promise (scaffold.Write, used by forge new/init/add and the MCP new_project/add_components tools) against every pre-existing filesystem state in a bounded universe — no overwrite without --force, all-or-nothing on refusal, never through symlinks, never touching an existing CLAUDE.md. Use before merging any change to Write, Conflicts, checkParentDirs, rejectSymlinksUnder, writeFileAtomic, exists, Kept, or File.KeepExisting in internal/scaffold/scaffold.go, or to how cmd/add.go, cmd/generate.go or internal/mcp/server.go call them.
---

# Write safety

## The promise and the harm

**Property.** When forge writes a project, it touches only paths inside the target directory. It never
alters anything that already existed unless `--force` is given, and even then only regular files at paths
forge writes. An existing `CLAUDE.md` is never touched. A refusal leaves the disk exactly as it was.

**Harm if broken.** `forge init` or `forge add` is run inside a user's existing repository. One slip here
silently destroys their files, or writes through a symlink into some other directory.

## What is checked, and how

The tool is bounded exhaustive checking of the real code, on a real filesystem. Go has no verifier that
models filesystem semantics, and the failure modes are filesystem-level: `Lstat` results, symlinks, a file
where a directory should be, `rename` over a directory. So the harness
[`harness/write_safety_test.go`](harness/write_safety_test.go) calls the real `scaffold.Write` once for
every case in this universe:

- **Paths.** The file list is a `KeepExisting` `CLAUDE.md`, a top-level `a`, and a nested `d/b`. That is
  one of each kind Render produces.
- **Pre-existing state.** `CLAUDE.md`, `a` and `d` can each be absent, a regular file, a directory, a
  symlink to an outside file, a symlink to an outside directory, or a dangling symlink. `d` can also be a
  symlink to an outside directory that already holds `b`. When `d` is a directory, `d/b` takes any of the
  first six. That gives 396 states. On Windows each of these paths can also be a junction (`mklink /J`) to an
  outside directory, and `d` a junction to the directory that holds `b`: 290 more states, 686 in all. Off
  Windows the junction states are skipped and the log says so.
- **Flags and order.** Each state runs with `force` false and true, and with the file list in sorted
  order (what `new`/`init` pass) and reversed order. `add` passes component order, which is not sorted.
  That makes 2,744 runs on Windows and 1,584 on Linux.
- **Evidence.** For each run, the whole temp tree (project plus an `outside/` directory that the symlinks
  point into) is snapshotted before and after without following links (a junction is recorded as a link). A snapshot records type, content
  hash, link target and permissions. Then seven properties are checked:

| ID | Property (plain words) | Code it guards |
|---|---|---|
| P1 all-or-nothing | A Write that fails (in this universe, always a refusal) leaves the disk exactly as it found it, with or without `--force`. | `Write` (conflict check before any write), `Conflicts`, `checkParentDirs` |
| P2 no clobber | Without `--force`, nothing that existed before is altered or removed. | `Write`, `Conflicts` |
| P3 containment | Nothing outside the project directory changes, with or without `--force`. | `rejectSymlinksUnder`, `writeFileAtomic` |
| P4 keep CLAUDE.md | An existing `CLAUDE.md` of any kind is left as it is, also with `--force`. | `Write`'s `KeepExisting` skip, `exists`, `Conflicts` |
| P5 force scope | `--force` replaces only regular files at paths forge writes, never a directory or a symlink. | `rejectSymlinksUnder`, `writeFileAtomic` (`rename` over a dir fails) |
| P6 no litter | No `.forge-*` temp file survives, whether Write succeeded or failed. | `writeFileAtomic` error paths |
| P7 complete on success | A nil error means every file is there with forge's exact content and mode (mode on non-Windows only). | `writeFileAtomic` |

A failure prints, per property, the count and the first three counterexamples. Each one is told as the
pre-existing state, the `Write` call and its error, and which nodes changed.

## Run it

```sh
.claude/skills/write-safety/scripts/check.sh
```

About 3 minutes on Windows, where each junction is made by a `cmd /c mklink /J` call, and about 3 seconds
on the Linux leg. It needs Go and git bash; on Windows it also needs WSL.

- **Host leg.** `go test -count=1 -v -run TestWriteSafety ./.claude/skills/write-safety/harness` with the
  repo's Go. The package sits under `.claude/`, so `go test ./...` and golangci-lint never see it.
- **Linux leg, Windows only.** Creating symlinks on Windows needs Developer Mode, so without it the host
  leg skips the 351 symlink states and says so. With Developer Mode on, the host leg covers all 686. `check.sh` then cross-compiles the harness
  (`GOOS=linux go test -c`) to `C:/tmp/write-safety/` and runs it in the default WSL distro with
  `WRITE_SAFETY_REQUIRE_SYMLINKS=1`. Pick another distro with `WRITE_SAFETY_WSL_DISTRO`. If WSL is
  missing, the leg reports `SKIPPED` and the check fails: symlink states unverified is not a pass.
- On Linux and macOS the host leg requires symlinks and covers everything.

Prove the harness can still fail (run it after editing the harness or the guarded code):

```sh
.claude/skills/write-safety/scripts/mutants.sh        # or: mutants.sh M3
```

It takes about 20 minutes. It applies seven one-line breaks of `scaffold.go`, one per property, and requires each property's
violation count to rise above an unmodified baseline. It restores `scaffold.go` byte for byte on exit,
even on error or Ctrl-C. The breaks are:

- M1: the `!force` conflict check disabled.
- M2: Write's symlink pre-check dropped.
- M3: `rejectSymlinksUnder` returns nil.
- M4: the `KeepExisting` skip dropped.
- M5: the non-regular-file refusal dropped, and `RemoveAll(target)` before rename.
- M6: the non-regular-file refusal dropped, and the temp file kept on rename failure.
- M7: mode 0600.

There is no mutant for `os.ModeIrregular` in `linkModes`. Dropping it was tried and every property still
holds: a junction is still refused as a non-directory parent or a non-regular target, only with a less
specific message. The bit governs the wording of the refusal, not whether it happens.

`DRIFTED` means a pattern no longer matches the code: update the pattern in `mutants.sh` to the new
code. `MISSED` means the harness has a hole: fix the harness.

## Read a failure: real bug or modelling error?

- **The harness changed nothing in product code**, so a new violation after a product change is a real
  behaviour change. Read the counterexample: the pre-existing state, the call, and what changed. Then
  replay it with the real CLI using `/verify`, for example `forge init` or `forge add <component>` in a
  directory laid out the same way.
- **Modelling error** means the harness's idea of the promise is wrong, not the code. Example: you meant
  `--force` to replace a directory. In that case, change the property in the harness, say why in the
  commit, and rerun `mutants.sh`.
- Never make a property pass by narrowing `states()`, dropping a leg, or adding a skip. Those are the
  scope of the claim.
- At the sync commit both legs pass with no violations, so any violation on either leg is new.

## Coverage record

- **Covered code**, all in `internal/scaffold/scaffold.go`:
  - `Write`, `Conflicts`, `checkParentDirs`, `rejectSymlinksUnder`, `linkModes`, `writeFileAtomic`, `exists`
  - `File.KeepExisting` and `keepExistingPaths`
- **Callers it stands for:**
  - `cmd/generate.go` (`new`, `init`: `scaffold.Write(dir, files, g.force)`)
  - `cmd/add.go` (`add`: component-ordered, de-duplicated files)
  - `internal/mcp/server.go` (`new_project`, `add_components`)
- **Sync commit: `d94e03f`.** At this commit the harness was confirmed to describe the covered code. To
  see whether it needs another look:
  `git log --oneline d94e03f..HEAD -- internal/scaffold/scaffold.go cmd/add.go cmd/generate.go internal/mcp/server.go`.
  For each commit that changed a covered function or its callers' use of `Write`, confirm the properties
  still state the intended promise. Then run `check.sh` and `mutants.sh`. Move the sync commit forward
  only after both say the harness still describes the code. Use `/maintain-formal-verification-skill`
  for that pass.
- **Tool versions at sync:** Go 1.27.5 (windows/amd64 host, Developer Mode on), WSL Ubuntu 24.04 (Linux leg).

## Not covered

- **Concurrency.** Another process changing the directory between `Conflicts` and `rename`
  (time-of-check to time-of-use). The harness runs forge alone.
- **Hard links, and reparse points other than symlinks and junctions** (`linkModes` refuses every
  name-surrogate reparse point, but only junctions are modelled); case-insensitive name clashes (`A` vs `a`);
  file systems other than NTFS and ext4; permission-denied directories; FIFOs, sockets and devices at a target
  path (refused by code, not modelled).
- **I/O errors while writing.** A read-only or locked file, or a full disk, fails `rename` or `CreateTemp`
  after earlier files were written. The harness models no I/O errors, so P1 covers refusals only.
- **Write order** beyond sorted and reversed, deeper nesting than one directory, and more than three
  files. The properties are per-path, so larger lists combine the same cases, but this is not proven.
- **Rendering** (what is in the files) and detection. Also `forge upgrade`, which rewrites existing
  workflow/Dockerfile files by design. It shares `writeFileAtomic` and `rejectSymlinksUnder`, so a break
  in those shows up here, but `upgrade` itself is never run by the harness.
- **The CLI's dry-run paths** (they call `Conflicts` only). Use `/verify` for those.
