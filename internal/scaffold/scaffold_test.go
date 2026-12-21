package scaffold

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func newOpts(t *testing.T, typ string) Options {
	t.Helper()
	o := Options{Name: "my-proj", Module: "example.com/me/my-proj", Type: typ, Author: "Jane Doe", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	return o
}

func paths(files []File) map[string]File {
	m := make(map[string]File, len(files))
	for _, f := range files {
		m[f.Path] = f
	}
	return m
}

func TestValidateName(t *testing.T) {
	good := []string{"a", "my-tool", "my_tool", "tool2", "a.b", "MyTool"}
	bad := []string{"", "1abc", "-x", "a b", "a/b", "../x", ".", "..", "a\\b"}
	for _, n := range good {
		if err := ValidateName(n); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", n, err)
		}
	}
	for _, n := range bad {
		if err := ValidateName(n); err == nil {
			t.Errorf("ValidateName(%q) = nil, want error", n)
		}
	}
}

func TestPackageName(t *testing.T) {
	tests := map[string]string{
		"my-tool":  "mytool",
		"My_Tool":  "mytool",
		"a.b-c":    "abc",
		"tool2":    "tool2",
		"---":      "p",
		"9lives":   "p9lives",
		"Foo-Bar9": "foobar9",
	}
	for in, want := range tests {
		if got := PackageName(in); got != want {
			t.Errorf("PackageName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSnakeName(t *testing.T) {
	tests := map[string]string{
		"my-tool":   "my_tool",
		"My.Tool":   "my_tool",
		"a--b":      "a_b",
		"tool2":     "tool2",
		"foo_bar":   "foo_bar",
		"trailing-": "trailing",
	}
	for in, want := range tests {
		if got := SnakeName(in); got != want {
			t.Errorf("SnakeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToPascal(t *testing.T) {
	tests := map[string]string{
		"my-app":      "MyApp",
		"hello_world": "HelloWorld",
		"foo.bar":     "FooBar",
		"a--b__c..d":  "ABCD",
		"MyApp":       "MyApp",
		"tool2":       "Tool2",
		"v2-api":      "V2Api",
	}
	for in, want := range tests {
		if got := toPascal(in); got != want {
			t.Errorf("toPascal(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRustRejectsDotsInName(t *testing.T) {
	if err := (&Options{Name: "a.b", Type: "rust"}).Normalize(); err == nil {
		t.Error("expected error for '.' in rust crate name")
	}
	if err := (&Options{Name: "a.b", Type: "python"}).Normalize(); err != nil {
		t.Errorf("python should accept dots: %v", err)
	}
}

func TestLanguageSpecificGitignore(t *testing.T) {
	// Each type ignores its own build output...
	want := map[string]string{
		"python": ".venv/", "node": "node_modules/", "rust": "/target/", "go-cli": "/bin/",
		"typescript": "node_modules/", "deno": "/bin/", "gleam": "erl_crash.dump", "zig": ".zig-cache/",
		"java": "*.class", "bun": "node_modules/", "shell": "*.log", "elixir": "/_build/",
		"csharp": "obj/", "cpp": "*.so", "ruby": "/vendor/bundle/", "php": ".phpunit.cache/",
		"kotlin": ".gradle/", "swift": ".build/",
	}
	// ...and these entries belong to one language only, so no other type may carry them.
	exclusive := map[string]string{
		"python": ".venv/", "rust": "/target/", "gleam": "*.beam", "zig": ".zig-cache/", "java": "*.class",
		"elixir": "/_build/", "csharp": "obj/", "cpp": "*.so", "ruby": "/vendor/bundle/",
		"php": ".phpunit.cache/", "kotlin": ".kotlin/", "swift": ".swiftpm/",
	}
	for typ, entry := range want {
		files, _ := Render(newOpts(t, typ))
		gi := string(paths(files)[".gitignore"].Content)
		if !strings.Contains(gi, entry) {
			t.Errorf("%s .gitignore missing %q", typ, entry)
		}
		for other, otherEntry := range exclusive {
			if other != typ && strings.Contains(gi, otherEntry) {
				t.Errorf("%s .gitignore wrongly contains %s entry %q", typ, other, otherEntry)
			}
		}
	}
}

func TestGitignoreIgnoresWindowsZoneIdentifierFiles(t *testing.T) {
	// WSL creates "<file>:Zone.Identifier" next to downloaded files; the pattern must contain the colon.
	files, _ := Render(newOpts(t, "generic"))
	if !strings.Contains(string(paths(files)[".gitignore"].Content), "*:Zone.Identifier") {
		t.Error(".gitignore should ignore *:Zone.Identifier")
	}
}

func TestDependabotMatchesLanguage(t *testing.T) {
	want := map[string]string{
		"go-cli": "gomod", "go-service": "gomod", "go-lib": "gomod",
		"python": "pip", "node": "npm", "rust": "cargo", "generic": "",
		"typescript": "npm", "deno": "", "gleam": "", "zig": "",
		"java": "maven", "bun": "bun",
		"shell": "", "elixir": "", "csharp": "nuget", "cpp": "",
		"ruby": "bundler", "php": "composer", "kotlin": "gradle", "swift": "swift",
	}
	ecosystems := []string{"gomod", "pip", "npm", "cargo", "maven", "bun", "nuget", "bundler", "composer", "gradle", "swift"}
	for typ, eco := range want {
		files, err := Render(newOpts(t, typ))
		if err != nil {
			t.Fatal(err)
		}
		cfg := string(paths(files)[".github/dependabot.yml"].Content)
		// Indentation is structure in YAML: each update entry must be a 2-space list item.
		if !strings.Contains(cfg, "\nupdates:\n  - package-ecosystem: ") ||
			!strings.Contains(cfg, "\n  - package-ecosystem: github-actions\n    directory: /\n") {
			t.Errorf("%s: dependabot.yml is mis-indented:\n%s", typ, cfg)
		}
		if !strings.Contains(cfg, "package-ecosystem: github-actions") {
			t.Errorf("%s: dependabot.yml should always update github-actions", typ)
		}
		for _, e := range ecosystems {
			has := strings.Contains(cfg, "package-ecosystem: "+e+"\n")
			if has != (e == eco) {
				t.Errorf("%s: ecosystem %s present=%v, want %v\n%s", typ, e, has, e == eco, cfg)
			}
		}
	}
}

func TestPackageJSONIsValidAndIndented(t *testing.T) {
	for _, lic := range []string{"MIT", "none"} {
		o := newOpts(t, "node")
		o.License = lic
		files, _ := Render(o)
		raw := paths(files)["package.json"].Content
		var pkg map[string]any
		if err := json.Unmarshal(raw, &pkg); err != nil {
			t.Fatalf("license %s: invalid JSON: %v\n%s", lic, err, raw)
		}
		if _, has := pkg["license"]; has != (lic != "none") {
			t.Errorf("license %s: license field present=%v", lic, has)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "\"") {
				t.Errorf("license %s: top-level key not indented: %q", lic, line)
			}
		}
	}
}

func TestZigFingerprint(t *testing.T) {
	o := newOpts(t, "zig")
	if !regexp.MustCompile(`^0x[0-9a-f]{16}$`).MatchString(o.ZigFingerprint) {
		t.Fatalf("fingerprint %q is not 0x + 16 hex digits", o.ZigFingerprint)
	}
	// Zig checks that the high 32 bits are the CRC32 of the package name.
	if want := fmt.Sprintf("0x%08x", crc32.ChecksumIEEE([]byte(o.Snake))); o.ZigFingerprint[:10] != want {
		t.Errorf("high bits %s, want %s (crc32 of %q)", o.ZigFingerprint[:10], want, o.Snake)
	}
	if other := newOpts(t, "zig"); other.ZigFingerprint == o.ZigFingerprint {
		t.Error("the random low 32 bits should differ between projects")
	}
	files, _ := Render(o)
	zon := string(paths(files)["build.zig.zon"].Content)
	if !strings.Contains(zon, ".name = .my_proj,") || !strings.Contains(zon, ".fingerprint = "+o.ZigFingerprint+",") {
		t.Errorf("build.zig.zon missing name or fingerprint:\n%s", zon)
	}
	if newOpts(t, "go-cli").ZigFingerprint != "" {
		t.Error("non-Zig projects should get no fingerprint")
	}
}

func TestGleamImportsSortedForAnyName(t *testing.T) {
	// gleam format sorts imports, so the order depends on how the name compares to "gleeunit".
	for _, name := range []string{"app", "my-proj", "zzz"} {
		o := Options{Name: name, Type: "gleam", Author: "A", Year: 2026}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		files, _ := Render(o)
		src := string(paths(files)["test/"+o.Snake+"_test.gleam"].Content)
		a, b := strings.Index(src, "import "+o.Snake+"\n"), strings.Index(src, "import gleeunit\n")
		if a < 0 || b < 0 || (a < b) != (o.Snake < "gleeunit") || !strings.HasPrefix(src, "import ") {
			t.Errorf("%s: imports not in gleam format order:\n%s", name, src)
		}
	}
}

func TestJavaPackage(t *testing.T) {
	cases := []struct{ module, name, want string }{
		{"github.com/DanielTso/my-java", "my-java", "io.github.danieltso.myjava"},
		{"my-java", "my-java", "com.example.myjava"},
		{"gitlab.com/x/y", "Cool.App", "com.example.coolapp"},
		{"github.com/1user/app", "app", "io.github._1user.app"},
	}
	for _, c := range cases {
		o := Options{Name: c.name, Module: c.module, Type: "java", Author: "A", Year: 2026}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if got := o.JavaPackage(); got != c.want {
			t.Errorf("JavaPackage(%q, %q) = %q, want %q", c.module, c.name, got, c.want)
		}
		files, _ := Render(o)
		p := "src/main/java/" + strings.ReplaceAll(c.want, ".", "/") + "/App.java"
		if f, ok := paths(files)[p]; !ok || !strings.HasPrefix(string(f.Content), "package "+c.want+";") {
			t.Errorf("%s: App.java not at %s with matching package", c.want, p)
		}
	}
}

func TestShebangFilesAreExecutable(t *testing.T) {
	files, _ := Render(newOpts(t, "node"))
	if m := paths(files)["bin/my-proj.js"].Mode; m != 0o755 {
		t.Errorf("bin script mode = %v, want 0755", m)
	}
}

func TestNormalizeErrors(t *testing.T) {
	if err := (&Options{Name: "x", Type: "nope"}).Normalize(); err == nil {
		t.Error("expected error for unknown type")
	}
	if err := (&Options{Name: "x", Type: "generic", License: "WTFPL"}).Normalize(); err == nil {
		t.Error("expected error for unknown license")
	}
	for _, lic := range []string{"x/../MIT", "./MIT", `MIT", "evil`} {
		if err := (&Options{Name: "x", Type: "generic", License: lic}).Normalize(); err == nil {
			t.Errorf("license %q accepted, want only exact IDs", lic)
		}
	}
	if err := (&Options{Name: "bad name", Type: "generic"}).Normalize(); err == nil {
		t.Error("expected error for invalid name")
	}
}

func TestRenderAllTypes(t *testing.T) {
	want := map[string][]string{
		"generic":    {"README.md", "LICENSE", ".gitignore", ".editorconfig", "CHANGELOG.md", "CONTRIBUTING.md", "docs/README.md", "docs/architecture.md"},
		"go-cli":     {"go.mod", "Makefile", "cmd/my-proj/main.go", "internal/app/app.go", "internal/app/app_test.go", ".github/workflows/ci.yml", ".golangci.yml"},
		"go-service": {"go.mod", "Makefile", "Dockerfile", ".dockerignore", "cmd/my-proj/main.go", "internal/server/server.go", "internal/server/server_test.go"},
		"go-lib":     {"go.mod", "myproj.go", "myproj_test.go", "example_test.go", "examples/basic/main.go"},
		"python":     {"pyproject.toml", "Makefile", "src/my_proj/__init__.py", "src/my_proj/cli.py", "src/my_proj/__main__.py", "tests/test_cli.py", ".github/workflows/ci.yml"},
		"node":       {"package.json", "Makefile", "eslint.config.js", "src/index.js", "bin/my-proj.js", "test/index.test.js", ".github/workflows/ci.yml"},
		"rust":       {"Cargo.toml", "Makefile", "rustfmt.toml", "src/lib.rs", "src/main.rs", "tests/cli.rs", ".github/workflows/ci.yml"},
		"typescript": {"package.json", "tsconfig.json", "eslint.config.js", "Makefile", "src/index.ts", "src/cli.ts", "test/index.test.ts", ".github/workflows/ci.yml"},
		"deno":       {"deno.json", "main.ts", "main_test.ts", "src/greet.ts", "src/greet_test.ts", "Makefile", ".github/workflows/ci.yml"},
		"gleam":      {"gleam.toml", "src/my_proj.gleam", "test/my_proj_test.gleam", "Makefile", ".github/workflows/ci.yml"},
		"zig":        {"build.zig", "build.zig.zon", "src/main.zig", "src/root.zig", "Makefile", ".github/workflows/ci.yml"},
		"java":       {"pom.xml", "src/main/java/com/example/myproj/App.java", "src/test/java/com/example/myproj/AppTest.java", "Makefile", ".github/workflows/ci.yml"},
		"bun":        {"package.json", "tsconfig.json", "src/index.ts", "src/cli.ts", "src/index.test.ts", "Makefile", ".github/workflows/ci.yml"},
		"shell":      {".shellcheckrc", "bin/my-proj", "tests/my-proj.bats", "Makefile", ".github/workflows/ci.yml"},
		"elixir":     {"mix.exs", ".formatter.exs", "lib/my_proj.ex", "test/my_proj_test.exs", "test/test_helper.exs", "Makefile", ".github/workflows/ci.yml"},
		"csharp":     {"src/MyProj/MyProj.csproj", "src/MyProj/Program.cs", "src/MyProj/Greeter.cs", "tests/MyProj.Tests/MyProj.Tests.csproj", "tests/MyProj.Tests/GreeterTests.cs", "Makefile", ".github/workflows/ci.yml"},
		"cpp":        {"CMakeLists.txt", "CMakePresets.json", ".clang-format", "include/my_proj/greeter.hpp", "src/greeter.cpp", "src/main.cpp", "tests/greeter_test.cpp", "Makefile", ".github/workflows/ci.yml"},
		"ruby":       {"my_proj.gemspec", "Gemfile", "Rakefile", ".rubocop.yml", "lib/my_proj.rb", "lib/my_proj/version.rb", "exe/my-proj", "test/test_helper.rb", "test/my_proj_test.rb", "Makefile", ".github/workflows/ci.yml"},
		"php":        {"composer.json", "phpunit.xml.dist", "phpstan.dist.neon", "src/Greeter.php", "tests/GreeterTest.php", "bin/my-proj", "Makefile", ".github/workflows/ci.yml"},
		"kotlin":     {"settings.gradle.kts", "build.gradle.kts", "gradle.properties", "src/main/kotlin/com/example/myproj/App.kt", "src/test/kotlin/com/example/myproj/AppTest.kt", "Makefile", ".github/workflows/ci.yml"},
		"swift":      {"Package.swift", ".swift-format", "Sources/MyProj/Greeting.swift", "Sources/MyProjCLI/main.swift", "Tests/MyProjTests/GreetingTests.swift", "Makefile", ".github/workflows/ci.yml"},
	}
	for _, pt := range Types() {
		t.Run(pt.ID, func(t *testing.T) {
			files, err := Render(newOpts(t, pt.ID))
			if err != nil {
				t.Fatal(err)
			}
			got := paths(files)
			for _, p := range append(want[pt.ID], want["generic"]...) {
				if _, ok := got[p]; !ok {
					t.Errorf("missing file %s", p)
				}
			}
			for _, f := range files {
				if strings.HasSuffix(f.Path, ".tmpl") {
					t.Errorf("%s still has .tmpl suffix", f.Path)
				}
				if strings.Contains(f.Path, "__name__") || strings.Contains(f.Path, "__pkg__") || strings.Contains(f.Path, "__snake__") || strings.Contains(f.Path, "__pascal__") || strings.Contains(f.Path, "__javapath__") || strings.Contains(f.Path, "__rock__") || strings.Contains(f.Path, "__hspkg__") {
					t.Errorf("%s has unreplaced placeholder", f.Path)
				}
				if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
					t.Errorf("%s has unrendered template delimiters", f.Path)
				}
				if len(f.Content) == 0 {
					t.Errorf("%s is empty", f.Path)
				}
			}
		})
	}
}

func TestTypeSpecificOverridesCommon(t *testing.T) {
	files, _ := Render(newOpts(t, "go-cli"))
	arch := string(paths(files)["docs/architecture.md"].Content)
	if !strings.Contains(arch, "cmd/my-proj/") {
		t.Errorf("go-cli architecture.md should be the type-specific one, got:\n%s", arch)
	}
	files, _ = Render(newOpts(t, "generic"))
	if strings.Contains(string(paths(files)["docs/architecture.md"].Content), "cmd/") {
		t.Error("generic architecture.md should not mention cmd/")
	}
}

func TestGoSpecificContent(t *testing.T) {
	gi := func(typ string) string {
		files, _ := Render(newOpts(t, typ))
		return string(paths(files)[".gitignore"].Content)
	}
	if !strings.Contains(gi("go-cli"), "/bin/") {
		t.Error("go .gitignore should ignore /bin/")
	}
	if strings.Contains(gi("generic"), "/bin/") {
		t.Error("generic .gitignore should not contain Go entries")
	}
	files, _ := Render(newOpts(t, "go-cli"))
	if mod := string(paths(files)["go.mod"].Content); !strings.HasPrefix(mod, "module example.com/me/my-proj\n") {
		t.Errorf("unexpected go.mod:\n%s", mod)
	}
}

func TestLicenses(t *testing.T) {
	for _, l := range Licenses() {
		o := newOpts(t, "generic")
		o.License = l
		files, err := Render(o)
		if err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		lic := string(paths(files)["LICENSE"].Content)
		if !strings.Contains(lic, "Jane Doe") || !strings.Contains(lic, "2026") {
			t.Errorf("%s license missing author/year", l)
		}
	}
	o := newOpts(t, "generic")
	o.License = "none"
	files, _ := Render(o)
	if _, ok := paths(files)["LICENSE"]; ok {
		t.Error("license none should not create LICENSE")
	}
	if strings.Contains(string(paths(files)["README.md"].Content), "## License") {
		t.Error("README should omit license section for none")
	}
}

func TestWriteAndConflicts(t *testing.T) {
	dir := t.TempDir()
	files, err := Render(newOpts(t, "go-cli"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, files, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd", "my-proj", "main.go")); err != nil {
		t.Error(err)
	}

	// Second write must refuse and leave existing content alone.
	marker := filepath.Join(dir, "README.md")
	if err := os.WriteFile(marker, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = Write(dir, files, false)
	var ce *ConflictError
	if !errors.As(err, &ce) {
		t.Fatalf("want ConflictError, got %v", err)
	}
	if len(ce.Paths) != len(files) {
		t.Errorf("want %d conflicts, got %d", len(files), len(ce.Paths))
	}
	if b, _ := os.ReadFile(marker); string(b) != "mine" {
		t.Error("README.md was modified despite conflict")
	}

	// --force overwrites.
	if err := Write(dir, files, true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(marker); string(b) == "mine" {
		t.Error("README.md not overwritten with force")
	}
}

func TestWriteIsAtomicOnConflict(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, _ := Render(newOpts(t, "go-cli"))
	if err := Write(dir, files, false); err == nil {
		t.Fatal("expected conflict")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("nothing else should have been written, found %d entries", len(entries))
	}
}

func TestWriteRefusesFileWhereDirectoryNeeded(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(fmt.Sprintf("force=%v", force), func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "docs"), []byte("keep me"), 0o644); err != nil {
				t.Fatal(err)
			}
			files, err := Render(newOpts(t, "go-cli"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Conflicts(dir, files); err == nil {
				t.Error("Conflicts should fail when a file sits where docs/ is needed")
			}
			if err := Write(dir, files, force); err == nil {
				t.Fatal("Write should fail when a file sits where docs/ is needed")
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 1 || entries[0].Name() != "docs" {
				names := make([]string, len(entries))
				for i, e := range entries {
					names[i] = e.Name()
				}
				t.Errorf("nothing else should have been written, found %v", names)
			}
			if got, _ := os.ReadFile(filepath.Join(dir, "docs")); string(got) != "keep me" {
				t.Errorf("docs content changed to %q", got)
			}
		})
	}
}

// dirNames lists the entry names directly under dir.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

func TestWriteForceRefusesDirectoryAtTarget(t *testing.T) {
	dir := t.TempDir()
	// docs/architecture.md sorts late, so a Write that checks too late has already written other files.
	if err := os.MkdirAll(filepath.Join(dir, "docs", "architecture.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := Render(newOpts(t, "generic"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, files, true); err == nil {
		t.Fatal("Write(..., true) succeeded with a directory at docs/architecture.md, want error")
	}
	if names := dirNames(t, dir); len(names) != 1 || names[0] != "docs" {
		t.Errorf("a refused Write must write nothing, found %v", names)
	}
	if names := dirNames(t, filepath.Join(dir, "docs")); len(names) != 1 || names[0] != "architecture.md" {
		t.Errorf("a refused Write must write nothing, docs/ holds %v", names)
	}
}

func TestWriteRejectsJunctions(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junctions exist only on windows")
	}
	files, err := Render(newOpts(t, "generic"))
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"README.md", "docs"} {
		for _, force := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/force_%v", link, force), func(t *testing.T) {
				outside := t.TempDir()
				if err := os.WriteFile(filepath.Join(outside, "keep.txt"), []byte("keep"), 0o644); err != nil {
					t.Fatal(err)
				}
				dir := t.TempDir()
				if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(dir, link), outside).CombinedOutput(); err != nil {
					t.Fatalf("mklink /J: %v: %s", err, out)
				}
				if c, err := Conflicts(dir, files); err == nil && len(c) == 0 {
					t.Errorf("Conflicts (--dry-run) reports a clean plan with a junction at %s", link)
				}
				if err := Write(dir, files, force); err == nil {
					t.Fatalf("Write(..., %v) succeeded through a junction at %s, want error", force, link)
				}
				if names := dirNames(t, dir); len(names) != 1 || names[0] != link {
					t.Errorf("a failed Write must write nothing, found %v", names)
				}
				if names := dirNames(t, outside); len(names) != 1 || names[0] != "keep.txt" {
					t.Errorf("outside dir changed, now holds %v", names)
				}
				if got, _ := os.ReadFile(filepath.Join(outside, "keep.txt")); string(got) != "keep" {
					t.Errorf("outside keep.txt changed to %q", got)
				}
			})
		}
	}
}

func TestGoDockerfileExposeAndGoSum(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}

	cliFiles, err := RenderComponent(newOpts(t, "go-cli"), c)
	if err != nil {
		t.Fatal(err)
	}
	cliDF := string(paths(cliFiles)["Dockerfile"].Content)
	if !strings.Contains(cliDF, "COPY go.mod go.sum* ./") {
		t.Errorf("go-cli Dockerfile missing go.sum* copy:\n%s", cliDF)
	}
	if strings.Contains(cliDF, "EXPOSE 8080") {
		t.Errorf("go-cli Dockerfile should not contain EXPOSE 8080:\n%s", cliDF)
	}
	if strings.Contains(cliDF, "\n\nENTRYPOINT") {
		t.Errorf("go-cli Dockerfile should not have extra blank line before ENTRYPOINT:\n%s", cliDF)
	}

	svcFiles, err := RenderComponent(newOpts(t, "go-service"), c)
	if err != nil {
		t.Fatal(err)
	}
	svcDF := string(paths(svcFiles)["Dockerfile"].Content)
	if !strings.Contains(svcDF, "COPY go.mod go.sum* ./") {
		t.Errorf("go-service Dockerfile missing go.sum* copy:\n%s", svcDF)
	}
	if !strings.Contains(svcDF, "EXPOSE 8080") {
		t.Errorf("go-service Dockerfile should contain EXPOSE 8080:\n%s", svcDF)
	}
}

func TestEditorconfigLanguageIndent(t *testing.T) {
	files, err := Render(newOpts(t, "generic"))
	if err != nil {
		t.Fatal(err)
	}
	ec := string(paths(files)[".editorconfig"].Content)
	idx := strings.Index(ec, "indent_size = 4")
	if idx == -1 {
		t.Fatalf(".editorconfig missing indent_size = 4:\n%s", ec)
	}
	headerStart := strings.LastIndex(ec[:idx], "[")
	if headerStart == -1 {
		t.Fatalf(".editorconfig has indent_size = 4 without section header:\n%s", ec)
	}
	section := ec[headerStart : idx+len("indent_size = 4")]
	for _, ext := range []string{"py", "rs", "java", "zig", "cs", "kt", "kts", "php"} {
		if !strings.Contains(section, ext) {
			t.Errorf(".editorconfig 4-space rule missing %q:\n%s", ext, section)
		}
	}
}

func TestRenderUnnormalizedInvalidLicenseReturnsError(t *testing.T) {
	for _, lic := range []string{"WTFPL", ""} {
		_, err := Render(Options{Name: "app", Type: "generic", License: lic})
		if err == nil {
			t.Errorf("Render with unnormalized invalid license %q = nil, want error", lic)
		}
	}
}

func TestGitignoreHasNoStrayBlankLines(t *testing.T) {
	for _, pt := range Types() {
		t.Run(pt.ID, func(t *testing.T) {
			files, err := Render(newOpts(t, pt.ID))
			if err != nil {
				t.Fatal(err)
			}
			f, ok := paths(files)[".gitignore"]
			if !ok {
				t.Fatal("missing .gitignore")
			}
			s := string(f.Content)
			if !strings.HasSuffix(s, "\n") || strings.HasSuffix(s, "\n\n") {
				t.Errorf(".gitignore must end with exactly one newline, tail %q", s[max(0, len(s)-30):])
			}
			if strings.Contains(s, "\n\n\n") {
				t.Errorf(".gitignore contains consecutive blank lines:\n%s", s)
			}
			lines := strings.Split(s, "\n")
			for i, l := range lines {
				if i == 0 || !strings.HasPrefix(l, "# ") {
					continue
				}
				if lines[i-1] != "" || (i >= 2 && lines[i-2] == "") {
					t.Errorf("line %d %q must be preceded by exactly one blank line", i+1, l)
				}
			}
		})
	}
}

func TestShellScriptStrictModeOnlyWhenExecuted(t *testing.T) {
	files, err := Render(newOpts(t, "shell"))
	if err != nil {
		t.Fatal(err)
	}
	got := paths(files)
	script := string(got["bin/my-proj"].Content)
	strict := strings.Index(script, "set -euo pipefail")
	guard := strings.Index(script, "BASH_SOURCE")
	if strict < 0 || guard < 0 || strict < guard {
		t.Errorf("set -euo pipefail (index %d) must come after the BASH_SOURCE guard (index %d)", strict, guard)
	}
	if mk := string(got["Makefile"].Content); !strings.Contains(mk, "shfmt -d") {
		t.Errorf("Makefile lint should run shfmt -d, got:\n%s", mk)
	}
}

func TestWriteForceRejectsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require elevated privileges on windows")
	}

	files, err := Render(newOpts(t, "generic"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("symlinked target file", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "outside.txt")
		if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(dir, "README.md")); err != nil {
			t.Fatal(err)
		}
		if err := Write(dir, files, true); err == nil {
			t.Fatal("Write(..., true) succeeded through symlinked target, want error")
		}
		got, err := os.ReadFile(outside)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "keep" {
			t.Fatalf("outside file modified: got %q, want %q", got, "keep")
		}
	})

	t.Run("symlinked parent directory", func(t *testing.T) {
		outsideDir := t.TempDir()
		outsideDoc := filepath.Join(outsideDir, "README.md")
		if err := os.WriteFile(outsideDoc, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.Symlink(outsideDir, filepath.Join(dir, "docs")); err != nil {
			t.Fatal(err)
		}
		if err := Write(dir, files, true); err == nil {
			t.Fatal("Write(..., true) succeeded through symlinked directory, want error")
		}
		got, err := os.ReadFile(outsideDoc)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "keep" {
			t.Fatalf("outside file modified: got %q, want %q", got, "keep")
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 {
			t.Errorf("Write wrote %d entries before failing pre-validation, want only the symlink", len(entries))
		}
	})
}

func TestPHPNames(t *testing.T) {
	tests := []struct {
		name, module, pkg, ns, nsJSON string
	}{
		{"my-tool", "", "app/my-tool", `App\MyTool`, `App\\MyTool`},
		{"My.Cool_App", "github.com/Me-Too/x", "me-too/my-cool-app", `MeToo\MyCoolApp`, `MeToo\\MyCoolApp`},
		{"x", "github.com/1user/x", "1user/x", `V1user\X`, `V1user\\X`},
	}
	composerName := regexp.MustCompile(`^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]|-{1,2})?[a-z0-9]+)*$`)
	for _, tc := range tests {
		o := Options{Name: tc.name, Type: "php", Module: tc.module}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if got := o.PHPPackage(); got != tc.pkg || !composerName.MatchString(got) {
			t.Errorf("PHPPackage(%q, %q) = %q, want %q (valid Composer name)", tc.name, tc.module, got, tc.pkg)
		}
		if got := o.PHPNamespace(); got != tc.ns {
			t.Errorf("PHPNamespace(%q, %q) = %q, want %q", tc.name, tc.module, got, tc.ns)
		}
		if got := o.PHPNamespaceJSON(); got != tc.nsJSON {
			t.Errorf("PHPNamespaceJSON(%q) = %q, want %q", tc.name, got, tc.nsJSON)
		}
	}
}

func TestCheckNewProjectNewLanguages(t *testing.T) {
	refused := map[string][]string{
		"ruby":   {"array", "kernel", "minitest", "rake", "gem"},
		"kotlin": {"fun", "object", "when"},
		"swift":  {"swift", "foundation", "testing"},
	}
	allowed := map[string][]string{
		"ruby":   {"greeter", "my-tool"},
		"kotlin": {"kotlin", "app", "main"},
		"swift":  {"greeter", "my-tool"},
		"php":    {"class", "list", "greeter"},
	}
	for typ, names := range refused {
		for _, n := range names {
			o := Options{Name: n, Type: typ}
			if err := o.Normalize(); err != nil {
				t.Fatalf("Normalize(%q, %s): %v", n, typ, err)
			}
			if o.CheckNewProject() == nil {
				t.Errorf("CheckNewProject(%q, %s) succeeded; want an error", n, typ)
			}
		}
	}
	for typ, names := range allowed {
		for _, n := range names {
			o := Options{Name: n, Type: typ}
			if err := o.Normalize(); err != nil {
				t.Fatal(err)
			}
			if err := o.CheckNewProject(); err != nil {
				t.Errorf("CheckNewProject(%q, %s) = %v; want nil", n, typ, err)
			}
		}
	}
	// Reserved names are refused only on create: components still render.
	o := Options{Name: "array", Type: "ruby"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	c, _ := LookupComponent("dependabot")
	if files, err := RenderComponent(o, c); err != nil || len(files) == 0 {
		t.Errorf("RenderComponent(dependabot) for a reserved Ruby name = %d files, %v", len(files), err)
	}
}

// TestManifestsEncodeFreeText: a description or author with quotes, backslashes or markup must stay
// data in every manifest, never break it or inject into it.
func TestManifestsEncodeFreeText(t *testing.T) {
	const desc = "A \"quoted\" \\ tool #{x} <b> & \u00e9"
	const author = `Ann "Ace" O'Brien\`
	for _, typ := range []string{"node", "typescript", "bun", "php", "python", "rust", "gleam", "java", "ruby"} {
		t.Run(typ, func(t *testing.T) {
			o := newOpts(t, typ)
			o.Description, o.Author = desc, author
			files, err := Render(o)
			if err != nil {
				t.Fatal(err)
			}
			got := paths(files)
			switch typ {
			case "node", "typescript", "bun", "php":
				name := map[string]string{"php": "composer.json"}[typ]
				if name == "" {
					name = "package.json"
				}
				var m map[string]any
				if err := json.Unmarshal(got[name].Content, &m); err != nil {
					t.Fatalf("%s is not valid JSON: %v\n%s", name, err, got[name].Content)
				}
				if m["description"] != desc {
					t.Errorf("description = %q, want %q", m["description"], desc)
				}
				if a, ok := m["author"]; ok && a != author {
					t.Errorf("author = %q, want %q", a, author)
				}
			case "python", "rust", "gleam":
				name := map[string]string{"python": "pyproject.toml", "rust": "Cargo.toml", "gleam": "gleam.toml"}[typ]
				want := `description = "A \"quoted\" \\ tool #{x} <b> & é"`
				if !strings.Contains(string(got[name].Content), want+"\n") {
					t.Errorf("%s lacks %s:\n%s", name, want, got[name].Content)
				}
			case "java":
				var pom struct {
					Description string `xml:"description"`
				}
				if err := xml.Unmarshal(got["pom.xml"].Content, &pom); err != nil {
					t.Fatalf("pom.xml is not valid XML: %v", err)
				}
				if pom.Description != desc {
					t.Errorf("pom description = %q, want %q", pom.Description, desc)
				}
			case "ruby":
				gs := string(got["my_proj.gemspec"].Content)
				for _, want := range []string{
					`spec.summary = "A \"quoted\" \\ tool \#{x} <b> & é"`,
					`spec.authors = ["Ann \"Ace\" O'Brien\\"]`,
				} {
					if !strings.Contains(gs, want+"\n") {
						t.Errorf("gemspec lacks %s:\n%s", want, gs)
					}
				}
			}
		})
	}
}
