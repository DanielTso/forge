package cmd

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/DanielTso/forge/internal/scaffold"
)

type guideGoal struct {
	label   string
	summary string
	types   []string
}

var guideGoals = []guideGoal{
	{
		label:   "Command-line tool",
		summary: "terminal apps, utilities, and developer tools",
		types:   []string{"go-cli", "python", "rust", "typescript", "node", "deno", "bun", "zig", "gleam", "java", "shell", "elixir", "csharp", "cpp", "ruby", "php", "kotlin", "swift", "haskell", "ocaml", "nim", "odin", "lua"},
	},
	{
		label:   "Website or web app",
		summary: "pages people open in a browser, with a backend",
		types:   []string{"nextjs", "django", "go-web", "node-web"},
	},
	{
		label:   "Web API or service",
		summary: "HTTP servers, backends, and microservices",
		types:   []string{"go-service", "fastapi", "python", "typescript", "node", "deno", "bun", "java", "rust", "elixir", "csharp", "ruby", "php", "kotlin"},
	},
	{
		label:   "Reusable library or package",
		summary: "shared code or modules for other projects",
		types:   []string{"go-lib", "python", "typescript", "rust", "zig", "gleam", "elixir", "csharp", "cpp", "ruby", "php", "kotlin", "swift", "haskell", "ocaml", "nim", "odin", "lua"},
	},
	{
		label:   "Quick script or prototype",
		summary: "small scripts, experiments, and automation",
		types:   []string{"python", "shell", "ruby", "php", "lua", "bun", "deno", "node"},
	},
	{
		label:   "Infrastructure as code",
		summary: "cloud and infrastructure modules (OpenTofu / Terraform)",
		types:   []string{"opentofu"},
	},
	{
		label:   "General / docs / notes project",
		summary: "documentation, notes, or language-agnostic repo",
		types:   []string{"generic"},
	},
}

func runGuide(cmd *cobra.Command, g *generateFlags, outDir string, args []string) error {
	p := newPrompter(cmd)
	changed := cmd.Flags().Changed

	name := ""
	if len(args) == 1 {
		name = args[0]
		if err := scaffold.ValidateName(name); err != nil {
			return err
		}
	}

	if !changed("type") {
		goal, err := chooseGuideGoal(p)
		if err != nil {
			return err
		}
		if len(goal.types) == 1 {
			g.projectType = goal.types[0]
		} else {
			chosen, err := chooseGuideType(p, goal)
			if err != nil {
				return err
			}
			g.projectType = chosen
		}
	}

	if name == "" {
		var err error
		name, err = p.ask("Project name", "", scaffold.ValidateName)
		if err != nil {
			return err
		}
	}
	if !changed("description") {
		var err error
		g.description, err = p.ask("One-line description (optional)", g.description, nil)
		if err != nil {
			return err
		}
	}

	pt, err := scaffold.Lookup(g.projectType)
	if err != nil {
		return err
	}
	if (pt.Lang == "go" || pt.Lang == "java" || pt.Lang == "kotlin" || pt.Lang == "php") && !changed("module") {
		label := "Go module path (e.g. github.com/you/" + name + ")"
		switch pt.Lang {
		case "java", "kotlin":
			label = "Repository path for the package name (e.g. github.com/you/" + name + ")"
		case "php":
			label = "Repository path for the Composer vendor (e.g. github.com/you/" + name + ")"
		}
		def := g.module
		if def == "" {
			def = name
		}
		g.module, err = p.ask(label, def, nil)
		if err != nil {
			return err
		}
	}
	fmt.Fprintln(p.w)

	dir, err := filepath.Abs(filepath.Join(outDir, name))
	if err != nil {
		return err
	}
	if err := generate(cmd, name, dir, g); err != nil {
		return err
	}
	if g.dryRun {
		return nil
	}

	opts := scaffold.Options{
		Name:        name,
		Module:      g.module,
		Description: g.description,
		Author:      g.author,
		License:     g.license,
		Type:        g.projectType,
		GoVersion:   g.goVersion,
	}
	if opts.Author == "" {
		opts.Author = gitConfig("user.name")
	}
	_ = opts.Normalize()

	printProjectTour(cmd.OutOrStdout(), opts)
	return nil
}

func chooseGuideGoal(p *prompter) (guideGoal, error) {
	fmt.Fprintln(p.w, "What are you building?")
	for i, goal := range guideGoals {
		fmt.Fprintf(p.w, "  %d) %-29s — %s\n", i+1, goal.label, goal.summary)
	}
	var chosen guideGoal
	_, err := p.ask("Choose", "1", func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > len(guideGoals) {
			return fmt.Errorf("enter a number between 1 and %d", len(guideGoals))
		}
		chosen = guideGoals[n-1]
		return nil
	})
	return chosen, err
}

func chooseGuideType(p *prompter, goal guideGoal) (string, error) {
	fmt.Fprintln(p.w, "\nWhich language or stack fits best?")
	for i, id := range goal.types {
		desc := id
		if pt, err := scaffold.Lookup(id); err == nil {
			desc = pt.Description
		}
		fmt.Fprintf(p.w, " %2d) %-11s %s\n", i+1, id, desc)
	}
	var chosen string
	_, err := p.ask("Choose", "1", func(s string) error {
		if n, err := strconv.Atoi(s); err == nil {
			if n >= 1 && n <= len(goal.types) {
				chosen = goal.types[n-1]
				return nil
			}
			return fmt.Errorf("enter a number between 1 and %d", len(goal.types))
		}
		for _, id := range goal.types {
			if s == id {
				chosen = id
				return nil
			}
		}
		return fmt.Errorf("enter a number between 1 and %d, or one of: %s", len(goal.types), strings.Join(goal.types, ", "))
	})
	return chosen, err
}

type tourSpec struct {
	entry string
	tests string
}

func tourForOptions(opts scaffold.Options) tourSpec {
	switch opts.Type {
	case "go-cli":
		return tourSpec{
			entry: fmt.Sprintf("cmd/%s/main.go (CLI entry point) and internal/app/app.go (core logic)", opts.Name),
			tests: "internal/app/app_test.go",
		}
	case "go-service":
		return tourSpec{
			entry: fmt.Sprintf("cmd/%s/main.go (server entry point) and internal/server/server.go (HTTP handlers)", opts.Name),
			tests: "internal/server/server_test.go",
		}
	case "go-lib":
		return tourSpec{
			entry: fmt.Sprintf("%s.go (library package) and examples/basic/main.go (runnable example)", opts.Pkg),
			tests: fmt.Sprintf("%s_test.go and example_test.go", opts.Pkg),
		}
	case "python":
		return tourSpec{
			entry: fmt.Sprintf("src/%s/cli.py and src/%s/__main__.py (package entry point)", opts.Snake, opts.Snake),
			tests: "tests/test_cli.py",
		}
	case "node":
		return tourSpec{
			entry: fmt.Sprintf("src/index.js (library) and bin/%s.js (CLI entry point)", opts.Name),
			tests: "test/index.test.js",
		}
	case "rust":
		return tourSpec{
			entry: "src/main.rs (binary entry point) and src/lib.rs (library crate)",
			tests: "tests/cli.rs (plus unit tests in src/lib.rs)",
		}
	case "typescript":
		return tourSpec{
			entry: "src/cli.ts (CLI entry point) and src/index.ts (library exports)",
			tests: "test/index.test.ts",
		}
	case "deno":
		return tourSpec{
			entry: "main.ts (entry point) and src/greet.ts (module helpers)",
			tests: "main_test.ts and src/greet_test.ts",
		}
	case "bun":
		return tourSpec{
			entry: "src/cli.ts (CLI entry point) and src/index.ts (library exports)",
			tests: "src/index.test.ts",
		}
	case "gleam":
		return tourSpec{
			entry: fmt.Sprintf("src/%s.gleam (module entry point)", opts.Snake),
			tests: fmt.Sprintf("test/%s_test.gleam", opts.Snake),
		}
	case "zig":
		return tourSpec{
			entry: "src/main.zig (executable) and src/root.zig (library module)",
			tests: "inline test blocks inside src/main.zig and src/root.zig",
		}
	case "java":
		return tourSpec{
			entry: fmt.Sprintf("src/main/java/%s/App.java (main class)", opts.JavaPath()),
			tests: fmt.Sprintf("src/test/java/%s/AppTest.java (JUnit tests)", opts.JavaPath()),
		}
	case "shell":
		return tourSpec{
			entry: fmt.Sprintf("bin/%s (Bash CLI entry point)", opts.Name),
			tests: fmt.Sprintf("tests/%s.bats (bats tests)", opts.Name),
		}
	case "elixir":
		return tourSpec{
			entry: fmt.Sprintf("lib/%s.ex (main module %s)", opts.Snake, opts.Pascal),
			tests: fmt.Sprintf("test/%s_test.exs (ExUnit tests)", opts.Snake),
		}
	case "csharp":
		return tourSpec{
			entry: fmt.Sprintf("src/%s/Program.cs (entry point) and src/%s/Greeter.cs", opts.Pascal, opts.Pascal),
			tests: fmt.Sprintf("tests/%s.Tests/GreeterTests.cs (xUnit tests)", opts.Pascal),
		}
	case "cpp":
		return tourSpec{
			entry: fmt.Sprintf("src/main.cpp (executable) and include/%s/greeter.hpp", opts.Snake),
			tests: "tests/greeter_test.cpp (CTest suite)",
		}
	case "ruby":
		return tourSpec{
			entry: fmt.Sprintf("exe/%s (command) and lib/%s.rb (module %s)", opts.Name, opts.Snake, opts.Pascal),
			tests: fmt.Sprintf("test/%s_test.rb (Minitest)", opts.Snake),
		}
	case "php":
		return tourSpec{
			entry: fmt.Sprintf("bin/%s (command) and src/Greeter.php", opts.Name),
			tests: "tests/GreeterTest.php (PHPUnit)",
		}
	case "kotlin":
		return tourSpec{
			entry: fmt.Sprintf("src/main/kotlin/%s/App.kt (main function)", opts.JavaPath()),
			tests: fmt.Sprintf("src/test/kotlin/%s/AppTest.kt (JUnit tests)", opts.JavaPath()),
		}
	case "swift":
		return tourSpec{
			entry: fmt.Sprintf("Sources/%sCLI/main.swift (executable) and Sources/%s/Greeting.swift", opts.Pascal, opts.Pascal),
			tests: fmt.Sprintf("Tests/%sTests/GreetingTests.swift (swift-testing)", opts.Pascal),
		}
	case "nextjs":
		return tourSpec{
			entry: "app/page.tsx (home page), app/greeter.tsx (interactive part) and app/api/greeting/route.ts (API)",
			tests: "tests/ (Vitest: lib, route handlers and the component)",
		}
	case "fastapi":
		return tourSpec{
			entry: fmt.Sprintf("src/%s/main.py (the FastAPI app and its routes; docs at /docs)", opts.Snake),
			tests: "tests/test_api.py (pytest with TestClient)",
		}
	case "go-web":
		return tourSpec{
			entry: fmt.Sprintf("cmd/%s/main.go (server), internal/web/web.go (routes) and internal/web/templates/index.html (the page, with htmx)", opts.Name),
			tests: "internal/web/web_test.go (httptest) and internal/greeting/greeting_test.go",
		}
	case "django":
		return tourSpec{
			entry: fmt.Sprintf("%[1]s/urls.py (routes), %[1]s/views.py (views) and %[1]s/templates/%[1]s/index.html (the page)", opts.Snake),
			tests: "tests/test_app.py (pytest-django's test client)",
		}
	case "node-web":
		return tourSpec{
			entry: "src/server.js (Node backend) serving public/index.html, css/ and js/app.js (the web page)",
			tests: "test/server.test.js (HTTP tests against the real server) and test/greeting.test.js",
		}
	case "lua":
		return tourSpec{
			entry: fmt.Sprintf("bin/%s.lua (command) and src/%s.lua (module)", opts.Name, opts.Snake),
			tests: fmt.Sprintf("spec/%s_spec.lua (busted)", opts.Snake),
		}
	case "haskell":
		return tourSpec{
			entry: fmt.Sprintf("app/Main.hs (command) and src/%s.hs (library)", opts.Pascal),
			tests: "test/Main.hs (hspec)",
		}
	case "nim":
		return tourSpec{
			entry: fmt.Sprintf("src/%s.nim (library, with the command under `when isMainModule`)", opts.Snake),
			tests: fmt.Sprintf("tests/test_%s.nim (std/unittest)", opts.Snake),
		}
	case "odin":
		return tourSpec{
			entry: fmt.Sprintf("%s/main.odin (command) and %s/greeting.odin (library code, one package)", opts.OdinSrc, opts.OdinSrc),
			tests: fmt.Sprintf("%s/greeting_test.odin (core:testing)", opts.OdinTests),
		}
	case "ocaml":
		return tourSpec{
			entry: fmt.Sprintf("bin/main.ml (command) and lib/%s.ml (library, interface in lib/%s.mli)", opts.Snake, opts.Snake),
			tests: fmt.Sprintf("test/test_%s.ml (alcotest)", opts.Snake),
		}
	case "opentofu":
		return tourSpec{
			entry: "main.tf (module logic), variables.tf (inputs) and outputs.tf",
			tests: "tests/greeting.tftest.hcl (tofu test)",
		}
	default:
		return tourSpec{
			entry: "README.md",
			tests: "project source files",
		}
	}
}

func printProjectTour(w io.Writer, opts scaffold.Options) {
	fmt.Fprintln(w, "\nWhat was created:")
	if opts.Type == "generic" {
		fmt.Fprintln(w, "  - Docs & overview: README.md and docs/ (starting notes in docs/architecture.md)")
		fmt.Fprintln(w, "  - Collaboration: CONTRIBUTING.md, CHANGELOG.md, and .github/ issue and PR templates")
		fmt.Fprintln(w, "  - Repo hygiene: .gitignore, .editorconfig, and LICENSE")
		fmt.Fprintln(w, "  - Next up: run \"forge doctor\" to inspect project health or \"forge add -i\" to add extras")
		return
	}

	spec := tourForOptions(opts)
	fmt.Fprintf(w, "  - Entry point: %s\n", spec.entry)
	fmt.Fprintf(w, "  - Tests: %s\n", spec.tests)
	fmt.Fprintln(w, "  - Build & CI: Makefile gives shortcut commands (\"make help\" lists them); .github/workflows/ci.yml checks pushes and PRs")
	fmt.Fprintln(w, "  - Docs & repo files: README.md, docs/architecture.md, .gitignore, and LICENSE")
	fmt.Fprintln(w, "  - Next up: run \"forge doctor\" to check project health or \"forge add -i\" to add optional extras")
}
