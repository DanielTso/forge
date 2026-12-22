package scaffold

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	write := func(t *testing.T, dir, name, content string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name  string
		files map[string]string
		want  Detected
	}{
		{"empty", nil, Detected{Type: "generic"}},
		{"go lib", map[string]string{"go.mod": "module example.com/lib\n\ngo 1.22.1\n"},
			Detected{Type: "go-lib", Module: "example.com/lib", GoVersion: "1.22"}},
		{"go cli single cmd", map[string]string{"go.mod": "module m\n\ngo 1.24\n", "cmd/tool/main.go": "package main"},
			Detected{Type: "go-cli", Name: "tool", Module: "m", GoVersion: "1.24", GoMain: "./cmd/tool"}},
		{"go cli many cmds", map[string]string{"go.mod": "module m\n", "cmd/a/main.go": "x", "cmd/b/main.go": "x"},
			Detected{Type: "go-cli", Module: "m"}},
		{"go cli cmd dir without main.go leaves GoMain empty", map[string]string{"go.mod": "module m\n", "cmd/tool/run.go": "package main"},
			Detected{Type: "go-cli", Name: "tool", Module: "m"}},
		{"go cli cmd and root main.go prefers cmd", map[string]string{"go.mod": "module m\n", "cmd/tool/main.go": "package main", "main.go": "package main"},
			Detected{Type: "go-cli", Name: "tool", Module: "m", GoMain: "./cmd/tool"}},
		{"python", map[string]string{"pyproject.toml": "[build-system]\nname = \"wrong\"\n\n[project]\nname = \"pyname\"\n"},
			Detected{Type: "python", Name: "pyname"}},
		{"node", map[string]string{"package.json": `{"name": "nodename", "version": "1.0.0"}`},
			Detected{Type: "node", Name: "nodename"}},
		{"node bad json", map[string]string{"package.json": `{nope`}, Detected{Type: "node"}},
		{"deno", map[string]string{"deno.json": "{}", "package.json": `{"name":"x"}`}, Detected{Type: "deno"}},
		{"deno scoped name", map[string]string{"deno.json": `{"name": "@me/denotool"}`}, Detected{Type: "deno", Name: "denotool"}},
		{"node scoped name", map[string]string{"package.json": `{"name": "@acme/widget"}`}, Detected{Type: "node", Name: "widget"}},
		{"zig quoted name", map[string]string{"build.zig": "", "build.zig.zon": ".{\n    .name = .@\"zig-tool\",\n}\n"},
			Detected{Type: "zig", Name: "zig-tool"}},
		// Precedence: Python wins over a JS/TS frontend in the same repo (as it did before 0.2.0).
		{"python with ts frontend", map[string]string{"pyproject.toml": "[project]\nname = \"webapp\"\n", "package.json": `{"name":"ui"}`, "tsconfig.json": "{}"},
			Detected{Type: "python", Name: "webapp"}},
		{"python with deno", map[string]string{"pyproject.toml": "[project]\nname = \"webapp\"\n", "deno.json": "{}"},
			Detected{Type: "python", Name: "webapp"}},
		{"node with ts is typescript", map[string]string{"package.json": `{"name":"app"}`, "tsconfig.json": "{}"},
			Detected{Type: "typescript", Name: "app"}},
		{"gleam", map[string]string{"gleam.toml": "name = \"glm\"\nversion = \"1.0.0\"\n\n[dependencies]\nname = \"nope\"\n"},
			Detected{Type: "gleam", Name: "glm"}},
		{"zig", map[string]string{"build.zig": "", "build.zig.zon": ".{\n    .name = .ziggy,\n}\n"}, Detected{Type: "zig", Name: "ziggy"}},
		{"typescript", map[string]string{"package.json": `{"name":"tsname"}`, "tsconfig.json": "{}"},
			Detected{Type: "typescript", Name: "tsname"}},
		{"java", map[string]string{"pom.xml": "<project/>"}, Detected{Type: "java"}},
		{"new bun project (no lockfile yet)", map[string]string{"package.json": `{"name":"b","packageManager":"bun@1.4.4"}`, "tsconfig.json": "{}"},
			Detected{Type: "bun", Name: "b"}},
		{"bun types dependency", map[string]string{"package.json": `{"name":"b","devDependencies":{"@types/bun":"^1"}}`},
			Detected{Type: "bun", Name: "b"}},
		{"bun", map[string]string{"package.json": `{"name":"bunny"}`, "tsconfig.json": "{}", "bun.lock": ""}, Detected{Type: "bun", Name: "bunny"}},
		{"python with bun frontend", map[string]string{"pyproject.toml": "[project]\nname = \"webapp\"\n", "bun.lock": ""},
			Detected{Type: "python", Name: "webapp"}},
		{"rust", map[string]string{"Cargo.toml": "[package]\nname = 'rustname'\n[dependencies]\nname = \"nope\"\n"},
			Detected{Type: "rust", Name: "rustname"}},
		{"go.mod directory ignored", map[string]string{"go.mod/": ""}, Detected{Type: "generic"}},
		{"go cli root main.go", map[string]string{"go.mod": "module github.com/me/my-cli\n", "main.go": "// comment\n/* block */\npackage main\nfunc main() {}\n"},
			Detected{Type: "go-cli", Name: "my-cli", Module: "github.com/me/my-cli", GoMain: "."}},
		{"go cli root main.go v2 suffix skipped", map[string]string{"go.mod": "module github.com/me/my-cli/v2\n", "main.go": "package main\n"},
			Detected{Type: "go-cli", Name: "", Module: "github.com/me/my-cli/v2", GoMain: "."}},
		{"go cli root main.go v-prefixed host and name", map[string]string{"go.mod": "module vercel.com/me/vault\n", "main.go": "package main\n"},
			Detected{Type: "go-cli", Name: "vault", Module: "vercel.com/me/vault", GoMain: "."}},
		{"go cli root main.go invalid module base skipped", map[string]string{"go.mod": "module github.com/me/123bad\n", "main.go": "package main\n"},
			Detected{Type: "go-cli", Name: "", Module: "github.com/me/123bad", GoMain: "."}},
		{"go lib root main.go non-main package", map[string]string{"go.mod": "module github.com/me/lib\n", "main.go": "package lib\n"},
			Detected{Type: "go-lib", Name: "", Module: "github.com/me/lib"}},
		{"java pom with parent", map[string]string{"pom.xml": `<project xmlns="http://maven.apache.org/POM/4.0.0"><parent><artifactId>spring-boot-starter-parent</artifactId></parent><artifactId>orders-api</artifactId></project>`},
			Detected{Type: "java", Name: "orders-api"}},
		{"python inline comment", map[string]string{"pyproject.toml": "[project] # metadata\nname = \"pyapp\" # inline comment\n"},
			Detected{Type: "python", Name: "pyapp"}},
		{"python hash in quoted name", map[string]string{"pyproject.toml": "[project]\nname = \"py#app\" # comment\n"},
			Detected{Type: "python", Name: "py#app"}},
		{"deno.jsonc with comments and trailing comma", map[string]string{"deno.jsonc": "{\n  // line comment\n  /* block comment */\n  \"name\": \"@me/deno-tool\",\n}\n"},
			Detected{Type: "deno", Name: "deno-tool"}},
		{"elixir", map[string]string{"mix.exs": "defmodule MyApp.MixProject do\n  def project do\n    [app: :my_app, version: \"0.1.0\"]\n  end\nend\n"},
			Detected{Type: "elixir", Name: "my_app"}},
		{"csharp sln", map[string]string{"MyApp.sln": ""},
			Detected{Type: "csharp", Name: "MyApp"}},
		{"csharp slnx", map[string]string{"MyApp.slnx": ""},
			Detected{Type: "csharp", Name: "MyApp"}},
		{"csharp root csproj", map[string]string{"MyTool.csproj": "<Project/>"},
			Detected{Type: "csharp", Name: "MyTool"}},
		{"csharp src csproj", map[string]string{"src/DemoApp/DemoApp.csproj": "<Project/>"},
			Detected{Type: "csharp", Name: "DemoApp", DotnetWorkspace: "src/DemoApp/DemoApp.csproj"}},
		{"cpp", map[string]string{"CMakeLists.txt": "cmake_minimum_required(VERSION 3.20)\nproject(my_cpp VERSION 0.1.0 LANGUAGES CXX)\n"},
			Detected{Type: "cpp", Name: "my_cpp"}},
		{"shell", map[string]string{".shellcheckrc": "shell=bash\n"},
			Detected{Type: "shell"}},
		{"ruby gemspec and exe", map[string]string{"my_tool.gemspec": "", "exe/my-tool": "#!/usr/bin/env ruby\n", ".ruby-version": "3.4.7\n"},
			Detected{Type: "ruby", Name: "my-tool", RubyVersion: "3.4"}},
		{"ruby Gemfile and Rakefile beat package.json", map[string]string{"Gemfile": "ruby \"3.3.1\"\n", "Rakefile": "", "package.json": `{"name":"web"}`},
			Detected{Type: "ruby", RubyVersion: "3.3"}},
		{"Gemfile alone does not beat package.json", map[string]string{"Gemfile": "", "package.json": `{"name":"rn-app"}`},
			Detected{Type: "node", Name: "rn-app"}},
		{"ruby Gemfile alone", map[string]string{"Gemfile": "source \"https://rubygems.org\"\n"},
			Detected{Type: "ruby"}},
		{"php composer beats package.json", map[string]string{"composer.json": `{"name": "acme/shop-app"}`, "package.json": `{"name":"assets"}`},
			Detected{Type: "php", Name: "shop-app"}},
		{"kotlin gradle", map[string]string{"settings.gradle.kts": "rootProject.name = \"kt-app\"\n", "build.gradle.kts": "plugins { kotlin(\"jvm\") version \"2.4.21\" }\nkotlin { jvmToolchain(21) }\n"},
			Detected{Type: "kotlin", Name: "kt-app", JavaVersion: "21"}},
		{"kotlin toolchain ignores comments", map[string]string{"settings.gradle.kts": "rootProject.name = \"kt-app\"\n",
			"build.gradle.kts": "// kotlin(\"android\") was here\nplugins { kotlin(\"jvm\") }\n// was: jvmToolchain(17)\n/* jvmToolchain(11) */\nkotlin { jvmToolchain(21) }\n"},
			Detected{Type: "kotlin", Name: "kt-app", JavaVersion: "21"}},
		{"kotlin toolchain after a URL on the same line", map[string]string{"settings.gradle.kts": "rootProject.name = \"kt-app\"\n",
			"build.gradle.kts": "plugins { kotlin(\"jvm\") }\nrepositories { maven { url = uri(\"https://repo.example.org\") } }; kotlin { jvmToolchain(21) } // not 17\n"},
			Detected{Type: "kotlin", Name: "kt-app", JavaVersion: "21"}},
		{"android kotlin app is not kotlin/jvm", map[string]string{"settings.gradle.kts": "rootProject.name = \"droid\"\n",
			"build.gradle.kts":     "plugins { alias(libs.plugins.android.application) apply false\n alias(libs.plugins.kotlin.android) apply false }\n",
			"app/build.gradle.kts": "plugins { id(\"com.android.application\")\n id(\"org.jetbrains.kotlin.android\") }\n", "app/src/main/kotlin/": ""},
			Detected{Type: "generic"}},
		{"composer root name, not a nested one", map[string]string{"composer.json": `{"repositories":[{"type":"package","package":{"name":"vendor/helper"}}],"name":"acme/shop"}`},
			Detected{Type: "php", Name: "shop"}},
		{"gradle without kotlin is generic", map[string]string{"build.gradle.kts": "plugins { java }\n"},
			Detected{Type: "generic"}},
		{"pom beats gradle kotlin", map[string]string{"pom.xml": "<project><artifactId>mvn-app</artifactId></project>", "build.gradle.kts": "plugins { kotlin(\"jvm\") }\n"},
			Detected{Type: "java", Name: "mvn-app"}},
		{"swift", map[string]string{"Package.swift": "// swift-tools-version: 6.0\nlet package = Package(\n  name: \"swift-tool\",\n  targets: [.target(name: \"Core\")]\n)\n"},
			Detected{Type: "swift", Name: "swift-tool"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for n, c := range tt.files {
				if strings.HasSuffix(n, "/") {
					if err := os.MkdirAll(filepath.Join(dir, n), 0o755); err != nil {
						t.Fatal(err)
					}
					continue
				}
				write(t, dir, n, c)
			}
			got, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Detect = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestEveryComponentRendersForSomeType(t *testing.T) {
	for _, c := range Components() {
		rendered := false
		for _, pt := range Types() {
			o := newOpts(t, pt.ID)
			files, err := RenderComponent(o, c)
			if err != nil {
				continue
			}
			rendered = true
			if len(files) == 0 {
				t.Errorf("%s/%s: no files", c.Name, pt.ID)
			}
		}
		if !rendered {
			t.Errorf("component %q cannot be rendered for any project type (dead component)", c.Name)
		}
	}
}

func TestComponentErrors(t *testing.T) {
	if _, err := LookupComponent("nope"); err == nil {
		t.Error("expected error for unknown component")
	}
	dockerfile, _ := LookupComponent("dockerfile")
	for _, typ := range []string{"go-lib", "gleam", "zig", "elixir", "generic"} {
		if _, err := RenderComponent(newOpts(t, typ), dockerfile); err == nil {
			t.Errorf("dockerfile should not apply to %s", typ)
		}
	}
	ci, _ := LookupComponent("ci")
	if _, err := RenderComponent(newOpts(t, "generic"), ci); err == nil {
		t.Error("ci should be unavailable for generic")
	}
}

func TestDockerfileIsLanguageSpecific(t *testing.T) {
	want := map[string]string{
		"go-cli": "golang:", "go-service": "golang:", "python": "python:", "node": "node:", "rust": "rust:",
		"typescript": "node:", "deno": "denoland/deno:", "java": "eclipse-temurin:", "bun": "oven/bun:",
		"shell": "alpine:", "csharp": "mcr.microsoft.com/dotnet/", "cpp": "debian:",
		"ruby": "ruby:", "php": "php:", "kotlin": "eclipse-temurin:", "swift": "swift:",
	}
	c, _ := LookupComponent("dockerfile")
	for typ, base := range want {
		files, err := RenderComponent(newOpts(t, typ), c)
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		got := paths(files)
		df, ok := got["Dockerfile"]
		if !ok || !strings.Contains(string(df.Content), base) {
			t.Errorf("%s: Dockerfile should use base %q", typ, base)
		}
		if _, ok := got[".dockerignore"]; !ok {
			t.Errorf("%s: missing .dockerignore", typ)
		}
	}
}

func TestAgentsComponentRendersForAllTypes(t *testing.T) {
	c, err := LookupComponent("agents")
	if err != nil {
		t.Fatalf("LookupComponent(agents): %v", err)
	}

	wantKeywords := map[string]string{
		"go-cli":     "go test",
		"go-service": "go test",
		"go-lib":     "go test",
		"python":     "pytest",
		"node":       "npm test",
		"typescript": "npm test",
		"deno":       "deno test",
		"bun":        "bun test",
		"java":       "mvn",
		"rust":       "cargo test",
		"gleam":      "gleam test",
		"zig":        "zig build",
		"shell":      "bats",
		"elixir":     "mix test",
		"csharp":     "dotnet test",
		"cpp":        "ctest",
		"ruby":       "rake test",
		"php":        "phpunit",
		"kotlin":     "gradle test",
		"swift":      "swift test",
		"opentofu":   "tofu test",
		"node-web":   "src/server.js",
		"nextjs":     "app/api/greeting/route.ts",
		"fastapi":    "fastapi run",
		"django":     "pytest-django",
		"go-web":     "hx-get",
		"lua":        "busted",
		"haskell":    "hspec",
		"ocaml":      "alcotest",
		"nim":        "nimpretty",
		"odin":       "odinfmt",
		"generic":    "my-proj",
	}

	for _, pt := range Types() {
		t.Run(pt.ID, func(t *testing.T) {
			files, err := RenderComponent(newOpts(t, pt.ID), c)
			if err != nil {
				t.Fatalf("RenderComponent(agents, %s): %v", pt.ID, err)
			}
			got := paths(files)
			agentsFile, ok := got["AGENTS.md"]
			if !ok {
				t.Fatalf("missing AGENTS.md for %s (got %v)", pt.ID, files)
			}
			body := string(agentsFile.Content)
			if strings.TrimSpace(body) == "" {
				t.Fatalf("AGENTS.md is empty for %s", pt.ID)
			}
			for _, bad := range []string{"<%", "%>", "__name__", "__pkg__", "__snake__", "__pascal__", "__javapath__", "__rock__", "__hspkg__"} {
				if strings.Contains(body, bad) {
					t.Errorf("AGENTS.md for %s contains unrendered marker %q", pt.ID, bad)
				}
			}
			kw, ok := wantKeywords[pt.ID]
			if !ok {
				t.Fatalf("no keyword assertion configured for project type %s", pt.ID)
			}
			if !strings.Contains(body, kw) {
				t.Errorf("AGENTS.md for %s missing expected keyword %q", pt.ID, kw)
			}
		})
	}
}

func TestRenderExtraFallbackAndError(t *testing.T) {
	// Type with no language-specific agents dir falls back to common.
	files, err := RenderExtra(newOpts(t, "generic"), "agents")
	if err != nil {
		t.Fatalf("RenderExtra(generic, agents): %v", err)
	}
	if _, ok := paths(files)["AGENTS.md"]; !ok {
		t.Errorf("expected AGENTS.md from common fallback, got %v", files)
	}

	// Extra with neither language variant nor common returns an error.
	if _, err := RenderExtra(newOpts(t, "gleam"), "dockerfile"); err == nil {
		t.Error("expected error when neither language variant nor common exists for dockerfile/gleam")
	}
	if _, err := RenderExtra(newOpts(t, "go-cli"), "does-not-exist"); err == nil {
		t.Error("expected error for unknown extra")
	}
}

func TestReleaseComponent(t *testing.T) {
	c, err := LookupComponent("release")
	if err != nil {
		t.Fatal(err)
	}

	for _, typ := range []string{"go-cli", "go-service", "go-web"} {
		t.Run(typ, func(t *testing.T) {
			files, err := RenderComponent(newOpts(t, typ), c)
			if err != nil {
				t.Fatal(err)
			}
			got := paths(files)
			if len(got) != 2 {
				t.Fatalf("want .goreleaser.yaml and release.yml, got %v", got)
			}
			gr := string(got[".goreleaser.yaml"].Content)
			for _, want := range []string{"main: ./cmd/my-proj\n", "binary: my-proj\n", "-X main.version={{.Version}}", "-X main.commit={{.ShortCommit}}", `"{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"`} {
				if !strings.Contains(gr, want) {
					t.Errorf(".goreleaser.yaml missing %q:\n%s", want, gr)
				}
			}
			wf := string(got[".github/workflows/release.yml"].Content)
			for _, want := range []string{"goreleaser/goreleaser-action@", "release --clean", `tags: ["v*"]`, "contents: write"} {
				if !strings.Contains(wf, want) {
					t.Errorf("release.yml missing %q:\n%s", want, wf)
				}
			}
		})
	}

	t.Run("root main package", func(t *testing.T) {
		o := newOpts(t, "go-cli")
		o.GoMain = "."
		files, err := RenderComponent(o, c)
		if err != nil {
			t.Fatal(err)
		}
		if gr := string(paths(files)[".goreleaser.yaml"].Content); !strings.Contains(gr, "main: .\n") {
			t.Errorf("want main: . in:\n%s", gr)
		}
	})

	t.Run("rust", func(t *testing.T) {
		files, err := RenderComponent(newOpts(t, "rust"), c)
		if err != nil {
			t.Fatal(err)
		}
		got := paths(files)
		if len(got) != 1 {
			t.Fatalf("want only release.yml, got %v", got)
		}
		wf := string(got[".github/workflows/release.yml"].Content)
		for _, want := range []string{"BIN: my-proj", "gh release create", `locked="--locked"`, "cargo build --release $locked --target", "${{ matrix.target }}"} {
			if !strings.Contains(wf, want) {
				t.Errorf("release.yml missing %q:\n%s", want, wf)
			}
		}
		if strings.Contains(wf, "<%") {
			t.Errorf("unrendered template in:\n%s", wf)
		}
	})

	for _, typ := range []string{"go-lib", "python", "generic", "node"} {
		_, err := RenderComponent(newOpts(t, typ), c)
		if err == nil || !strings.Contains(err.Error(), "does not apply to project type") {
			t.Errorf("%s: want a does-not-apply error, got %v", typ, err)
		}
	}
}

func TestGoMainDefaultsAndPassThrough(t *testing.T) {
	if o := newOpts(t, "go-cli"); o.GoMain != "./cmd/my-proj" {
		t.Errorf("GoMain = %q, want ./cmd/my-proj", o.GoMain)
	}
	if o := newOpts(t, "python"); o.GoMain != "" {
		t.Errorf("non-Go GoMain = %q, want empty", o.GoMain)
	}
}

// renderExtraSingleSet is RenderExtra as it was before an extra's common set was layered under its
// type or language set: the first set that exists, alone.
func renderExtraSingleSet(opts Options, name string) ([]File, error) {
	for _, key := range []string{opts.Type, opts.Lang(), "common"} {
		if key == "" {
			continue
		}
		set := path.Join("extras", name, key)
		if _, err := fs.Stat(templateFS, path.Join("templates", set)); err == nil {
			return renderSet(set, opts)
		}
	}
	return nil, errors.New("not available")
}

func TestRenderExtraUnchangedForExistingExtras(t *testing.T) {
	for _, extra := range []string{"dockerfile", "agents", "release"} {
		for _, pt := range Types() {
			t.Run(extra+"/"+pt.ID, func(t *testing.T) {
				opts := newOpts(t, pt.ID)
				want, wantErr := renderExtraSingleSet(opts, extra)
				got, err := RenderExtra(opts, extra)
				if (err != nil) != (wantErr != nil) {
					t.Fatalf("error = %v, before the change: %v", err, wantErr)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("rendered files differ from the single-set algorithm:\ngot  %d files\nwant %d files", len(got), len(want))
				}
			})
		}
	}
}

var demoPaths = []string{
	".github/workflows/demo.yml",
	"docs/demo/body.tape",
	"docs/demo/expected",
	"docs/demo/linux.tape",
	"docs/demo/macos.tape",
	"docs/demo/settings.tape",
	"docs/demo/windows.tape",
}

func TestDemoComponent(t *testing.T) {
	c, err := LookupComponent("demo")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		typ      string
		goMain   string
		wantBody []string
		wantOut  string
	}{
		{"go-cli", "go-cli", "", []string{"go run ./cmd/my-proj -version", "go run ./cmd/my-proj\"\n", "go test ./...", `"go build ./..."`}, "Hello from my-proj!"},
		{"go-cli root main package", "go-cli", ".", []string{"go run . -version", "go run .\"\n"}, "Hello from my-proj!"},
		{"rust", "rust", "", []string{"cargo run --quiet -- --version", "cargo run --quiet\"\n", "cargo test --quiet", `"cargo build --quiet"`}, "Hello, world!"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := newOpts(t, tt.typ)
			if tt.goMain != "" {
				o.GoMain = tt.goMain
			}
			files, err := RenderComponent(o, c)
			if err != nil {
				t.Fatal(err)
			}
			got := paths(files)
			var names []string
			for p := range got {
				names = append(names, p)
			}
			slices.Sort(names)
			if !slices.Equal(names, demoPaths) {
				t.Fatalf("files = %v, want %v", names, demoPaths)
			}
			for p, f := range got {
				if strings.Contains(string(f.Content), "<%") {
					t.Errorf("%s has an unrendered template:\n%s", p, f.Content)
				}
			}

			body := string(got["docs/demo/body.tape"].Content)
			for _, want := range tt.wantBody {
				if !strings.Contains(body, want) {
					t.Errorf("body.tape missing %q:\n%s", want, body)
				}
			}
			if exp := string(got["docs/demo/expected"].Content); !strings.Contains(exp, "\n"+tt.wantOut+"\n") {
				t.Errorf("expected missing line %q:\n%s", tt.wantOut, exp)
			}
			wf := string(got[".github/workflows/demo.yml"].Content)
			for _, want := range []string{"workflow_dispatch:", "charmbracelet/vhs-action@v3", "docs/demo/expected", "fail-fast: false", "if: inputs.commit", "docs: re-record the per-OS demo GIFs",
				"{ os: linux, runner: ubuntu-latest }", "{ os: macos, runner: macos-latest }", "{ os: windows, runner: windows-latest }"} {
				if !strings.Contains(wf, want) {
					t.Errorf("demo.yml missing %q:\n%s", want, wf)
				}
			}
			if tt.typ == "rust" && !strings.Contains(wf, "dtolnay/rust-toolchain@stable") {
				t.Errorf("rust demo.yml has no Rust toolchain step:\n%s", wf)
			}
			if tt.typ == "go-cli" && !strings.Contains(wf, "go-version-file: go.mod") {
				t.Errorf("go demo.yml has no Go toolchain step:\n%s", wf)
			}

			// The reels run from the checkout: no install step in any per-OS tape.
			for _, os := range []string{"linux", "macos", "windows"} {
				tape := string(got["docs/demo/"+os+".tape"].Content)
				for _, want := range []string{"Output docs/demo/" + os + ".gif", "Output docs/demo/" + os + ".txt", "Source docs/demo/settings.tape", "Source docs/demo/body.tape"} {
					if !strings.Contains(tape, want) {
						t.Errorf("%s.tape missing %q", os, want)
					}
				}
				for _, bad := range []string{"install", "brew", "scoop", "apt", "curl"} {
					if strings.Contains(strings.ToLower(tape), bad+" ") {
						t.Errorf("%s.tape has an install step (%q):\n%s", os, bad, tape)
					}
				}
			}
		})
	}
}

// The check in demo.yml runs docs/demo/expected through shell: a line with a comment, blank lines and
// CRLF endings must be handled as the workflow's script says, so test the script itself.
func TestDemoWorkflowCheckScript(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	c, err := LookupComponent("demo")
	if err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(newOpts(t, "go-cli"), c)
	if err != nil {
		t.Fatal(err)
	}
	wf := string(paths(files)[".github/workflows/demo.yml"].Content)
	_, after, ok := strings.Cut(wf, "name: Check the reel shows the tool working")
	if !ok {
		t.Fatal("no check step in demo.yml")
	}
	_, after, ok = strings.Cut(after, "        run: |\n")
	if !ok {
		t.Fatal("no run block in the check step")
	}
	var script []string
	for _, l := range strings.Split(after, "\n") {
		if l != "" && !strings.HasPrefix(l, "          ") {
			break
		}
		script = append(script, strings.TrimPrefix(l, "          "))
	}
	check := strings.ReplaceAll(strings.Join(script, "\n"), "${{ matrix.os }}", "linux")

	tests := []struct {
		name     string
		expected string
		reel     string
		wantFail bool
		wantOut  string
	}{
		{"every line shown", "# a comment\n\nHello from x!\nDone.\n", "$ run\nHello from x!\nDone.\n", false, ""},
		{"CRLF expected", "Hello from x!\r\n", "Hello from x!\n", false, ""},
		{"last line without newline", "Hello from x!", "Hello from x!\n", false, ""},
		{"a line missing", "Hello from x!\nDone.\n", "Hello from x!\nerror: boom\n", true, "does not show: Done."},
		{"regex characters are literal", "a.c (1)\n", "abc (1)\n", true, "does not show: a.c (1)"},
		{"nothing to check", "# only a comment\n\n", "Hello\n", true, "lists nothing to check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "docs", "demo"), 0o755); err != nil {
				t.Fatal(err)
			}
			for name, content := range map[string]string{"expected": tt.expected, "linux.txt": tt.reel} {
				if err := os.WriteFile(filepath.Join(dir, "docs", "demo", name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(bash, "-c", check)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if failed := err != nil; failed != tt.wantFail {
				t.Fatalf("failed = %v, want %v\n%s", failed, tt.wantFail, out)
			}
			if tt.wantFail && !strings.Contains(string(out), tt.wantOut) {
				t.Errorf("output missing %q:\n%s", tt.wantOut, out)
			}
			if tt.wantFail && tt.wantOut != "lists nothing to check" && !strings.Contains(string(out), "last frame") {
				t.Errorf("a failing check should print the reel's last frame:\n%s", out)
			}
		})
	}
}

func TestDemoComponentRefusedForOtherTypes(t *testing.T) {
	c, err := LookupComponent("demo")
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"go-lib", "go-service", "python"} {
		t.Run(typ, func(t *testing.T) {
			_, err := RenderComponent(newOpts(t, typ), c)
			if err == nil || !strings.Contains(err.Error(), "does not apply to project type") {
				t.Errorf("err = %v, want a refusal", err)
			}
		})
	}
}

func TestRenderExtraLayersCommonUnderTypeOrLanguageSet(t *testing.T) {
	files, err := RenderExtra(newOpts(t, "go-cli"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	got := paths(files)
	// settings.tape comes from demo/common, body.tape from demo/go.
	if _, ok := got["docs/demo/settings.tape"]; !ok {
		t.Errorf("common file missing: %v", got)
	}
	if !strings.Contains(string(got["docs/demo/body.tape"].Content), "go run") {
		t.Errorf("language file missing or wrong:\n%s", got["docs/demo/body.tape"].Content)
	}
	// An extra with common but no set for the type renders common alone, as agents does.
	if _, err := RenderExtra(newOpts(t, "python"), "demo"); err != nil {
		t.Errorf("RenderExtra(python, demo): %v (common alone should render; RenderComponent refuses the type)", err)
	}
}

func TestCheckComponentRendersForEveryType(t *testing.T) {
	c, err := LookupComponent("check")
	if err != nil {
		t.Fatal(err)
	}
	for _, pt := range Types() {
		t.Run(pt.ID, func(t *testing.T) {
			files, err := RenderComponent(newOpts(t, pt.ID), c)
			if err != nil {
				t.Fatal(err)
			}
			got := paths(files)
			if len(got) != 2 {
				t.Errorf("files = %v, want .forge/check.json and .github/workflows/forge-check.yml", slices.Collect(maps.Keys(got)))
			}
			rules, ok := got[".forge/check.json"]
			if !ok {
				t.Fatal("no .forge/check.json")
			}
			var parsed struct {
				MaxLines int `json:"maxLines"`
			}
			if err := json.Unmarshal(rules.Content, &parsed); err != nil {
				t.Fatalf(".forge/check.json is not JSON: %v\n%s", err, rules.Content)
			}
			if parsed.MaxLines != 1000 {
				t.Errorf("maxLines = %d, want 1000", parsed.MaxLines)
			}
			wf, ok := got[".github/workflows/forge-check.yml"]
			if !ok {
				t.Fatal("no .github/workflows/forge-check.yml")
			}
			if want := "DanielTso/forge@v" + ForgeActionVersion + "\n"; !strings.Contains(string(wf.Content), want) {
				t.Errorf("forge-check.yml does not pin %q:\n%s", want, wf.Content)
			}
		})
	}
}
