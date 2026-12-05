package cmd

import (
	"os"
	"os/exec"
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
	checkTofuOverride(t, dir)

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

// checkTofuOverride runs make check with TOFU= pointing at a wrapper that logs its calls, proving every
// target uses the variable (as TOFU=terraform would). Skipped, like makeCheck, when make is missing.
func checkTofuOverride(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Log("make not installed; skipped the TOFU= override check")
		return
	}
	shimDir := t.TempDir()
	logFile := filepath.Join(shimDir, "calls.log")
	shim := filepath.Join(shimDir, "tf-shim")
	script := "#!/bin/sh\necho \"$1\" >> '" + logFile + "'\nexec tofu \"$@\"\n"
	if err := os.WriteFile(shim, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	runIn(t, dir, "make", "check", "TOFU="+shim)
	calls, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("TOFU=%s was not used: %v", shim, err)
	}
	for _, sub := range []string{"init", "fmt", "validate", "test"} {
		if !strings.Contains(string(calls), sub+"\n") {
			t.Errorf("make check TOFU=... did not run %q through the wrapper; calls:\n%s", sub, calls)
		}
	}
}
