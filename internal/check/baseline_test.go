package check

import (
	"os/exec"
	"strings"
	"testing"
)

func TestBaselineNoCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{"a.go": "package x\n"})
	c, found, err := Baseline(dir, "HEAD", "a.go")
	if c != nil || found || err != nil {
		t.Errorf("Baseline = %q, %v, %v", c, found, err)
	}
	if got, note, err := ResolveBase(dir, ""); got != "" || note != "" || err != nil {
		t.Errorf("ResolveBase(\"\") without commits = %q, %q, %v, want empty", got, note, err)
	}
	if got, note, err := ResolveBase(dir, zeroSHA); got != "" || note != "" || err != nil {
		t.Errorf("ResolveBase(zero) = %q, %q, %v, want empty", got, note, err)
	}
}

func TestBaselineAndResolveBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{"a.go": "one\n"})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "1")
	writeFiles(t, dir, map[string]string{"a.go": "two\n"})
	gitIn(t, dir, "commit", "-q", "-am", "2")

	c, found, err := Baseline(dir, "HEAD~1", "a.go")
	if string(c) != "one\n" || !found || err != nil {
		t.Errorf("Baseline = %q, %v, %v", c, found, err)
	}
	if _, found, _ := Baseline(dir, "HEAD", "missing.go"); found {
		t.Error("missing path reported as found")
	}
	if _, found, _ := Baseline(dir, "nope", "a.go"); found {
		t.Error("unknown ref reported as found")
	}
	if got, note, err := ResolveBase(dir, ""); got != "HEAD" || note != "" || err != nil {
		t.Errorf("ResolveBase(\"\") = %q, %q, %v", got, note, err)
	}
	if got, note, err := ResolveBase(dir, zeroSHA); got != "HEAD~1" || note != "" || err != nil {
		t.Errorf("ResolveBase(zero) = %q, %q, %v, want HEAD~1", got, note, err)
	}
	if got, note, err := ResolveBase(dir, "HEAD~1"); got == "" || got == "HEAD~1" || note != "" || err != nil {
		t.Errorf("ResolveBase(HEAD~1) = %q, %q, %v, want a merge-base sha", got, note, err)
	}
	writeFiles(t, dir, map[string]string{"b.go": "x\n"})
	files, _, ok := ChangedFiles(dir, "HEAD~1")
	if !ok || len(files) != 2 {
		t.Errorf("ChangedFiles = %v, %v, want a.go and b.go", files, ok)
	}
}

func TestBaselineForPathWithSpaceAndNoRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if c, found := BaselineFor(dir, "HEAD", "a.go"); c != nil || found {
		t.Errorf("not a repo: %q, %v", c, found)
	}
	gitIn(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{"a b/c d.go": "one\n"})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "1")
	if c, found := BaselineFor(dir, "HEAD", "a b/c d.go"); string(c) != "one\n" || !found {
		t.Errorf("BaselineFor = %q, %v", c, found)
	}
	if c, found := BaselineFor(dir, "HEAD", "a b"); c != nil || found {
		t.Errorf("a directory at HEAD: %q, %v", c, found)
	}
}

func TestNextBlob(t *testing.T) {
	out := []byte("HEAD:./x missing\n" + "HEAD:./a b missing\n" + "HEAD:./c  d e 7 missing\n" +
		"0123 blob 3\nabc\n" + "4567 blob 9\nshort\n")
	rest := out
	for _, name := range []string{"x", "a b", "c  d e 7"} {
		var b []byte
		var found bool
		if b, found, rest = nextBlob(rest); b != nil || found || rest == nil {
			t.Fatalf("missing %q: %q, %v, rest %q", name, b, found, rest)
		}
	}
	var b []byte
	var found bool
	if b, found, rest = nextBlob(rest); string(b) != "abc" || !found {
		t.Errorf("blob: %q, %v", b, found)
	}
	if b, found, rest = nextBlob(rest); b != nil || found || rest != nil {
		t.Errorf("truncated: %q, %v, %q", b, found, rest)
	}
	if b, found, _ := nextBlob(nil); b != nil || found {
		t.Errorf("empty: %q, %v", b, found)
	}
}

// TestResolveBaseUnknownRef: a base the user names but git does not know is an
// error, never "no baseline" (which would turn every bit of debt into new
// violations). A missing full SHA, as after a force-push in CI, falls back to
// HEAD~1 with a note.
func TestResolveBaseUnknownRef(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{"a.go": "one\n"})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "1")

	missing := strings.Repeat("deadbeef", 5)
	// One commit: no HEAD~1, so a missing SHA means no baseline, with a note.
	if got, note, err := ResolveBase(dir, missing); got != "" || err != nil || !strings.Contains(note, missing) {
		t.Errorf("missing SHA, one commit = %q, %q, %v; want no baseline and a note", got, note, err)
	}

	writeFiles(t, dir, map[string]string{"a.go": "two\n"})
	gitIn(t, dir, "commit", "-q", "-am", "2")
	if got, note, err := ResolveBase(dir, missing); got != "HEAD~1" || err != nil || !strings.Contains(note, "HEAD~1") {
		t.Errorf("missing SHA = %q, %q, %v; want HEAD~1 and a note", got, note, err)
	}
	for _, ref := range []string{"origin/mian", "nope", "-x", "--output=x", "deadbeef"} {
		got, note, err := ResolveBase(dir, ref)
		if err == nil || !strings.Contains(err.Error(), `unknown base ref "`+ref+`"`) {
			t.Errorf("ResolveBase(%q) = %q, %q, %v; want an unknown base ref error", ref, got, note, err)
		}
	}

	notRepo := t.TempDir()
	if _, _, err := ResolveBase(notRepo, "origin/main"); err == nil {
		t.Error("an explicit base outside a repo resolved without error")
	}
	if got, _, err := ResolveBase(notRepo, ""); got != "" || err != nil {
		t.Errorf("no base outside a repo = %q, %v; want no baseline", got, err)
	}
}

func TestBaselines(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	big := strings.Repeat("x", maxRulesSize+10)
	writeFiles(t, dir, map[string]string{"a.go": "one\n", "b c/d e.go": "two\n", "big.go": big, "empty.go": ""})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "init")

	got := Baselines(dir, "HEAD", []string{"a.go", "missing.go", "b c/d e.go", "a.go", "big.go", "empty.go", "b c", ""})
	if len(got) != 4 || string(got["a.go"]) != "one\n" || string(got["b c/d e.go"]) != "two\n" ||
		len(got["big.go"]) != maxRulesSize {
		t.Errorf("Baselines = %d entries, a.go %q, d e.go %q, big.go %d bytes", len(got), got["a.go"], got["b c/d e.go"], len(got["big.go"]))
	}
	if _, ok := got["empty.go"]; !ok {
		t.Error("empty file at base not found")
	}
	for _, ref := range []string{"", "-x", "nope"} {
		if got := Baselines(dir, ref, []string{"a.go"}); len(got) != 0 {
			t.Errorf("Baselines(%q) = %v, want none", ref, got)
		}
	}
}
