package check

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func openWith(t *testing.T, files map[string]string, rules Rules) *Project {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files)
	p, err := OpenProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	p.Rules = rules
	return p
}

func nLines(n int) string { return strings.Repeat("x\n", n) }

func TestLines(t *testing.T) {
	for in, want := range map[string]int{"": 0, "a": 1, "a\n": 1, "a\nb": 2, "a\nb\n": 2, "\n": 1} {
		if got := lines([]byte(in)); got != want {
			t.Errorf("lines(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestSizeRatchet(t *testing.T) {
	p := openWith(t, nil, Rules{MaxLines: 10})
	cases := []struct {
		name         string
		base, now    int
		baseFound    bool
		wantN        int
		wantExisting bool
	}{
		{"unchanged debt", 12, 12, true, 1, true},
		{"grew", 12, 13, true, 1, false},
		{"crossed", 5, 11, true, 1, false},
		{"no base", 0, 11, false, 1, false},
		{"within", 0, 10, false, 0, false},
		{"shrunk but still over", 15, 12, true, 1, true},
	}
	for _, c := range cases {
		got := p.CheckFile("a.ts", []byte(nLines(c.now)), []byte(nLines(c.base)), c.baseFound)
		if len(got) != c.wantN {
			t.Errorf("%s: %d violations, want %d", c.name, len(got), c.wantN)
			continue
		}
		if c.wantN == 1 && (got[0].Existing != c.wantExisting || got[0].Rule != "size") {
			t.Errorf("%s: %+v, want existing=%v", c.name, got[0], c.wantExisting)
		}
	}
}

func frontDoorFiles() map[string]string {
	return map[string]string{
		"tsconfig.json":              `{"compilerOptions":{"paths":{"@/*":["./*"]}}}`,
		"src/modules/trips/logic.ts": "",
		"src/modules/trips/index.ts": "",
		"src/modules/trips/ui.tsx":   "",
		"app/garage.tsx":             "",
	}
}

func TestFrontDoor(t *testing.T) {
	p := openWith(t, frontDoorFiles(), Rules{MaxLines: 1000, Features: []string{"src/modules/*"}})
	bad := "import React from 'react'\nimport { quote } from \"@/src/modules/trips/logic\"\n"
	got := p.CheckFile("app/garage.tsx", []byte(bad), nil, false)
	if len(got) != 1 {
		t.Fatalf("got %+v, want one violation", got)
	}
	v := got[0]
	if v.Rule != "front-door" || v.Line != 2 || v.Target != "src/modules/trips/logic.ts" || v.Existing ||
		!strings.Contains(v.Text, "@/src/modules/trips/logic") {
		t.Errorf("violation = %+v", v)
	}
	if !strings.Contains(v.Fix, `import from "@/src/modules/trips" and export what you need from src/modules/trips/index.ts`) {
		t.Errorf("fix = %q", v.Fix)
	}

	if got := p.CheckFile("app/garage.tsx", []byte(`import { x } from "@/src/modules/trips"`+"\n"), nil, false); len(got) != 0 {
		t.Errorf("front door import flagged: %+v", got)
	}
	if got := p.CheckFile("src/modules/trips/ui.tsx", []byte(`import { x } from "./logic"`+"\n"), nil, false); len(got) != 0 {
		t.Errorf("import inside the feature flagged: %+v", got)
	}
	got = p.CheckFile("app/garage.tsx", []byte(bad), []byte(bad), true)
	if len(got) != 1 || !got[0].Existing {
		t.Errorf("same import in base: %+v, want existing", got)
	}
}

func TestForbid(t *testing.T) {
	files := map[string]string{"src/logic.ts": "", "src/ui.tsx": ""}
	rules := Rules{MaxLines: 1000, Forbid: []Forbid{{From: "**/logic.ts", To: "**/ui.tsx", Why: "business rules never import screens"}}}
	p := openWith(t, files, rules)
	got := p.CheckFile("src/logic.ts", []byte(`import { Screen } from "./ui"`+"\n"), nil, false)
	if len(got) != 1 || got[0].Rule != "forbid" || got[0].Why != "business rules never import screens" {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(got[0].Fix, "remove this import") {
		t.Errorf("fix = %q", got[0].Fix)
	}
	rules.Forbid[0].Why = ""
	got = p.CheckFile("src/logic.ts", []byte(`import { Screen } from "./ui"`+"\n"), nil, false)
	if len(got) != 1 || got[0].Why != "this import is forbidden by .forge/check.json" {
		t.Errorf("default why: %+v", got)
	}
}

func TestIgnoreAppliesToEveryRule(t *testing.T) {
	p := openWith(t, nil, Rules{MaxLines: 10, Ignore: []string{"gen/**"}})
	if got := p.CheckFile("gen/big.ts", []byte(nLines(50)), nil, false); len(got) != 0 {
		t.Errorf("ignored file flagged: %+v", got)
	}
}

func TestSizeRuleSkipsNonSourceAndHugeFiles(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"package-lock.json": nLines(5000),
		"big.ts":            strings.Repeat("x\n", 1<<20),
		"ok.ts":             "x\n",
	})
	r, err := CheckProject(dir, Options{All: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Violations) != 0 {
		t.Errorf("violations = %+v, want none", r.Violations)
	}
}

func TestCheckFileWithoutGit(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"big.go": "package x\n" + nLines(1200)})
	if _, found, err := Baseline(dir, "HEAD", "big.go"); found || err != nil {
		t.Fatalf("Baseline = found %v, err %v", found, err)
	}
	r, err := CheckProject(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.New()) != 1 || r.New()[0].File != "big.go" {
		t.Errorf("report = %+v", r)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestCheckProjectOnlyChangedFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{"old.go": "package x\n" + nLines(1200)})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	writeFiles(t, dir, map[string]string{"new.go": "package x\n" + nLines(1100)})

	base, _, err := ResolveBase(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	r, err := CheckProject(dir, Options{Base: base})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Violations) != 1 || r.Violations[0].File != "new.go" || r.Violations[0].Existing {
		t.Errorf("default report = %+v", r.Violations)
	}
	r, err = CheckProject(dir, Options{Base: base, All: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Violations) != 2 || len(r.New()) != 1 {
		t.Fatalf("all report = %+v", r.Violations)
	}
	for _, v := range r.Violations {
		if (v.File == "old.go") != v.Existing {
			t.Errorf("%s existing = %v", v.File, v.Existing)
		}
	}
}

func TestCheckProjectEmptyBaseIsNoBaseline(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{"old.go": "package x\n" + nLines(1200)})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	r, err := CheckProject(dir, Options{Base: ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.New()) != 1 || r.New()[0].File != "old.go" {
		t.Errorf("empty base: %+v, want old.go as new", r.Violations)
	}
}

func TestOptionsDefaultsUsedWithoutRulesFile(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.go": "package x\n" + nLines(20)})
	r, err := CheckProject(dir, Options{All: true, Defaults: &Rules{MaxLines: 10}})
	if err != nil {
		t.Fatal(err)
	}
	if r.RulesFound || len(r.New()) != 1 {
		t.Errorf("report = %+v", r)
	}
}

func TestFormat(t *testing.T) {
	v := Violation{
		Rule: "front-door", File: "src/modules/payments/ui.tsx", Line: 12,
		Text:    `import { quote } from "@/src/modules/trips/logic"`,
		Problem: "imports another feature's internals",
		Fix:     `import from "@/src/modules/trips" and export what you need from src/modules/trips/index.ts`,
		Why:     "features talk through a front door, so one can change inside without breaking the others",
	}
	want := `forge check: src/modules/payments/ui.tsx imports another feature's internals
  line 12: import { quote } from "@/src/modules/trips/logic"
  fix: import from "@/src/modules/trips" and export what you need from src/modules/trips/index.ts
  why: features talk through a front door, so one can change inside without breaking the others`
	if got := Format(v); got != want {
		t.Errorf("Format =\n%s\nwant\n%s", got, want)
	}
	v.Line = 0
	if strings.Contains(Format(v), "line") {
		t.Errorf("size message has a line row: %s", Format(v))
	}
}

func TestFrontDoorFixWithoutIndexFile(t *testing.T) {
	files := frontDoorFiles()
	delete(files, "src/modules/trips/index.ts")
	p := openWith(t, files, Rules{MaxLines: 1000, Features: []string{"src/modules/*"}})
	got := p.CheckFile("app/garage.tsx", []byte(`import { quote } from "@/src/modules/trips/logic"`+"\n"), nil, false)
	if len(got) != 1 || !strings.Contains(got[0].Fix, `import from "@/src/modules/trips" and export`) {
		t.Errorf("got %+v, want the alias spelling in the fix", got)
	}
}

func TestSameImportTwiceReportedOnce(t *testing.T) {
	p := openWith(t, frontDoorFiles(), Rules{MaxLines: 1000, Features: []string{"src/modules/*"}})
	src := "import { a } from \"@/src/modules/trips/logic\"\nimport { b } from \"@/src/modules/trips/logic\"\n"
	got := p.CheckFile("app/garage.tsx", []byte(src), nil, false)
	if len(got) != 1 || got[0].Line != 1 {
		t.Errorf("got %+v, want one violation at line 1", got)
	}
}

func TestProjectInGitSubfolderAndRenames(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	dir := filepath.Join(repo, "sub")
	gitIn(t, repo, "init", "-q")
	writeFiles(t, dir, map[string]string{"big.ts": nLines(1200), "other.ts": "x\n"})
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	if c, found, _ := Baseline(dir, "HEAD", "big.ts"); !found || lines(c) != 1200 {
		t.Fatalf("Baseline from subfolder: found %v, %d lines", found, lines(c))
	}
	// Edit one line (same length) and rename another file in; paths are relative to dir.
	writeFiles(t, dir, map[string]string{"big.ts": "y\n" + nLines(1199), "new.ts": "x\n"})
	r, err := CheckProject(dir, Options{Base: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Violations) != 1 || r.Violations[0].File != "big.ts" || !r.Violations[0].Existing {
		t.Fatalf("report = %+v, want big.ts as existing debt", r.Violations)
	}

	r, err = CheckProject(dir, Options{Base: "HEAD", All: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Violations) != 1 || r.Violations[0].File != "big.ts" {
		t.Fatalf("--all from a subfolder = %+v, want big.ts relative to dir", r.Violations)
	}

	gitIn(t, repo, "mv", "sub/big.ts", "sub/moved.ts")
	r, err = CheckProject(dir, Options{Base: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.New()) != 0 {
		t.Errorf("renamed file reported as new: %+v", r.Violations)
	}
	found := false
	for _, v := range r.Violations {
		found = found || v.File == "moved.ts"
	}
	if !found {
		t.Errorf("moved.ts not reported at all: %+v", r.Violations)
	}
	if c, ok := BaselineFor(dir, "HEAD", "moved.ts"); !ok || lines(c) != 1200 {
		t.Errorf("BaselineFor(moved.ts) = %d lines, %v", lines(c), ok)
	}
}

func TestFrontDoorSkipsTestFiles(t *testing.T) {
	files := frontDoorFiles()
	files["go.mod"] = "module example.com/app\n\ngo 1.27\n"
	files["internal/billing/store/store.go"] = "package store"
	files["src/app/billing/__init__.py"] = ""
	files["src/app/billing/store.py"] = ""
	rules := Rules{MaxLines: 1000, Features: []string{"src/modules/*", "internal/*", "src/app/*"}}
	p := openWith(t, files, rules)
	ts := `import { quote } from "@/src/modules/trips/logic"` + "\n"
	goSrc := "package foo\n\nimport \"example.com/app/internal/billing/store\"\n"
	py := "from app.billing.store import save\n"
	for _, c := range []struct{ file, src string }{
		{"tests/t.test.ts", ts},
		{"src/app/__tests__/x.tsx", ts},
		{"app/garage.spec.ts", ts},
		{"test/helpers.ts", ts},
		{"pkg/foo_test.go", goSrc},
		{"tests/test_x.py", py},
		{"src/billing_test.py", py},
	} {
		if got := p.CheckFile(c.file, []byte(c.src), nil, false); len(got) != 0 {
			t.Errorf("%s: test file flagged: %+v", c.file, got)
		}
	}
	for _, c := range []struct{ file, src string }{
		{"app/garage.tsx", ts},
		{"app/testing.tsx", ts},
		{"pkg/foo.go", goSrc},
		{"scripts/x.py", py},
	} {
		if got := p.CheckFile(c.file, []byte(c.src), nil, false); len(got) != 1 || got[0].Rule != "front-door" {
			t.Errorf("%s: got %+v, want one front-door violation", c.file, got)
		}
	}

	p.Rules.Forbid = []Forbid{{From: "tests/**", To: "src/modules/trips/ui.tsx", Why: "tests never import screens"}}
	got := p.CheckFile("tests/t.test.ts", []byte(`import { Screen } from "@/src/modules/trips/ui"`+"\n"), nil, false)
	if len(got) != 1 || got[0].Rule != "forbid" {
		t.Errorf("forbid on a test file: got %+v, want one forbid violation", got)
	}
	p.Rules.MaxLines = 5
	if got := p.CheckFile("tests/t.test.ts", []byte(nLines(6)), nil, false); len(got) != 1 || got[0].Rule != "size" {
		t.Errorf("size on a test file: got %+v, want one size violation", got)
	}
}

// TestCheckProjectAllSkipsGitIgnored: --all lists files through git, so an
// ignored folder (a virtualenv, a build output) never reads as new debt.
func TestCheckProjectAllSkipsGitIgnored(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	writeFiles(t, dir, map[string]string{
		".gitignore": ".venv/\ngenerated/\n",
		"app.py":     "x = 1\n",
	})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	writeFiles(t, dir, map[string]string{
		".venv/lib/site-packages/big/mod.py": nLines(1500),
		"generated/schema.py":                nLines(1500),
		"fresh.py":                           nLines(1500),
	})
	rules := Rules{MaxLines: 1000}
	r, err := CheckProject(dir, Options{Base: "HEAD", All: true, Defaults: &rules})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Violations) != 1 || r.Violations[0].File != "fresh.py" {
		t.Errorf("violations = %+v, want only fresh.py (ignored files skipped)", r.Violations)
	}
}

func TestCheckProjectAllReadsBaselinesInOneGitCall(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	dir := filepath.Join(repo, "sub")
	files := map[string]string{".forge/check.json": `{"maxLines":5}`, "ok.ts": "x\n"}
	for _, name := range []string{"a.ts", "b c.ts", "d.ts", "e.ts", "f.ts", "g.ts"} {
		files[name] = strings.Repeat(name+"\n", 6)
	}
	writeFiles(t, dir, files)
	gitIn(t, repo, "init", "-q")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "init")
	gitIn(t, repo, "mv", "sub/b c.ts", "sub/moved b.ts")
	writeFiles(t, dir, map[string]string{"g.ts": nLines(7), "new.ts": nLines(6)})
	calls := spyGit(t)

	r, err := CheckProject(dir, Options{Base: "HEAD", All: true})
	if err != nil {
		t.Fatal(err)
	}
	var fresh []string
	for _, v := range r.New() {
		fresh = append(fresh, v.File)
	}
	if len(r.Violations) != 7 || strings.Join(fresh, ",") != "g.ts,new.ts" {
		t.Errorf("violations = %+v, want 7 with only g.ts and new.ts new", r.Violations)
	}
	// diff + ls-files for the changes, ls-files for every file, one cat-file
	// for all baselines: a constant, not one process per violating file.
	if *calls > 4 {
		t.Errorf("git calls = %d, want at most 4", *calls)
	}
}
