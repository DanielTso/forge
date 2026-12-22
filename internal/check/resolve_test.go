package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func fixture(t *testing.T, files map[string]string) *Resolver {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return NewResolver(root)
}

type resolveCase struct {
	from, spec, want string
}

func runCases(t *testing.T, r *Resolver, cases []resolveCase) {
	t.Helper()
	for _, c := range cases {
		got, ok := r.Resolve(c.from, c.spec)
		if c.want == "" {
			if ok {
				t.Errorf("Resolve(%q, %q) = %q, want unresolved", c.from, c.spec, got)
			}
			continue
		}
		if !ok || got != c.want {
			t.Errorf("Resolve(%q, %q) = %q, %v; want %q", c.from, c.spec, got, ok, c.want)
		}
	}
}

func TestResolverJS(t *testing.T) {
	r := fixture(t, map[string]string{
		"tsconfig.json":              `{"compilerOptions":{"paths":{"@/*":["./*"]}}}`,
		"src/modules/trips/logic.ts": "",
		"src/modules/trips/index.ts": "",
		"app/garage.tsx":             "",
		"src/util.ts":                "",
		"src/dir/readme":             "",
		"src/dir/x.js":               "",
	})
	runCases(t, r, []resolveCase{
		{"app/garage.tsx", "@/src/modules/trips/logic", "src/modules/trips/logic.ts"},
		{"app/garage.tsx", "@/src/modules/trips", "src/modules/trips/index.ts"},
		{"app/garage.tsx", "../src/modules/trips", "src/modules/trips/index.ts"},
		{"app/garage.tsx", "../src/util.js", "src/util.ts"},
		{"app/garage.tsx", "../src/dir", ""},
		{"app/garage.tsx", "../src/util?raw", ""},
		{"app/garage.tsx", "../../../etc/passwd", ""},
		{"app/garage.tsx", "react", ""},
		{"app/garage.tsx", "@/missing", ""},
	})
}

func TestResolverTSConfigJSONC(t *testing.T) {
	r := fixture(t, map[string]string{
		"tsconfig.json": `{
  // comment
  "extends": "./tsconfig.base.json", /* block */
  "compilerOptions": {"strict": true,},
}`,
		"tsconfig.base.json": `{"compilerOptions":{"baseUrl":".","paths":{"@lib/*":["src/lib/*"],},},}`,
		"src/lib/a.ts":       "",
		"app/x.ts":           "",
	})
	runCases(t, r, []resolveCase{
		{"app/x.ts", "@lib/a", "src/lib/a.ts"},
		{"app/x.ts", "src/lib/a", "src/lib/a.ts"},
		{"app/x.ts", "nope", ""},
	})

	bad := fixture(t, map[string]string{"tsconfig.json": "{{{", "src/lib/a.ts": "", "app/x.ts": ""})
	runCases(t, bad, []resolveCase{{"app/x.ts", "@lib/a", ""}, {"app/x.ts", "src/lib/a", ""}})
}

func TestStripJSONC(t *testing.T) {
	in := `{"a":"// not a comment, /* nor this */","b":[1,2,], // c
/* x */ "c":{"d":1,}}`
	var v map[string]any
	if err := json.Unmarshal(stripJSONC([]byte(in)), &v); err != nil {
		t.Fatalf("strip result not valid JSON: %v\n%s", err, stripJSONC([]byte(in)))
	}
	if v["a"] != "// not a comment, /* nor this */" {
		t.Errorf("string content changed: %v", v["a"])
	}
}

func TestResolverGo(t *testing.T) {
	r := fixture(t, map[string]string{
		"go.mod":                          "module example.com/app\n\ngo 1.27\n",
		"internal/billing/store/store.go": "package store",
		"main.go":                         "package main",
	})
	runCases(t, r, []resolveCase{
		{"main.go", "example.com/app/internal/billing/store", "internal/billing/store"},
		{"main.go", "example.com/app/internal/nope", ""},
		{"main.go", "example.com/other/internal/billing/store", ""},
		{"main.go", "example.com/appx/internal", ""},
		{"main.go", "fmt", ""},
	})
}

func TestResolverPython(t *testing.T) {
	r := fixture(t, map[string]string{
		"src/app/billing/__init__.py": "",
		"src/app/billing/store.py":    "",
		"src/app/trips/x.py":          "",
		"src/app/trips/__init__.py":   "",
		"top.py":                      "",
		"src/app/dual.py":             "",
		"src/app/dual/__init__.py":    "",
	})
	runCases(t, r, []resolveCase{
		{"src/app/trips/x.py", "app.billing.store", "src/app/billing/store.py"},
		{"src/app/trips/x.py", "app.billing", "src/app/billing/__init__.py"},
		{"src/app/trips/x.py", "..billing", "src/app/billing/__init__.py"},
		{"src/app/trips/x.py", "..billing.store", "src/app/billing/store.py"},
		{"src/app/trips/x.py", ".", "src/app/trips/__init__.py"},
		{"src/app/trips/x.py", "..", ""}, // no src/app/__init__.py
		{"src/app/trips/x.py", "os.path", ""},
		{"src/app/trips/x.py", "top", "top.py"},
		{"top.py", "..x", ""},
		{"src/app/trips/x.py", "app.dual", "src/app/dual/__init__.py"},
	})
}

func TestResolverRefusesAbsolute(t *testing.T) {
	r := fixture(t, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"baseUrl":".","paths":{"#abs/*":["/abs/*"]}}}`,
		"src/x.ts":      "",
		"abs/y.ts":      "",
		"app/a.ts":      "",
	})
	runCases(t, r, []resolveCase{
		{"app/a.ts", "src/x", "src/x.ts"},
		{"app/a.ts", "/src/x", ""},
		{"app/a.ts", "#abs/y", ""},
	})
}

// TestResolverSkipsAbsolutePathsTargets: a tsconfig "paths" target that is
// absolute (or a Windows drive path) is outside the project's control, so it
// is skipped even when stripping the root would name a real project file.
func TestResolverSkipsAbsolutePathsTargets(t *testing.T) {
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"paths":{"@abs/*":["/abs/*"],"@drv/*":["C:/x/*"],"@ok/*":["./abs/*"]}}}`,
		"abs/y.ts":      "",
		"app/a.ts":      "",
	}
	if runtime.GOOS != "windows" {
		files["C:/x/y.ts"] = "" // a folder named "C:", which only a non-Windows disk can hold
	}
	r := fixture(t, files)
	runCases(t, r, []resolveCase{
		{"app/a.ts", "@ok/y", "abs/y.ts"},
		{"app/a.ts", "@abs/y", ""},
		{"app/a.ts", "@drv/y", ""},
	})
}
