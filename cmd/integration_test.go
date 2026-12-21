package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratedGoProjectsBuildAndPass proves the Go templates produce code that is
// gofmt-clean, vets, compiles and passes its own tests.
func TestGeneratedGoProjectsBuildAndPass(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow integration test in -short mode")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		missingTool(t, "go toolchain not on PATH")
	}

	for _, typ := range []string{"go-cli", "go-service", "go-lib", "go-web"} {
		t.Run(typ, func(t *testing.T) {
			parent := t.TempDir()
			if out, err := run(t, "new", "sample-app", "-t", typ, "-o", parent, "--no-git", "-m", "sample-app"); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			proj := filepath.Join(parent, "sample-app")

			if out, _ := exec.Command("gofmt", "-l", proj).CombinedOutput(); len(out) > 0 {
				t.Errorf("generated code is not gofmt-clean:\n%s", out)
			}
			for _, args := range [][]string{{"vet", "./..."}, {"test", "./..."}} {
				c := exec.Command(goBin, args...)
				c.Dir = proj
				if out, err := c.CombinedOutput(); err != nil {
					t.Fatalf("go %v failed: %v\n%s", args, err, out)
				}
			}

			// The generated CI runs golangci-lint, so the generated code must pass it.
			lint, err := exec.LookPath("golangci-lint")
			if err != nil {
				missingTool(t, "golangci-lint not installed")
			}
			c := exec.Command(lint, "run", "./...")
			c.Dir = proj
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("golangci-lint failed on generated %s project: %v\n%s", typ, err, out)
			}

			if typ == "go-web" {
				checkGoWebServer(t, goBin, proj)
			}
		})
	}
}

// TestGeneratedGoCLIReleasesWithGoReleaser proves `forge add release` writes a GoReleaser config
// that validates and builds a binary carrying the version from the ldflags.
func TestGeneratedGoCLIReleasesWithGoReleaser(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow integration test in -short mode")
	}
	goreleaser, err := exec.LookPath("goreleaser")
	if err != nil {
		missingTool(t, "goreleaser not installed")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		missingTool(t, "git not installed")
	}

	parent := t.TempDir()
	if out, err := run(t, "new", "sample-app", "-t", "go-cli", "-o", parent, "--no-git", "-m", "example.com/sample-app"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	proj := filepath.Join(parent, "sample-app")
	t.Chdir(proj)
	if out, err := run(t, "add", "release"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	sh := func(name string, args ...string) string {
		t.Helper()
		c := exec.Command(name, args...)
		c.Dir = proj
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	// GoReleaser reads the git history and needs a remote to name the release's repository.
	sh(git, "init", "-q")
	sh(git, "remote", "add", "origin", "https://github.com/example/sample-app.git")
	sh(git, "add", "-A")
	sh(git, "-c", "user.name=forge", "-c", "user.email=forge@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")

	sh(goreleaser, "check")
	sh(goreleaser, "build", "--snapshot", "--clean", "--single-target")

	bins, _ := filepath.Glob(filepath.Join(proj, "dist", "*", "sample-app*"))
	if len(bins) == 0 {
		t.Fatalf("goreleaser built no sample-app binary under dist/")
	}
	out := sh(bins[0], "-version")
	if !strings.HasPrefix(out, "sample-app ") || strings.Contains(out, "dev") {
		t.Errorf("-version = %q, want the snapshot version injected by GoReleaser's ldflags", out)
	}
}

// TestGeneratedNonGoProjectsWork runs each language's own test runner against freshly generated
// projects. Tools that are not installed cause that language's subtest to be skipped.
func TestGeneratedNonGoProjectsWork(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow integration test in -short mode")
	}

	gen := func(t *testing.T, typ string) string {
		t.Helper()
		parent := t.TempDir()
		if out, err := run(t, "new", "sample-app", "-t", typ, "-o", parent, "--no-git"); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return filepath.Join(parent, "sample-app")
	}
	sh := func(t *testing.T, dir, name string, args ...string) {
		t.Helper()
		c := exec.Command(name, args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, out)
		}
	}

	t.Run("node", func(t *testing.T) {
		if _, err := exec.LookPath("node"); err != nil {
			missingTool(t, "node not installed")
		}
		if _, err := exec.LookPath("npm"); err != nil {
			missingTool(t, "npm not installed")
		}
		dir := gen(t, "node")
		sh(t, dir, "npm", "install", "--no-audit", "--no-fund")
		sh(t, dir, "npm", "run", "lint")
		sh(t, dir, "npm", "test")
	})
	t.Run("python", func(t *testing.T) {
		if _, err := exec.LookPath("python3"); err != nil {
			missingTool(t, "python3 not installed")
		}
		dir := gen(t, "python")
		sh(t, dir, "python3", "-m", "compileall", "-q", "src", "tests") // syntax check always

		// Mirror the generated CI: ruff, mypy, pytest.
		for _, step := range [][]string{
			{"ruff", "check", "."},
			{"ruff", "format", "--check", "."},
			{"mypy"},
			{"pytest", "-q"},
		} {
			t.Run(strings.Join(step, " "), func(t *testing.T) {
				if _, err := exec.LookPath(step[0]); err != nil {
					missingTool(t, step[0]+" not installed")
				}
				c := exec.Command(step[0], step[1:]...)
				c.Dir = dir
				c.Env = append(os.Environ(), "PYTHONPATH="+filepath.Join(dir, "src"))
				if out, err := c.CombinedOutput(); err != nil {
					t.Fatalf("%v failed: %v\n%s", step, err, out)
				}
			})
		}
	})
	t.Run("typescript", func(t *testing.T) {
		if _, err := exec.LookPath("npm"); err != nil {
			missingTool(t, "npm not installed")
		}
		dir := gen(t, "typescript")
		sh(t, dir, "npm", "install", "--no-audit", "--no-fund") // needs network: typescript, eslint
		sh(t, dir, "npm", "run", "lint")
		sh(t, dir, "npm", "run", "typecheck")
		sh(t, dir, "npm", "test")
	})
	t.Run("deno", func(t *testing.T) {
		if _, err := exec.LookPath("deno"); err != nil {
			missingTool(t, "deno not installed")
		}
		sh(t, gen(t, "deno"), "deno", "task", "check") // fmt --check, lint, check, test
	})
	t.Run("gleam", func(t *testing.T) {
		if _, err := exec.LookPath("gleam"); err != nil {
			missingTool(t, "gleam not installed")
		}
		if _, err := exec.LookPath("erl"); err != nil {
			missingTool(t, "erlang (erl) not installed")
		}
		dir := gen(t, "gleam")
		sh(t, dir, "gleam", "format", "--check", "src", "test")
		sh(t, dir, "gleam", "test") // downloads gleam_stdlib and gleeunit from Hex
	})
	t.Run("zig", func(t *testing.T) {
		if _, err := exec.LookPath("zig"); err != nil {
			missingTool(t, "zig not installed")
		}
		dir := gen(t, "zig")
		sh(t, dir, "zig", "fmt", "--check", ".")
		sh(t, dir, "zig", "build", "test") // also checks the build.zig.zon fingerprint
	})
	t.Run("java", func(t *testing.T) {
		if _, err := exec.LookPath("mvn"); err != nil {
			missingTool(t, "maven (mvn) not installed")
		}
		dir := gen(t, "java")
		pomPath := filepath.Join(dir, "pom.xml")
		pom, err := os.ReadFile(pomPath)
		if err != nil {
			t.Fatal(err)
		}
		updated := strings.Replace(string(pom), "<version>0.1.0</version>", "<version>0.2.0</version>", 1)
		if updated == string(pom) {
			t.Fatalf("pom.xml did not contain <version>0.1.0</version>")
		}
		if err := os.WriteFile(pomPath, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
		sh(t, dir, "mvn", "-B", "-q", "verify") // downloads JUnit and plugins from Maven Central
		if _, err := exec.LookPath("make"); err == nil {
			sh(t, dir, "make", "run")
		} else {
			t.Log("make not installed; skipped make run check")
		}
	})
	t.Run("bun", func(t *testing.T) {
		if _, err := exec.LookPath("bun"); err != nil {
			missingTool(t, "bun not installed")
		}
		dir := gen(t, "bun")
		sh(t, dir, "bun", "install")
		sh(t, dir, "bun", "check")
		sh(t, dir, "bun", "test")
	})
	t.Run("rust", func(t *testing.T) {
		if _, err := exec.LookPath("cargo"); err != nil {
			missingTool(t, "cargo not installed")
		}
		dir := gen(t, "rust")
		sh(t, dir, "cargo", "fmt", "--check")
		sh(t, dir, "cargo", "clippy", "--all-targets", "--", "-D", "warnings")
		sh(t, dir, "cargo", "test")
	})
	t.Run("shell", func(t *testing.T) {
		for _, tool := range []string{"shellcheck", "shfmt", "bats"} {
			if _, err := exec.LookPath(tool); err != nil {
				missingTool(t, tool+" not installed")
			}
		}
		dir := gen(t, "shell")
		sh(t, dir, "shellcheck", "bin/sample-app")
		sh(t, dir, "shfmt", "-d", "-i", "2", "-ci", "bin/sample-app")
		sh(t, dir, "bats", "tests/")
		makeCheck(t, dir)
	})
	t.Run("elixir", func(t *testing.T) {
		if _, err := exec.LookPath("mix"); err != nil {
			missingTool(t, "elixir (mix) not installed")
		}
		dir := gen(t, "elixir")
		sh(t, dir, "mix", "format", "--check-formatted")
		sh(t, dir, "mix", "test")
	})
	t.Run("csharp", func(t *testing.T) {
		if _, err := exec.LookPath("dotnet"); err != nil {
			missingTool(t, "dotnet not installed")
		}
		dir := gen(t, "csharp")
		sh(t, dir, "dotnet", "format", "--verify-no-changes")
		sh(t, dir, "dotnet", "test", "tests/SampleApp.Tests/SampleApp.Tests.csproj", "--configuration", "Release")
		makeCheck(t, dir)

		// A project without a root solution: forge add must name the workspace, because a bare
		// `dotnet format` finds no project to format there.
		if err := os.Remove(filepath.Join(dir, "SampleApp.slnx")); err != nil {
			t.Fatal(err)
		}
		mustFail(t, dir, "dotnet", "format", "--verify-no-changes")
		t.Chdir(dir)
		if out, err := run(t, "add", "ci", "makefile", "--force"); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		ci, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "ci.yml"))
		if err != nil {
			t.Fatal(err)
		}
		const formatCmd = "dotnet format src/SampleApp/SampleApp.csproj --verify-no-changes"
		if !strings.Contains(string(ci), "- run: "+formatCmd) {
			t.Fatalf("ci.yml should run %q:\n%s", formatCmd, ci)
		}
		sh(t, dir, "dotnet", "format", "src/SampleApp/SampleApp.csproj", "--verify-no-changes")
		makeCheck(t, dir)

		// Names whose PascalCase form matches a type the code uses (Greeter, Console, Program)
		// must still build; the solution file (.slnx) at the root must work too.
		for _, name := range []string{"greeter", "console", "program"} {
			parent := t.TempDir()
			if out, err := run(t, "new", name, "-t", "csharp", "-o", parent, "--no-git"); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			sh(t, filepath.Join(parent, name), "dotnet", "build")
		}
	})
	t.Run("cpp", func(t *testing.T) {
		requireTools(t, "cmake", "ctest", "clang-format")
		dir := genType(t, "cpp", "sample-app")
		runIn(t, dir, "clang-format", "--dry-run", "--Werror",
			"include/sample_app/greeter.hpp", "src/greeter.cpp", "src/main.cpp", "tests/greeter_test.cpp")
		runIn(t, dir, "cmake", "--preset", "default")
		runIn(t, dir, "cmake", "--build", "--preset", "default")
		runIn(t, dir, "ctest", "--preset", "default", "--output-on-failure")
		makeCheck(t, dir)

		// The tests must really check something: break the greeting and expect ctest to fail.
		replaceInFile(t, filepath.Join(dir, "src", "greeter.cpp"), "Hello, ", "Howdy, ")
		runIn(t, dir, "cmake", "--build", "--preset", "default")
		mustFail(t, dir, "ctest", "--preset", "default")
	})
	// v0.9.0 languages: each lives in its own integration_<lang>_test.go.
	t.Run("ruby", testRubyProject)
	t.Run("php", testPHPProject)
	t.Run("kotlin", testKotlinProject)
	t.Run("swift", testSwiftProject)
	t.Run("opentofu", testOpenTofuProject)
	t.Run("node-web", testNodeWebProject)
	t.Run("nextjs", testNextjsProject)
	t.Run("fastapi", testFastAPIProject)
	t.Run("django", testDjangoProject)
	t.Run("lua", testLuaProject)
	t.Run("haskell", testHaskellProject)
	t.Run("ocaml", testOCamlProject)
	t.Run("nim", testNimProject)
	t.Run("odin", testOdinProject)
}

// genType generates a project of type typ named name in a fresh temp dir and returns its path.
func genType(t *testing.T, typ, name string, extra ...string) string {
	t.Helper()
	parent := t.TempDir()
	args := append([]string{"new", name, "-t", typ, "-o", parent, "--no-git"}, extra...)
	if out, err := run(t, args...); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return filepath.Join(parent, name)
}

// runIn runs a command in dir and fails the test with its output if it fails.
func runIn(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	c := exec.Command(name, args...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// mustFail runs a command in dir and fails the test if it succeeds (used to prove a generated test
// suite really checks something).
func mustFail(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	c := exec.Command(name, args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err == nil {
		t.Fatalf("%s %v passed but should have failed:\n%s", name, args, out)
	}
}

// replaceInFile replaces the first from with to in path (fails the test if from is absent).
func replaceInFile(t *testing.T, path, from, to string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), from) {
		t.Fatalf("%s does not contain %q", path, from)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), from, to, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// requireTools skips (or, with FORGE_REQUIRE_TOOLCHAINS=1, fails) unless every tool is on PATH.
func requireTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			missingTool(t, tool+" not installed")
		}
	}
}

// makeCheck runs the generated project's `make check`, which must match what its CI runs.
func makeCheck(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Log("make not installed; skipped make check")
		return
	}
	c := exec.Command("make", "check")
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("make check failed: %v\n%s", err, out)
	}
}

// missingTool skips a test whose toolchain is not installed, or fails it when
// FORGE_REQUIRE_TOOLCHAINS=1 (set in CI), so a green CI run proves every template was exercised.
func missingTool(t *testing.T, why string) {
	t.Helper()
	if os.Getenv("FORGE_REQUIRE_TOOLCHAINS") == "1" {
		t.Fatalf("%s (FORGE_REQUIRE_TOOLCHAINS=1)", why)
	}
	t.Skip(why)
}
