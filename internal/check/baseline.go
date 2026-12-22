package check

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"time"
)

// gitTimeout bounds every git call, so a hook can never hang on a stuck repo.
const gitTimeout = 5 * time.Second

const zeroSHA = "0000000000000000000000000000000000000000"

// git runs git in dir and returns its stdout. Any failure (git missing, not a
// repo, bad ref, timeout) is an error the callers read as "no baseline".
func git(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	return runGit(ctx, dir, args...)
}

// runGit executes one git command; tests replace it to count or fake calls.
var runGit = func(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
}

// Baseline returns the content of rel at ref. Not a repo, no git, an unknown
// ref or a path that is not at ref all give nil, false, nil: no baseline is
// not an error. The content is capped at 1 MiB.
func Baseline(dir, ref, rel string) (content []byte, found bool, err error) {
	if ref == "" || strings.HasPrefix(ref, "-") || rel == "" {
		return nil, false, nil
	}
	out, gerr := git(dir, "show", ref+":./"+rel)
	if gerr != nil {
		return nil, false, nil
	}
	if len(out) > maxRulesSize {
		out = out[:maxRulesSize]
	}
	return out, true, nil
}

// ResolveBase turns a user-supplied ref into the commit to compare against.
// "" means HEAD, or "" (no baseline) when there is no git or no commit. An all-zero SHA (a branch's first push) means HEAD~1, or ""
// (an empty baseline) when that does not exist. Anything else becomes the
// merge-base with HEAD, falling back to the ref itself.
func ResolveBase(dir, ref string) string {
	switch {
	case ref == "":
		if _, err := git(dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err == nil {
			return "HEAD"
		}
		return ""
	case ref == zeroSHA:
		if _, err := git(dir, "rev-parse", "--verify", "--quiet", "HEAD~1^{commit}"); err == nil {
			return "HEAD~1"
		}
		return ""
	case strings.HasPrefix(ref, "-"):
		return ref
	}
	if out, err := git(dir, "merge-base", ref, "HEAD"); err == nil {
		if sha := strings.TrimSpace(string(out)); sha != "" {
			return sha
		}
	}
	return ref
}

// ChangedFiles lists the files under dir that differ from base in the working
// tree, plus untracked files that are not git-ignored, as slash paths relative
// to dir (not to the repo root). It reports false when git cannot answer; the
// caller then checks every file.
func ChangedFiles(dir, base string) ([]string, bool) {
	if base == "" || strings.HasPrefix(base, "-") {
		return nil, false
	}
	changes, ok := diffNames(dir, base)
	if !ok {
		return nil, false
	}
	others, err := git(dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, false
	}
	seen := map[string]bool{}
	var files []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			files = append(files, s)
		}
	}
	for _, c := range changes {
		add(c.path)
	}
	for _, name := range bytes.Split(others, []byte{0}) {
		add(string(name))
	}
	return files, true
}

// change is one entry of `git diff --name-status`: path is the current name,
// from the old name when the file was renamed.
type change struct{ path, from string }

// diffNames lists what differs from base under dir, with renames detected.
func diffNames(dir, base string) ([]change, bool) {
	out, err := git(dir, "diff", "--name-status", "-M", "-z", "--relative", base, "--")
	if err != nil {
		return nil, false
	}
	tok := strings.Split(string(out), "\x00")
	var cs []change
	for i := 0; i < len(tok); i++ {
		status := tok[i]
		if status == "" {
			continue
		}
		if status[0] == 'R' || status[0] == 'C' {
			if i+2 >= len(tok) {
				break
			}
			cs = append(cs, change{path: tok[i+2], from: tok[i+1]})
			i += 2
			continue
		}
		if i+1 >= len(tok) {
			break
		}
		cs = append(cs, change{path: tok[i+1]})
		i++
	}
	return cs, true
}

// BaselineFor returns the content at ref of rel, or, when rel is not there, of
// the path git says rel was renamed from, so a moved file keeps its history
// and its old debt stays existing. A rename is only seen once git knows both
// sides: `git mv` or a staged change. A plain `mv` (a delete plus an
// untracked file) stays unmatched and reads as a new file.
func BaselineFor(dir, ref, rel string) (content []byte, found bool) {
	if c, ok, _ := Baseline(dir, ref, rel); ok {
		return c, true
	}
	if ref == "" || strings.HasPrefix(ref, "-") {
		return nil, false
	}
	changes, ok := diffNames(dir, ref)
	if !ok {
		return nil, false
	}
	for _, c := range changes {
		if c.path == rel && c.from != "" {
			c, ok, _ := Baseline(dir, ref, c.from)
			return c, ok
		}
	}
	return nil, false
}
