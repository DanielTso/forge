package check

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// gitTimeout bounds every git call, so a hook can never hang on a stuck repo.
const gitTimeout = 5 * time.Second

const zeroSHA = "0000000000000000000000000000000000000000"

// git runs git in dir and returns its stdout. Any failure (git missing, not a
// repo, bad ref, timeout) is an error the callers read as "no baseline".
func git(dir string, args ...string) ([]byte, error) {
	return gitWithInput(dir, nil, args...)
}

// gitWithInput is git with stdin.
func gitWithInput(dir string, stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	return runGit(ctx, dir, stdin, args...)
}

// runGit executes one git command; tests replace it to count or fake calls.
var runGit = func(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	return cmd.Output()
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

// Baselines is Baseline for many paths with one git process: it maps each
// path that is at ref to its content, capped at 1 MiB. A path git cannot
// read (or the whole call failing) is simply absent.
func Baselines(dir, ref string, paths []string) map[string][]byte {
	out := map[string][]byte{}
	if ref == "" || strings.HasPrefix(ref, "-") {
		return out
	}
	var in bytes.Buffer
	var asked []string
	seen := map[string]bool{}
	for _, rel := range paths {
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		if strings.ContainsAny(ref+rel, "\r\n") {
			// cat-file --batch reads one name per line; such a path takes
			// its own process.
			if c, found, _ := Baseline(dir, ref, rel); found {
				out[rel] = c
			}
			continue
		}
		asked = append(asked, rel)
		in.WriteString(ref + ":./" + rel + "\n")
	}
	if len(asked) == 0 {
		return out
	}
	answers, err := gitWithInput(dir, in.Bytes(), "cat-file", "--batch")
	if err != nil {
		return out
	}
	for _, rel := range asked {
		blob, found, rest := nextBlob(answers)
		if found {
			if len(blob) > maxRulesSize {
				blob = blob[:maxRulesSize]
			}
			out[rel] = blob
		}
		answers = rest
	}
	return out
}

// ResolveBase turns a user-supplied ref into the commit to compare against.
//
//   - "" means HEAD, or "" (no baseline) when there is no git or no commit.
//   - An all-zero SHA (a branch's first push) means HEAD~1, or "" (no
//     baseline) when that does not exist.
//   - A ref git knows becomes its merge-base with HEAD (the ref itself when
//     there is none).
//   - A full SHA git does not have (a push's "before" after a force-push)
//     falls back to HEAD~1, or "", and note says so for the caller to show.
//   - Anything else, or a ref starting with "-", is an error: comparing with
//     nothing would report every bit of existing debt as new.
func ResolveBase(dir, ref string) (base, note string, err error) {
	switch {
	case ref == "":
		if commitExists(dir, "HEAD") {
			return "HEAD", "", nil
		}
		return "", "", nil
	case ref == zeroSHA:
		return previousCommit(dir), "", nil
	case strings.HasPrefix(ref, "-") || !commitExists(dir, ref):
		if !isFullSHA(ref) {
			return "", "", fmt.Errorf("unknown base ref %q", ref)
		}
		base = previousCommit(dir)
		if base == "" {
			return "", fmt.Sprintf("forge check: base %s is not in this clone (force-pushed?); checking without a baseline", ref), nil
		}
		return base, fmt.Sprintf("forge check: base %s is not in this clone (force-pushed?); comparing with HEAD~1", ref), nil
	}
	if out, err := git(dir, "merge-base", ref, "HEAD"); err == nil {
		if sha := strings.TrimSpace(string(out)); sha != "" {
			return sha, "", nil
		}
	}
	return ref, "", nil
}

// commitExists reports whether ref names a commit in dir's repository.
func commitExists(dir, ref string) bool {
	_, err := git(dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}

// previousCommit returns "HEAD~1" when HEAD has a parent, else "".
func previousCommit(dir string) string {
	if commitExists(dir, "HEAD~1") {
		return "HEAD~1"
	}
	return ""
}

// isFullSHA reports whether ref is a full SHA-1 or SHA-256 object name.
func isFullSHA(ref string) bool {
	if len(ref) != 40 && len(ref) != 64 {
		return false
	}
	return strings.Trim(ref, "0123456789abcdef") == ""
}

// ChangedFiles lists the files under dir that differ from base in the working
// tree, plus untracked files that are not git-ignored, as slash paths relative
// to dir (not to the repo root), and maps each renamed file to the path it had
// at base. It reports false when git cannot answer; the caller then checks
// every file.
func ChangedFiles(dir, base string) (files []string, renamedFrom map[string]string, ok bool) {
	if base == "" || strings.HasPrefix(base, "-") {
		return nil, nil, false
	}
	changes, ok := diffNames(dir, base)
	if !ok {
		return nil, nil, false
	}
	others, err := git(dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, nil, false
	}
	seen := map[string]bool{}
	renamedFrom = map[string]string{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			files = append(files, s)
		}
	}
	for _, c := range changes {
		add(c.path)
		if c.from != "" {
			renamedFrom[c.path] = c.from
		}
	}
	for _, name := range bytes.Split(others, []byte{0}) {
		add(string(name))
	}
	return files, renamedFrom, true
}

// gitFiles lists the files under dir that git tracks or that are untracked
// and not git-ignored, as slash paths relative to dir. It reports false when
// git cannot answer (no git, not a repo); the caller then walks the disk.
func gitFiles(dir string) ([]string, bool) {
	out, err := git(dir, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, false
	}
	var files []string
	seen := map[string]bool{}
	for _, name := range strings.Split(string(out), "\x00") {
		if name != "" && !seen[name] {
			seen[name] = true
			files = append(files, name)
		}
	}
	return files, true
}

// change is one entry of `git diff --name-status`: path is the current name,
// from the old name when the file was renamed.
type change struct{ path, from string }

// diffNames lists what differs from base under dir in the working tree, with
// renames detected.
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

// BaselineFor returns the content at ref of rel, or, when rel is a staged
// rename, of the path it was renamed from, so a moved file keeps its history
// and its old debt stays existing. One git process answers the usual cases
// (rel is at ref, or rel is not staged); only a file that is staged but not at
// ref pays for rename detection, the same work-tree diff CheckProject uses, so
// the two agree. A rename is seen once git tracks the new name (`git mv`, or
// `git add` of it); a plain `mv` leaves an untracked file that reads as new.
func BaselineFor(dir, ref, rel string) (content []byte, found bool) {
	if ref == "" || strings.HasPrefix(ref, "-") || rel == "" || strings.ContainsAny(ref+rel, "\r\n") {
		return nil, false
	}
	out, err := gitWithInput(dir, []byte(ref+":./"+rel+"\n:./"+rel+"\n"), "cat-file", "--batch")
	if err != nil {
		return nil, false
	}
	atRef, found, rest := nextBlob(out)
	if found {
		if len(atRef) > maxRulesSize {
			atRef = atRef[:maxRulesSize]
		}
		return atRef, true
	}
	if _, staged, _ := nextBlob(rest); !staged {
		return nil, false // untracked: git knows of no rename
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

// nextBlob reads one answer of `git cat-file --batch` from out: the object's
// content when it is a blob, and the output after it. A missing object's
// answer is the one line "<name> missing".
func nextBlob(out []byte) (blob []byte, found bool, rest []byte) {
	header, rest, ok := bytes.Cut(out, []byte{'\n'})
	if !ok {
		return nil, false, nil
	}
	// Parse from the right: a found object's header ends "<type> <size>"; a
	// missing one ends "missing", after a name that may hold any spaces.
	h := string(header)
	i := strings.LastIndexByte(h, ' ')
	size, err := strconv.Atoi(h[i+1:])
	if i < 0 || err != nil {
		return nil, false, rest
	}
	if size < 0 || size >= len(rest) {
		return nil, false, nil
	}
	typ := h[strings.LastIndexByte(h[:i], ' ')+1 : i]
	return rest[:size], typ == "blob", rest[size+1:]
}
