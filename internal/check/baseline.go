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
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	return cmd.Output()
}

// Baseline returns the content of rel at ref. Not a repo, no git, an unknown
// ref or a path that is not at ref all give nil, false, nil: no baseline is
// not an error. The content is capped at 1 MiB.
func Baseline(dir, ref, rel string) (content []byte, found bool, err error) {
	if ref == "" || strings.HasPrefix(ref, "-") || rel == "" {
		return nil, false, nil
	}
	out, gerr := git(dir, "show", ref+":"+rel)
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
// to dir. It reports false when git cannot answer; the caller then checks every file.
func ChangedFiles(dir, base string) ([]string, bool) {
	if base == "" || strings.HasPrefix(base, "-") {
		return nil, false
	}
	diff, err := git(dir, "diff", "--name-only", "-z", "--relative", base, "--")
	if err != nil {
		return nil, false
	}
	others, err := git(dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, false
	}
	seen := map[string]bool{}
	var files []string
	for _, chunk := range [][]byte{diff, others} {
		for _, name := range bytes.Split(chunk, []byte{0}) {
			if s := string(name); s != "" && !seen[s] {
				seen[s] = true
				files = append(files, s)
			}
		}
	}
	return files, true
}
