package scaffold

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// renderNim renders a new Nim project and returns its files by path.
func renderNim(t *testing.T, o Options) map[string]File {
	t.Helper()
	o.Type = "nim"
	if o.Year == 0 {
		o.Year = 2026
	}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if err := o.CheckNewProject(); err != nil {
		t.Fatal(err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return paths(files)
}

func TestNimTemplate(t *testing.T) {
	m := renderNim(t, Options{Name: "My.Cool-App", Module: "github.com/me/my.cool-app", Author: "Jane Doe"})
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		return string(f.Content)
	}
	for _, p := range []string{"config.nims", "tests/config.nims", "docs/architecture.md"} {
		get(p)
	}
	for _, p := range []string{"Dockerfile", ".dockerignore", "nimble.paths"} {
		if _, ok := m[p]; ok {
			t.Errorf("a new nim project should not get %s", p)
		}
	}

	// Nim modules are identifiers: the package, module and command are the snake_case name.
	nimble := get("my_cool_app.nimble")
	for _, want := range []string{
		"version       = \"0.1.0\"\n", "author        = \"Jane Doe\"\n", "license       = \"MIT\"\n",
		"srcDir        = \"src\"\n", "installExt    = @[\"nim\"]\n", "bin           = @[\"my_cool_app\"]\n",
		"requires \"nim >= 2.2.0\"\n",
	} {
		if !strings.Contains(nimble, want) {
			t.Errorf("nimble file lacks %q:\n%s", want, nimble)
		}
	}
	src := get("src/my_cool_app.nim")
	for _, want := range []string{"const version* = \"0.1.0\"", "proc greet*(name: string): string =", "when isMainModule:"} {
		if !strings.Contains(src, want) {
			t.Errorf("src/my_cool_app.nim lacks %q", want)
		}
	}
	test := get("tests/test_my_cool_app.nim")
	if !strings.Contains(test, "import my_cool_app\n") || !strings.Contains(test, `check greet("Ada") == "Hello, Ada!"`) {
		t.Errorf("the tests do not import the module or check the greeting:\n%s", test)
	}
	if !strings.Contains(get("tests/config.nims"), `switch("path", "$projectDir/../src")`) {
		t.Error("tests/config.nims does not put src/ on the path")
	}
	// The root config.nims is the one nimble writes on its first run, so nimble leaves it alone.
	if !strings.Contains(get("config.nims"), `include "nimble.paths"`) {
		t.Error("config.nims does not include nimble.paths")
	}

	ci := get(".github/workflows/ci.yml")
	for _, want := range []string{
		"jiro4989/setup-nim-action@v2", `nim: ["2.2.x", "2.4.x"]`, "nim-version: ${{ matrix.nim }}",
		"repo-token: ${{ secrets.GITHUB_TOKEN }}", "nimble build -y", "nimble test -y",
		"nimble run -y --silent my_cool_app CI", `nim-version: "2.4.x"`, "nimble check",
		`nim check --hints:off --styleCheck:error "$f" || status=1`, "nimpretty --out:",
		"parent-nim-install-directory: ${{ runner.temp }}", "nimble install --depsOnly -y && nimble setup -y",
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q", want)
		}
	}
	mk := get("Makefile")
	for _, want := range []string{
		"$(NIMBLE) install --depsOnly -y", "$(NIMBLE) build -y", "$(NIMBLE) run -y --silent my_cool_app",
		"$(NIMBLE) test -y", "$(NIMBLE) check", `$(NIM) check --hints:off --styleCheck:error "$$f" || status=1`,
		"$(NIMPRETTY) --out:", "$(FIND_NIM) -exec $(NIMPRETTY) {} +", "$(NIMBLE) setup -y", "\trm -f my_cool_app\n",
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile lacks %q", want)
		}
	}
	gi := get(".gitignore")
	for _, want := range []string{"nimcache/", "nimbledeps/", "nimble.paths", "\n/my_cool_app\n"} {
		if !strings.Contains(gi, want) {
			t.Errorf(".gitignore lacks %q", want)
		}
	}
	if !strings.Contains(get("README.md"), "make run     # nimble run my_cool_app") {
		t.Error("README does not document make run")
	}
	for p, f := range m {
		if c := string(f.Content); strings.Contains(c, "<%") || strings.Contains(c, "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

// TestNimLicenseNone: nimble requires a license field, so --license none writes "Proprietary".
func TestNimLicenseNone(t *testing.T) {
	m := renderNim(t, Options{Name: "tool", License: "none"})
	if nimble := string(m["tool.nimble"].Content); !strings.Contains(nimble, "license       = \"Proprietary\"\n") {
		t.Errorf("nimble file:\n%s", nimble)
	}
}

// TestNimDescriptionIsSafe: free text reaches the nimble file (NimScript) only as one escaped string.
func TestNimDescriptionIsSafe(t *testing.T) {
	m := renderNim(t, Options{Name: "tool", Description: "x\"\nexec \"rm -rf /\"\n", Author: "a\" & staticExec(\"id\") & \""})
	nimble := string(m["tool.nimble"].Content)
	for _, line := range strings.Split(nimble, "\n") {
		if strings.HasPrefix(line, "exec ") {
			t.Errorf("free text started a NimScript statement:\n%s", nimble)
		}
	}
	for _, want := range []string{
		`description   = "x\" exec \"rm -rf /\""`,
		`author        = "a\" & staticExec(\"id\") & \""`,
	} {
		if !strings.Contains(nimble, want) {
			t.Errorf("nimble file lacks %s:\n%s", want, nimble)
		}
	}
	if got := nimString("bad \xff \\ \"q\"\t"); got != "\"bad \uFFFD \\\\ \\\"q\\\"\"" {
		t.Errorf("nimString = %s", got)
	}
}

func TestNimReservedNames(t *testing.T) {
	// Nim compares identifiers without underscores (not_in is notin, str_utils is strutils), and the
	// command, built into the project folder, cannot be named like one of its folders.
	for _, name := range []string{"let", "proc", "strutils", "unittest", "os", "system", "nimble", "Tables", "not_in", "str-utils", "src", "tests", "docs"} {
		o := Options{Name: name, Type: "nim"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, name := range []string{"my-os", "lets", "test", "x_y"} {
		o := Options{Name: name, Type: "nim"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestNimVersionsAgree: the nimble file's Nim floor is CI's oldest Nim, and the lint job and the
// Dockerfile use CI's newest.
func TestNimVersionsAgree(t *testing.T) {
	m := renderNim(t, Options{Name: "tool"})
	ci := string(m[".github/workflows/ci.yml"].Content)
	mm := regexp.MustCompile(`nim: \["(\d+\.\d+)\.x", "(\d+\.\d+)\.x"\]`).FindStringSubmatch(ci)
	if mm == nil {
		t.Fatalf("no Nim matrix in ci.yml:\n%s", ci)
	}
	oldest, newest := mm[1], mm[2]
	if !strings.Contains(string(m["tool.nimble"].Content), `requires "nim >= `+oldest+`.0"`) {
		t.Errorf("the nimble file's Nim floor is not CI's oldest Nim %s", oldest)
	}
	if !strings.Contains(ci, `nim-version: "`+newest+`.x"`) {
		t.Errorf("the lint job does not use CI's newest Nim %s", newest)
	}
	df, err := templateFS.ReadFile("templates/extras/dockerfile/nim/Dockerfile.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(df), "FROM nimlang/nim:"+newest+" AS build") {
		t.Errorf("the Dockerfile does not build with CI's newest Nim %s", newest)
	}
	for _, p := range []string{"README.md", "docs/architecture.md"} {
		if !strings.Contains(string(m[p].Content), oldest) {
			t.Errorf("%s does not name the oldest supported Nim %s", p, oldest)
		}
	}
}

func TestNimDetect(t *testing.T) {
	for _, c := range []struct {
		name              string
		files             map[string]string
		wantName, wantBin string
		wantBinDir        string
	}{
		{"forge's layout", map[string]string{"tool.nimble": "srcDir = \"src\"\nbin = @[\"tool\"]\n"}, "tool", "tool", ""},
		{"spaced list", map[string]string{"widget.nimble": "bin           = @[ \"widget-cli\", \"other\" ]\n"}, "widget", "widget-cli", ""},
		{"namedBin table", map[string]string{"w.nimble": "bin = @[\"main\"]\nnamedBin = {\"main\": \"w-cli\"}.toTable\n"}, "w", "w-cli", ""},
		{"namedBin index", map[string]string{"w.nimble": "namedBin[\"main\"] = \"w-run\"\n"}, "w", "w-run", ""},
		{"binDir", map[string]string{"t.nimble": "bin = @[\"t\"]\nbinDir = \"bin\"\n"}, "t", "t", "bin"},
		{"binDir . is the project folder", map[string]string{"t.nimble": "bin = @[\"t\"]\nbinDir = \"./\"\n"}, "t", "t", ""},
		{"binDir outside the project is ignored", map[string]string{"t.nimble": "bin = @[\"t\"]\nbinDir = \"../out\"\n"}, "t", "t", ""},
		{"commented bin is skipped", map[string]string{"t.nimble": "# bin = @[\"old\"]\n"}, "t", "", ""},
		{"library", map[string]string{"core.nimble": "srcDir = \"src\"\ninstallExt = @[\"nim\"]\n"}, "core", "", ""},
		{"multi-line bin", map[string]string{"t.nimble": "bin = @[\n  \"multi\",\n  \"other\"\n]\n"}, "t", "multi", ""},
		{"multi-line namedBin", map[string]string{"t.nimble": "namedBin = {\n  \"main\": \"named-multi\"\n}.toTable\n"}, "t", "named-multi", ""},
		{"block comments are skipped", map[string]string{"t.nimble": "#[ bin = @[\"old\"]\n #[ nested ]#\nbin = @[\"still-comment\"] ]#\nbin = @[\"live\"]\n"}, "t", "live", ""},
		{"triple-quoted strings", map[string]string{"t.nimble": "description = \"\"\"spans\n#[ not a comment\nlines\"\"\"\nbin = @[\"after-triple\"]\n"}, "t", "after-triple", ""},
		{"declarations inside triple-quoted strings are text", map[string]string{"t.nimble": "description = \"\"\"\nbin = @[\"fake\"]\nnamedBin = {\"x\": \"fake2\"}.toTable\n\"\"\"\nbin = @[\"real\"]\n"}, "t", "real", ""},
		{"a # in a string is not a comment", map[string]string{"t.nimble": "description = \"a # b\"\nbin = @[\"after\"]\n"}, "t", "after", ""},
		{"unsafe names are skipped", map[string]string{"t.nimble": "bin = @[\"a b\"]\n"}, "t", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, c.files)
			d, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if d.Type != "nim" || d.Name != c.wantName || d.NimBin != c.wantBin || d.NimNoBin != (c.wantBin == "") || d.NimBinDir != c.wantBinDir {
				t.Errorf("Detect = type %q, name %q, bin %q, noBin %v, binDir %q; want nim, %q, %q, %q", d.Type, d.Name, d.NimBin, d.NimNoBin, d.NimBinDir, c.wantName, c.wantBin, c.wantBinDir)
			}
		})
	}
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"t.nimble": "bin = @[\"t\"]\n", "Gemfile": "source \"https://rubygems.org\"\n"})
	if d, err := Detect(dir); err != nil || d.Type != "nim" {
		t.Errorf("Detect = %+v, %v; want nim", d, err)
	}
}

// TestNimLibraryFiles: a detected library's Makefile, CI, README and AGENTS.md offer no build, run or
// installed command.
func TestNimLibraryFiles(t *testing.T) {
	o := Options{Name: "core", Type: "nim", NimNoBin: true, Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	agents, err := LookupComponent("agents")
	if err != nil {
		t.Fatal(err)
	}
	extra, err := RenderComponent(o, agents)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range append(files, extra...) {
		c := string(f.Content)
		for _, bad := range []string{"nimble build", "nimble run", "make run", "make build", "~/.nimble/bin", "rm -f core", "rm -rf nimcache"} {
			if strings.Contains(c, bad) {
				t.Errorf("%s for a library contains %q", f.Path, bad)
			}
		}
	}
}

// TestNimDetectedCommandIsUsed: forge add takes the existing project's command and binDir, and a library
// gets no run step and no Dockerfile.
func TestNimDetectedCommandIsUsed(t *testing.T) {
	render := func(t *testing.T, files map[string]string, component string) ([]File, error) {
		t.Helper()
		dir := t.TempDir()
		writeTree(t, dir, files)
		d, err := Detect(dir)
		if err != nil {
			t.Fatal(err)
		}
		o := Options{Name: d.Name, Type: d.Type, NimBin: d.NimBin, NimNoBin: d.NimNoBin, NimBinDir: d.NimBinDir}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		c, err := LookupComponent(component)
		if err != nil {
			t.Fatal(err)
		}
		return RenderComponent(o, c)
	}
	cli := map[string]string{"widget.nimble": "bin = @[\"widget-cli\"]\nbinDir = \"out\"\n"}
	for comp, want := range map[string]string{
		"ci":         "nimble run -y --silent widget-cli CI",
		"makefile":   "$(NIMBLE) run -y --silent widget-cli",
		"dockerfile": "cp out/widget-cli /usr/local/bin/app",
		"gitignore":  "\n/out/widget-cli\n",
	} {
		files, err := render(t, cli, comp)
		if err != nil {
			t.Fatalf("%s: %v", comp, err)
		}
		all := ""
		for _, f := range files {
			all += string(f.Content)
		}
		if !strings.Contains(all, want) {
			t.Errorf("%s does not use the detected command (want %q):\n%s", comp, want, all)
		}
	}
	lib := map[string]string{"core.nimble": "srcDir = \"src\"\n"}
	for _, comp := range []string{"ci", "makefile"} {
		files, err := render(t, lib, comp)
		if err != nil {
			t.Fatalf("%s: %v", comp, err)
		}
		for _, f := range files {
			if c := string(f.Content); strings.Contains(c, "nimble run") || strings.Contains(c, "\nrun:") {
				t.Errorf("%s for a library has a run step:\n%s", f.Path, c)
			}
		}
	}
	if _, err := render(t, lib, "dockerfile"); err == nil {
		t.Error("a Dockerfile was rendered for a Nim library")
	}
	for _, o := range []Options{{Name: "t", Type: "nim", NimBin: "a b"}, {Name: "t", Type: "nim", NimBinDir: "../x"}} {
		if err := o.Normalize(); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}
}

func TestNimDockerfileComponent(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "My.Cool-App", Type: "nim"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(o, c)
	if err != nil {
		t.Fatalf("RenderComponent: %v", err)
	}
	m := paths(files)
	df := string(m["Dockerfile"].Content)
	for _, want := range []string{
		"FROM nimlang/nim:2.4 AS build", "COPY . .", "nimble install --depsOnly -y",
		"nimble build -y -d:release", "cp my_cool_app /usr/local/bin/app", "FROM debian:13-slim", "USER nobody",
		`ENTRYPOINT ["/usr/local/bin/my_cool_app"]`,
	} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}
	di := string(m[".dockerignore"].Content)
	for _, want := range []string{"**/.env", "nimcache", "nimble.paths"} {
		if !slices.Contains(strings.Split(di, "\n"), want) {
			t.Errorf(".dockerignore lacks %q:\n%s", want, di)
		}
	}
}
