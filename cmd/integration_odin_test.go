package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testOdinProject checks a generated odin project with its real toolchain: odin check with -vet and
// -strict-style on both packages, the odinfmt formatting, the core:testing tests and the command. It
// needs odin (and a C linker for it) and odinfmt (from ols); the code uses only core: packages, so no
// network is needed.
func testOdinProject(t *testing.T) {
	requireTools(t, "odin", "odinfmt", "make")
	check := func(t *testing.T, dir, name string) {
		t.Helper()
		runIn(t, dir, "odin", "check", "src", "-vet", "-strict-style")
		runIn(t, dir, "odin", "check", "tests", "-vet", "-strict-style", "-no-entry-point")
		for _, f := range odinFiles(t, dir) {
			want, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if got := runIn(t, dir, "odinfmt", "-path:"+f); got != string(want) {
				t.Errorf("%s is not odinfmt-formatted:\n%s", f, got)
			}
		}
		if out := runIn(t, dir, "odin", "test", "tests"); !strings.Contains(out, "Finished 3 tests") || !strings.Contains(out, "All tests were successful") {
			t.Errorf("%s: odin test did not pass the 3 generated tests:\n%s", name, out)
		}
		runIn(t, dir, "mkdir", "-p", "bin")
		runIn(t, dir, "odin", "build", "src", "-out:bin/"+name)
		if got := runIn(t, dir, filepath.Join("bin", name), "Ada"); got != "Hello, Ada!\n" {
			t.Errorf("%s: the command printed %q", name, got)
		}
	}

	dir := genType(t, "odin", "sample-app")
	check(t, dir, "sample-app")
	if got := runIn(t, dir, "make", "-s", "--no-print-directory", "run"); got != "Hello, world!\n" {
		t.Errorf("make run printed %q", got)
	}
	if got := runIn(t, dir, "make", "-s", "--no-print-directory", "run", "ARGS=Ada"); got != "Hello, Ada!\n" {
		t.Errorf("make run ARGS=Ada printed %q", got)
	}
	makeCheck(t, dir)
	runIn(t, dir, "make", "clean")
	if _, err := os.Stat(filepath.Join(dir, "bin", "sample-app")); !os.IsNotExist(err) {
		t.Errorf("make clean left the command behind: %v", err)
	}

	// make lint must catch badly formatted code, and make fmt must fix it.
	main := filepath.Join(dir, "src", "main.odin")
	replaceInFile(t, main, `name := ""`, `name   :=   ""`)
	mustFail(t, dir, "make", "lint")
	runIn(t, dir, "make", "fmt")
	makeCheck(t, dir)

	// odinfmt exits 0 on a file it cannot parse; make lint must still fail.
	broken := filepath.Join(dir, "src", "broken.odin")
	if err := os.WriteFile(broken, []byte("package sample_app\n\nbroken :: proc( {\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustFail(t, dir, "make", "lint")
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}

	// The tests must really check something: break the greeting and expect them to fail.
	replaceInFile(t, filepath.Join(dir, "src", "greeting.odin"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "make", "test")

	// Dots and mixed case make a snake_case package and keep the command's name; names that look
	// like Odin built-ins or other packages' names (but are no keyword or loaded package) must
	// still build; a long name must still come out formatted.
	for _, name := range []string{
		"My.Cool-App", "a", "x_y", "test", "tests", "src", "bin", "main", "lib", "string", "int", "any", "core", "base", "true",
		"a-really-long-project-name-that-odinfmt-might-wrap-somewhere-in-the-package-line",
	} {
		check(t, genType(t, "odin", name), name)
	}

	// Without a license the project still builds and passes make check.
	makeCheck(t, genType(t, "odin", "unlicensed", "--license", "none"))

	// Free text never reaches an Odin file or a Makefile: a hostile description stays in the prose.
	d := genType(t, "odin", "quoted", "--description", "Says \"hi\" \\ back $(touch pwned) `touch pwned2`\nagain", "--author", `O"Brien $(touch pwned3)`)
	makeCheck(t, d)
	for _, f := range []string{"pwned", "pwned2", "pwned3"} {
		if _, err := os.Stat(filepath.Join(d, f)); err == nil {
			t.Errorf("free text ran a command: %s exists", f)
		}
	}
	for _, f := range append(odinFiles(t, d), filepath.Join(d, "Makefile"), filepath.Join(d, ".github", "workflows", "ci.yml")) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "touch pwned") {
			t.Errorf("%s contains the description text", f)
		}
	}

	// Names that clash with a package the project loads, or with a keyword, are refused up front.
	for _, name := range []string{"fmt", "os", "testing", "mem", "runtime", "proc", "when", "context"} {
		if out, err := run(t, "new", name, "-t", "odin", "-o", t.TempDir(), "--no-git"); err == nil {
			t.Errorf("%s: forge new accepted it:\n%s", name, out)
		}
	}

	// An existing project with its code in the project folder and its tests in the same package:
	// forge add reads that layout, and the Makefile it writes passes make check.
	flat := filepath.Join(t.TempDir(), "flat-app")
	if err := os.MkdirAll(flat, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flat, "main.odin"), []byte(flatOdin), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(flat)
	if out, err := run(t, "add", "makefile", "ci", "gitignore", "dockerfile"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := runIn(t, flat, "make", "-s", "--no-print-directory", "run"); got != "3\n" {
		t.Errorf("make run in the flat layout printed %q", got)
	}
	makeCheck(t, flat)
	// make fmt and make lint look only at the project folder's own files, not nested folders.
	nested := filepath.Join(flat, "vendor", "dep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "dep.odin"), []byte("package   dep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	makeCheck(t, flat)
}

// flatOdin is a one-file Odin project: the command and its test in the package at the project root.
const flatOdin = `package flat_app

import "core:fmt"
import "core:testing"

add :: proc(a, b: int) -> int {
	return a + b
}

main :: proc() {
	fmt.println(add(1, 2))
}

@(test)
test_add :: proc(t: ^testing.T) {
	testing.expect_value(t, add(1, 2), 3)
}
`

// odinFiles lists the .odin files under dir's src and tests folders.
func odinFiles(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	for _, sub := range []string{"src", "tests"} {
		m, err := filepath.Glob(filepath.Join(dir, sub, "*.odin"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Fatalf("no .odin files under %s", dir)
	}
	return files
}
