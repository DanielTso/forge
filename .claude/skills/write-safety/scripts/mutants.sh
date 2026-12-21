#!/usr/bin/env bash
# mutants.sh: prove the write-safety harness can fail. Each mutant is a one-line break of
# internal/scaffold/scaffold.go that defeats one property; the harness must report that property.
#
#   .claude/skills/write-safety/scripts/mutants.sh           # all mutants
#   .claude/skills/write-safety/scripts/mutants.sh M3        # one mutant
#
# scaffold.go is copied aside first and restored byte-for-byte on exit (also on Ctrl-C or error), so
# uncommitted edits survive. A mutant whose pattern no longer matches is reported as DRIFTED: the code
# moved, so update the pattern below to the new code before trusting the harness.
set -uo pipefail

repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
target="$repo/internal/scaffold/scaffold.go"
check="$repo/.claude/skills/write-safety/scripts/check.sh"
backup="$target.write-safety-backup"

[ -e "$backup" ] && { echo "mutants: $backup exists (an earlier run died?). Compare it with scaffold.go, restore by hand, delete it, then rerun." >&2; exit 2; }
cp -p "$target" "$backup" || exit 2
restore() { cp -p "$backup" "$target" && rm -f "$backup"; }
trap restore EXIT INT TERM

# id | property it must trip | perl substitution applied to scaffold.go (-0 slurps the whole file)
# M5 and M6 first drop rejectSymlinksUnder's non-regular-file refusal, or no directory reaches rename.
mutants=(
  'M1|P2 no clobber|s/func Write\(dir string, files \[\]File, force bool\) error \{\n\tif !force \{/func Write(dir string, files []File, force bool) error {\n\tif false {/'
  'M2|P1 all-or-nothing|s/\t\tif err := rejectSymlinksUnder\(dir, f.Path\); err != nil \{\n\t\t\treturn err\n\t\t\}\n\t\twrite = append/\t\twrite = append/'
  'M3|P3 containment|s/(func rejectSymlinksUnder\(dir, rel string\) error \{\n)/$1\treturn nil\n/'
  'M4|P4 keep CLAUDE.md|s/\t\tif f.KeepExisting && exists\(dir, f.Path\) \{\n\t\t\tcontinue\n\t\t\}\n//'
  'M5|P5 force scope|s/\tif !info.Mode\(\).IsRegular\(\) \{\n\t\treturn fmt.Errorf\("%s exists and is not a regular file", filepath.ToSlash\(clean\)\)\n\t\}\n//; s/(\tif err := os.Rename\(tmpName, target\); err != nil \{)/\t_ = os.RemoveAll(target)\n$1/'
  'M6|P6 no litter|s/\tif !info.Mode\(\).IsRegular\(\) \{\n\t\treturn fmt.Errorf\("%s exists and is not a regular file", filepath.ToSlash\(clean\)\)\n\t\}\n//; s/(\tif err := os.Rename\(tmpName, target\); err != nil \{\n)\t\t_ = os.Remove\(tmpName\)\n/$1/'
  'M7|P7 complete on success|s/tmp.Chmod\(mode\)/tmp.Chmod(0o600)/'
)

# Total violations of one property across every leg in a check.sh transcript.
count() { grep -o "$1: [0-9]* violation" <<<"$2" | awk '{s += $(NF-1)} END {print s + 0}'; }

# Known findings in the unmodified code also show up under a mutant, so a mutant is caught only when
# its property's count rises above this baseline.
baseline=$("$check" 2>&1)

only=${1:-}
fail=0
for m in "${mutants[@]}"; do
  IFS='|' read -r id prop sub <<<"$m"
  [ -n "$only" ] && [ "$only" != "$id" ] && continue
  cp -p "$backup" "$target"
  perl -0pi -e "$sub" "$target"
  if cmp -s "$backup" "$target"; then
    echo "$id DRIFTED: pattern for '$prop' no longer matches scaffold.go"; fail=1; continue
  fi
  out=$("$check" 2>&1)
  before=$(count "$prop" "$baseline"); after=$(count "$prop" "$out")
  if [ "$after" -gt "$before" ]; then
    echo "$id caught: $prop $before -> $after violation(s)"
  elif grep -q 'no symlink privilege' <<<"$out" && grep -q 'linux leg SKIPPED' <<<"$out"; then
    echo "$id UNPROVEN: '$prop' not reported and symlink states were skipped on this machine"; fail=1
  else
    echo "$id MISSED: harness did not report '$prop'"; echo "$out" | tail -15; fail=1
  fi
done
exit "$fail"
