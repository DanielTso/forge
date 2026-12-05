package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

// testKotlinProject checks a generated kotlin project with its real toolchain: ktlint and the tests
// (what the generated CI runs), a broken greeting, and shadow names.
func testKotlinProject(t *testing.T) {
	requireTools(t, "gradle", "java")
	// No lingering Gradle daemons after the test run.
	t.Setenv("GRADLE_OPTS", "-Dorg.gradle.daemon=false")

	dir := genType(t, "kotlin", "sample-app")
	app := filepath.Join(dir, "src", "main", "kotlin", "com", "example", "sampleapp", "App.kt")

	runIn(t, dir, "gradle", "--console=plain", "-q", "ktlintCheck")
	runIn(t, dir, "gradle", "--console=plain", "-q", "test")
	if out := runIn(t, dir, "gradle", "--console=plain", "-q", "run"); !strings.Contains(out, "Hello, world!") {
		t.Errorf("run without an argument printed %q, want Hello, world!", out)
	}
	if out := runIn(t, dir, "gradle", "--console=plain", "-q", "run", "--args=Ada"); !strings.Contains(out, "Hello, Ada!") {
		t.Errorf("run with an argument printed %q, want Hello, Ada!", out)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect the test task to fail.
	replaceInFile(t, app, "Hello, ", "Howdy, ")
	mustFail(t, dir, "gradle", "--console=plain", "-q", "test")

	// Names that match identifiers the code uses, or that need an escaped package segment, must
	// still pass ktlint and the tests. The first runs the full check; the rest compile and test.
	shadows := []struct {
		name string
		args []string
	}{
		{"kotlin", nil},
		{"app", nil},
		{"test", nil},
		{"main", nil},
		{"greet", nil},
		{"digit-app", []string{"-m", "github.com/1user/x"}},
	}
	for _, s := range shadows {
		t.Run(s.name, func(t *testing.T) {
			p := genType(t, "kotlin", s.name, s.args...)
			if s.name == "kotlin" || len(s.args) > 0 {
				runIn(t, p, "gradle", "--console=plain", "-q", "check")
			} else {
				runIn(t, p, "gradle", "--console=plain", "-q", "test")
			}
		})
	}
}
