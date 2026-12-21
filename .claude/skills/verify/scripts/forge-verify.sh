#!/usr/bin/env bash
# forge-verify.sh: build the forge binary from this checkout and drive it like a user, recording evidence.
#
#   forge-verify.sh start                          # build, create a run dir, print `export FORGE_VERIFY_RUN=...`
#   forge-verify.sh doctor                         # is this run worth driving? (read-only)
#   forge-verify.sh cli <label> [--cwd <rel>] [--stdin <file>] -- <forge args...>
#   forge-verify.sh mcp <label> <requests.jsonl>   # pipe newline-delimited JSON-RPC into `forge mcp`
#   forge-verify.sh snapshot <label> <rel-dir>     # sorted file list + sha256 of every file under work/<rel-dir>
#   forge-verify.sh cleanup                        # delete bin/ and work/, keep evidence/
#
# Every command except `start` needs FORGE_VERIFY_RUN (printed by `start`). Paths given to --cwd and
# snapshot are relative to $FORGE_VERIFY_RUN/work. Evidence lands in $FORGE_VERIFY_RUN/evidence/<label>/.
set -euo pipefail

die() { echo "forge-verify: $*" >&2; exit 2; }

repo_root() { git -C "$(dirname "$0")" rev-parse --show-toplevel; }

verify_root() {
  if [ -n "${FORGE_VERIFY_ROOT:-}" ]; then echo "$FORGE_VERIFY_ROOT"
  elif [ -d /c/tmp ]; then echo /c/tmp/forge-verify            # Windows (git bash): off OneDrive
  else echo "${TMPDIR:-/tmp}/forge-verify"; fi
}

need_run() {
  [ -n "${FORGE_VERIFY_RUN:-}" ] || die "FORGE_VERIFY_RUN is not set; run 'forge-verify.sh start' and eval its export line"
  [ -f "$FORGE_VERIFY_RUN/meta.txt" ] || die "$FORGE_VERIFY_RUN is not a forge-verify run (no meta.txt)"
}

bin_path() { echo "$FORGE_VERIFY_RUN/bin/forge$(go env GOEXE)"; }

# Native path for arguments handed to forge (on Windows, C:/... rather than /c/...).
native() { if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else echo "$1"; fi; }

sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

# A digest of the checkout's source as the build sees it: HEAD, uncommitted edits, and untracked files
# (this skill's own .claude/ dir excluded). doctor compares it to the one recorded at build time.
source_state() {
  local repo=$1
  {
    git -C "$repo" rev-parse HEAD
    git -C "$repo" diff HEAD -- . ':!.claude'
    git -C "$repo" ls-files -o --exclude-standard -- . ':!.claude' | while IFS= read -r f; do
      echo "$f"; sha256 < "$repo/$f"
    done
  } | sha256 | cut -c1-16
}

cmd_start() {
  local root repo sha dirty run
  root=$(verify_root); repo=$(repo_root)
  sha=$(git -C "$repo" rev-parse --short HEAD)
  dirty=""; [ -n "$(git -C "$repo" status --porcelain -- . ':!.claude')" ] && dirty="-dirty"
  run="$root/$(date +%Y%m%d-%H%M%S)-$$"
  mkdir -p "$run/bin" "$run/work" "$run/evidence"
  export FORGE_VERIFY_RUN="$run"
  (cd "$repo" && go build -ldflags "-X github.com/DanielTso/forge/cmd.version=verify -X github.com/DanielTso/forge/cmd.commit=$sha$dirty" -o "$(bin_path)" .)
  {
    echo "repo=$repo"
    echo "commit=$sha$dirty"
    echo "source=$(source_state "$repo")"
    echo "go=$(go version)"
    echo "started=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  } > "$run/meta.txt"
  echo "export FORGE_VERIFY_RUN='$run'"
}

cmd_doctor() {
  need_run
  local bin want got ok=1
  bin=$(bin_path)
  want=$(sed -n 's/^commit=//p' "$FORGE_VERIFY_RUN/meta.txt")
  if [ -x "$bin" ]; then
    got=$("$bin" --version)
    if [ "$got" = "forge verify ($want)" ]; then echo "ok    binary: $got"; else echo "FAIL  binary reports '$got', want 'forge verify ($want)'"; ok=0; fi
  else echo "FAIL  no binary at $bin (run start)"; ok=0; fi
  local built now
  built=$(sed -n 's/^source=//p' "$FORGE_VERIFY_RUN/meta.txt"); now=$(source_state "$(repo_root)")
  if [ "$built" = "$now" ]; then echo "ok    binary matches the checkout's current source ($want)"
  else echo "FAIL  source changed since the binary was built ($want): run start again for a fresh build"; ok=0; fi
  if git -C "$FORGE_VERIFY_RUN/work" rev-parse --show-toplevel >/dev/null 2>&1; then
    echo "FAIL  work dir is inside a git repo, so forge new skips git init: set FORGE_VERIFY_ROOT outside any repo"; ok=0
  else echo "ok    work dir outside any git repo: $FORGE_VERIFY_RUN/work"; fi
  if command -v git >/dev/null 2>&1; then echo "ok    git: $(git --version)"; else echo "warn  git not on PATH: forge new will print 'Skipped git init'"; fi
  local who; who=$(git config --get user.name || true)
  echo "info  git user.name='${who}' (forge's default --author; pass -a \"Verify Bot\" for stable output)"
  [ "$ok" = 1 ] || exit 1
}

cmd_cli() {
  need_run
  local label=${1:?label}; shift
  local cwd="" stdin=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --cwd) cwd=$2; shift 2 ;;
      --stdin) stdin=$2; shift 2 ;;
      --) shift; break ;;
      *) die "cli: unexpected '$1' (forge args go after --)" ;;
    esac
  done
  local ev="$FORGE_VERIFY_RUN/evidence/$label" dir="$FORGE_VERIFY_RUN/work${cwd:+/$cwd}" code=0
  mkdir -p "$ev" "$dir"
  printf 'cwd: work/%s\n$ forge' "$cwd" > "$ev/cmd.txt"; printf ' %q' "$@" >> "$ev/cmd.txt"; echo >> "$ev/cmd.txt"
  [ -n "$stdin" ] && { cp "$stdin" "$ev/stdin.txt"; echo "stdin: stdin.txt" >> "$ev/cmd.txt"; }
  (cd "$dir" && if [ -n "$stdin" ]; then "$(bin_path)" "$@" < "$stdin"; else "$(bin_path)" "$@" < /dev/null; fi) \
    > "$ev/stdout.txt" 2> "$ev/stderr.txt" || code=$?
  echo "$code" > "$ev/exit.txt"
  echo "== $label: exit $code (evidence: $ev)"
  cat "$ev/stdout.txt"; [ -s "$ev/stderr.txt" ] && { echo "-- stderr:"; cat "$ev/stderr.txt"; }
  return 0
}

cmd_mcp() {
  need_run
  local label=${1:?label} req=${2:?requests.jsonl}
  local ev="$FORGE_VERIFY_RUN/evidence/$label" code=0
  mkdir -p "$ev"
  cp "$req" "$ev/requests.jsonl"
  (cd "$FORGE_VERIFY_RUN/work" && "$(bin_path)" mcp < "$req") > "$ev/responses.jsonl" 2> "$ev/stderr.txt" || code=$?
  echo "$code" > "$ev/exit.txt"
  echo "== $label: forge mcp exit $code, $(wc -l < "$ev/responses.jsonl") response line(s) (evidence: $ev)"
  cat "$ev/responses.jsonl"
}

cmd_snapshot() {
  need_run
  local label=${1:?label} rel=${2:?rel-dir}
  local ev="$FORGE_VERIFY_RUN/evidence/$label" dir="$FORGE_VERIFY_RUN/work/$rel"
  [ -d "$dir" ] || die "snapshot: no directory work/$rel"
  mkdir -p "$ev"
  (cd "$dir" && find . -path ./.git -prune -o -type f -print | LC_ALL=C sort | while IFS= read -r f; do sha256 "$f"; done) > "$ev/files.sha256"
  (cd "$dir" && find . -type d -name .git -prune -print) > "$ev/git-dirs.txt"
  echo "== $label: $(wc -l < "$ev/files.sha256") file(s) under work/$rel (evidence: $ev/files.sha256)"
  cat "$ev/files.sha256"
  [ -s "$ev/git-dirs.txt" ] && echo "git repos: $(tr '\n' ' ' < "$ev/git-dirs.txt")"
  return 0
}

cmd_cleanup() {
  need_run
  case "$PWD/" in "$FORGE_VERIFY_RUN"/*) die "cleanup: cd out of $FORGE_VERIFY_RUN first" ;; esac
  rm -rf -- "$FORGE_VERIFY_RUN/bin" "$FORGE_VERIFY_RUN/work"
  echo "removed bin/ and work/; evidence kept at $(native "$FORGE_VERIFY_RUN")/evidence"
}

case "${1:-}" in
  start) cmd_start ;;
  doctor) cmd_doctor ;;
  cli) shift; cmd_cli "$@" ;;
  mcp) shift; cmd_mcp "$@" ;;
  snapshot) shift; cmd_snapshot "$@" ;;
  cleanup) cmd_cleanup ;;
  native) native "${2:?path}" ;;
  *) sed -n '2,12p' "$0"; exit 2 ;;
esac
