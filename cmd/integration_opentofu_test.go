package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

// testOpenTofuProject checks a generated opentofu module with the real tofu CLI: fmt, init (no backend,
// no providers, so no network), validate and the plan-only tofu test suite.
func testOpenTofuProject(t *testing.T) {
	requireTools(t, "tofu")
	check := func(t *testing.T, dir string) string {
		t.Helper()
		runIn(t, dir, "tofu", "fmt", "-check", "-recursive")
		runIn(t, dir, "tofu", "init", "-backend=false", "-input=false", "-no-color")
		runIn(t, dir, "tofu", "validate", "-no-color")
		return runIn(t, dir, "tofu", "test", "-no-color")
	}
	dir := genType(t, "opentofu", "sample-app")
	if out := check(t, dir); !strings.Contains(out, "3 passed, 0 failed") {
		t.Errorf("tofu test did not run the generated tests:\n%s", out)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect tofu test to fail.
	replaceInFile(t, filepath.Join(dir, "main.tf"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "tofu", "test", "-no-color")

	// The module never embeds the project name, so names that are HCL keywords or odd still work.
	for _, name := range []string{"test", "main", "my.tool", "x-cli", "terraform", "variable"} {
		t.Run(name, func(t *testing.T) {
			check(t, genType(t, "opentofu", name))
		})
	}
}
