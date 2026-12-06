package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLuaTemplate(t *testing.T) {
	o := Options{Name: "My.Cool-App", Module: "github.com/me/my.cool-app", Type: "lua", Author: "Jane Doe", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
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
			t.Fatalf("missing %s (have %v)", p, files)
		}
		return string(f.Content)
	}

	for _, p := range []string{
		"src/my_cool_app.lua", "bin/My.Cool-App.lua", "spec/my_cool_app_spec.lua", ".busted", ".luacheckrc",
		".stylua.toml", "Makefile", ".github/workflows/ci.yml", "docs/architecture.md",
	} {
		get(p)
	}
	for _, p := range []string{"Dockerfile", ".dockerignore", "My.Cool-App-dev-1.rockspec"} {
		if _, ok := m[p]; ok {
			t.Errorf("a new lua project should not get %s", p)
		}
	}

	// LuaRocks refuses a rockspec whose file name differs from its (lowercased) package name.
	rs := get("my.cool-app-dev-1.rockspec")
	for _, want := range []string{
		`package = "my.cool-app"`, `version = "dev-1"`, `url = "git+https://github.com/me/my.cool-app.git"`,
		`homepage = "https://github.com/me/my.cool-app"`, `license = "MIT"`, `maintainer = "Jane Doe"`,
		`"lua >= 5.1"`, `["my_cool_app"] = "src/my_cool_app.lua"`, `["My.Cool-App"] = "bin/My.Cool-App.lua"`,
		`type = "busted"`,
	} {
		if !strings.Contains(rs, want) {
			t.Errorf("rockspec lacks %q:\n%s", want, rs)
		}
	}
	if got := get("bin/My.Cool-App.lua"); !strings.HasPrefix(got, "#!/usr/bin/env lua\n") || !strings.Contains(got, `require("my_cool_app")`) {
		t.Errorf("bin script:\n%s", got)
	}
	if !strings.Contains(get("spec/my_cool_app_spec.lua"), `"Hello, Ada!"`) {
		t.Error("the specs do not check the greeting")
	}
	if !strings.Contains(get(".luacheckrc"), `std = "min"`) {
		t.Error(".luacheckrc should keep the code portable (std = \"min\")")
	}

	ci := get(".github/workflows/ci.yml")
	for _, want := range []string{
		"leafo/gh-actions-lua@v13", "leafo/gh-actions-luarocks@v6", `lua: ["5.4", "5.5", "luajit"]`,
		"luacheck src spec bin", "luarocks lint my.cool-app-dev-1.rockspec", "JohnnyMorganz/stylua-action@v5",
		"args: --check src spec bin", "luarocks make --tree lua_modules my.cool-app-dev-1.rockspec",
		"./lua_modules/bin/My.Cool-App CI",
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q", want)
		}
	}
	mk := get("Makefile")
	for _, want := range []string{"ROCKSPEC := my.cool-app-dev-1.rockspec", "SOURCES := src spec bin", "bin/My.Cool-App.lua",
		"$(filter 5.5,$(shell $(LUAROCKS) config lua_version 2>/dev/null)),--dev)", "install --local luacheck $(LUACHECK_DEV)"} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile lacks %q", want)
		}
	}
	gi := get(".gitignore")
	for _, want := range []string{"/lua_modules/", "/.lua/", "/.luarocks/", "*.rock"} {
		if !strings.Contains(gi, want) {
			t.Errorf(".gitignore lacks %q", want)
		}
	}
	for p, f := range m {
		if c := string(f.Content); strings.Contains(c, "<%") || strings.Contains(c, "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

// TestLuaRockspecWithoutRepository: a bare module (forge's default for non-Go projects) gets a marked
// placeholder source URL and no homepage; --license none leaves the license out.
func TestLuaRockspecWithoutRepository(t *testing.T) {
	o := Options{Name: "tool", Type: "lua", License: "none", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	rs := string(paths(files)["tool-dev-1.rockspec"].Content)
	if !strings.Contains(rs, `url = "git+https://example.com/tool.git"`) || !strings.Contains(rs, "TODO") {
		t.Errorf("rockspec without a repository module:\n%s", rs)
	}
	for _, bad := range []string{"homepage", "license"} {
		if strings.Contains(rs, bad) {
			t.Errorf("rockspec should not set %s:\n%s", bad, rs)
		}
	}
}

func TestLuaDescriptionIsEscaped(t *testing.T) {
	o := newOpts(t, "lua")
	o.Description = "Says \"hi\" \\ back\x01" + "2\nnext ]] --"
	o.Author = `O"Brien`
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	rs := string(paths(files)["my-proj-dev-1.rockspec"].Content)
	for _, want := range []string{`summary = "Says \"hi\" \\ back\0012\nnext ]] --",`, `maintainer = "O\"Brien",`} {
		if !strings.Contains(rs, want) {
			t.Errorf("rockspec lacks %s:\n%s", want, rs)
		}
	}
}

func TestLuaString(t *testing.T) {
	for in, want := range map[string]string{
		"":           `""`,
		"plain":      `"plain"`,
		`a"b\c`:      `"a\"b\\c"`,
		"tab\there":  `"tab\there"`,
		"cr\rlf\n":   `"cr\rlf\n"`,
		"\x00" + "1": `"\0001"`, // three digits, so the "1" is not read as part of the escape
		"\x7f":       `"\127"`,
		"héllo ✓":    `"héllo ✓"`,
	} {
		if got := luaString(in); got != want {
			t.Errorf("luaString(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestRepoURL(t *testing.T) {
	for module, want := range map[string]string{
		"github.com/me/tool":   "https://github.com/me/tool",
		"gitlab.com/g/sub/x/":  "https://gitlab.com/g/sub/x",
		"tool":                 "",
		"me/tool":              "",
		"example.com":          "",
		"example.com/":         "",
		"codeberg.org/me/tool": "https://codeberg.org/me/tool",
		// Manifests write the URL unquoted: anything beyond host and path characters is refused.
		"github.com/me/tool\nlicense: x": "",
		"github.com/me/t ool":            "",
		`github.com/me/"tool"`:           "",
		"github.com/me/tool?x=1":         "",
	} {
		if got := (Options{Module: module}).RepoURL(); got != want {
			t.Errorf("RepoURL(%q) = %q, want %q", module, got, want)
		}
	}
}

func TestLuaReservedNames(t *testing.T) {
	for _, name := range []string{"string", "table", "os", "utf8", "jit", "busted", "say", "pl", "lua", "Luacheck", "lua_cliargs", "penlight"} {
		o := Options{Name: name, Type: "lua"}
		if err := o.Normalize(); err != nil {
			t.Fatalf("Normalize(%s): %v", name, err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("CheckNewProject accepted lua project %q", name)
		}
	}
	for _, name := range []string{"tool", "end", "assert", "init", "strings", "My.Cool-App"} {
		o := Options{Name: name, Type: "lua"}
		if err := o.Normalize(); err != nil {
			t.Fatalf("Normalize(%s): %v", name, err)
		}
		if err := o.CheckNewProject(); err != nil {
			t.Errorf("CheckNewProject(%q): %v", name, err)
		}
	}
}

// TestLuaVersionPinsAgree: the template's lint job and Dockerfile use the same Lua (5.4, the newest
// that luacheck 1.2 runs on); a bump has to move both.
func TestLuaVersionPinsAgree(t *testing.T) {
	ci, err := templateFS.ReadFile("templates/lua/.github/workflows/ci.yml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`luaVersion: "(\d+\.\d+)"`).FindSubmatch(ci)
	if m == nil {
		t.Fatal("lua ci.yml has no pinned luaVersion")
	}
	df, err := templateFS.ReadFile("templates/extras/dockerfile/lua/Dockerfile.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"lua" + string(m[1]) + "-dev", "luarocks" + string(m[1]), "luarocks-" + string(m[1]), "apk add --no-cache lua" + string(m[1]) + " &&"} {
		if !strings.Contains(string(df), want) {
			t.Errorf("Dockerfile lacks %q (the CI lint job uses Lua %s)", want, m[1])
		}
	}
}

func TestLuaDockerfileComponent(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "My.Cool-App", Type: "lua"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(o, c)
	if err != nil {
		t.Fatalf("RenderComponent: %v", err)
	}
	m := paths(files)
	df := string(m["Dockerfile"].Content)
	for _, want := range []string{"FROM alpine:3.25 AS build", "--tree /opt/rocks make my.cool-app-dev-1.rockspec", "USER app", `ENTRYPOINT ["/opt/rocks/bin/My.Cool-App"]`} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}
	if !strings.Contains(string(m[".dockerignore"].Content), "**/.env") {
		t.Error(".dockerignore does not exclude .env files")
	}

	// An existing project with only a release rockspec: the Dockerfile builds that one.
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"tool-1.2.0-1.rockspec": "", "bin/tool.lua": ""})
	d, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	o = Options{Name: d.Name, Type: d.Type, LuaRockspec: d.LuaRockspec}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err = RenderComponent(o, c)
	if err != nil {
		t.Fatal(err)
	}
	if df := string(paths(files)["Dockerfile"].Content); !strings.Contains(df, "make tool-1.2.0-1.rockspec") {
		t.Errorf("Dockerfile for a release-only project does not build its rockspec:\n%s", df)
	}
}

func TestLuaDetect(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		wantType string
		wantName string
	}{
		{"rockspec", map[string]string{"tool-dev-1.rockspec": ""}, "lua", "tool"},
		{"dev rockspec beats releases", map[string]string{"tool-1.2.0-1.rockspec": "", "tool-dev-1.rockspec": ""}, "lua", "tool"},
		{"dashed rock and release rockspec", map[string]string{"lua-my-tool-1.2.0-1.rockspec": ""}, "lua", "lua-my-tool"},
		{"name from the dev rockspec", map[string]string{"b-dev-1.rockspec": "", "a-0.1.0-1.rockspec": ""}, "lua", "b"},
		{"command spelling from bin/", map[string]string{"my.cool-app-dev-1.rockspec": "", "bin/My.Cool-App.lua": ""}, "lua", "My.Cool-App"},
		{"unrelated bin script", map[string]string{"tool-dev-1.rockspec": "", "bin/other.lua": ""}, "lua", "tool"},
		{"malformed rockspec name", map[string]string{"tool.rockspec": ""}, "lua", ""},
		{".luacheckrc only", map[string]string{".luacheckrc": "std = \"min\"\n"}, "lua", ""},
		{".busted only", map[string]string{".busted": "return {}\n"}, "lua", ""},
		{"rockspec beats CMakeLists.txt", map[string]string{"tool-dev-1.rockspec": "", "CMakeLists.txt": "project(tool)\n"}, "lua", "tool"},
		{"package.json wins", map[string]string{".luacheckrc": "", "package.json": `{"name":"x"}`}, "node", "x"},
		{"rockspec beats .shellcheckrc", map[string]string{"tool-dev-1.rockspec": "", ".shellcheckrc": ""}, "lua", "tool"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, c.files)
			d, err := Detect(dir)
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}
			if d.Type != c.wantType || d.Name != c.wantName {
				t.Errorf("Detect = (%q, %q), want (%q, %q)", d.Type, d.Name, c.wantType, c.wantName)
			}
		})
	}

	t.Run("a rockspec directory or outside symlink does not count", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "x-dev-1.rockspec"), 0o755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "y-dev-1.rockspec")
		if err := os.WriteFile(outside, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "y-dev-1.rockspec")); err != nil {
			t.Skipf("symlink: %v", err)
		}
		d, err := Detect(dir)
		if err != nil {
			t.Fatalf("Detect: %v", err)
		}
		if d.Type == "lua" {
			t.Error("a directory or an outside symlink named *.rockspec was detected as a lua project")
		}
	})
}

func TestLuaRockspecChoice(t *testing.T) {
	for _, c := range []struct {
		files []string
		want  string
	}{
		{[]string{"tool-dev-1.rockspec"}, "tool-dev-1.rockspec"},
		{[]string{"tool-1.2.0-1.rockspec", "tool-dev-1.rockspec"}, "tool-dev-1.rockspec"},
		{[]string{"tool-0.9.0-1.rockspec", "tool-scm-1.rockspec"}, "tool-scm-1.rockspec"},
		{[]string{"tool-1.9.0-1.rockspec", "tool-1.10.0-1.rockspec"}, "tool-1.10.0-1.rockspec"},
		{[]string{"tool-1.2.0-1.rockspec"}, "tool-1.2.0-1.rockspec"},
		{[]string{"odd.rockspec", "tool-1.0-1.rockspec"}, "tool-1.0-1.rockspec"},
	} {
		dir := t.TempDir()
		files := map[string]string{}
		for _, f := range c.files {
			files[f] = ""
		}
		writeTree(t, dir, files)
		if got := luaRockspec(dir); got != c.want {
			t.Errorf("luaRockspec(%v) = %q, want %q", c.files, got, c.want)
		}
	}
}

// TestLuaRockspecNameIsSafe: a crafted rockspec file name must never reach the Makefile (where even
// `make help` would expand $(shell ...)), neither through detection nor through Options.
func TestLuaRockspecNameIsSafe(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"tool-dev-$(shell touch PWN).rockspec": "", "tool-0.1.0-1.rockspec": ""})
	d, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Type != "lua" || d.LuaRockspec != "tool-0.1.0-1.rockspec" {
		t.Errorf("Detect = (%q, rockspec %q), want lua with tool-0.1.0-1.rockspec", d.Type, d.LuaRockspec)
	}
	for _, bad := range []string{"x-dev-$(shell id).rockspec", "x y-dev-1.rockspec", "x-dev-1.rockspec\nall:", "-x-dev-1.rockspec", "x-dev-1"} {
		o := Options{Name: "tool", Type: "lua", LuaRockspec: bad}
		if err := o.Normalize(); err == nil {
			t.Errorf("Normalize accepted rockspec %q", bad)
		}
	}
}
