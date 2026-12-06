package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestHaskellTemplate(t *testing.T) {
	o := Options{Name: "My.Cool-App", Module: "github.com/me/my.cool-app", Type: "haskell", Author: "Jane Doe", Year: 2026}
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
	m := paths(files)
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s (have %v)", p, files)
		}
		return string(f.Content)
	}

	for _, p := range []string{"cabal.project", ".hlint.yaml", "docs/architecture.md", "app/Main.hs"} {
		get(p)
	}
	for _, p := range []string{"Dockerfile", ".dockerignore", "My.Cool-App.cabal"} {
		if _, ok := m[p]; ok {
			t.Errorf("a new haskell project should not get %s", p)
		}
	}

	// Cabal package and executable names allow only letters, digits and single hyphens.
	cabal := get("My-Cool-App.cabal")
	for _, want := range []string{
		"cabal-version:      3.0\n", "name:               My-Cool-App\n", "version:            0.1.0\n",
		"homepage:           https://github.com/me/my.cool-app\n", "license:            MIT\n", "license-file:       LICENSE\n",
		"author:             Jane Doe\n", "maintainer:         Jane Doe\n", "location: https://github.com/me/my.cool-app\n",
		"exposed-modules:  MyCoolApp\n", "executable My-Cool-App\n", "test-suite My-Cool-App-test\n",
		"hspec  >=2.11 && <3", "-Wunused-packages", "tested-with:        GHC ==9.10 || ==9.12 || ==9.14\n",
	} {
		if !strings.Contains(cabal, want) {
			t.Errorf("cabal file lacks %q:\n%s", want, cabal)
		}
	}
	if !strings.Contains(get("src/MyCoolApp.hs"), "module MyCoolApp (greet, version) where") {
		t.Error("library module is not MyCoolApp")
	}
	for _, p := range []string{"app/Main.hs", "test/Main.hs"} {
		if !strings.Contains(get(p), "import MyCoolApp (greet") {
			t.Errorf("%s does not import the library module", p)
		}
	}
	if !strings.Contains(get("test/Main.hs"), `greet "Ada" `+"`shouldBe`"+` "Hello, Ada!"`) {
		t.Error("the tests do not check the greeting")
	}

	ci := get(".github/workflows/ci.yml")
	for _, want := range []string{
		"haskell-actions/setup@v2", `ghc: ["9.10", "9.12", "9.14"]`, "ghc-version: ${{ matrix.ghc }}",
		"actions/cache@v6", "path: ${{ steps.setup.outputs.cabal-store }}", "cabal test all --test-show-details=direct",
		"cabal run -v0 exe:My-Cool-App -- CI", "cabal check", "haskell-actions/hlint-setup@v2", `version: "3.10"`,
		"haskell-actions/hlint-run@v2", "fail-on: suggestion", "haskell-actions/run-ormolu@v21", `version: "0.9.0.0"`,
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q", want)
		}
	}
	mk := get("Makefile")
	for _, want := range []string{"$(CABAL) run -v0 exe:My-Cool-App", "$(HLINT) $(HS_DIRS)", "HS_DIRS = $(or $(wildcard src app test),.)", "$(FIND_HS) -exec $(ORMOLU) --mode check {} +", "$(CABAL) check"} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile lacks %q", want)
		}
	}
	gi := get(".gitignore")
	for _, want := range []string{"dist-newstyle/", ".stack-work/", "cabal.project.local*"} {
		if !strings.Contains(gi, want) {
			t.Errorf(".gitignore lacks %q", want)
		}
	}
	if !strings.Contains(get("README.md"), "make run     # cabal run My-Cool-App") {
		t.Error("README does not document make run")
	}
	for p, f := range m {
		if c := string(f.Content); strings.Contains(c, "<%") || strings.Contains(c, "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

// TestHaskellCabalWithoutRepository: a bare module (forge's default for non-Go projects) gets no homepage
// or source-repository; --license none leaves the license fields out.
func TestHaskellCabalWithoutRepository(t *testing.T) {
	o := Options{Name: "tool", Type: "haskell", License: "none", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	cabal := string(paths(files)["tool.cabal"].Content)
	for _, bad := range []string{"homepage", "bug-reports", "source-repository", "license", "\n\n\n"} {
		if strings.Contains(cabal, bad) {
			t.Errorf("cabal file should not contain %q:\n%s", bad, cabal)
		}
	}
}

func TestCabalText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`Says "hi" \ back -- } x`, `Says "hi" \ back -- } x`},
		{"two\nlines\r\n\tand  tabs", "two lines and tabs"},
		{"ctl\x01x", "ctl x"},
		{"{ braced } text", "braced } text"},
		{" { {x", "x"},
		{"bad \xff byte", "bad \uFFFD byte"},
		{"ünï ☃", "ünï ☃"},
		{"  ", "TODO"},
		{"{", "TODO"},
	} {
		if got := cabalText(c.in); got != c.want {
			t.Errorf("cabalText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestHaskellDescriptionIsSafe(t *testing.T) {
	o := newOpts(t, "haskell")
	o.Description = "{line one\nline two\x01"
	o.Author = "O\"Brien\n{x}"
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	cabal := string(paths(files)["my-proj.cabal"].Content)
	for _, want := range []string{"synopsis:           line one line two\n", "description:        line one line two\n  .\n", "author:             O\"Brien {x}\n"} {
		if !strings.Contains(cabal, want) {
			t.Errorf("cabal file lacks %q:\n%s", want, cabal)
		}
	}
}

func TestHaskellNames(t *testing.T) {
	for _, c := range []struct{ name, pkg, module string }{
		{"My.Cool-App", "My-Cool-App", "MyCoolApp"},
		{"my_tool", "my-tool", "MyTool"},
		{"a..b__c--d", "a-b-c-d", "ABCD"},
		{"x2y", "x2y", "X2y"},
	} {
		o := Options{Name: c.name, Type: "haskell"}
		if err := o.Normalize(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := o.HaskellPackage(); got != c.pkg {
			t.Errorf("HaskellPackage(%q) = %q, want %q", c.name, got, c.pkg)
		}
		if o.Pascal != c.module {
			t.Errorf("module for %q = %q, want %q", c.name, o.Pascal, c.module)
		}
	}
}

// TestHaskellReservedNames: a package part without a letter, a module base exports at the top level (or
// Main), and a package GHC or hspec uses are refused on create; ordinary words, keywords included, are not.
func TestHaskellReservedNames(t *testing.T) {
	for _, name := range []string{"tool-2", "v1.2", "app_3", "prelude", "Foreign", "main", "hspec", "HSpec", "text", "base", "QuickCheck", "ghc-prim"} {
		o := Options{Name: name, Type: "haskell"}
		if err := o.Normalize(); err != nil {
			t.Fatalf("Normalize(%q) should pass (only creating refuses it): %v", name, err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("CheckNewProject accepted the haskell name %q", name)
		}
	}
	for _, name := range []string{"end", "where", "test", "spec", "data", "tool2", "hspec-extra"} {
		o := Options{Name: name, Type: "haskell"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err != nil {
			t.Errorf("CheckNewProject refused %q: %v", name, err)
		}
	}
	// The reserved names only apply to Haskell.
	o := Options{Name: "tool-2", Type: "go-cli"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if err := o.CheckNewProject(); err != nil {
		t.Errorf("go-cli refused tool-2: %v", err)
	}
}

// TestHaskellGHCVersionsAgree: the Dockerfile builds with a GHC the CI matrix tests, and the cabal file's
// tested-with lists exactly the CI matrix.
func TestHaskellGHCVersionsAgree(t *testing.T) {
	ci, err := templateFS.ReadFile("templates/haskell/.github/workflows/ci.yml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	mm := regexp.MustCompile(`ghc: \[([^\]]+)\]`).FindSubmatch(ci)
	if mm == nil {
		t.Fatal("haskell ci.yml has no ghc matrix")
	}
	matrix := versionTokenRe.FindAllString(string(mm[1]), -1)
	cabal, err := templateFS.ReadFile("templates/haskell/__hspkg__.cabal.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if want := "tested-with:        GHC ==" + strings.Join(matrix, " || =="); !strings.Contains(string(cabal), want+"\n") {
		t.Errorf("cabal tested-with does not match the CI matrix %v (want %q)", matrix, want)
	}
	df, err := templateFS.ReadFile("templates/extras/dockerfile/haskell/Dockerfile.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	dm := regexp.MustCompile(`FROM haskell:(\d+\.\d+)-`).FindSubmatch(df)
	if dm == nil {
		t.Fatal("haskell Dockerfile has no FROM haskell:<ver>- line")
	}
	found := false
	for _, v := range matrix {
		found = found || v == string(dm[1])
	}
	if !found {
		t.Errorf("Dockerfile GHC %s is not in the CI matrix %v", dm[1], matrix)
	}
}

// TestHaskellExecutableDetect: the executable is read from the cabal files separately from the package
// name (also one folder down, for a cabal.project with packages in subfolders); a library has none.
func TestHaskellExecutableDetect(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		wantExe string
		noExe   bool
	}{
		{"same as the package", map[string]string{"t.cabal": "name: t\nexecutable t\n  main-is: Main.hs\n"}, "t", false},
		{"named differently", map[string]string{"t.cabal": "name: widget\nlibrary\nExecutable widget-cli\n  main-is: Main.hs\n"}, "widget-cli", false},
		{"first executable", map[string]string{"t.cabal": "name: t\nexecutable b\nexecutable a\n"}, "b", false},
		{"library only", map[string]string{"t.cabal": "name: t\nlibrary\n  exposed-modules: T\n"}, "", true},
		{"packages in subfolders", map[string]string{"cabal.project": "packages: */*.cabal\n", "core/core.cabal": "name: core\nlibrary\n", "cli/cli.cabal": "name: cli\nexecutable tool\n"}, "tool", false},
		{"cabal.project without packages", map[string]string{"cabal.project": "packages: .\n"}, "", false},
		{"an indented executable line is not a section", map[string]string{"t.cabal": "name: t\n  executable x\n"}, "", true},
		{"an unsafe executable name is ignored", map[string]string{"t.cabal": "name: t\nexecutable a--b\n"}, "", true},
		{"explicit section brace", map[string]string{"t.cabal": "name: t\nexecutable tool {\n  main-is: Main.hs\n}\n"}, "tool", false},
		{"every top-level package counts", map[string]string{"a.cabal": "name: a\nlibrary\n", "b.cabal": "name: b\nexecutable bee\n"}, "bee", false},
		{"only the packages cabal.project lists", map[string]string{
			"cabal.project":       "packages: app\n",
			"aaa-example/x.cabal": "name: x\nexecutable demo\n",
			"app/tool.cabal":      "name: tool\nexecutable tool\n",
		}, "tool", false},
		{"a multi-line packages field in order", map[string]string{
			"cabal.project":  "-- local packages\npackages:\n  lib/\n  ./cli/cli.cabal,\n  https://example.com/x.tar.gz\nwith-compiler: ghc\n",
			"lib/lib.cabal":  "name: lib\nlibrary\n",
			"cli/cli.cabal":  "name: cli\nexecutable c1\n",
			"zzz/zzz.cabal":  "name: zzz\nexecutable z\n",
			"cli/extra.text": "",
		}, "c1", false},
		{"paths outside the project are ignored", map[string]string{"cabal.project": "packages: ../other ./lib\n", "lib/lib.cabal": "name: lib\nlibrary\n"}, "", true},
		{"optional-packages count", map[string]string{"cabal.project": "packages: lib\noptional-packages: tools/*\n", "lib/lib.cabal": "name: lib\nlibrary\n", "tools/t/t.cabal": "name: t\nexecutable tee\n"}, "tee", false},
		{"optional globs without matches", map[string]string{"cabal.project": "packages: lib\noptional-packages: vendor/*/\n", "lib/lib.cabal": "name: lib\nlibrary\n"}, "", true},
		{"brace globs", map[string]string{"cabal.project": "packages: {core,cli}/*.cabal, extra\n", "core/core.cabal": "name: core\nlibrary\n", "cli/cli.cabal": "name: cli\nexecutable brace\n"}, "brace", false},
		{"quoted entries", map[string]string{"cabal.project": "packages: \"cli\"\n", "cli/cli.cabal": "name: cli\nexecutable quoted\n"}, "quoted", false},
		{"dot-prefixed package folders", map[string]string{"cabal.project": "packages: .packages/core\n", ".packages/core/core.cabal": "name: core\nexecutable dotted\n"}, "dotted", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, c.files)
			d, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if d.Type != "haskell" || d.HaskellExe != c.wantExe || d.HaskellNoExe != c.noExe {
				t.Errorf("Detect = (%q, exe %q, noExe %v), want (haskell, %q, %v)", d.Type, d.HaskellExe, d.HaskellNoExe, c.wantExe, c.noExe)
			}
		})
	}
}

// TestHaskellPackageDirs: the name falls back to the first listed package, the package directories are
// recorded, and CI and the Makefile run cabal check in each (cabal check reads its working directory).
func TestHaskellPackageDirs(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"cabal.project":   "packages: cli core\n",
		"cli/cli.cabal":   "name: my-cli\nexecutable tool\n",
		"core/core.cabal": "name: core\nlibrary\n",
	})
	d, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "my-cli" || !slices.Equal(d.HaskellPackageDirs, []string{"cli", "core"}) {
		t.Fatalf("Detect = name %q, dirs %v", d.Name, d.HaskellPackageDirs)
	}
	o := Options{Name: d.Name, Type: d.Type, HaskellExe: d.HaskellExe, HaskellPackageDirs: d.HaskellPackageDirs}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	for comp, wants := range map[string][]string{
		"ci":       {"      - run: cabal check\n        working-directory: \"cli\"\n", "      - run: cabal check\n        working-directory: \"core\"\n", `path: '["cli/", "core/"]'`},
		"makefile": {"\tcd cli && $(CABAL) check\n", "\tcd core && $(CABAL) check\n", "HS_DIRS = cli core\n"},
	} {
		c, err := LookupComponent(comp)
		if err != nil {
			t.Fatal(err)
		}
		files, err := RenderComponent(o, c)
		if err != nil {
			t.Fatal(err)
		}
		all := ""
		for _, f := range files {
			all += string(f.Content)
		}
		for _, w := range wants {
			if !strings.Contains(all, w) {
				t.Errorf("%s lacks %q:\n%s", comp, w, all)
			}
		}
		if strings.Contains(all, "\t$(CABAL) check\n") || strings.Contains(all, "      - run: cabal check\n      -") {
			t.Errorf("%s still runs cabal check at the top level:\n%s", comp, all)
		}
	}

	// A single top-level package keeps the plain step.
	o = Options{Name: "t", Type: "haskell", HaskellPackageDirs: []string{"."}}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if o.HaskellCheckDirs() != nil {
		t.Errorf("HaskellCheckDirs for a top-level package = %v", o.HaskellCheckDirs())
	}
	o = Options{Name: "t", Type: "haskell", HaskellPackageDirs: []string{"a b"}}
	if err := o.Normalize(); err == nil {
		t.Error("Normalize accepted a package directory with a space")
	}
}

// TestCabalPackageSearchIsBounded: a crafted cabal.project cannot make the package search unbounded.
func TestCabalPackageSearchIsBounded(t *testing.T) {
	if got := len(expandBraces("{a,b,c,d,e,f}/{a,b,c,d,e,f}/{a,b,c,d,e,f}")); got != maxCabalBraceAlts {
		t.Errorf("expandBraces kept %d alternatives, want the cap %d", got, maxCabalBraceAlts)
	}
	if got := expandBraces("{a,b}{a,b}{a,b}{a,b}{a,b}"); got != nil {
		t.Errorf("expandBraces expanded %d groups (> maxCabalBraces): %v", 5, got)
	}
	if got := expandBraces("{core,cli}/*.cabal"); !slices.Equal(got, []string{"core/*.cabal", "cli/*.cabal"}) {
		t.Errorf("expandBraces = %v", got)
	}
	dir := t.TempDir()
	files := map[string]string{"cabal.project": "packages: " + strings.Repeat("p ", 500) + "a/b/c/d/e\n"}
	for i := range 100 {
		files[fmt.Sprintf("p%03d.cabal", i)] = "name: x\nlibrary\n"
	}
	writeTree(t, dir, files)
	if got := cabalProjectEntries(dir); len(got) != maxCabalEntries {
		t.Errorf("read %d entries, want the cap %d", len(got), maxCabalEntries)
	}
	writeTree(t, dir, map[string]string{"cabal.project": "packages: *.cabal a/b/c/d/e/*.cabal\n"})
	if got := cabalPackageFiles(dir); len(got) != maxCabalPackages {
		t.Errorf("kept %d package files, want the cap %d", len(got), maxCabalPackages)
	}
}

// TestHaskellDockerfileKeepsDocs: a package may live under docs/, so the Docker build context keeps it.
func TestHaskellDockerfileKeepsDocs(t *testing.T) {
	b, err := templateFS.ReadFile("templates/extras/dockerfile/haskell/.dockerignore")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if line == "docs" || line == "docs/" {
			t.Errorf(".dockerignore excludes %q, where a listed package may live", line)
		}
	}
}

// TestHaskellDetectedExecutableIsUsed: forge add renders the detected executable into CI, the Makefile and
// the Dockerfile; a library gets no run step and no Dockerfile.
func TestHaskellDetectedExecutableIsUsed(t *testing.T) {
	render := func(t *testing.T, files map[string]string, component string) ([]File, error) {
		t.Helper()
		dir := t.TempDir()
		writeTree(t, dir, files)
		d, err := Detect(dir)
		if err != nil {
			t.Fatal(err)
		}
		o := Options{Name: d.Name, Type: d.Type, HaskellExe: d.HaskellExe, HaskellNoExe: d.HaskellNoExe}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		c, err := LookupComponent(component)
		if err != nil {
			t.Fatal(err)
		}
		return RenderComponent(o, c)
	}
	cli := map[string]string{"widget.cabal": "name: widget\nexecutable widget-cli\n"}
	for comp, want := range map[string]string{
		"ci":         "cabal run -v0 exe:widget-cli -- CI",
		"makefile":   "$(CABAL) run -v0 exe:widget-cli",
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
		if !strings.Contains(all, want) || regexp.MustCompile(`exe:widget\b[^-]`).MatchString(all) {
			t.Errorf("%s does not use the detected executable (want %q):\n%s", comp, want, all)
		}
	}

	lib := map[string]string{"core.cabal": "name: core\nlibrary\n"}
	for _, comp := range []string{"ci", "makefile"} {
		files, err := render(t, lib, comp)
		if err != nil {
			t.Fatalf("%s: %v", comp, err)
		}
		for _, f := range files {
			if c := string(f.Content); strings.Contains(c, "cabal run") || strings.Contains(c, "\nrun:") {
				t.Errorf("%s for a library has a run step:\n%s", f.Path, c)
			}
		}
	}
	if _, err := render(t, lib, "dockerfile"); err == nil {
		t.Error("a Dockerfile was rendered for a Haskell library")
	}
}

// TestHaskellLicenseNone: cabal check fails without a license, so --license none leaves it out of make
// lint and CI (the cabal file has no license fields).
func TestHaskellLicenseNone(t *testing.T) {
	render := func(license string) map[string]File {
		t.Helper()
		o := Options{Name: "tool", Type: "haskell", License: license, Year: 2026}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		files, err := Render(o)
		if err != nil {
			t.Fatal(err)
		}
		return paths(files)
	}
	m := render("none")
	if strings.Contains(string(m["Makefile"].Content), "$(CABAL) check") || strings.Contains(string(m[".github/workflows/ci.yml"].Content), "cabal check") {
		t.Error("a project without a license runs cabal check")
	}
	if !strings.Contains(string(render("MIT")["Makefile"].Content), "$(CABAL) check") {
		t.Error("a licensed project's make lint does not run cabal check")
	}
}

func TestHaskellDockerfileComponent(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "My.Cool-App", Type: "haskell"}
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
		"FROM haskell:9.12-slim-bookworm AS build", "COPY . .", "--mount=type=cache,target=/root/.cache/cabal",
		"--mount=type=cache,target=/root/.local/state/cabal", "cabal build --disable-tests exe:My-Cool-App",
		"cabal list-bin --disable-tests exe:My-Cool-App", "FROM debian:13-slim", "libgmp10", "USER nobody",
		`ENTRYPOINT ["/usr/local/bin/My-Cool-App"]`,
	} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}
	di := string(m[".dockerignore"].Content)
	if !strings.Contains(di, "**/.env") || !strings.Contains(di, "dist-newstyle") {
		t.Errorf(".dockerignore:\n%s", di)
	}
	// cabal reads every component's sources when it plans the build, so test/ must reach the image.
	if strings.Contains(di, "test") {
		t.Errorf(".dockerignore must not exclude test/:\n%s", di)
	}
}

func TestHaskellDetect(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		wantType string
		wantName string
	}{
		{"cabal name field", map[string]string{"x.cabal": "cabal-version: 3.0\nname:    my-tool\nversion: 0.1\n"}, "haskell", "my-tool"},
		{"field names are case-insensitive", map[string]string{"x.cabal": "Name: Other\r\nVersion: 1\r\n"}, "haskell", "Other"},
		{"file name without a name field", map[string]string{"tool.cabal": "version: 1\n"}, "haskell", "tool"},
		{"indented name is not the package name", map[string]string{"tool.cabal": "library\n  name: inner\n"}, "haskell", "tool"},
		{"first cabal file by name", map[string]string{"b.cabal": "name: b\n", "a.cabal": "name: a\n"}, "haskell", "a"},
		{"cabal.project only", map[string]string{"cabal.project": "packages: */*.cabal\n"}, "haskell", ""},
		{"stack.yaml without a cabal file", map[string]string{"stack.yaml": "snapshot: lts-24.0\n", "package.yaml": "name: x\n"}, "generic", ""},
		{"stack.yaml with a cabal file", map[string]string{"stack.yaml": "", "x.cabal": "name: x\n"}, "haskell", "x"},
		{"a bare .cabal is not a package", map[string]string{".cabal": "name: x\n"}, "generic", ""},
		{"package.json wins", map[string]string{"x.cabal": "name: x\n", "package.json": `{"name":"web"}`}, "node", "web"},
		{"cabal beats CMakeLists.txt", map[string]string{"t.cabal": "name: t\n", "CMakeLists.txt": "project(t)\n"}, "haskell", "t"},
		{"cabal beats a rockspec", map[string]string{"t.cabal": "name: t\n", "t-dev-1.rockspec": ""}, "haskell", "t"},
		{"cabal beats a lone Gemfile", map[string]string{"t.cabal": "name: t\n", "Gemfile": "source 'https://rubygems.org'\n"}, "haskell", "t"},
		{"rockspec beats a lone Gemfile", map[string]string{"t-dev-1.rockspec": "", "Gemfile": ""}, "lua", "t"},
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

	t.Run("a cabal directory or outside symlink does not count", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "x.cabal"), 0o755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "y.cabal")
		if err := os.WriteFile(outside, []byte("name: y\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "y.cabal")); err != nil {
			t.Skipf("symlink: %v", err)
		}
		d, err := Detect(dir)
		if err != nil {
			t.Fatalf("Detect: %v", err)
		}
		if d.Type == "haskell" {
			t.Error("a directory or an outside symlink named *.cabal was detected as a haskell project")
		}
	})
}
