package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCSharpTemplate(t *testing.T) {
	cases := []struct{ name, pascal string }{
		{"greeter", "Greeter"},
		{"console", "Console"},
		{"program", "Program"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := Options{Name: tc.name, Module: "example.com/me/" + tc.name, Type: "csharp", Author: "Jane Doe", Year: 2026}
			if err := o.Normalize(); err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			files, err := Render(o)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			m := paths(files)
			get := func(p string) string {
				t.Helper()
				f, ok := m[p]
				if !ok {
					t.Fatalf("missing rendered file %s", p)
				}
				return string(f.Content)
			}

			prog := get("src/" + tc.pascal + "/Program.cs")
			if !strings.HasPrefix(prog, "namespace "+tc.pascal+";") {
				t.Errorf("Program.cs should start with namespace %s;, got:\n%s", tc.pascal, prog)
			}
			if !strings.Contains(prog, "System.Console.WriteLine(Greeter.Greet(") {
				t.Errorf("Program.cs should call System.Console.WriteLine(Greeter.Greet(...)):\n%s", prog)
			}

			tests := get("tests/" + tc.pascal + ".Tests/GreeterTests.cs")
			nsAt := strings.Index(tests, "namespace "+tc.pascal+".Tests;")
			usingAt := strings.Index(tests, "using Xunit;")
			if nsAt < 0 || usingAt < 0 || nsAt > usingAt {
				t.Errorf("namespace line must precede `using Xunit;`:\n%s", tests)
			}

			get(tc.pascal + ".slnx")
			for p, f := range m {
				if strings.HasSuffix(p, ".sln") {
					t.Errorf("unexpected legacy solution file %s", p)
				}
				if strings.Contains(string(f.Content), "11111111-") {
					t.Errorf("%s contains a placeholder GUID", p)
				}
			}

			for _, p := range []string{"Makefile", ".github/workflows/ci.yml"} {
				if !strings.Contains(get(p), "dotnet format --verify-no-changes") {
					t.Errorf("%s should run dotnet format --verify-no-changes", p)
				}
			}
		})
	}
}

func TestCSharpRejectsReservedNames(t *testing.T) {
	for _, name := range []string{"xunit", "System", "mscorlib", "net-standard"} {
		o := Options{Name: name, Type: "csharp"}
		if err := o.Normalize(); err != nil {
			t.Fatalf("Normalize(%q): %v", name, err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("CheckNewProject(%q, csharp) succeeded; want a clash error", name)
		}
	}
	// The same names are fine for other languages.
	o := Options{Name: "xunit", Type: "python"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if err := o.CheckNewProject(); err != nil {
		t.Errorf("xunit should be allowed for python: %v", err)
	}
}

// An existing C# project with a reserved name can still get components added: only creating a
// new project under that name is refused.
func TestCSharpReservedNameStillRendersComponents(t *testing.T) {
	o := Options{Name: "xunit", Type: "csharp"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	c, err := LookupComponent("dependabot")
	if err != nil {
		t.Fatal(err)
	}
	if files, err := RenderComponent(o, c); err != nil || len(files) == 0 {
		t.Errorf("RenderComponent(dependabot) for xunit = %d files, %v", len(files), err)
	}
}

// A Dockerfile added to an existing project must use the .NET version the project targets, or the
// framework-dependent app would not start on the runtime image.
func TestCSharpDockerfileFollowsDetectedTargetFramework(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "src", "OldApp")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	csproj := "<Project Sdk=\"Microsoft.NET.Sdk\">\n  <PropertyGroup>\n    <TargetFramework>net9.0</TargetFramework>\n  </PropertyGroup>\n</Project>\n"
	if err := os.WriteFile(filepath.Join(proj, "OldApp.csproj"), []byte(csproj), 0o644); err != nil {
		t.Fatal(err)
	}
	det, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if det.Type != "csharp" || det.DotnetVersion != "9.0" {
		t.Fatalf("Detect = %+v, want csharp with DotnetVersion 9.0", det)
	}

	o := Options{Name: det.Name, Type: det.Type, DotnetVersion: det.DotnetVersion}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(o, c)
	if err != nil {
		t.Fatal(err)
	}
	var df string
	for _, f := range files {
		if f.Path == "Dockerfile" {
			df = string(f.Content)
		}
	}
	for _, want := range []string{"dotnet/sdk:9.0 AS build", "dotnet/runtime:9.0"} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile missing %q:\n%s", want, df)
		}
	}

	// A new project targets the default (current LTS) version everywhere.
	n := Options{Name: "fresh", Type: "csharp"}
	if err := n.Normalize(); err != nil {
		t.Fatal(err)
	}
	all, err := Render(n)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all {
		if strings.HasSuffix(f.Path, ".csproj") && !strings.Contains(string(f.Content), "<TargetFramework>net"+DefaultDotnetVersion+"</TargetFramework>") {
			t.Errorf("%s does not target net%s", f.Path, DefaultDotnetVersion)
		}
	}
}

// In a workspace with several projects, the version comes from the project the Dockerfile builds.
func TestCSharpTargetFrameworkPrefersNamedProject(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, tfm string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "<Project Sdk=\"Microsoft.NET.Sdk\"><PropertyGroup><TargetFramework>" + tfm + "</TargetFramework></PropertyGroup></Project>"
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("src/Aaa.Tools/Aaa.Tools.csproj", "net10.0")
	write("src/MyApp/MyApp.csproj", "net9.0")
	if err := os.WriteFile(filepath.Join(dir, "MyApp.slnx"), []byte("<Solution />"), 0o644); err != nil {
		t.Fatal(err)
	}
	det, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if det.Name != "MyApp" || det.DotnetVersion != "9.0" {
		t.Errorf("Detect = %+v, want name MyApp with DotnetVersion 9.0", det)
	}
	if got := csharpTargetFramework(dir, ""); got != "10.0" && got != "9.0" {
		t.Errorf("csharpTargetFramework without a name = %q", got)
	}
}
