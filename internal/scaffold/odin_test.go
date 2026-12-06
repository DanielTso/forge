package scaffold

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// renderOdin renders a new Odin project and returns its files by path.
func renderOdin(t *testing.T, o Options) map[string]File {
	t.Helper()
	o.Type = "odin"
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

func TestOdinTemplate(t *testing.T) {
	m := renderOdin(t, Options{Name: "My.Cool-App", Module: "github.com/me/my.cool-app", Author: "Jane Doe"})
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		return string(f.Content)
	}
	get("docs/architecture.md")
	for _, p := range []string{"Dockerfile", ".dockerignore", "odinfmt.json", "ols.json"} {
		if _, ok := m[p]; ok {
			t.Errorf("a new odin project should not get %s", p)
		}
	}

	// The package is the snake_case name; the command keeps the project name.
	for _, p := range []string{"src/greeting.odin", "src/main.odin"} {
		if !strings.HasPrefix(get(p), "package my_cool_app\n") {
			t.Errorf("%s is not in package my_cool_app:\n%s", p, get(p))
		}
	}
	if g := get("src/greeting.odin"); !strings.Contains(g, "greeting :: proc(name: string, allocator := context.allocator) -> string {") ||
		!strings.Contains(g, `"Hello, %s!"`) || !strings.Contains(g, `"world"`) {
		t.Errorf("src/greeting.odin:\n%s", g)
	}
	test := get("tests/greeting_test.odin")
	for _, want := range []string{
		"package my_cool_app_tests\n", "import lib \"../src\"\nimport \"core:testing\"\n",
		"test_greeting_default", "test_greeting_named", "test_greeting_uses_the_allocator",
	} {
		if !strings.Contains(test, want) {
			t.Errorf("tests/greeting_test.odin lacks %q:\n%s", want, test)
		}
	}
	// odinfmt sorts imports: the alias import must stay first, whatever the project is called.
	if strings.Index(test, `import lib "../src"`) > strings.Index(test, `import "core:testing"`) {
		t.Error("tests/greeting_test.odin imports core:testing before lib: odinfmt would reorder them")
	}

	ci := get(".github/workflows/ci.yml")
	for _, want := range []string{
		"laytan/setup-odin@v2", "release: dev-2026-12", "token: ${{ github.token }}",
		"mkdir -p bin && odin build src -out:bin/My.Cool-App", "odin test tests\n", "./bin/My.Cool-App CI",
		"odin check src -vet -strict-style", "odin check tests -vet -strict-style -no-entry-point",
		"sha256sum -c -", `odinfmt -path:"$f" | cmp -s - "$f"`, `"$RUNNER_TEMP/odinfmt" >> "$GITHUB_PATH"`,
		"find -H src tests -name '*.odin' -exec sh -c",
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q", want)
		}
	}
	mk := get("Makefile")
	for _, want := range []string{
		"BIN := bin/My.Cool-App\n", "$(ODIN) build src -out:$(BIN)", "run: build ", "./$(BIN) $(ARGS)",
		"$(ODIN) test tests\n", "$(ODIN) check src -vet -strict-style\n",
		"$(ODIN) check tests -vet -strict-style -no-entry-point\n", "FIND_ODIN = find -H src tests -name '*.odin'\n",
		`$(ODINFMT) -path:"$$f" | cmp -s - "$$f"`, `$(ODINFMT) -w -path:"$$f"`, "\trm -f $(BIN)\n",
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile lacks %q", want)
		}
	}
	if !slices.Contains(strings.Split(get(".gitignore"), "\n"), "bin/") {
		t.Error(".gitignore lacks bin/")
	}
	if !strings.Contains(get("README.md"), "make run     # build bin/My.Cool-App and run it (make run ARGS=Ada)") {
		t.Error("README does not document make run")
	}
	for p, f := range m {
		if c := string(f.Content); strings.Contains(c, "<%") || strings.Contains(c, "%>") || strings.Contains(c, "__snake__") {
			t.Errorf("%s contains an unrendered template marker", p)
		}
	}
}

// TestOdinFreeTextStaysInProse: the description and author reach only the prose files, never a source
// file, the Makefile or the workflow.
func TestOdinFreeTextStaysInProse(t *testing.T) {
	m := renderOdin(t, Options{Name: "tool", Description: "x\"\n$(touch pwned) `id`", Author: "a\" $(id)"})
	for p, f := range m {
		if strings.HasSuffix(p, ".odin") || p == "Makefile" || strings.HasSuffix(p, ".yml") {
			if c := string(f.Content); strings.Contains(c, "touch pwned") || strings.Contains(c, "$(id)") {
				t.Errorf("%s contains free text:\n%s", p, c)
			}
		}
	}
}

func TestOdinReservedNames(t *testing.T) {
	// Keywords and the packages a project loads (the compiler refuses two packages of one name) are
	// refused; names that merely look like built-ins or fail only elsewhere are fine.
	for _, name := range []string{"proc", "when", "context", "bit_field", "or_else", "Struct", "fmt", "os", "testing", "mem", "runtime", "builtin", "Strings", "utf8"} {
		o := Options{Name: name, Type: "odin"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, name := range []string{"my-os", "fmt-tool", "lets", "test", "tests", "src", "main", "lib", "string", "int", "any", "true", "nil", "core", "x_y", "json"} {
		o := Options{Name: name, Type: "odin"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A name a type other than odin takes is not affected.
	if err := (Options{Name: "fmt", Type: "nim"}).CheckNewProject(); err != nil {
		t.Errorf("an unrelated type refuses fmt: %v", err)
	}
}

func TestOdinOptionsDefaultsAndValidation(t *testing.T) {
	o := Options{Name: "tool", Type: "odin"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if o.OdinSrc != "src" || o.OdinTests != "tests" || o.OdinNoTests || o.OdinBinPath() != "bin/tool" || !slices.Equal(o.OdinDirs(), []string{"src", "tests"}) {
		t.Errorf("defaults: %+v", o)
	}
	o = Options{Name: "tool", Type: "odin", OdinSrc: ".", OdinNoTests: true}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if o.OdinTests != "" || !slices.Equal(o.OdinDirs(), []string{"."}) {
		t.Errorf("no-tests layout: %+v", o)
	}
	for _, o := range []Options{
		{Name: "t", Type: "odin", OdinSrc: "../x"}, {Name: "t", Type: "odin", OdinSrc: "a b"}, {Name: "t", Type: "odin", OdinSrc: "$(id)"},
		{Name: "t", Type: "odin", OdinTests: "."}, {Name: "t", Type: "odin", OdinTests: "/etc"}, {Name: "t", Type: "odin", OdinTests: "x;y"},
	} {
		if err := o.Normalize(); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}
}

func TestOdinDetect(t *testing.T) {
	odinSrc := "package x\n\nmain :: proc() {}\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  Detected
	}{
		{"forge's layout", map[string]string{"src/main.odin": odinSrc, "tests/main_test.odin": odinSrc},
			Detected{Type: "odin", OdinSrc: "src", OdinTests: "tests"}},
		{"no tests folder", map[string]string{"src/main.odin": odinSrc},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"top-level package", map[string]string{"main.odin": odinSrc},
			Detected{Type: "odin", OdinSrc: ".", OdinNoTests: true}},
		{"top-level package with a tests folder", map[string]string{"main.odin": odinSrc, "tests/t.odin": odinSrc},
			Detected{Type: "odin", OdinSrc: ".", OdinTests: "tests"}},
		{"src beats the top level", map[string]string{"src/main.odin": odinSrc, "scratch.odin": odinSrc},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"an empty tests folder is no tests package", map[string]string{"src/main.odin": odinSrc, "tests/README.md": ""},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"a src folder without .odin files is not odin", map[string]string{"src/main.c": ""},
			Detected{Type: "generic"}},
		{"a file named .odin does not count", map[string]string{"src/.odin": ""},
			Detected{Type: "generic"}},
		{"a folder named like an odin file does not count", map[string]string{"src/x.odin/readme": ""},
			Detected{Type: "generic"}},
		{"nested folders do not count", map[string]string{"vendor/dep/dep.odin": odinSrc},
			Detected{Type: "generic"}},
		{"odin beats a lone Gemfile", map[string]string{"src/main.odin": odinSrc, "Gemfile": "source \"https://rubygems.org\"\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"a library without main", map[string]string{"src/lib.odin": "package x\n\nhelper :: proc() {}\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true, OdinNoMain: true}},
		{"main in any file of the package counts", map[string]string{"src/a.odin": "package x\n", "src/b.odin": odinSrc},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"main split over two lines counts", map[string]string{"src/m.odin": "package x\n\nmain ::\n\tproc() {}\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"main inside a raw string does not count", map[string]string{"src/lib.odin": "package x\n\nDOC :: `\nmain ::\n\tproc() {}\n`\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true, OdinNoMain: true}},
		{"main inside a nested block comment does not count", map[string]string{"src/lib.odin": "package x\n/* outer /* inner */\nmain :: proc() {}\n*/\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true, OdinNoMain: true}},
		{"main after a string with an escaped quote counts", map[string]string{"src/m.odin": "package x\n\nS :: \"a\\\"b\"\nmain :: proc() {}\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"main after a triple-quoted string holding a quote counts", map[string]string{"src/m.odin": "package x\n\nS :: \"\"\"\na\"b\n\"\"\"\nmain :: proc() {}\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"main after a triple-backtick string holding a backtick counts", map[string]string{"src/m.odin": "package x\n\nS :: ```\na`b\n```\nmain :: proc() {}\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true}},
		{"main inside a triple-quoted string does not count", map[string]string{"src/lib.odin": "package x\n\nS :: \"\"\"\nmain :: proc() {}\n\"\"\"\n"},
			Detected{Type: "odin", OdinSrc: "src", OdinNoTests: true, OdinNoMain: true}},
		{"a *.tf file keeps the folder opentofu", map[string]string{"main.tf": "", "src/main.odin": odinSrc},
			Detected{Type: "opentofu"}},
		{"go.mod beats odin", map[string]string{"go.mod": "module example.com/x\n\ngo 1.26\n", "src/main.odin": odinSrc},
			Detected{Type: "go-lib", Module: "example.com/x", GoVersion: "1.26"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, c.files)
			d, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if d.Type != c.want.Type || d.OdinSrc != c.want.OdinSrc || d.OdinTests != c.want.OdinTests || d.OdinNoTests != c.want.OdinNoTests || d.OdinNoMain != c.want.OdinNoMain ||
				d.Module != c.want.Module {
				t.Errorf("Detect = %+v, want %+v", d, c.want)
			}
		})
	}
}

// TestOdinDetectStaysInsideTheProject: a symlinked src folder or .odin file that points outside the
// project is not followed.
func TestOdinDetectStaysInsideTheProject(t *testing.T) {
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"main.odin": "package x\n"})
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "src")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "main.odin"), filepath.Join(dir, "top.odin")); err != nil {
		t.Fatal(err)
	}
	if d, err := Detect(dir); err != nil || d.Type != "generic" {
		t.Errorf("Detect = %+v, %v; want generic", d, err)
	}
}

// TestOdinDetectedLayoutIsUsed: forge add writes a Makefile, CI workflow and Dockerfile that follow the
// existing project's folders.
func TestOdinDetectedLayoutIsUsed(t *testing.T) {
	render := func(t *testing.T, files map[string]string, component string) string {
		t.Helper()
		dir := t.TempDir()
		writeTree(t, dir, files)
		d, err := Detect(dir)
		if err != nil {
			t.Fatal(err)
		}
		o := Options{Name: "widget", Type: d.Type, OdinSrc: d.OdinSrc, OdinTests: d.OdinTests, OdinNoTests: d.OdinNoTests, OdinNoMain: d.OdinNoMain}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		c, err := LookupComponent(component)
		if err != nil {
			t.Fatal(err)
		}
		out, err := RenderComponent(o, c)
		if err != nil {
			t.Fatalf("%s: %v", component, err)
		}
		all := ""
		for _, f := range out {
			all += f.Path + ":\n" + string(f.Content) + "\n"
		}
		return all
	}
	flat := map[string]string{"main.odin": "package w\n\nmain :: proc() {}\n"}
	for comp, wants := range map[string][]string{
		"makefile": {
			"$(ODIN) build . -out:$(BIN)", "$(ODIN) test .\n", "$(ODIN) check . -vet -strict-style\n",
			"FIND_ODIN = find -H . -maxdepth 1 -name '*.odin'\n",
		},
		"ci": {
			"odin build . -out:bin/widget", "- run: odin test .\n", "odin check . -vet -strict-style\n",
			"find -H . -maxdepth 1 -name '*.odin' -exec sh -c",
		},
		"dockerfile": {"/opt/odin/odin build . -out:bin/widget -o:speed", "COPY --from=build /src/bin/widget /usr/local/bin/widget"},
	} {
		got := render(t, flat, comp)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s for a top-level package lacks %q:\n%s", comp, want, got)
			}
		}
		if strings.Contains(got, "-no-entry-point") || strings.Contains(got, "odin test tests") || strings.Contains(got, "check tests") {
			t.Errorf("%s without a tests package still mentions one:\n%s", comp, got)
		}
	}
	split := map[string]string{"app/x.go": "", "src/main.odin": "package w\n\nmain :: proc() {}\n", "tests/t.odin": "package w_tests\n"}
	got := render(t, split, "makefile")
	for _, want := range []string{"$(ODIN) test tests\n", "$(ODIN) check tests -vet -strict-style -no-entry-point\n", "FIND_ODIN = find -H src tests -name '*.odin'\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("makefile for src + tests lacks %q:\n%s", want, got)
		}
	}
	library := map[string]string{"src/lib.odin": "package w\n\nhelper :: proc() {}\n", "tests/t.odin": "package w_tests\n"}
	for _, comp := range []string{"makefile", "ci"} {
		got := render(t, library, comp)
		if !strings.Contains(got, "check src -vet -strict-style -no-entry-point\n") {
			t.Errorf("%s for a library does not check src with -no-entry-point:\n%s", comp, got)
		}
		for _, bad := range []string{"odin build", "ODIN) build", "bin/widget"} {
			if strings.Contains(got, bad) {
				t.Errorf("%s for a library still builds or runs a command (%q):\n%s", comp, bad, got)
			}
		}
	}
	if got := render(t, flat, "gitignore"); !strings.Contains(got, "\nbin/\n") {
		t.Errorf("gitignore lacks bin/:\n%s", got)
	}
}

// TestOdinLibraryRefusesDockerfile: a library has no command for a Dockerfile to run.
func TestOdinLibraryRefusesDockerfile(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "widget", Type: "odin", OdinNoMain: true}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if _, err := RenderComponent(o, c); err == nil || !strings.Contains(err.Error(), "no main proc") {
		t.Errorf("RenderComponent(dockerfile) for a library = %v, want a no-main-proc error", err)
	}
}

func TestOdinDockerfileComponent(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "My.Cool-App", Type: "odin"}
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
		"FROM debian:13-slim AS build", "ARG ODIN_VERSION=dev-2026-12", "clang", "sha256sum -c -", "COPY . .",
		"mkdir -p bin && /opt/odin/odin build src -out:bin/My.Cool-App -o:speed",
		"FROM debian:13-slim\n", "COPY --from=build /src/bin/My.Cool-App /usr/local/bin/My.Cool-App", "USER nobody",
		`ENTRYPOINT ["/usr/local/bin/My.Cool-App"]`,
	} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}
	di := string(m[".dockerignore"].Content)
	for _, want := range []string{"**/.env", "**/.env.*", "**/.envrc", "!**/.env.example", "bin"} {
		if !slices.Contains(strings.Split(di, "\n"), want) {
			t.Errorf(".dockerignore lacks %q:\n%s", want, di)
		}
	}
}

// TestOdinAgentsNoTestsPackage: the AGENTS.md of a project whose tests live in its main package does
// not name a tests folder.
func TestOdinAgentsNoTestsPackage(t *testing.T) {
	o := Options{Name: "widget", Type: "odin", OdinSrc: ".", OdinNoTests: true}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	c, err := LookupComponent("agents")
	if err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(o, c)
	if err != nil {
		t.Fatal(err)
	}
	body := string(paths(files)["AGENTS.md"].Content)
	if !strings.Contains(body, "an Odin package in `./`") || strings.Contains(body, "tests/") {
		t.Errorf("AGENTS.md:\n%s", body)
	}
}

// TestUpgradeLeavesOdinPinsAlone: Odin releases are tagged dev-YYYY-MM, not versions, so forge upgrade
// does not track the setup-odin release (its tool-version mechanism is numeric); the rest of a generated
// odin project, its action pins and Dockerfile image, is current, and an older release is left as written.
func TestUpgradeLeavesOdinPinsAlone(t *testing.T) {
	m := renderOdin(t, Options{Name: "tool"})
	dir := t.TempDir()
	ci := strings.ReplaceAll(string(m[".github/workflows/ci.yml"].Content), "dev-2026-12", "dev-2025-01")
	writeWorkflow(t, dir, "ci.yml", ci)
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "tool", Type: "odin"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(o, c)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), paths(files)["Dockerfile"].Content, 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 0 || len(plan.Advisories) != 0 {
		t.Errorf("want nothing to upgrade, got changes %+v and advisories %q", plan.Changes, plan.Advisories)
	}
	if plan.Workflows != 1 || plan.Dockerfiles != 1 {
		t.Errorf("inspected %d workflows and %d Dockerfiles, want 1 and 1", plan.Workflows, plan.Dockerfiles)
	}
}
