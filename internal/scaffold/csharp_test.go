package scaffold

import (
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
		if err := (&Options{Name: name, Type: "csharp"}).Normalize(); err == nil {
			t.Errorf("Normalize(%q, csharp) succeeded; want a clash error", name)
		}
	}
	// The same names are fine for other languages.
	if err := (&Options{Name: "xunit", Type: "python"}).Normalize(); err != nil {
		t.Errorf("xunit should be allowed for python: %v", err)
	}
}
