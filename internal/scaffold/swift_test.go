package scaffold

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSwiftTemplate(t *testing.T) {
	o := newOpts(t, "swift")
	files, err := Render(o)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		return string(f.Content)
	}

	t.Run("swift files", func(t *testing.T) {
		for _, p := range []string{
			"Package.swift", ".swift-format", "Makefile", ".github/workflows/ci.yml", "docs/architecture.md",
			"Sources/MyProj/Greeting.swift", "Sources/MyProjCLI/main.swift", "Tests/MyProjTests/GreetingTests.swift",
		} {
			get(p)
		}
		for p := range m {
			if strings.Contains(p, "__") {
				t.Errorf("unexpanded path placeholder in %s", p)
			}
		}
	})

	t.Run("manifest", func(t *testing.T) {
		pkg := get("Package.swift")
		for _, want := range []string{
			"// swift-tools-version: 6.0",
			`name: "my-proj"`,
			`.executable(name: "my-proj", targets: ["MyProjCLI"])`,
			`.library(name: "MyProj", targets: ["MyProj"])`,
			`.testTarget(name: "MyProjTests"`,
		} {
			if !strings.Contains(pkg, want) {
				t.Errorf("Package.swift lacks %q", want)
			}
		}
	})

	t.Run("tests use swift-testing and check the greeting", func(t *testing.T) {
		src := get("Tests/MyProjTests/GreetingTests.swift")
		for _, want := range []string{"import Testing", "@testable import MyProj", "@Test", "#expect(greet(\"Ada\") == \"Hello, Ada!\")"} {
			if !strings.Contains(src, want) {
				t.Errorf("GreetingTests.swift lacks %q", want)
			}
		}
	})

	t.Run("format check wired in", func(t *testing.T) {
		const lint = "swift format lint --strict --recursive Package.swift Sources Tests"
		for _, p := range []string{"Makefile", ".github/workflows/ci.yml"} {
			if !strings.Contains(get(p), lint) {
				t.Errorf("%s lacks %q", p, lint)
			}
		}
		if !strings.Contains(get(".github/workflows/ci.yml"), "container: swift:6.4") {
			t.Error("ci.yml does not run in the swift:6.4 container")
		}
	})

	t.Run("no unrendered delimiters", func(t *testing.T) {
		for p, f := range m {
			if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
				t.Errorf("%s contains an unrendered template delimiter", p)
			}
		}
	})
}

func TestSwiftShadowNamesRender(t *testing.T) {
	for _, name := range []string{"greet", "greeter", "test", "suite", "main", "string", "my.tool", "cli", "x-cli"} {
		o := Options{Name: name, Type: "swift", Module: "example.com/me/" + name, Year: 2026}
		if err := o.Normalize(); err != nil {
			t.Fatalf("Normalize(%q): %v", name, err)
		}
		if err := o.CheckNewProject(); err != nil {
			t.Errorf("CheckNewProject(%q) = %v", name, err)
			continue
		}
		files, err := Render(o)
		if err != nil {
			t.Fatalf("Render(%q): %v", name, err)
		}
		m := paths(files)
		for _, p := range []string{
			"Sources/" + o.Pascal + "/Greeting.swift",
			"Sources/" + o.Pascal + "CLI/main.swift",
			"Tests/" + o.Pascal + "Tests/GreetingTests.swift",
		} {
			if _, ok := m[p]; !ok {
				t.Errorf("%q: missing %s", name, p)
			}
		}
	}
}

func TestSwiftDockerfile(t *testing.T) {
	o := newOpts(t, "swift")
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(o, c)
	if err != nil {
		t.Fatalf("RenderComponent: %v", err)
	}
	m := paths(files)
	df, ok := m["Dockerfile"]
	if !ok {
		t.Fatal("missing Dockerfile")
	}
	for _, want := range []string{
		"FROM swift:6.4 AS build",
		"COPY Tests Tests",
		"swift build -c release --product my-proj --static-swift-stdlib",
		"FROM swift:6.4-slim",
		"USER 65534:65534",
		`ENTRYPOINT ["my-proj"]`,
	} {
		if !strings.Contains(string(df.Content), want) {
			t.Errorf("Dockerfile lacks %q", want)
		}
	}
	di, ok := m[".dockerignore"]
	if !ok {
		t.Fatal("missing .dockerignore")
	}
	for _, line := range strings.Split(string(di.Content), "\n") {
		if l := strings.TrimSuffix(strings.TrimSpace(line), "/"); l == "Tests" || l == "Sources" || l == "Package.swift" {
			t.Errorf(".dockerignore excludes %q, which the build needs", l)
		}
	}
}

func TestSwiftRoundTripDetect(t *testing.T) {
	o := newOpts(t, "swift")
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range files {
		p := filepath.Join(dir, f.Path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, f.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Type != "swift" || d.Name != "my-proj" {
		t.Errorf("Detect = %+v, want swift my-proj", d)
	}
	if !slices.ContainsFunc(files, func(f File) bool { return f.Path == "Package.swift" }) {
		t.Error("Package.swift not rendered")
	}
}
