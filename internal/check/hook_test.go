package check

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// eventJSON renders a testdata event with cwd and file substituted (JSON-escaped).
func eventJSON(t *testing.T, fixture, cwd, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	esc := func(s string) string {
		j, _ := json.Marshal(s)
		return string(j[1 : len(j)-1])
	}
	s := strings.ReplaceAll(string(b), "{{CWD}}", esc(cwd))
	return strings.ReplaceAll(s, "{{FILE}}", esc(file))
}

func runHook(in string) (int, string) {
	var errBuf bytes.Buffer
	code := RunHook(strings.NewReader(in), &errBuf)
	return code, errBuf.String()
}

func hookProject(t *testing.T, rules string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if rules != "" {
		files[".forge/check.json"] = rules
	}
	writeFiles(t, dir, files)
	return dir
}

func TestRunHookNewViolation(t *testing.T) {
	dir := hookProject(t, `{"maxLines":5}`, map[string]string{"a.ts": nLines(6)})
	for _, fx := range []string{"hook-write.json", "hook-edit.json"} {
		code, stderr := runHook(eventJSON(t, fx, dir, filepath.Join(dir, "a.ts")))
		if code != 2 || !strings.HasPrefix(stderr, "forge check: a.ts") {
			t.Errorf("%s: code %d, stderr %q", fx, code, stderr)
		}
	}
}

func TestRunHookClean(t *testing.T) {
	dir := hookProject(t, `{"maxLines":5}`, map[string]string{"a.ts": nLines(3), "big.txt": nLines(50)})
	for _, f := range []string{"a.ts", "big.txt", "missing.ts"} {
		code, stderr := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, f)))
		if code != 0 || stderr != "" {
			t.Errorf("%s: code %d, stderr %q", f, code, stderr)
		}
	}
}

func TestRunHookIgnoredAndOutside(t *testing.T) {
	dir := hookProject(t, `{"maxLines":5,"ignore":["gen/**"]}`, map[string]string{"gen/a.ts": nLines(9)})
	outside := t.TempDir()
	writeFiles(t, outside, map[string]string{"b.ts": nLines(9)})
	for _, f := range []string{filepath.Join(dir, "gen", "a.ts"), filepath.Join(outside, "b.ts")} {
		if code, stderr := runHook(eventJSON(t, "hook-write.json", dir, f)); code != 0 || stderr != "" {
			t.Errorf("%s: code %d, stderr %q", f, code, stderr)
		}
	}
}

func TestRunHookNoRulesFile(t *testing.T) {
	dir := hookProject(t, "", map[string]string{"a.ts": nLines(5000)})
	code, stderr := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "a.ts")))
	if code != 0 || stderr != "" {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func TestRunHookWindowsAndRelativePaths(t *testing.T) {
	dir := hookProject(t, `{"maxLines":5}`, map[string]string{"src/a.ts": nLines(6)})
	abs := filepath.Join(dir, "src", "a.ts")
	wantCode, wantErr := runHook(eventJSON(t, "hook-write.json", dir, abs))
	if wantCode != 2 || !strings.HasPrefix(wantErr, "forge check: src/a.ts") {
		t.Fatalf("absolute: code %d, stderr %q", wantCode, wantErr)
	}
	variants := map[string][2]string{
		"relative":      {dir, filepath.Join("src", "a.ts")},
		"relative dot":  {dir, "./src/a.ts"},
		"cwd in subdir": {filepath.Join(dir, "src"), "a.ts"},
		"dotdot":        {filepath.Join(dir, "src"), filepath.Join("..", "src", "a.ts")},
	}
	if runtime.GOOS == "windows" {
		lower := strings.ToLower(dir[:1]) + dir[1:]
		variants["backslashes"] = [2]string{dir, strings.ReplaceAll(abs, "/", `\`)}
		variants["lowercase drive"] = [2]string{lower, strings.ToLower(abs[:1]) + abs[1:]}
		variants["forward slashes"] = [2]string{dir, filepath.ToSlash(abs)}
		variants["upper drive"] = [2]string{dir, strings.ToUpper(abs[:1]) + abs[1:]}
	}
	for name, v := range variants {
		code, stderr := runHook(eventJSON(t, "hook-write.json", v[0], v[1]))
		if code != wantCode || stderr != wantErr {
			t.Errorf("%s: code %d, stderr %q; want %d %q", name, code, stderr, wantCode, wantErr)
		}
	}
}

func TestRunHookBadRulesFile(t *testing.T) {
	dir := hookProject(t, `{`, map[string]string{"a.ts": nLines(1)})
	code, stderr := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "a.ts")))
	if code != 2 || !strings.HasPrefix(stderr, "forge check: .forge/check.json") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func TestRunHookGarbageInput(t *testing.T) {
	for _, in := range []string{"not json", "", "{}", `{"tool_input":{}}`, `{"tool_input":{"file_path":5}}`, "null", "[]"} {
		if code, stderr := runHook(in); code != 0 || stderr != "" {
			t.Errorf("%q: code %d, stderr %q", in, code, stderr)
		}
	}
}

func TestRunHookExistingViolationIsQuiet(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := hookProject(t, `{"maxLines":5}`, map[string]string{"a.ts": nLines(6)})
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	if code, stderr := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "a.ts"))); code != 0 || stderr != "" {
		t.Errorf("unchanged old debt: code %d, stderr %q", code, stderr)
	}
	writeFiles(t, dir, map[string]string{"a.ts": nLines(7)})
	if code, _ := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "a.ts"))); code != 2 {
		t.Errorf("grown file: code %d, want 2", code)
	}
}

func TestRunHookCleanEditSpawnsNoGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := hookProject(t, `{"maxLines":5}`, map[string]string{"a.ts": nLines(3), "b.ts": nLines(6)})
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	writeFiles(t, dir, map[string]string{"b.ts": nLines(7)})

	calls := spyGit(t)

	if code, stderr := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "a.ts"))); code != 0 || stderr != "" || *calls != 0 {
		t.Errorf("clean: code %d, stderr %q, git calls %d; want 0, empty, 0", code, stderr, *calls)
	}
	if code, _ := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "b.ts"))); code != 2 || *calls == 0 {
		t.Errorf("violating: code %d, git calls %d; want 2 and at least 1", code, *calls)
	}
}

// spyGit counts the git processes started until the test ends.
func spyGit(t *testing.T) *int {
	t.Helper()
	calls := 0
	real := runGit
	runGit = func(ctx context.Context, d string, stdin []byte, args ...string) ([]byte, error) {
		calls++
		return real(ctx, d, stdin, args...)
	}
	t.Cleanup(func() { runGit = real })
	return &calls
}

func TestRunHookViolatingEditGitCalls(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	dir := filepath.Join(repo, "sub")
	writeFiles(t, dir, map[string]string{".forge/check.json": `{"maxLines":5}`, "old.ts": nLines(6), "big.ts": nLines(6)})
	gitIn(t, repo, "init", "-q")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "init")
	writeFiles(t, dir, map[string]string{"new.ts": strings.Repeat("new\n", 6)})
	gitIn(t, repo, "mv", "sub/big.ts", "sub/moved.ts")
	calls := spyGit(t)

	for _, c := range []struct {
		file      string
		wantCode  int
		wantCalls int
	}{
		{"new.ts", 2, 1},   // untracked: one probe, no rename lookup
		{"old.ts", 0, 1},   // debt already at HEAD: one probe
		{"moved.ts", 0, 3}, // git mv: probe, staged rename lookup, old content
	} {
		*calls = 0
		code, stderr := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, c.file)))
		if code != c.wantCode || *calls != c.wantCalls {
			t.Errorf("%s: code %d, git calls %d, stderr %q; want %d and %d", c.file, code, *calls, stderr, c.wantCode, c.wantCalls)
		}
	}
	writeFiles(t, dir, map[string]string{"moved.ts": nLines(7)})
	if code, _ := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "moved.ts"))); code != 2 {
		t.Errorf("grown moved file: code %d, want 2", code)
	}
	gitIn(t, repo, "add", "sub/new.ts")
	if code, _ := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, "new.ts"))); code != 2 {
		t.Errorf("staged new file: code %d, want 2", code)
	}
}

func TestRunHookRenamedDebtIsQuiet(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	dir := filepath.Join(repo, "sub")
	writeFiles(t, dir, map[string]string{
		".forge/check.json": `{"maxLines":5}`,
		"a b.ts":            nLines(6),
		"old.ts":            strings.Repeat("old\n", 6),
	})
	gitIn(t, repo, "init", "-q")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	// git mv to a name with spaces: the "missing" answer's header has spaces too.
	gitIn(t, repo, "mv", "sub/a b.ts", "sub/c d.ts")
	// A plain mv with only the new side staged: the deletion is in the work tree.
	if err := os.Rename(filepath.Join(dir, "old.ts"), filepath.Join(dir, "new.ts")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "sub/new.ts")

	for _, f := range []string{"c d.ts", "new.ts"} {
		if code, stderr := runHook(eventJSON(t, "hook-write.json", dir, filepath.Join(dir, f))); code != 0 || stderr != "" {
			t.Errorf("%s: code %d, stderr %q; want old debt quiet", f, code, stderr)
		}
	}
	r, err := CheckProject(dir, Options{Base: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.New()) != 0 {
		t.Errorf("CheckProject disagrees: %+v", r.Violations)
	}
}
