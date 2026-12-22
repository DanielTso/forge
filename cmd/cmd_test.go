package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DanielTso/forge/internal/scaffold"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return runWithInput(t, "", args...)
}

func runWithInput(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetIn(strings.NewReader(input))
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestNewCreatesProject(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, "new", "demo", "-o", dir, "--no-git", "-a", "Tester", "-m", "example.com/demo")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, p := range []string{"go.mod", "LICENSE", "cmd/demo/main.go", "docs/architecture.md"} {
		if _, err := os.Stat(filepath.Join(dir, "demo", p)); err != nil {
			t.Errorf("expected %s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "demo", ".git")); err == nil {
		t.Error("--no-git should not create .git")
	}
}

// TestNextStepsSuggestAgents: after creating a project forge points AI-agent users at `forge add agents`,
// but not when the folder already has an AGENTS.md.
func TestNextStepsSuggestAgents(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, "new", "demo", "-t", "rust", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "  forge add agents -t rust --name demo -m demo\n") {
		t.Errorf("next steps do not suggest forge add agents:\n%s", out)
	}
	out, err = run(t, "new", "widget", "-t", "kotlin", "-o", dir, "--no-git", "-m", "github.com/me/widget")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "  forge add agents -t kotlin --name widget -m github.com/me/widget\n") {
		t.Errorf("next steps do not suggest forge add agents:\n%s", out)
	}

	existing := filepath.Join(t.TempDir(), "has-agents")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existing, "AGENTS.md"), []byte("# Guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(existing)
	out, err = run(t, "init", "-t", "rust", "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "forge add agents") {
		t.Errorf("suggested forge add agents although AGENTS.md exists:\n%s", out)
	}
}

func TestNewInsideRepoNamesTheRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	// Ask git for the top level itself so symlinked temp dirs compare equal.
	top, err := exec.Command("git", "-C", repo, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.FromSlash(strings.TrimSpace(string(top)))

	out, err := run(t, "new", "demo", "-o", repo, "-m", "example.com/demo")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "already inside the git repository at "+want+".") {
		t.Errorf("output should name the enclosing repo %s:\n%s", want, out)
	}
	if _, err := os.Stat(filepath.Join(repo, "demo", ".git")); err == nil {
		t.Error("git init should be skipped inside an existing repository")
	}
}

func TestNewDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, "new", "demo", "-o", dir, "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Would create") || !strings.Contains(out, "go.mod") {
		t.Errorf("unexpected output:\n%s", out)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("dry run wrote %d entries", len(entries))
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"new", "bad name", "-o", dir},
		{"new", "../evil", "-o", dir},
		{"new", "ok", "-o", dir, "-t", "cobol"},
		{"new", "ok", "-o", dir, "-l", "nope"},
		{"new"},
	} {
		if _, err := run(t, args...); err == nil {
			t.Errorf("args %v: expected error", args)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("invalid input created files: %v", entries)
	}
}

func TestNewConflictRequiresForce(t *testing.T) {
	dir := t.TempDir()
	if _, err := run(t, "new", "demo", "-o", dir, "--no-git"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "new", "demo", "-o", dir, "--no-git"); err == nil {
		t.Fatal("expected conflict error on second run")
	}
	if _, err := run(t, "new", "demo", "-o", dir, "--no-git", "--force"); err != nil {
		t.Fatalf("--force should succeed: %v", err)
	}
}

func TestInitUsesDirectoryName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-existing")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if _, err := run(t, "init", "-t", "generic", "--no-git"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "# my-existing") {
		t.Errorf("README should use dir name, got %q", string(b)[:30])
	}
}

func TestList(t *testing.T) {
	out, err := run(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"go-cli", "go-service", "go-lib", "python", "node", "rust", "typescript", "deno", "gleam", "zig", "bun", "java", "shell", "elixir", "csharp", "cpp", "ruby", "php", "kotlin", "swift", "opentofu", "node-web", "nextjs", "fastapi", "django", "go-web", "lua", "haskell", "ocaml", "nim", "odin", "generic", "MIT"} {
		if !strings.Contains(out, want) {
			t.Errorf("list output missing %q", want)
		}
	}
}

func TestNewAllLanguageTypes(t *testing.T) {
	want := map[string]string{
		"python":     "pyproject.toml",
		"node":       "package.json",
		"rust":       "Cargo.toml",
		"typescript": "tsconfig.json",
		"deno":       "deno.json",
		"gleam":      "gleam.toml",
		"zig":        "build.zig.zon",
		"java":       "pom.xml",
		"bun":        "tsconfig.json",
		"shell":      ".shellcheckrc",
		"elixir":     "mix.exs",
		"csharp":     "src/DemoApp/DemoApp.csproj",
		"cpp":        "CMakeLists.txt",
		"ruby":       "demo_app.gemspec",
		"php":        "composer.json",
		"kotlin":     "build.gradle.kts",
		"swift":      "Package.swift",
		"opentofu":   "main.tf",
		"node-web":   "src/server.js",
		"nextjs":     "next.config.ts",
		"fastapi":    "src/demo_app/main.py",
		"django":     "demo_app/settings.py",
		"go-web":     "internal/web/web.go",
		"lua":        "demo-app-dev-1.rockspec",
		"haskell":    "demo-app.cabal",
		"ocaml":      "demo-app.opam",
		"nim":        "demo_app.nimble",
		"odin":       "src/greeting.odin",
	}
	for typ, manifest := range want {
		dir := t.TempDir()
		if out, err := run(t, "new", "demo-app", "-t", typ, "-o", dir, "--no-git"); err != nil {
			t.Fatalf("%s: %v\n%s", typ, err, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "demo-app", manifest)); err != nil {
			t.Errorf("%s: missing %s: %v", typ, manifest, err)
		}
	}
}

func TestNewWithoutNameFailsWhenNotInteractive(t *testing.T) {
	out, err := run(t, "new", "-o", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "project name is required") {
		t.Fatalf("want 'project name is required' error, got err=%v out=%s", err, out)
	}
}

// ---- interactive prompts ----

func TestInteractiveNewAnswersEveryPrompt(t *testing.T) {
	dir := t.TempDir()
	// name, type (3 = go-lib), description, module, author, license
	in := "my-lib\n3\nA tiny lib\nexample.com/me/my-lib\nJane Doe\nApache-2.0\n"
	out, err := runWithInput(t, in, "new", "-i", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	proj := filepath.Join(dir, "my-lib")
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(proj, p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !strings.HasPrefix(read("go.mod"), "module example.com/me/my-lib\n") {
		t.Errorf("go.mod: %s", read("go.mod"))
	}
	if _, err := os.Stat(filepath.Join(proj, "mylib.go")); err != nil {
		t.Errorf("go-lib type was not selected: %v", err)
	}
	if !strings.Contains(read("LICENSE"), "Apache License") || !strings.Contains(read("LICENSE"), "Jane Doe") {
		t.Error("license/author prompt answers not applied")
	}
	if !strings.Contains(read("README.md"), "A tiny lib") {
		t.Error("description not applied")
	}
}

func TestInteractiveAcceptsDefaultsAndTypeNames(t *testing.T) {
	dir := t.TempDir()
	// name; type by id; blank description/author/license -> defaults
	in := "defaults-app\npython\n\n\n\n"
	out, err := runWithInput(t, in, "new", "-i", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "defaults-app", "pyproject.toml")); err != nil {
		t.Errorf("python type not selected by name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "defaults-app", "LICENSE")); err != nil {
		t.Errorf("default MIT license missing: %v", err)
	}
}

func TestInteractiveSkipsPromptsForGivenFlags(t *testing.T) {
	dir := t.TempDir()
	// Only the description is asked (name arg + type + module + author + license come from flags).
	out, err := runWithInput(t, "From prompt\n", "new", "x-app", "-i", "-o", dir, "--no-git",
		"-t", "go-cli", "-m", "example.com/x", "-a", "A", "-l", "MIT")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "x-app", "README.md"))
	if !strings.Contains(string(b), "From prompt") {
		t.Error("description from prompt not applied")
	}
	if strings.Contains(out, "Project type:") || strings.Contains(out, "License (") {
		t.Errorf("should not prompt for values supplied by flags:\n%s", out)
	}
}

func TestInteractiveRepromptsOnInvalidInput(t *testing.T) {
	dir := t.TempDir()
	// invalid name, then valid; invalid type number, then valid; invalid license, then valid
	in := "1bad\ngood-name\n99\n4\n\n\nmit\n"
	out, err := runWithInput(t, in, "new", "-i", "-o", dir, "--no-git", "-a", "X")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "invalid project name") || !strings.Contains(out, "between 1 and") {
		t.Errorf("expected validation messages:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "good-name", "pyproject.toml")); err != nil {
		t.Errorf("project not created from corrected answers: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "good-name", "LICENSE"))
	if !strings.HasPrefix(string(b), "MIT License") { // "mit" normalised
		t.Errorf("license case not normalised: %q", string(b)[:20])
	}
}

func TestInteractiveEOFWithInvalidRequiredFails(t *testing.T) {
	if _, err := runWithInput(t, "", "new", "-i", "-o", t.TempDir(), "--no-git"); err == nil {
		t.Fatal("expected error: no project name and input closed")
	}
}

func TestBareInvocationPromptsOnlyOnTerminal(t *testing.T) {
	orig := isTerminal
	defer func() { isTerminal = orig }()
	isTerminal = func(io.Reader) bool { return true }

	// Bare "forge new" on a terminal prompts: name, type, description, module, author, license.
	t.Chdir(t.TempDir())
	out, err := runWithInput(t, "term-app\n1\n\n\n\n\n", "new", "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Project type:") {
		t.Errorf("expected prompts on a terminal:\n%s", out)
	}
	if _, err := os.Stat("term-app/go.mod"); err != nil {
		t.Errorf("project not created: %v", err)
	}

	// A bare "forge init" prompts too, offering the directory name as the default.
	genericIdx := ""
	for i, pt := range scaffold.Types() {
		if pt.ID == "generic" {
			genericIdx = strconv.Itoa(i + 1)
			break
		}
	}
	if genericIdx == "" {
		t.Fatal("generic type not found in scaffold.Types()")
	}
	dir := filepath.Join(t.TempDir(), "inited")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	out, err = runWithInput(t, "\n"+genericIdx+"\n\n\n\n", "init", "--no-git") // name default, type = generic, then defaults
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Project name [inited]") {
		t.Errorf("init should default the name to the directory:\n%s", out)
	}
	for _, unexpected := range []string{"go.mod", "package.json"} {
		if _, err := os.Stat(unexpected); err == nil {
			t.Errorf("generic init should not create %s", unexpected)
		}
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	if !strings.HasPrefix(string(readme), "# inited") {
		t.Errorf("README.md should start with %q, got:\n%s", "# inited", readme)
	}

	// A value flag opts out of bare-invocation prompting; with no name it is an error, not a prompt.
	t.Chdir(t.TempDir())
	if _, err := runWithInput(t, "x\n", "new", "-t", "go-cli", "--no-git"); err == nil {
		t.Error("value flag should disable bare-invocation prompting")
	}

	// Without a terminal, a bare invocation must not prompt (and so errors without a name).
	isTerminal = func(io.Reader) bool { return false }
	if _, err := run(t, "new"); err == nil {
		t.Error("non-terminal bare 'new' should fail, not prompt")
	}
}

func TestYesFlagSuppressesPrompts(t *testing.T) {
	orig := isTerminal
	defer func() { isTerminal = orig }()
	isTerminal = func(io.Reader) bool { return true }

	if _, err := run(t, "new", "-y", "-o", t.TempDir()); err == nil || !strings.Contains(err.Error(), "project name is required") {
		t.Fatalf("--yes must not prompt; got %v", err)
	}
	if _, err := run(t, "new", "x", "-i", "-y"); err == nil {
		t.Error("--interactive and --yes should be mutually exclusive")
	}
}

// ---- forge add ----

func TestAddDetectsLanguageAndWrites(t *testing.T) {
	cases := []struct {
		manifest, content, wantFile string
	}{
		{"go.mod", "module example.com/x\n\ngo 1.24.0\n", ".github/workflows/ci.yml"},
		{"pyproject.toml", "[project]\nname = \"pyx\"\n", ".github/workflows/ci.yml"},
		{"package.json", `{"name":"nodex"}`, ".github/workflows/ci.yml"},
		{"Cargo.toml", "[package]\nname = \"rustx\"\n", ".github/workflows/ci.yml"},
	}
	for _, c := range cases {
		t.Run(c.manifest, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, c.manifest), []byte(c.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if c.manifest == "go.mod" { // a cmd/ directory makes it a go-cli (a bare module is a library)
				if err := os.MkdirAll(filepath.Join(dir, "cmd", "sample"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)
			out, err := run(t, "add", "ci", "dockerfile", "gitignore", "--name", "sample")
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			for _, f := range []string{c.wantFile, "Dockerfile", ".dockerignore", ".gitignore"} {
				if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
					t.Errorf("missing %s: %v", f, err)
				}
			}
		})
	}
}

func TestAddGoUsesGoModAndCmdName(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/thing\n\ngo 1.23.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "thingd"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if out, err := run(t, "add", "dockerfile", "--name", "thingd"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if !strings.Contains(string(b), "golang:1.23 ") || !strings.Contains(string(b), "./cmd/thingd") {
		t.Errorf("Dockerfile should use go.mod version and cmd/ name:\n%s", b)
	}
}

func TestAddCSharpUsesDetectedDotnetWorkspace(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"App.sln", "App.csproj"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("<Project Sdk=\"Microsoft.NET.Sdk\" />"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	if out, err := run(t, "add", "ci", "makefile"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	ci, _ := os.ReadFile(filepath.Join(dir, ".github", "workflows", "ci.yml"))
	if !strings.Contains(string(ci), "- run: dotnet format App.sln --verify-no-changes\n") {
		t.Errorf("ci.yml should format the detected solution:\n%s", ci)
	}
	mk, _ := os.ReadFile(filepath.Join(dir, "Makefile"))
	if !strings.Contains(string(mk), "\n\tdotnet format App.sln\n") {
		t.Errorf("Makefile should format the detected solution:\n%s", mk)
	}
}

func TestAddRefusesOverwriteWithoutForce(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("LICENSE", []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "add", "license", "-a", "Z", "--name", "sample"); err == nil {
		t.Fatal("expected conflict")
	}
	if b, _ := os.ReadFile("LICENSE"); string(b) != "mine" {
		t.Error("LICENSE was modified")
	}
	if _, err := run(t, "add", "license", "-a", "Z", "--name", "sample", "--force"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile("LICENSE"); !strings.Contains(string(b), "MIT License") {
		t.Error("--force should overwrite")
	}
}

func TestAddDryRunAndErrors(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	out, err := run(t, "add", "docs", "--dry-run", "--name", "sample")
	if err != nil || !strings.Contains(out, "docs/architecture.md") {
		t.Fatalf("dry-run: %v\n%s", err, out)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Error("dry run wrote files")
	}

	if _, err := run(t, "add", "nonsense"); err == nil {
		t.Error("unknown component should fail")
	}
	// Dockerfile makes no sense for a language-agnostic project.
	if _, err := run(t, "add", "dockerfile", "--name", "sample"); err == nil {
		t.Error("dockerfile on generic should fail")
	}
	// A bad name in the list must not leave earlier components half-applied.
	if _, err := run(t, "add", "docs", "nonsense", "--name", "sample"); err == nil {
		t.Error("expected error")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("failed add left files behind: %v", entries)
	}

	out, err = run(t, "add")
	if err != nil || !strings.Contains(out, "dockerfile") {
		t.Errorf("bare add should list components: %v\n%s", err, out)
	}
}

func TestAddInteractiveSelectsMissingComponents(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	// Diagnose first so we pick ci and license by their exact 1-based positions.
	report, err := scaffold.Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	var ciIdx, licIdx int
	idx := 0
	for _, c := range report.Compatible {
		if c.Present {
			continue
		}
		idx++
		switch c.Name {
		case "ci":
			ciIdx = idx
		case "license":
			licIdx = idx
		}
	}
	if ciIdx == 0 || licIdx == 0 {
		t.Fatalf("expected ci and license to be missing, got ci=%d license=%d", ciIdx, licIdx)
	}

	// Include an invalid attempt first to verify re-prompting, then duplicate/space-comma selection.
	in := "999\n" + strconv.Itoa(ciIdx) + ", " + strconv.Itoa(licIdx) + "," + strconv.Itoa(ciIdx) + "\n"
	out, err := runWithInput(t, in, "add", "-i", "--name", "demo", "-a", "Tester")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Choose components") {
		t.Errorf("expected interactive prompt in output:\n%s", out)
	}
	for _, want := range []string{".github/workflows/ci.yml", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Errorf("expected selected component file %s: %v", want, err)
		}
	}
	for _, unwanted := range []string{"Dockerfile", "CHANGELOG.md", "CONTRIBUTING.md"} {
		if _, err := os.Stat(filepath.Join(dir, unwanted)); err == nil {
			t.Errorf("unselected component file %s should not have been created", unwanted)
		}
	}
}

func TestAddInteractiveAllAndCancel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	// Blank input cancels cleanly without writing any files.
	out, err := runWithInput(t, "\n", "add", "-i", "--name", "demo", "-a", "Tester")
	if err != nil {
		t.Fatalf("cancel failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Cancelled.") {
		t.Errorf("expected Cancelled. in output:\n%s", out)
	}
	for _, f := range []string{"LICENSE", ".github/workflows/ci.yml", "Dockerfile"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("cancel should not write %s", f)
		}
	}

	// "all" adds every missing compatible component.
	out, err = runWithInput(t, "all\n", "add", "-i", "--name", "demo", "-a", "Tester")
	if err != nil {
		t.Fatalf("add -i all failed: %v\n%s", err, out)
	}
	for _, want := range []string{".github/workflows/ci.yml", "Dockerfile", "LICENSE", "CHANGELOG.md"} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Errorf("expected %s after 'all': %v", want, err)
		}
	}

	// Running add -i again when everything is present prints the already-present message.
	out, err = runWithInput(t, "", "add", "-i", "--name", "demo")
	if err != nil {
		t.Fatalf("second add -i failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "All compatible components are already present.") {
		t.Errorf("expected all-present message, got:\n%s", out)
	}
}

func TestAddInteractiveRejectsPositionalArgs(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	out, err := runWithInput(t, "", "add", "-i", "ci")
	if err == nil {
		t.Fatalf("expected error when combining -i with positional args, got output:\n%s", out)
	}
	if !strings.Contains(err.Error(), "--interactive") {
		t.Errorf("expected error mentioning --interactive, got: %v", err)
	}
}

func TestUpgradeCommand(t *testing.T) {
	dir := t.TempDir()
	wf := filepath.Join(dir, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(wf), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "jobs:\n  t:\n    steps:\n      - uses: actions/checkout@v2\n"
	if err := os.WriteFile(wf, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	out, err := run(t, "upgrade", "--dry-run")
	if err != nil || !strings.Contains(out, "Would update 1 version") || !strings.Contains(out, "forge add dependabot") {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(wf); string(b) != body {
		t.Fatal("--dry-run wrote the file")
	}

	out, err = run(t, "upgrade")
	if err != nil || !strings.Contains(out, "Updated 1 version") {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(wf); strings.Contains(string(b), "@v2") {
		t.Errorf("pin not updated:\n%s", b)
	}

	out, _ = run(t, "upgrade")
	if !strings.Contains(out, "up to date") {
		t.Errorf("second run should report up to date:\n%s", out)
	}
}

func TestUpgradeRefusalPrintsNoUpdate(t *testing.T) {
	outside := t.TempDir()
	wf := filepath.Join(outside, "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(wf), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "jobs:\n  t:\n    steps:\n      - uses: actions/checkout@v2\n"
	if err := os.WriteFile(wf, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, ".github")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	t.Chdir(dir)

	out, err := run(t, "upgrade")
	if err == nil {
		t.Fatalf("upgrade through a symlinked .github succeeded:\n%s", out)
	}
	if strings.Contains(out, "Updated") {
		t.Errorf("refused upgrade claimed an update:\n%s", out)
	}
	if b, _ := os.ReadFile(wf); string(b) != body {
		t.Errorf("file outside the project changed:\n%s", b)
	}
}

func TestUpgradeCommandDockerfile(t *testing.T) {
	dir := t.TempDir()
	df := filepath.Join(dir, "Dockerfile")
	body := "FROM golang:1.22 AS build\nFROM python:3.11-slim\n"
	if err := os.WriteFile(df, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	out, err := run(t, "upgrade", "--dry-run")
	if err != nil || !strings.Contains(out, "Would update 1 version") || !strings.Contains(out, "Dockerfile:1") || !strings.Contains(out, "python 3.11-slim -> 3.13-slim") {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(df); string(b) != body {
		t.Fatal("--dry-run wrote Dockerfile")
	}

	out, err = run(t, "upgrade")
	if err != nil || !strings.Contains(out, "Updated 1 version") {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	b, _ := os.ReadFile(df)
	if !strings.Contains(string(b), "FROM golang:"+scaffold.DefaultGoVersion()+" AS build") {
		t.Errorf("golang image not updated:\n%s", b)
	}
	if !strings.Contains(string(b), "FROM python:3.11-slim") {
		t.Errorf("python advisory image should not be modified:\n%s", b)
	}

	out, err = run(t, "upgrade")
	if err != nil || !strings.Contains(out, "Everything in 1 file(s) is up to date.") {
		t.Errorf("second run should report 1 file up to date: err=%v\n%s", err, out)
	}

	emptyDir := t.TempDir()
	t.Chdir(emptyDir)
	out, err = run(t, "upgrade")
	if err != nil || !strings.Contains(out, "No GitHub Actions workflows or Dockerfile found.") {
		t.Errorf("empty dir output: err=%v\n%s", err, out)
	}
}

func TestInteractiveJavaAsksModuleAndSetsPackage(t *testing.T) {
	javaIdx := ""
	for i, pt := range scaffold.Types() {
		if pt.ID == "java" {
			javaIdx = strconv.Itoa(i + 1)
			break
		}
	}
	if javaIdx == "" {
		t.Fatal("java type not found in scaffold.Types()")
	}

	dir := t.TempDir()
	// name, type (java), description, module, author, license
	in := "hello-java\n" + javaIdx + "\n\ngithub.com/octocat/hello-java\n\n\n"
	out, err := runWithInput(t, in, "new", "-i", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	proj := filepath.Join(dir, "hello-java")
	pom, err := os.ReadFile(filepath.Join(proj, "pom.xml"))
	if err != nil {
		t.Fatalf("read pom.xml: %v", err)
	}
	if !strings.Contains(string(pom), "<groupId>io.github.octocat</groupId>") {
		t.Errorf("pom.xml missing expected groupId:\n%s", pom)
	}
	appJava := filepath.Join(proj, "src/main/java/io/github/octocat/hellojava/App.java")
	if _, err := os.Stat(appJava); err != nil {
		t.Errorf("expected %s: %v", appJava, err)
	}
}

func TestChooseTypeAlignment(t *testing.T) {
	types := scaffold.Types()
	if len(types) < 10 {
		t.Fatalf("expected at least 10 types, got %d", len(types))
	}

	dir := t.TempDir()
	out, err := runWithInput(t, "align-app\n1\n\n\n\n\n", "new", "-i", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if !strings.Contains(out, "\n  1) go-cli      ") {
		t.Errorf("expected padded 1st entry:\n%s", out)
	}
	if !strings.Contains(out, "\n 10) zig         ") {
		t.Errorf("expected padded 10th entry:\n%s", out)
	}

	var line1, line10 string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, " 1) "+types[0].ID) {
			line1 = line
		}
		if strings.Contains(line, "10) "+types[9].ID) {
			line10 = line
		}
	}
	if line1 == "" || line10 == "" {
		t.Fatalf("missing type lines: line1=%q line10=%q", line1, line10)
	}
	if strings.Index(line1, types[0].ID) != strings.Index(line10, types[9].ID) {
		t.Errorf("type names misaligned: %q vs %q", line1, line10)
	}
	if strings.Index(line1, types[0].Description) != strings.Index(line10, types[9].Description) {
		t.Errorf("descriptions misaligned: %q vs %q", line1, line10)
	}
}

func TestNextStepsQuotesPathsWithSpaces(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)
	outDir := filepath.Join(tmp, "my projects")

	out, err := run(t, "new", "app", "-o", outDir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := `cd "` + filepath.Join("my projects", "app") + `"`
	if !strings.Contains(out, want) {
		t.Errorf("expected %q in output:\n%s", want, out)
	}
}

func TestQuoteShellArgForOS(t *testing.T) {
	tests := []struct {
		goos string
		in   string
		want string
	}{
		{"linux", "app", "app"},
		{"linux", "my projects/app", `"my projects/app"`},
		{"linux", "dir$HOME/app", `'dir$HOME/app'`},
		{"windows", `sub\app`, `sub\app`},
		{"windows", `my projects\app`, `"my projects\app"`},
	}
	for _, tt := range tests {
		if got := quoteShellArgForOS(tt.in, tt.goos); got != tt.want {
			t.Errorf("quoteShellArgForOS(%q, %q) = %q, want %q", tt.in, tt.goos, got, tt.want)
		}
	}
}

func TestAddLicenseFlagCompletion(t *testing.T) {
	out, err := run(t, "__complete", "add", "--license", "")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"MIT", "Apache-2.0", "BSD-3-Clause", "none"} {
		if !strings.Contains(out, want) {
			t.Errorf("completion output missing %q:\n%s", want, out)
		}
	}
}

func TestDoctorCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wf := filepath.Join(dir, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(wf), 0o755); err != nil {
		t.Fatal(err)
	}
	wfBody := "jobs:\n  t:\n    steps:\n      - uses: actions/checkout@v2\n"
	if err := os.WriteFile(wf, []byte(wfBody), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	// Human-readable output.
	out, err := run(t, "doctor")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	for _, want := range []string{"Project type: go-cli", "Module:       example.com/demo", "forge add ", "actions/checkout", "forge upgrade"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output missing %q:\n%s", want, out)
		}
	}
	// Read-only guarantee.
	if b, _ := os.ReadFile(wf); string(b) != wfBody {
		t.Fatal("doctor modified workflow file")
	}

	// JSON output.
	jsonOut, err := run(t, "doctor", "--json")
	if err != nil {
		t.Fatalf("doctor --json: %v\n%s", err, jsonOut)
	}
	if strings.Contains(jsonOut, `"updated"`) || strings.Contains(jsonOut, `"Updated"`) {
		t.Errorf("doctor --json must not include raw Updated bytes:\n%s", jsonOut)
	}
	var report scaffold.DoctorReport
	if err := json.Unmarshal([]byte(jsonOut), &report); err != nil {
		t.Fatalf("invalid JSON from doctor --json: %v\n%s", err, jsonOut)
	}
	if report.Type != "go-cli" || report.Detected.Type != "go-cli" {
		t.Errorf("JSON report type = %q (detected %q), want go-cli", report.Type, report.Detected.Type)
	}
	if len(report.Upgrade.Changes) != 1 || report.Upgrade.Changes[0].Action != "actions/checkout" {
		t.Errorf("JSON report upgrade changes = %+v", report.Upgrade.Changes)
	}
	if len(report.Missing) == 0 {
		t.Errorf("expected missing components in JSON report")
	}

	// Invalid --type returns an error.
	if _, err := run(t, "doctor", "--type", "cobol"); err == nil {
		t.Error("expected error for invalid --type")
	}
}

// forge new refuses a C# name that clashes with a package the project uses, but forge add still
// works inside an existing project with that name.
func TestReservedCSharpNameRefusedOnlyForNew(t *testing.T) {
	parent := t.TempDir()
	if _, err := run(t, "new", "xunit", "-t", "csharp", "-o", parent, "--no-git"); err == nil {
		t.Fatal("forge new xunit -t csharp succeeded; want a name clash error")
	}
	if _, err := os.Stat(filepath.Join(parent, "xunit")); !os.IsNotExist(err) {
		t.Errorf("forge new created files despite the error: %v", err)
	}

	proj := filepath.Join(parent, "existing")
	if err := os.Mkdir(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "xunit.csproj"), []byte("<Project/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(proj)
	if out, err := run(t, "add", "dependabot"); err != nil {
		t.Fatalf("forge add dependabot in an existing xunit project: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(proj, ".github", "dependabot.yml")); err != nil {
		t.Errorf("dependabot.yml not written: %v", err)
	}
}

func TestAddReleaseWritesGoReleaserFiles(t *testing.T) {
	dir := t.TempDir()
	if out, err := run(t, "new", "relproj", "-t", "go-cli", "-o", dir, "--no-git", "-m", "example.com/relproj"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Chdir(filepath.Join(dir, "relproj"))
	if _, err := os.Stat(".goreleaser.yaml"); err == nil {
		t.Fatal("forge new must not write .goreleaser.yaml")
	}
	if out, err := run(t, "add", "release"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	gr, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gr), "main: ./cmd/relproj\n") || !strings.Contains(string(gr), "binary: relproj\n") {
		t.Errorf(".goreleaser.yaml:\n%s", gr)
	}
	if _, err := os.Stat(filepath.Join(".github", "workflows", "release.yml")); err != nil {
		t.Errorf("release.yml not written: %v", err)
	}
	// Running it again would overwrite, so it is refused.
	if _, err := run(t, "add", "release"); err == nil {
		t.Error("second add release should refuse to overwrite")
	}
}

func TestAddReleaseRefusedForPython(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("pyproject.toml", []byte("[project]\nname = \"pyapp\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "add", "release")
	if err == nil || !strings.Contains(err.Error(), `component "release" does not apply to project type "python"`) {
		t.Fatalf("want a does-not-apply error, got %v\n%s", err, out)
	}
	if _, statErr := os.Stat(".github"); statErr == nil {
		t.Error("refused add wrote files")
	}
}

func TestAddReleaseRefusedWithOtherGoReleaserConfig(t *testing.T) {
	dir := t.TempDir()
	if out, err := run(t, "new", "relproj", "-t", "go-cli", "-o", dir, "--no-git", "-m", "example.com/relproj"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Chdir(filepath.Join(dir, "relproj"))
	if err := os.WriteFile(".goreleaser.yml", []byte("version: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "release"}, {"add", "release", "--force"}, {"add", "release", "--dry-run"}} {
		out, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), `component "release" is already set up here: .goreleaser.yml exists`) {
			t.Errorf("forge %s: want an already-set-up refusal, got %v\n%s", strings.Join(args, " "), err, out)
		}
		if strings.Contains(out, "Would add") {
			t.Errorf("forge %s printed a dry-run plan:\n%s", strings.Join(args, " "), out)
		}
	}
	for _, p := range []string{".goreleaser.yaml", filepath.Join(".github", "workflows", "release.yml")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("refused add wrote %s", p)
		}
	}
}

var demoFiles = []string{
	filepath.Join(".github", "workflows", "demo.yml"),
	filepath.Join("docs", "demo", "body.tape"),
	filepath.Join("docs", "demo", "expected"),
	filepath.Join("docs", "demo", "linux.tape"),
	filepath.Join("docs", "demo", "macos.tape"),
	filepath.Join("docs", "demo", "settings.tape"),
	filepath.Join("docs", "demo", "windows.tape"),
}

func newDemoProject(t *testing.T, name, typ string) {
	t.Helper()
	dir := t.TempDir()
	if out, err := run(t, "new", name, "-t", typ, "-o", dir, "--no-git", "-m", "example.com/"+name); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Chdir(filepath.Join(dir, name))
}

func TestAddDemoWritesTapesAndPrintsNextSteps(t *testing.T) {
	for _, typ := range []string{"go-cli", "rust"} {
		t.Run(typ, func(t *testing.T) {
			newDemoProject(t, "reel", typ)
			if _, err := os.Stat(filepath.Join("docs", "demo")); err == nil {
				t.Fatal("forge new must not write docs/demo")
			}
			out, err := run(t, "add", "demo")
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			for _, p := range demoFiles {
				if _, err := os.Stat(p); err != nil {
					t.Errorf("%s not written: %v", p, err)
				}
			}
			for _, want := range []string{"Next steps:", "gh workflow run demo.yml", "docs/demo/*.txt", "docs/demo/linux.gif"} {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestAddDemoDryRunPrintsNextStepsAndWritesNothing(t *testing.T) {
	newDemoProject(t, "reel", "go-cli")
	out, err := run(t, "add", "demo", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "gh workflow run demo.yml") {
		t.Errorf("dry run should print the next steps:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join("docs", "demo")); err == nil {
		t.Error("dry run wrote files")
	}
}

func TestAddDemoTwiceRefusesWithoutForce(t *testing.T) {
	newDemoProject(t, "reel", "go-cli")
	if out, err := run(t, "add", "demo"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	expected := filepath.Join("docs", "demo", "expected")
	const edited = "my own line\n"
	if err := os.WriteFile(expected, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "add", "demo"); err == nil {
		t.Fatal("second add demo should refuse to overwrite")
	}
	got, err := os.ReadFile(expected)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != edited {
		t.Errorf("refused add changed docs/demo/expected:\n%s", got)
	}
	if _, err := run(t, "add", "demo", "--force"); err != nil {
		t.Fatalf("add demo --force: %v", err)
	}
	if got, _ := os.ReadFile(expected); string(got) == edited {
		t.Error("--force did not restore docs/demo/expected")
	}
}

func TestAddDemoUsesRootMainPackage(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, body := range map[string]string{
		"go.mod":  "module example.com/tool\n\ngo 1.24\n",
		"main.go": "package main\n\nfunc main() {}\n",
	} {
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := run(t, "add", "demo"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	body, err := os.ReadFile(filepath.Join("docs", "demo", "body.tape"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"go run . -version"`) || strings.Contains(string(body), "./cmd/") {
		t.Errorf("body.tape should run the root package:\n%s", body)
	}
}

func TestAddDemoRefusedForPython(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("pyproject.toml", []byte("[project]\nname = \"pyapp\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "add", "demo")
	if err == nil || !strings.Contains(err.Error(), `component "demo" does not apply to project type "python"`) {
		t.Fatalf("want a does-not-apply error, got %v\n%s", err, out)
	}
	if _, statErr := os.Stat("docs"); statErr == nil {
		t.Error("refused add wrote files")
	}
}

func checkProject(t *testing.T, rules string) string {
	t.Helper()
	dir := t.TempDir()
	if rules != "" {
		if err := os.MkdirAll(filepath.Join(dir, ".forge"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".forge", "check.json"), []byte(rules), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheckCommandReportsNewViolation(t *testing.T) {
	dir := checkProject(t, `{"maxLines":3}`)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "check", dir)
	if err == nil {
		t.Fatalf("want an error for a new violation, got none\n%s", out)
	}
	for _, want := range []string{"forge check: main.go", "1 new, 0 existing"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Error:") {
		t.Errorf("violations must not print an Error: line:\n%s", out)
	}
}

func TestCheckCommandClean(t *testing.T) {
	dir := checkProject(t, `{"maxLines":3}`)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "check", dir)
	if err != nil {
		t.Fatalf("check: %v\n%s", err, out)
	}
	if !strings.Contains(out, "0 new, 0 existing") {
		t.Errorf("output missing summary:\n%s", out)
	}
}

func TestCheckCommandNoRulesUsesDefaults(t *testing.T) {
	dir := checkProject(t, "")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "check", dir)
	if err != nil {
		t.Fatalf("check: %v\n%s", err, out)
	}
	if !strings.Contains(out, "No .forge/check.json here") {
		t.Errorf("output missing the defaults notice:\n%s", out)
	}
}

func TestCheckCommandJSON(t *testing.T) {
	dir := checkProject(t, `{"maxLines":3}`)
	out, err := run(t, "check", "--json", dir)
	if err != nil {
		t.Fatalf("check --json: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"violations": []`) {
		t.Errorf("want an empty violations array:\n%s", out)
	}
}

func TestCheckCommandExistingDebtDoesNotBlock(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := checkProject(t, `{"maxLines":3}`)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"},
	} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
	}
	for _, args := range [][]string{{"check", "--all", dir}, {"check", dir}} {
		out, err := run(t, args...)
		if err != nil {
			t.Fatalf("%v: want exit 0, got %v\n%s", args, err, out)
		}
		if !strings.Contains(out, "0 new") {
			t.Errorf("%v: output missing 0 new:\n%s", args, out)
		}
	}
	out, _ := run(t, "check", "--all", dir)
	if !strings.Contains(out, "0 new, 1 existing") || !strings.Contains(out, "Existing (not blocking):") {
		t.Errorf("--all output:\n%s", out)
	}
}

func runCheckHook(t *testing.T, event string) (codes []int, out string, err error) {
	t.Helper()
	old := exitFunc
	exitFunc = func(code int) { codes = append(codes, code) }
	t.Cleanup(func() { exitFunc = old })
	out, err = runWithInput(t, event, "check", "--hook")
	return codes, out, err
}

func hookEvent(t *testing.T, dir, file string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"cwd":        dir,
		"tool_input": map[string]string{"file_path": filepath.Join(dir, file)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCheckHookExitsTwoOnViolation(t *testing.T) {
	dir := checkProject(t, `{"maxLines":3}`)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	codes, out, err := runCheckHook(t, hookEvent(t, dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 1 || codes[0] != 2 {
		t.Errorf("exit calls = %v, want [2]", codes)
	}
	if !strings.Contains(out, "forge check:") {
		t.Errorf("stderr missing message:\n%s", out)
	}
}

func TestCheckHookCleanDoesNotExit(t *testing.T) {
	dir := checkProject(t, `{"maxLines":3}`)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	codes, out, err := runCheckHook(t, hookEvent(t, dir, "main.go"))
	if err != nil || len(codes) != 0 || out != "" {
		t.Errorf("err %v, exit calls %v, output %q", err, codes, out)
	}
}

// TestNewIncludesCheck: forge new writes the check component's rules, with the type's feature folders.
func TestNewIncludesCheck(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, "new", "demo-app", "-t", "nextjs", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "demo-app", ".forge", "check.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rules struct {
		Features []string `json:"features"`
	}
	if err := json.Unmarshal(b, &rules); err != nil {
		t.Fatalf("check.json: %v\n%s", err, b)
	}
	if !slices.Contains(rules.Features, "src/modules/*") {
		t.Errorf("features = %v, want src/modules/*", rules.Features)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo-app", ".github", "workflows", "forge-check.yml")); err != nil {
		t.Error(err)
	}
}

// TestCheckCommandUnknownBase: a misspelt --base is an error, not a check with
// no baseline that reports every bit of existing debt as new.
func TestCheckCommandUnknownBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := checkProject(t, `{"maxLines":3}`)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"},
	} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
	}
	out, err := run(t, "check", "--all", "--base", "origin/mian", dir)
	if err == nil || !strings.Contains(err.Error(), `unknown base ref "origin/mian"`) {
		t.Errorf("want an unknown base ref error, got %v\n%s", err, out)
	}
	if strings.Contains(out, "1 new") {
		t.Errorf("existing debt reported as new:\n%s", out)
	}

	// A full SHA that is not in the clone (a force-pushed `before`) warns and
	// falls back; with one commit there is no HEAD~1, so there is no baseline.
	out, _ = run(t, "check", "--base", strings.Repeat("deadbeef", 5), dir)
	if !strings.Contains(out, "is not in this clone") {
		t.Errorf("missing SHA: want a note on stderr:\n%s", out)
	}
}
