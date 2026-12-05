package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func renderPHP(t *testing.T, name, module string) map[string]File {
	t.Helper()
	o := Options{Name: name, Module: module, Type: "php", Author: "Jane Doe", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatalf("Normalize(%q): %v", name, err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatalf("Render(%q): %v", name, err)
	}
	return paths(files)
}

func TestPHPTemplateFiles(t *testing.T) {
	m := renderPHP(t, "my-tool", "github.com/acme/my-tool")
	for _, want := range []string{
		"composer.json", "phpunit.xml.dist", "phpstan.dist.neon", "Makefile",
		"src/Greeter.php", "tests/GreeterTest.php", "bin/my-tool",
		".github/workflows/ci.yml", "docs/architecture.md",
		"README.md",
	} {
		if _, ok := m[want]; !ok {
			t.Errorf("missing %s", want)
		}
	}
	for p, f := range m {
		if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
			t.Errorf("%s has unrendered template delimiters", p)
		}
	}
	if m["bin/my-tool"].Mode&0o111 == 0 {
		t.Error("bin/my-tool is not executable")
	}
	if !strings.HasPrefix(string(m["bin/my-tool"].Content), "#!/usr/bin/env php\n") {
		t.Error("bin/my-tool lacks the php shebang")
	}
}

func TestPHPChecksWiredIntoMakefileAndCI(t *testing.T) {
	m := renderPHP(t, "my-tool", "")
	mk, ci := string(m["Makefile"].Content), string(m[".github/workflows/ci.yml"].Content)
	for _, cmd := range []string{"composer validate --strict", "vendor/bin/phpstan analyse --no-progress", "vendor/bin/phpunit"} {
		if !strings.Contains(mk, cmd) {
			t.Errorf("Makefile lacks %q", cmd)
		}
		if !strings.Contains(ci, cmd) {
			t.Errorf("ci.yml lacks %q", cmd)
		}
	}
	if !strings.Contains(ci, `php-version: "8.5"`) || !strings.Contains(ci, "shivammathur/setup-php@v2") {
		t.Errorf("ci.yml does not set up PHP 8.5:\n%s", ci)
	}
	for _, target := range []string{"install", "run", "test", "lint", "check", "clean", "help"} {
		if !strings.Contains(mk, "\n"+target+":") {
			t.Errorf("Makefile lacks target %q", target)
		}
	}
	if !strings.Contains(string(m["phpunit.xml.dist"].Content), `failOnEmptyTestSuite="true"`) {
		t.Error("phpunit.xml.dist must fail on an empty test suite")
	}
}

func TestPHPComposerJSONIsValidForAnyName(t *testing.T) {
	cases := []struct{ name, module, pkg, ns string }{
		{"my-tool", "", "app/my-tool", `App\MyTool`},
		{"class", "", "app/class", `App\Class`},
		{"list", "", "app/list", `App\List`},
		{"greeter", "", "app/greeter", `App\Greeter`},
		{"tests", "", "app/tests", `App\Tests`},
		{"string", "", "app/string", `App\String`},
		{"x", "github.com/1user/x", "1user/x", `V1user\X`},
		{"my-app", "github.com/Me-Too/my-app", "me-too/my-app", `MeToo\MyApp`},
	}
	for _, tc := range cases {
		m := renderPHP(t, tc.name, tc.module)
		var c struct {
			Name     string `json:"name"`
			License  string `json:"license"`
			Bin      []string
			Autoload struct {
				PSR4 map[string]string `json:"psr-4"`
			} `json:"autoload"`
			AutoloadDev struct {
				PSR4 map[string]string `json:"psr-4"`
			} `json:"autoload-dev"`
		}
		if err := json.Unmarshal(m["composer.json"].Content, &c); err != nil {
			t.Fatalf("%s: composer.json is not valid JSON: %v\n%s", tc.name, err, m["composer.json"].Content)
		}
		if c.Name != tc.pkg {
			t.Errorf("%s: name = %q, want %q", tc.name, c.Name, tc.pkg)
		}
		if c.Autoload.PSR4[tc.ns+`\`] != "src/" {
			t.Errorf("%s: autoload psr-4 = %v, want %q => src/", tc.name, c.Autoload.PSR4, tc.ns+`\`)
		}
		if c.AutoloadDev.PSR4[tc.ns+`\Tests\`] != "tests/" {
			t.Errorf("%s: autoload-dev psr-4 = %v", tc.name, c.AutoloadDev.PSR4)
		}
		if got := string(m["src/Greeter.php"].Content); !strings.Contains(got, "namespace "+tc.ns+";") {
			t.Errorf("%s: Greeter.php lacks namespace %s:\n%s", tc.name, tc.ns, got)
		}
		if got := string(m["tests/GreeterTest.php"].Content); !strings.Contains(got, "namespace "+tc.ns+`\Tests;`) {
			t.Errorf("%s: GreeterTest.php lacks namespace %s\\Tests", tc.name, tc.ns)
		}
	}
}

func TestPHPLicenseMapsToComposer(t *testing.T) {
	for lic, want := range map[string]string{"MIT": "MIT", "Apache-2.0": "Apache-2.0", "none": "proprietary"} {
		o := Options{Name: "x", Type: "php", License: lic, Year: 2026}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		files, err := Render(o)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			License string `json:"license"`
		}
		if err := json.Unmarshal(paths(files)["composer.json"].Content, &c); err != nil {
			t.Fatalf("license %s: invalid JSON: %v", lic, err)
		}
		if c.License != want {
			t.Errorf("license %s: composer license = %q, want %q", lic, c.License, want)
		}
	}
}

func TestPHPRoundTripDetect(t *testing.T) {
	o := Options{Name: "my-tool", Module: "github.com/acme/my-tool", Type: "php", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := Write(dir, files, false); err != nil {
		t.Fatal(err)
	}
	d, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Type != "php" || d.Name != "my-tool" {
		t.Errorf("Detect = %+v, want php my-tool", d)
	}
	// Windows has no executable bit.
	if fi, err := os.Stat(filepath.Join(dir, "bin", "my-tool")); err != nil || (runtime.GOOS != "windows" && fi.Mode()&0o111 == 0) {
		t.Errorf("bin/my-tool not written executable: %v", err)
	}
}

func TestPHPDockerfile(t *testing.T) {
	o := Options{Name: "my-tool", Type: "php", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := RenderExtra(o, "dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	m := paths(files)
	df := string(m["Dockerfile"].Content)
	for _, want := range []string{"FROM composer:2 AS deps", "--no-dev --optimize-autoloader", "FROM php:8.5-cli", "USER 65534:65534", `ENTRYPOINT ["php", "bin/my-tool"]`} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}
	ignore := strings.Fields(string(m[".dockerignore"].Content))
	for _, needed := range []string{"composer.json", "src", "bin"} {
		if slices.Contains(ignore, needed) {
			t.Errorf(".dockerignore excludes %q, which the build needs", needed)
		}
	}
}
