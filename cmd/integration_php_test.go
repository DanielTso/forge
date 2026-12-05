package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

// testPHPProject checks a generated php project with its real toolchain (php and composer).
func testPHPProject(t *testing.T) {
	requireTools(t, "php", "composer")
	dir := genType(t, "php", "sample-app")
	runIn(t, dir, "composer", "install", "--no-interaction", "--no-progress")
	runIn(t, dir, "composer", "validate", "--strict")
	// PHPStan prints a harmless warning on stderr when php cannot load its optional turbo
	// extension, so only the exit status is checked.
	runIn(t, dir, "vendor/bin/phpstan", "analyse", "--no-progress")
	runIn(t, dir, "vendor/bin/phpunit")
	makeCheck(t, dir)

	if got := runIn(t, dir, "php", "bin/sample-app"); !strings.Contains(got, "Hello, world!") {
		t.Errorf("no-argument output = %q", got)
	}
	if got := runIn(t, dir, "php", "bin/sample-app", "Ada"); !strings.Contains(got, "Hello, Ada!") {
		t.Errorf("argument output = %q", got)
	}

	// The tests must really check something: break the greeting and expect PHPUnit to fail.
	replaceInFile(t, filepath.Join(dir, "src", "Greeter.php"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "vendor/bin/phpunit")

	// Names that match identifiers the template uses, PHP reserved words (legal inside a
	// namespaced name), a vendor starting with a digit and a mixed-case vendor must still work.
	cases := []struct {
		name string
		args []string
	}{
		{"class", nil},
		{"list", nil},
		{"greeter", nil},
		{"tests", nil},
		{"string", nil},
		{"x", []string{"-m", "github.com/1user/x"}},
		{"my-app", []string{"-m", "github.com/Me-Too/my-app"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := genType(t, "php", tc.name, tc.args...)
			runIn(t, d, "composer", "install", "--no-interaction", "--no-progress")
			runIn(t, d, "composer", "validate", "--strict")
			runIn(t, d, "vendor/bin/phpstan", "analyse", "--no-progress")
			runIn(t, d, "vendor/bin/phpunit")
			if got := runIn(t, d, "php", "bin/"+tc.name, "Ada"); !strings.Contains(got, "Hello, Ada!") {
				t.Errorf("output = %q", got)
			}
		})
	}
}
