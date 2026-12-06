package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// nimbleBinRe finds the command name in a generated nimble file.
var nimbleBinRe = regexp.MustCompile(`bin\s+= @\["([^"]+)"\]`)

// testNimProject checks a generated nim project with its real toolchain: nimble check, nim check with
// --styleCheck:error on every module, the nimpretty formatting, the unittest tests and the command. It
// needs nim, nimble and nimpretty (all come with Nim); the tests use only the standard library, so no
// network is needed beyond nimble's first package-list download.
func testNimProject(t *testing.T) {
	requireTools(t, "nim", "nimble", "nimpretty")
	check := func(t *testing.T, dir string) string {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(dir, "*.nimble"))
		if len(files) != 1 {
			t.Fatalf("want one .nimble file, got %v", files)
		}
		b, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		m := nimbleBinRe.FindSubmatch(b)
		if m == nil {
			t.Fatalf("no bin in %s:\n%s", files[0], b)
		}
		bin := string(m[1])
		runIn(t, dir, "nimble", "check")
		srcs, _ := filepath.Glob(filepath.Join(dir, "*", "*.nim"))
		for _, f := range srcs {
			runIn(t, dir, "nim", "check", "--hints:off", "--styleCheck:error", f)
			formatted := filepath.Join(t.TempDir(), "out.nim")
			runIn(t, dir, "nimpretty", "--out:"+formatted, f)
			if want, _ := os.ReadFile(f); !filesEqual(t, formatted, want) {
				t.Errorf("%s is not nimpretty-formatted", f)
			}
		}
		if out := runIn(t, dir, "nimble", "test", "-y"); strings.Count(out, "[OK]") != 4 || !strings.Contains(out, "All tests passed") {
			t.Errorf("%s: unittest did not pass the 4 generated tests:\n%s", bin, out)
		}
		if got := runIn(t, dir, "nimble", "run", "-y", "--silent", bin, "Ada"); got != "Hello, Ada!\n" {
			t.Errorf("%s: the command printed %q", bin, got)
		}
		return bin
	}

	dir := genType(t, "nim", "sample-app")
	check(t, dir)
	if _, err := exec.LookPath("make"); err != nil {
		t.Log("make not installed; skipped make run")
	} else if got := runIn(t, dir, "make", "-s", "--no-print-directory", "run"); got != "Hello, world!\n" {
		t.Errorf("make run printed %q", got)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect them to fail.
	replaceInFile(t, filepath.Join(dir, "src", "sample_app.nim"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "nimble", "test", "-y")

	// Dots and mixed case become a snake_case module and command; a long name must still come out
	// formatted (nimpretty wraps long lines).
	for name, want := range map[string]string{
		"My.Cool-App": "my_cool_app", "a": "a", "x_y": "x_y", "tests": "tests",
		"a-really-long-project-name-that-nimpretty-might-wrap-somewhere": "a_really_long_project_name_that_nimpretty_might_wrap_somewhere",
	} {
		if got := check(t, genType(t, "nim", name)); got != want {
			t.Errorf("%s: command %q, want %q", name, got, want)
		}
	}

	// Without a license nimble still needs the field: "Proprietary" keeps nimble check and make check passing.
	makeCheck(t, genType(t, "nim", "unlicensed", "--license", "none"))

	// Free text goes into the nimble file (NimScript) as one escaped string: quotes, backslashes, a '#'
	// and a line break must come back as nimble reads them.
	d := genType(t, "nim", "quoted", "--description", "Says \"hi\" \\ back # not a comment\nagain", "--author", `O"Brien \ Co`)
	check(t, d)
	out := runIn(t, d, "nimble", "dump", "--json")
	for _, want := range []string{
		`"desc": "Says \"hi\" \\ back # not a comment again"`,
		`"author": "O\"Brien \\ Co"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("nimble dump lacks %s:\n%s", want, out)
		}
	}
}

// filesEqual reports whether the file at path holds want.
func filesEqual(t *testing.T, path string, want []byte) bool {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got) == string(want)
}
