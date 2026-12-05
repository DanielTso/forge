package cmd

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// testSwiftProject checks a generated swift project with its real toolchain (swift, swift-format via
// `swift format`, swift-testing).
func testSwiftProject(t *testing.T) {
	requireTools(t, "swift")
	// A swift binary can be on PATH yet unable to start (missing system libraries); treat that
	// like a missing tool. `swift format` is a toolchain subcommand, so this covers it too.
	if out, err := exec.Command("swift", "format", "--version").CombinedOutput(); err != nil {
		missingTool(t, "swift is not runnable: "+strings.TrimSpace(string(out)))
	}
	dir := genType(t, "swift", "sample-app")
	lint := []string{"format", "lint", "--strict", "--recursive", "Package.swift", "Sources", "Tests"}
	runIn(t, dir, "swift", lint...)
	runIn(t, dir, "swift", "build")
	if out := runIn(t, dir, "swift", "test"); !strings.Contains(out, "2 tests") {
		t.Errorf("swift test did not run the generated tests:\n%s", out)
	}
	if out := runIn(t, dir, "swift", "run", "sample-app"); !strings.Contains(out, "Hello, world!") {
		t.Errorf("run output %q lacks Hello, world!", out)
	}
	if out := runIn(t, dir, "swift", "run", "sample-app", "Ada"); !strings.Contains(out, "Hello, Ada!") {
		t.Errorf("run output %q lacks Hello, Ada!", out)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect swift test to fail.
	replaceInFile(t, filepath.Join(dir, "Sources", "SampleApp", "Greeting.swift"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "swift", "test")

	// Names that match identifiers the generated code uses (or that SwiftPM may reject) must still work.
	for _, name := range []string{"greet", "greeter", "test", "suite", "main", "string", "my.tool", "cli", "x-cli"} {
		t.Run(name, func(t *testing.T) {
			d := genType(t, "swift", name)
			runIn(t, d, "swift", lint...)
			runIn(t, d, "swift", "build")
			runIn(t, d, "swift", "test")
		})
	}
}
