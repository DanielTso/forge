package check

import (
	"os/exec"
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
	if got := ResolveBase(dir, ""); got != "" {
		t.Errorf("ResolveBase(\"\") without commits = %q, want empty", got)
	}
	if got := ResolveBase(dir, "0000000000000000000000000000000000000000"); got != "" {
		t.Errorf("ResolveBase(zero) = %q, want empty", got)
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
	if got := ResolveBase(dir, ""); got != "HEAD" {
		t.Errorf("ResolveBase(\"\") = %q", got)
	}
	if got := ResolveBase(dir, "0000000000000000000000000000000000000000"); got != "HEAD~1" {
		t.Errorf("ResolveBase(zero) = %q, want HEAD~1", got)
	}
	if got := ResolveBase(dir, "HEAD~1"); got == "" || got == "HEAD~1" {
		t.Errorf("ResolveBase(HEAD~1) = %q, want a merge-base sha", got)
	}
	if got := ResolveBase(dir, "nope"); got != "nope" {
		t.Errorf("ResolveBase(nope) = %q, want fallback to ref", got)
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
