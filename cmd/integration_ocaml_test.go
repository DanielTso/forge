package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// dunePublicNameRe finds the command name in a generated bin/dune.
var dunePublicNameRe = regexp.MustCompile(`\(public_name (\S+)\)`)

// testOCamlProject checks a generated ocaml project with its real toolchain: a warning-free build (dune's
// dev profile makes warnings errors), ocamlformat through dune build @fmt, opam lint, the alcotest tests
// and the command. It needs an active opam switch with dune, alcotest and ocamlformat (the version
// .ocamlformat names).
func testOCamlProject(t *testing.T) {
	requireTools(t, "opam", "dune", "ocamlformat")
	check := func(t *testing.T, dir string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "bin", "dune"))
		if err != nil {
			t.Fatal(err)
		}
		m := dunePublicNameRe.FindSubmatch(b)
		if m == nil {
			t.Fatalf("no public_name in bin/dune:\n%s", b)
		}
		exe := string(m[1])
		runIn(t, dir, "dune", "build")
		runIn(t, dir, "dune", "build", "@fmt")
		if out := runIn(t, dir, "opam", "lint"); !strings.Contains(out, "Passed") && !strings.Contains(out, "Warnings") {
			t.Errorf("%s: opam lint:\n%s", exe, out)
		}
		if out := runIn(t, dir, "dune", "test", "--force"); !strings.Contains(out, "4 tests run") {
			t.Errorf("%s: alcotest did not run the 4 generated tests:\n%s", exe, out)
		}
		if got := runIn(t, dir, "dune", "exec", "--display=quiet", "--", exe, "Ada"); got != "Hello, Ada!\n" {
			t.Errorf("%s: the command printed %q", exe, got)
		}
		return exe
	}

	dir := genType(t, "ocaml", "sample-app")
	check(t, dir)
	if _, err := exec.LookPath("make"); err != nil {
		t.Log("make not installed; skipped make run")
	} else if got := runIn(t, dir, "make", "-s", "--no-print-directory", "run"); got != "Hello, world!\n" {
		t.Errorf("make run printed %q", got)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect them to fail.
	replaceInFile(t, filepath.Join(dir, "lib", "sample_app.ml"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "dune", "test", "--force")

	// Dots and mixed case become a valid opam name (my-cool-app, library my_cool_app); OCaml keywords
	// stay usable, since dune capitalizes the library's module (Let); a long name must still come out
	// formatted (ocamlformat wraps at 80 columns).
	for name, want := range map[string]string{
		"My.Cool-App": "my-cool-app", "let": "let", "match": "match", "test": "test", "a": "a", "x_y": "x_y",
		"a-really-long-project-name-that-ocamlformat-would-wrap": "a-really-long-project-name-that-ocamlformat-would-wrap",
	} {
		if got := check(t, genType(t, "ocaml", name)); got != want {
			t.Errorf("%s: command %q, want %q", name, got, want)
		}
	}

	// Without a license the opam file has none (opam lint only warns) and make check still passes.
	makeCheck(t, genType(t, "ocaml", "unlicensed", "--license", "none"))

	// Free text goes into the opam file as one escaped string per field: quotes, backslashes, %{...}
	// (which opam expands in some fields) and a line break must come back as opam reads them.
	d := genType(t, "ocaml", "quoted", "--description", "Says \"hi\" \\ back %{name}%\nagain", "--author", `O"Brien \ Co`)
	check(t, d)
	for field, want := range map[string]string{
		"synopsis":    `Says "hi" \ back %{name}% again`,
		"description": `Says "hi" \ back %{name}% again. See README.md for usage.`,
		"authors":     `O"Brien \ Co`,
	} {
		if got := strings.TrimSpace(runIn(t, d, "opam", "show", "--just-file", "--field="+field, "./quoted.opam")); got != want {
			t.Errorf("opam file %s = %q, want %q", field, got, want)
		}
	}
}
