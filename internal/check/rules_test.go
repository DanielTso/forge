package check

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func rootWith(t *testing.T, content *string) *os.Root {
	t.Helper()
	dir := t.TempDir()
	if content != nil {
		if err := os.Mkdir(dir+"/.forge", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/"+RulesPath, []byte(*content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func TestLoadRules(t *testing.T) {
	s := func(v string) *string { return &v }
	cases := []struct {
		name      string
		content   *string
		wantFound bool
		wantErr   string
		check     func(t *testing.T, r Rules)
	}{
		{"missing file gives defaults", nil, false, "", func(t *testing.T, r Rules) {
			if !reflect.DeepEqual(r, DefaultRules("")) {
				t.Errorf("got %+v, want defaults", r)
			}
		}},
		{"valid file", s(`{"maxLines":300,"features":["a/*"],"forbid":[{"from":"x/**","to":"y/**","why":"w"}],"ignore":["z"]}`), true, "", func(t *testing.T, r Rules) {
			want := Rules{MaxLines: 300, Features: []string{"a/*"}, Forbid: []Forbid{{From: "x/**", To: "y/**", Why: "w"}}, Ignore: append(append([]string{}, DefaultIgnore...), "z")}
			if !reflect.DeepEqual(r, want) {
				t.Errorf("got %+v, want %+v", r, want)
			}
		}},
		{"zero maxLines becomes 1000", s(`{"maxLines":0}`), true, "", func(t *testing.T, r Rules) {
			if r.MaxLines != 1000 {
				t.Errorf("MaxLines = %d", r.MaxLines)
			}
		}},
		{"minimal file keeps default ignores", s(`{"maxLines":500}`), true, "", func(t *testing.T, r Rules) {
			if !reflect.DeepEqual(r.Ignore, DefaultIgnore) {
				t.Errorf("Ignore = %v, want DefaultIgnore", r.Ignore)
			}
		}},
		{"own ignore is appended to defaults", s(`{"ignore":["drizzle/**"]}`), true, "", func(t *testing.T, r Rules) {
			want := append(append([]string{}, DefaultIgnore...), "drizzle/**")
			if !reflect.DeepEqual(r.Ignore, want) {
				t.Errorf("Ignore = %v, want %v", r.Ignore, want)
			}
		}},
		{"listed defaults are not duplicated", s(string(MarshalRules(DefaultRules("")))), true, "", func(t *testing.T, r Rules) {
			if !reflect.DeepEqual(r.Ignore, DefaultIgnore) {
				t.Errorf("Ignore = %v, want DefaultIgnore", r.Ignore)
			}
		}},
		{"top-level $schema is allowed", s(`{"$schema":"https://example.com/check.schema.json","maxLines":500}`), true, "", func(t *testing.T, r Rules) {
			if r.MaxLines != 500 || !reflect.DeepEqual(r.Ignore, DefaultIgnore) {
				t.Errorf("got %+v", r)
			}
		}},
		{"unknown field", s(`{"maxline":5}`), false, ".forge/check.json", nil},
		{"unknown field next to $schema", s(`{"$schema":"x","maxline":5}`), false, ".forge/check.json", nil},
		{"$schema that is not a string", s(`{"$schema":5}`), false, ".forge/check.json", nil},
		{"nested $schema", s(`{"forbid":[{"$schema":"x","from":"a","to":"b"}]}`), false, ".forge/check.json", nil},
		{"bad json", s(`{`), false, ".forge/check.json", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, found, err := LoadRules(rootWith(t, c.content))
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if found != c.wantFound {
				t.Errorf("found = %v, want %v", found, c.wantFound)
			}
			c.check(t, r)
		})
	}
}

func TestLoadRulesRefusesOversizedAndNonRegular(t *testing.T) {
	big := `{"maxLines":5,"ignore":["` + strings.Repeat("a", 1<<20) + `"]}`
	if _, _, err := LoadRules(rootWith(t, &big)); err == nil || !strings.Contains(err.Error(), RulesPath) {
		t.Errorf("oversized: err = %v", err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(dir+"/"+RulesPath, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if _, _, err := LoadRules(root); err == nil || !strings.Contains(err.Error(), RulesPath) {
		t.Errorf("directory: err = %v", err)
	}
}

func TestDefaultRulesByType(t *testing.T) {
	cases := []struct {
		typ  string
		want []string
	}{
		{"nextjs", []string{"src/modules/*", "src/features/*"}},
		{"node", []string{"src/modules/*", "src/features/*"}},
		{"typescript", []string{"src/modules/*", "src/features/*"}},
		{"node-web", []string{"src/modules/*", "src/features/*"}},
		{"bun", []string{"src/modules/*", "src/features/*"}},
		{"deno", []string{"src/modules/*", "src/features/*"}},
		{"go-cli", []string{"internal/*"}},
		{"go-lib", []string{"internal/*"}},
		{"python", nil},
		{"", nil},
	}
	for _, c := range cases {
		r := DefaultRules(c.typ)
		if r.MaxLines != 1000 {
			t.Errorf("%s: MaxLines = %d", c.typ, r.MaxLines)
		}
		if !reflect.DeepEqual(r.Features, c.want) {
			t.Errorf("%s: Features = %v, want %v", c.typ, r.Features, c.want)
		}
		if !reflect.DeepEqual(r.Ignore, DefaultIgnore) {
			t.Errorf("%s: Ignore = %v", c.typ, r.Ignore)
		}
		if len(r.Forbid) != 0 {
			t.Errorf("%s: Forbid = %v", c.typ, r.Forbid)
		}
	}
}

func TestDefaultRulesDoNotAliasDefaultIgnore(t *testing.T) {
	r := DefaultRules("")
	r.Ignore[0] = "changed"
	if DefaultIgnore[0] == "changed" {
		t.Error("DefaultRules shares DefaultIgnore's backing array")
	}
}

func TestMarshalRulesRoundTrip(t *testing.T) {
	r := DefaultRules("go-cli")
	r.Forbid = []Forbid{{From: "a/**", To: "b/**", Why: "layering"}}
	b := MarshalRules(r)
	if !strings.HasSuffix(string(b), "\n") || !strings.Contains(string(b), "\n  \"maxLines\": 1000") {
		t.Errorf("unexpected formatting:\n%s", b)
	}
	got, found, err := LoadRules(rootWith(t, func() *string { s := string(b); return &s }()))
	if err != nil || !found || !reflect.DeepEqual(got, r) {
		t.Errorf("round trip: got %+v found=%v err=%v", got, found, err)
	}
}

// TestDefaultIgnoreCoversToolchainFolders: the folders toolchains fill with
// code nobody writes by hand are skipped even where git cannot list files.
func TestDefaultIgnoreCoversToolchainFolders(t *testing.T) {
	r := DefaultRules("")
	for _, rel := range []string{
		".venv/lib/site-packages/big/mod.py", "venv/lib/x.py", "target/debug/build/x.rs",
		"deps/plug/lib/plug.ex", "_build/dev/lib/x.ex", ".build/checkouts/x.swift",
		"ios/Pods/x/y.m", ".expo/web/x.js", "coverage/lcov-report/x.js",
		"dist-newstyle/build/x.hs", ".zig-cache/o/x.zig", "zig-cache/o/x.zig",
		"web/node_modules/x/y.js",
	} {
		if !r.Ignored(rel) {
			t.Errorf("%s is not ignored by default", rel)
		}
	}
	if r.Ignored("src/target.py") || r.Ignored("app/deps.ts") {
		t.Error("a file merely named like an ignored folder is ignored")
	}
}
