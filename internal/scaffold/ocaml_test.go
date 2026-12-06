package scaffold

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// renderOCaml renders a new OCaml project and returns its files by path.
func renderOCaml(t *testing.T, o Options) map[string]File {
	t.Helper()
	o.Type = "ocaml"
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

func TestOCamlTemplate(t *testing.T) {
	m := renderOCaml(t, Options{Name: "My.Cool-App", Module: "github.com/me/my.cool-app", Author: "Jane Doe"})
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		return string(f.Content)
	}
	for _, p := range []string{".ocamlformat", "docs/architecture.md", "lib/my_cool_app.mli", "bin/main.ml"} {
		get(p)
	}
	for _, p := range []string{"Dockerfile", ".dockerignore", "My.Cool-App.opam"} {
		if _, ok := m[p]; ok {
			t.Errorf("a new ocaml project should not get %s", p)
		}
	}

	// opam names allow no '.', and the library is the snake_case name, wrapped as module My_cool_app.
	opam := get("my-cool-app.opam")
	for _, want := range []string{
		"opam-version: \"2.0\"\n", "maintainer: [\"Jane Doe\"]\n", "authors: [\"Jane Doe\"]\n", "license: \"MIT\"\n",
		"homepage: \"https://github.com/me/my.cool-app\"\n", "bug-reports: \"https://github.com/me/my.cool-app/issues\"\n",
		"dev-repo: \"git+https://github.com/me/my.cool-app.git\"\n", `"ocaml" {>= "4.14"}`, `"dune" {>= "3.20"}`,
		`"alcotest" {with-test & >= "1.7"}`, `"@runtest" {with-test}`,
	} {
		if !strings.Contains(opam, want) {
			t.Errorf("opam file lacks %q:\n%s", want, opam)
		}
	}
	if dp := get("dune-project"); !strings.Contains(dp, "(lang dune 3.20)") || !strings.Contains(dp, "(name my-cool-app)") ||
		!strings.Contains(dp, "(enabled_for ocaml)") || strings.Contains(dp, "generate_opam_files") {
		t.Errorf("dune-project:\n%s", dp)
	}
	if lib := get("lib/dune"); !strings.Contains(lib, "(name my_cool_app)") || !strings.Contains(lib, "(public_name my-cool-app)") {
		t.Errorf("lib/dune:\n%s", lib)
	}
	if bin := get("bin/dune"); !strings.Contains(bin, "(public_name my-cool-app)") || !strings.Contains(bin, "(libraries my_cool_app)") {
		t.Errorf("bin/dune:\n%s", bin)
	}
	if td := get("test/dune"); !strings.Contains(td, "(name test_my_cool_app)") || !strings.Contains(td, "(libraries my_cool_app alcotest)") {
		t.Errorf("test/dune:\n%s", td)
	}
	for _, p := range []string{"bin/main.ml", "test/test_my_cool_app.ml"} {
		if !strings.HasPrefix(get(p), "module Lib = My_cool_app\n") {
			t.Errorf("%s does not alias the library module", p)
		}
	}
	if !strings.Contains(get("test/test_my_cool_app.ml"), `check "greets the name" "Hello, Ada!" (Lib.greet "Ada")`) {
		t.Error("the tests do not check the greeting")
	}
	if get(".ocamlformat") != "version = 0.30.0\nprofile = default\n" {
		t.Errorf(".ocamlformat:\n%s", get(".ocamlformat"))
	}

	ci := get(".github/workflows/ci.yml")
	for _, want := range []string{
		"ocaml/setup-ocaml@v3", `ocaml: ["4.14", "5.4", "5.5"]`, "ocaml-compiler: ${{ matrix.ocaml }}",
		"opam install . --deps-only --with-test --yes", "opam exec -- dune build", "opam exec -- dune test",
		"opam exec -- dune exec --display=quiet -- my-cool-app CI", `ocaml-compiler: "5.5"`,
		"ocaml/setup-ocaml/lint-fmt@v3", "ocaml/setup-ocaml/lint-opam@v3",
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q", want)
		}
	}
	mk := get("Makefile")
	for _, want := range []string{
		"$(DUNE) exec --display=quiet -- my-cool-app", "$(OPAM) install . --deps-only --with-test --yes",
		"$(DUNE) build @check", "$(DUNE) build @fmt",
		"$(OPAM) lint", "$(DUNE) test", "$(DUNE) fmt",
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile lacks %q", want)
		}
	}
	gi := get(".gitignore")
	for _, want := range []string{"_build/", "_opam/", "*.install"} {
		if !strings.Contains(gi, want) {
			t.Errorf(".gitignore lacks %q", want)
		}
	}
	if !strings.Contains(get("README.md"), "make run     # dune exec my-cool-app") {
		t.Error("README does not document make run")
	}
	for p, f := range m {
		if c := string(f.Content); strings.Contains(c, "<%") || strings.Contains(c, "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

// TestOCamlOpamWithoutRepository: a bare module gets no links in the opam file; --license none leaves
// the license out.
func TestOCamlOpamWithoutRepository(t *testing.T) {
	m := renderOCaml(t, Options{Name: "tool", License: "none"})
	opam := string(m["tool.opam"].Content)
	for _, bad := range []string{"homepage", "bug-reports", "dev-repo", "license", "\n\n"} {
		if strings.Contains(opam, bad) {
			t.Errorf("opam file should not contain %q:\n%s", bad, opam)
		}
	}
}

func TestOpamString(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`Says "hi" \ back %{x}%`, `"Says \"hi\" \\ back %{x}%"`},
		{"two\nlines\r\n\tand  tabs", `"two lines and tabs"`},
		{"ctl\x01x", `"ctl x"`},
		{"bad \xff byte", "\"bad \uFFFD byte\""},
		{"ünï ☃", `"ünï ☃"`},
		{"  ", `"TODO"`},
		{"", `"TODO"`},
	} {
		if got := opamString(c.in); got != c.want {
			t.Errorf("opamString(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

// TestOCamlDescriptionIsSafe: free text reaches the opam file only as one escaped string per field.
func TestOCamlDescriptionIsSafe(t *testing.T) {
	m := renderOCaml(t, Options{Name: "tool", Description: "x\"\nbuild: [\"rm\" \"-rf\"]\n", Author: "a\"] depends: [\"evil\""})
	opam := string(m["tool.opam"].Content)
	for _, line := range strings.Split(opam, "\n") {
		if strings.HasPrefix(line, "build: [\"rm\"") || strings.HasPrefix(line, "depends: [\"evil\"") {
			t.Errorf("free text started an opam field:\n%s", opam)
		}
	}
	for _, want := range []string{`synopsis: "x\" build: [\"rm\" \"-rf\"]"`, `authors: ["a\"] depends: [\"evil\""]`} {
		if !strings.Contains(opam, want) {
			t.Errorf("opam file lacks %s:\n%s", want, opam)
		}
	}
}

func TestOCamlNames(t *testing.T) {
	for _, c := range []struct{ name, pkg, snake, module string }{
		{"My.Cool-App", "my-cool-app", "my_cool_app", "My_cool_app"},
		{"tool", "tool", "tool", "Tool"},
		{"x_y", "x_y", "x_y", "X_y"},
		{"let", "let", "let", "Let"},
	} {
		o := Options{Name: c.name, Type: "ocaml"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if o.OCamlPackage() != c.pkg || o.Snake != c.snake || o.OCamlModule() != c.module || o.OCamlExe != c.pkg {
			t.Errorf("%s: package %q, library %q, module %q, command %q", c.name, o.OCamlPackage(), o.Snake, o.OCamlModule(), o.OCamlExe)
		}
	}
	if (Options{}).OCamlModule() != "" {
		t.Error("OCamlModule of an empty name")
	}
}

// TestOCamlReservedNames: a library named like a standard library module would hide it (the tests use
// List and String), and a package named like one the switch has cannot be installed next to it.
func TestOCamlReservedNames(t *testing.T) {
	for _, name := range []string{"list", "String", "stdlib", "main", "unix", "alcotest", "dune", "ocaml", "fmt", "Re", "ocamlformat"} {
		o := Options{Name: name, Type: "ocaml"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("%s: accepted", name)
		}
		// Only new projects are refused: forge add in such a folder still works.
		if err := (&Options{Name: name, Type: "ocaml"}).Normalize(); err != nil {
			t.Errorf("%s: Normalize refused it: %v", name, err)
		}
	}
	for _, name := range []string{"lists", "my-list", "tests"} {
		o := Options{Name: name, Type: "ocaml"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestOCamlVersionsAgree: the opam file's OCaml floor is CI's oldest compiler, and the lint job and
// the Dockerfile use CI's newest.
func TestOCamlVersionsAgree(t *testing.T) {
	m := renderOCaml(t, Options{Name: "tool"})
	ci := string(m[".github/workflows/ci.yml"].Content)
	mm := regexp.MustCompile(`ocaml: \["([\d.]+)", "[\d.]+", "([\d.]+)"\]`).FindStringSubmatch(ci)
	if mm == nil {
		t.Fatalf("no OCaml matrix in ci.yml:\n%s", ci)
	}
	oldest, newest := mm[1], mm[2]
	if !strings.Contains(string(m["tool.opam"].Content), `"ocaml" {>= "`+oldest+`"}`) {
		t.Errorf("the opam file's OCaml floor is not CI's oldest compiler %s", oldest)
	}
	if !strings.Contains(ci, `ocaml-compiler: "`+newest+`"`) {
		t.Errorf("the lint job does not use CI's newest compiler %s", newest)
	}
	df, err := templateFS.ReadFile("templates/extras/dockerfile/ocaml/Dockerfile.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(df), "FROM ocaml/opam:debian-13-ocaml-"+newest+" AS build") {
		t.Errorf("the Dockerfile does not build with CI's newest compiler %s", newest)
	}
	for _, p := range []string{"README.md", "docs/architecture.md"} {
		if !strings.Contains(string(m[p].Content), oldest) {
			t.Errorf("%s does not name the oldest supported OCaml %s", p, oldest)
		}
	}
}

func TestOCamlDetect(t *testing.T) {
	for _, c := range []struct {
		name     string
		files    map[string]string
		wantName string
		wantExe  string
	}{
		{"forge's layout", map[string]string{"dune-project": "(lang dune 3.20)\n\n(name tool)\n", "tool.opam": "", "bin/dune": "(executable\n (public_name tool)\n (name main)\n (libraries tool))\n"}, "tool", "tool"},
		{"name from the opam file", map[string]string{"dune-project": "(lang dune 3.0)\n", "widget.opam": "", "bin/dune": "(executable (public_name widget-cli) (name main))\n"}, "widget", "widget-cli"},
		{"quoted project name", map[string]string{"dune-project": "(lang dune 3.0)\n(name \"quoted\")\n"}, "quoted", ""},
		{"package stanza names are not the project name", map[string]string{"dune-project": "(lang dune 3.0)\n(package\n (name inner))\n", "outer.opam": ""}, "outer", ""},
		{"executables stanza", map[string]string{"dune-project": "(lang dune 3.0)\n(name multi)\n", "src/dune": "(executables\n (names a b)\n (public_names first second))\n"}, "multi", "first"},
		{"top-level dune file first", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "dune": "(executable (name m) (public_name root-cmd))\n", "app/dune": "(executable (name m) (public_name app-cmd))\n"}, "t", "root-cmd"},
		{"commented and private executables are skipped", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "; (executable (public_name old))\n(executable\n (name main))\n(executable\n (name tool)\n ; (public_name gone)\n (public_name real))\n"}, "t", "real"},
		{"library only", map[string]string{"dune-project": "(lang dune 3.0)\n(name core)\n", "src/dune": "(library (name core) (public_name core))\n"}, "core", ""},
		{"public library names are not commands", map[string]string{"dune-project": "(lang dune 3.0)\n(name core)\n", "src/dune": "(library\n (name core)\n (public_name core))\n(test (name t))\n"}, "core", ""},
		{"indented stanzas", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "  (library (name l))\n  (executable\n   (name main)\n   (public_name indented))\n"}, "t", "indented"},
		{"quoted public names", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "(executable (name main) (public_name \"widget-cli\"))\n"}, "t", "widget-cli"},
		{"private entries in public_names are skipped", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "(executables (names a b) (public_names - second))\n"}, "t", "second"},
		{"block and datum comments are skipped", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "#| (executable (public_name old)) |#\n#; (executable (name x) (public_name gone))\n(executable (name main) (public_name kept))\n"}, "t", "kept"},
		{"a nested field is not a stanza", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "(rule\n (action\n  (executable (public_name not-a-stanza))))\n"}, "t", ""},
		{"too deep is ignored", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": strings.Repeat("(", 100) + strings.Repeat(")", 100) + "\n(executable (name m) (public_name after))\n"}, "t", ""},
		{"end-of-line strings", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "(rule (with-stdout-to x (echo \"\\| unbalanced \" quote\n  \"\\> and (paren\n)))\n(executable (name main) (public_name after-eol))\n"}, "t", "after-eol"},
		{"unconditional executables win", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "(executable (name a) (public_name win-only) (enabled_if (= %{os_type} Win32)))\n(executable (name b) (public_name everywhere))\n"}, "t", "everywhere"},
		{"a conditional executable when it is the only one", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "(executable (name a) (public_name only) (enabled_if (>= %{ocaml_version} 5.0)))\n"}, "t", "only"},
		{"unsafe executable names are skipped", map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "bin/dune": "(executable (name m) (public_name \"a$(b)\"))\n"}, "t", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, c.files)
			d, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if d.Type != "ocaml" || d.Name != c.wantName || d.OCamlExe != c.wantExe || d.OCamlNoExe != (c.wantExe == "") {
				t.Errorf("Detect = type %q, name %q, exe %q, noExe %v; want ocaml, %q, %q", d.Type, d.Name, d.OCamlExe, d.OCamlNoExe, c.wantName, c.wantExe)
			}
		})
	}
	// dune-project wins over a Gemfile kept for tooling.
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"dune-project": "(lang dune 3.0)\n(name t)\n", "Gemfile": "source \"https://rubygems.org\"\n"})
	if d, err := Detect(dir); err != nil || d.Type != "ocaml" {
		t.Errorf("Detect = %+v, %v; want ocaml", d, err)
	}
}

// TestOCamlDetectedExecutableIsUsed: forge add takes the existing project's command, and a library gets
// no run step and no Dockerfile.
func TestOCamlDetectedExecutableIsUsed(t *testing.T) {
	render := func(t *testing.T, files map[string]string, component string) ([]File, error) {
		t.Helper()
		dir := t.TempDir()
		writeTree(t, dir, files)
		d, err := Detect(dir)
		if err != nil {
			t.Fatal(err)
		}
		o := Options{Name: d.Name, Type: d.Type, OCamlExe: d.OCamlExe, OCamlNoExe: d.OCamlNoExe}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		c, err := LookupComponent(component)
		if err != nil {
			t.Fatal(err)
		}
		return RenderComponent(o, c)
	}
	cli := map[string]string{"dune-project": "(lang dune 3.0)\n(name widget)\n", "bin/dune": "(executable (name main) (public_name widget-cli))\n"}
	for comp, want := range map[string]string{
		"ci":         "dune exec --display=quiet -- widget-cli CI",
		"makefile":   "$(DUNE) exec --display=quiet -- widget-cli",
		"dockerfile": `ENTRYPOINT ["/usr/local/bin/widget-cli"]`,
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
			t.Errorf("%s does not use the detected executable (want %q):\n%s", comp, want, all)
		}
	}

	lib := map[string]string{"dune-project": "(lang dune 3.0)\n(name core)\n", "src/dune": "(library (name core))\n"}
	for _, comp := range []string{"ci", "makefile"} {
		files, err := render(t, lib, comp)
		if err != nil {
			t.Fatalf("%s: %v", comp, err)
		}
		for _, f := range files {
			if c := string(f.Content); strings.Contains(c, "dune exec") || strings.Contains(c, "\nrun:") {
				t.Errorf("%s for a library has a run step:\n%s", f.Path, c)
			}
		}
	}
	if _, err := render(t, lib, "dockerfile"); err == nil {
		t.Error("a Dockerfile was rendered for an OCaml library")
	}
	if err := (&Options{Name: "t", Type: "ocaml", OCamlExe: "a b"}).Normalize(); err == nil {
		t.Error("an executable name with a space was accepted")
	}
}

func TestParseDune(t *testing.T) {
	got := parseDune("(a \"q\\\"x\\065\\n\" ; c\n (b c)) #;(gone) (d)")
	if len(got) != 2 || got[0].list[1].atom != "q\"xA\n" || got[0].list[2].list[1].atom != "c" || got[1].list[0].atom != "d" {
		t.Errorf("parseDune = %+v", got)
	}
	for _, bad := range []string{"(unclosed", "\"open", ")", "(x \"\\999\")"} {
		if got := parseDune(bad); len(got) != 0 {
			t.Errorf("parseDune(%q) = %+v, want nothing", bad, got)
		}
	}
}

// TestOCamlMakefileFormatterVersion: the ocamlformat version comes from .ocamlformat, which forge add
// makefile does not write, so only digits and dots reach the install command; without one it installs
// the latest ocamlformat.
func TestOCamlMakefileFormatterVersion(t *testing.T) {
	m := renderOCaml(t, Options{Name: "tool"})
	mk := string(m["Makefile"].Content)
	for _, want := range []string{
		`sed -n 's/^version *= *\([0-9][0-9.]*\) *$$/\1/p' .ocamlformat`,
		"$(OPAM) install $(if $(OCAMLFORMAT_VERSION),ocamlformat.$(OCAMLFORMAT_VERSION),ocamlformat) --yes",
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile lacks %q", want)
		}
	}
}

func TestOCamlDockerfileComponent(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "My.Cool-App", Type: "ocaml"}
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
		"FROM ocaml/opam:debian-13-ocaml-5.5 AS build", "COPY --chown=opam *.opam dune-project ./",
		"opam install . --deps-only --yes", "dune build --profile release @install",
		"cp -L _build/install/default/bin/my-cool-app /tmp/app", "FROM debian:13-slim", "USER nobody",
		`ENTRYPOINT ["/usr/local/bin/my-cool-app"]`,
	} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}
	di := string(m[".dockerignore"].Content)
	for _, want := range []string{"**/.env", "_build", "_opam"} {
		if !slices.Contains(strings.Split(di, "\n"), want) {
			t.Errorf(".dockerignore lacks %q:\n%s", want, di)
		}
	}
}
