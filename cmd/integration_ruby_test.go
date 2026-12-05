package cmd

import (
	"path/filepath"
	"testing"
)

// testRubyProject checks a generated ruby project with its real toolchain.
func testRubyProject(t *testing.T) {
	requireTools(t, "ruby", "bundle")
	dir := genType(t, "ruby", "sample-app")
	runIn(t, dir, "bundle", "install")
	runIn(t, dir, "bundle", "exec", "rubocop")
	runIn(t, dir, "bundle", "exec", "rake", "test")
	if got := runIn(t, dir, "bundle", "exec", "exe/sample-app"); got != "Hello, world!\n" {
		t.Errorf("exe/sample-app printed %q", got)
	}
	if got := runIn(t, dir, "bundle", "exec", "exe/sample-app", "Ada"); got != "Hello, Ada!\n" {
		t.Errorf("exe/sample-app Ada printed %q", got)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect them to fail.
	replaceInFile(t, filepath.Join(dir, "lib", "sample_app.rb"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "bundle", "exec", "rake", "test")

	// Names whose module or file name could clash with stdlib or generated code must still work.
	for _, name := range []string{"greeter", "version", "test", "my.tool", "string-utils"} {
		d := genType(t, "ruby", name)
		runIn(t, d, "bundle", "install")
		runIn(t, d, "bundle", "exec", "rubocop")
		runIn(t, d, "bundle", "exec", "rake", "test")
		if got := runIn(t, d, "bundle", "exec", "exe/"+name, "Ada"); got != "Hello, Ada!\n" {
			t.Errorf("%s: exe printed %q", name, got)
		}
	}
}
