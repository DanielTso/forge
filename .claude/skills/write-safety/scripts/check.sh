#!/usr/bin/env bash
# check.sh: run the write-safety harness against the real scaffold.Write.
#
#   .claude/skills/write-safety/scripts/check.sh            # host leg, plus a Linux leg in WSL on Windows
#   WRITE_SAFETY_LEGS=host .claude/skills/write-safety/scripts/check.sh   # host leg only
#
# The host leg runs `go test` on this machine. Symlink states need symlink privilege; without it (Windows
# without Developer Mode) they are skipped and the log says how many. On Windows the Linux leg cross-compiles
# the harness and runs it in WSL with WRITE_SAFETY_REQUIRE_SYMLINKS=1, so every state is covered somewhere.
# On Linux/macOS the host leg already requires symlinks. Exit status: 0 only if every leg that ran passed.
set -uo pipefail

repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
pkg=./.claude/skills/write-safety/harness
legs=${WRITE_SAFETY_LEGS:-all}
status=0

scratch() {
  if [ -n "${WRITE_SAFETY_TMP:-}" ]; then echo "$WRITE_SAFETY_TMP"
  elif [ -d /c/tmp ]; then echo /c/tmp/write-safety
  else echo "${TMPDIR:-/tmp}/write-safety"; fi
}

on_windows() { case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) return 0 ;; *) return 1 ;; esac; }

wsl_ok() { on_windows && command -v wsl.exe >/dev/null 2>&1 && wsl.exe -e true >/dev/null 2>&1; }

cd "$repo" || exit 2
echo "write-safety: $(go version), commit $(git rev-parse --short HEAD)$( [ -n "$(git status --porcelain -- internal/scaffold)" ] && echo ' (internal/scaffold has uncommitted changes)')"

echo "== host leg ($(go env GOOS)/$(go env GOARCH))"
if on_windows; then
  go test -count=1 -v -run TestWriteSafety "$pkg" || status=1
else
  WRITE_SAFETY_REQUIRE_SYMLINKS=1 go test -count=1 -v -run TestWriteSafety "$pkg" || status=1
fi

if [ "$legs" = all ] && on_windows; then
  if wsl_ok; then
    out=$(scratch); mkdir -p "$out"
    bin="$out/write-safety.linux.test"
    echo "== linux leg (WSL${WRITE_SAFETY_WSL_DISTRO:+ $WRITE_SAFETY_WSL_DISTRO})"
    if GOOS=linux GOARCH=amd64 go test -c -o "$bin" "$pkg"; then
      wbin="/mnt/$(cygpath -m "$bin" | sed -E 's#^([A-Za-z]):#\L\1#')"
      MSYS_NO_PATHCONV=1 wsl.exe ${WRITE_SAFETY_WSL_DISTRO:+-d "$WRITE_SAFETY_WSL_DISTRO"} -- \
        env WRITE_SAFETY_REQUIRE_SYMLINKS=1 "$wbin" -test.run TestWriteSafety -test.v -test.count=1 || status=1
    else
      status=1
    fi
  else
    echo "== linux leg SKIPPED: no working WSL distro; symlink states are unverified on this machine"
    status=1
  fi
fi

[ "$status" = 0 ] && echo "write-safety: PASS" || echo "write-safety: FAIL (see counterexamples above)"
exit "$status"
