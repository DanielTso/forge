package scaffold

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFastAPITemplate(t *testing.T) {
	files, err := Render(newOpts(t, "fastapi"))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	for _, p := range []string{
		"pyproject.toml", "Makefile", ".github/workflows/ci.yml", "docs/architecture.md", "Dockerfile", ".dockerignore",
		"src/my_proj/__init__.py", "src/my_proj/main.py", "src/my_proj/greeting.py", "tests/test_api.py",
	} {
		if _, ok := m[p]; !ok {
			t.Errorf("missing %s", p)
		}
	}
	if _, ok := m["src/my_proj/cli.py"]; ok {
		t.Error("fastapi should not contain the python CLI")
	}
	py := string(m["pyproject.toml"].Content)
	for _, want := range []string{`requires-python = ">=3.11"`, `"fastapi[standard]>=0.165"`, "[tool.fastapi]", `entrypoint = "my_proj.main:app"`, `plugins = ["pydantic.mypy"]`} {
		if !strings.Contains(py, want) {
			t.Errorf("pyproject.toml lacks %q", want)
		}
	}
	df := string(m["Dockerfile"].Content)
	for _, want := range []string{"FROM python:3.13-slim", "USER nobody", "EXPOSE 8000", "exec fastapi run"} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q", want)
		}
	}
	if !strings.Contains(string(m["README.md"].Content), "http://localhost:8000/docs") {
		t.Error("README does not describe the API")
	}
	if !strings.Contains(string(m[".gitignore"].Content), ".venv/") {
		t.Error(".gitignore lacks the Python entries")
	}
	for p, f := range m {
		if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

func TestNextjsTemplate(t *testing.T) {
	files, err := Render(newOpts(t, "nextjs"))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	for _, p := range []string{
		"package.json", "tsconfig.json", "next.config.ts", "next-env.d.ts", "eslint.config.mjs", "vitest.config.mts",
		"app/layout.tsx", "app/page.tsx", "app/greeter.tsx", "app/api/greeting/route.ts", "app/healthz/route.ts",
		"lib/greeting.ts", "public/robots.txt", "tests/greeter.test.tsx", "Makefile", ".github/workflows/ci.yml",
		"Dockerfile", ".dockerignore",
	} {
		if _, ok := m[p]; !ok {
			t.Errorf("missing %s", p)
		}
	}
	for _, p := range []string{"src/index.ts", "src/cli.ts", "eslint.config.js"} {
		if _, ok := m[p]; ok {
			t.Errorf("nextjs should not contain the typescript CLI file %s", p)
		}
	}
	var pkg struct {
		Name            string            `json:"name"`
		Type            string            `json:"type"`
		Scripts         map[string]string `json:"scripts"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(m["package.json"].Content, &pkg); err != nil {
		t.Fatalf("package.json is not valid JSON: %v", err)
	}
	// Next.js expects no "type" field: next.config.ts and the generated files are loaded both ways.
	if pkg.Name != "my-proj" || pkg.Type != "" {
		t.Errorf("package.json name/type = %q/%q", pkg.Name, pkg.Type)
	}
	if pkg.Dependencies["next"] != pkg.DevDependencies["eslint-config-next"] {
		t.Errorf("next %q and eslint-config-next %q must match", pkg.Dependencies["next"], pkg.DevDependencies["eslint-config-next"])
	}
	if pkg.DevDependencies["typescript"] != "~6.0" {
		t.Errorf("typescript = %q, want ~6.0 (TypeScript 7 has no tsserver)", pkg.DevDependencies["typescript"])
	}
	if pkg.Scripts["typecheck"] != "next typegen && tsc --noEmit" || pkg.Scripts["test"] != "vitest run" {
		t.Errorf("scripts = %v", pkg.Scripts)
	}
	gi := string(m[".gitignore"].Content)
	for _, want := range []string{"node_modules/", "/.next/", "next-env.d.ts"} {
		if !strings.Contains(gi, want) {
			t.Errorf(".gitignore lacks %q", want)
		}
	}
	df := string(m["Dockerfile"].Content)
	for _, want := range []string{"BUILD_STANDALONE=1 npm run build", ".next/standalone", "USER node", "EXPOSE 3000", `CMD ["node", "server.js"]`} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q", want)
		}
	}
	if !strings.Contains(string(m["app/layout.tsx"].Content), `title: "my-proj"`) {
		t.Error("layout.tsx title is not the project name")
	}
	for p, f := range m {
		if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

func TestWebTypesDetect(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"fastapi via tool table", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\n\n[tool.fastapi]\nentrypoint = \"shop.main:app\"\n"}, "fastapi"},
		{"fastapi dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"fastapi[standard]>=0.1\", \"sqlmodel\"]\n"}, "fastapi"},
		{"fastapi poetry", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\n\n[tool.poetry.dependencies]\nfastapi = \"^0.1\"\n"}, "fastapi"},
		{"fastapi-users is not fastapi", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"fastapi-users\"]\n"}, "python"},
		{"plain python", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\n"}, "python"},
		{"django startproject without pyproject", map[string]string{"manage.py": djangoManage("shop.settings"), "requirements.txt": "Django\n"}, "django"},
		{"django with pyproject", map[string]string{"manage.py": djangoManage("shop.settings"), "pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"fastapi\", \"django\"]\n"}, "django"},
		{"manage.py without django is not django", map[string]string{"manage.py": "print('hi')\n", "pyproject.toml": "[project]\nname = \"shop\"\n"}, "python"},
		{"fastapi keyword is not a dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\nkeywords = [\"fastapi\", \"plugin\"]\ndependencies = [\"requests\"]\n"}, "python"},
		{"isort setting is not a dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"click\"]\n\n[tool.ruff.lint.isort]\nknown-third-party = [\"fastapi\"]\n"}, "python"},
		{"commented-out dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\n  # \"fastapi\",\n  \"click\",\n]\n"}, "python"},
		{"FastAPI capitalised", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"FastAPI>=0.110\"]\n"}, "fastapi"},
		{"multi-line array after extras", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\n  \"sqlmodel[asyncio]\",\n  'fastapi[standard] >= 0.1 ; python_version > \"3.10\"',\n]\n"}, "fastapi"},
		{"optional dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\n\n[project.optional-dependencies]\nweb = [\"fastapi\"]\n"}, "fastapi"},
		{"dependency group", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\n\n[dependency-groups]\nserve = [\"fastapi\"]\n"}, "fastapi"},
		{"group named fastapi is not a dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\n\n[dependency-groups]\nfastapi = [\"click\"]\ndev = [{ include-group = \"fastapi\" }]\n"}, "python"},
		{"table inside a ''' string", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndescription = '''\nExample:\n[tool.fastapi]\n'''\ndependencies = [\"requests\"]\n"}, "python"},
		{"dependency inside a \"\"\" string", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\nreadme = \"\"\"\n[project]\ndependencies = [\"fastapi\"]\n\"\"\"\ndependencies = [\"requests\"]\n"}, "python"},
		{"# inside a one-line \"\"\" string", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndescription = \"\"\"a \" # b\"\"\"\ndependencies = [\"fastapi\"]\n"}, "fastapi"},
		{"''' string spanning lines then dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndescription = '''first # not a comment\n[tool.fastapi]\nlast''' # comment\ndependencies = [\"requests\"]\n"}, "python"},
		{"\"\"\"fastapi\"\"\" dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"\"\"fastapi\"\"\"]\n"}, "fastapi"},
		{"'''fastapi''' dependency", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = ['''fastapi>=0.1''']\n"}, "fastapi"},
		{"one-line \"\"\" table text is not a table", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndescription = \"\"\"[tool.fastapi]\"\"\"\ndependencies = [\"requests\"]\n"}, "python"},
		{"escaped quotes in a \"\"\" requirement", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"\"\"requests; os_name == \\\"nt\\\"\"\"\", \"fastapi\"]\n"}, "fastapi"},
		{"delimiter in a comment", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\n# Example delimiter: \"\"\"\ndependencies = [\"fastapi\"]\n"}, "fastapi"},
		{"real table after a multi-line string", map[string]string{"pyproject.toml": "[project]\nname = \"shop\"\ndescription = \"\"\"\nAn API.\n\"\"\"\n\n[tool.fastapi]\nentrypoint = \"shop.main:app\"\n"}, "fastapi"},
		{"nextjs config", map[string]string{"package.json": `{"name":"shop"}`, "tsconfig.json": "{}", "next.config.ts": ""}, "nextjs"},
		{"nextjs dependency", map[string]string{"package.json": `{"name":"shop","dependencies":{"next":"16.5.0"}}`}, "nextjs"},
		{"typescript stays", map[string]string{"package.json": `{"name":"shop"}`, "tsconfig.json": "{}"}, "typescript"},
		{"nextjs with bun.lock", map[string]string{"package.json": `{"name":"shop","dependencies":{"next":"16.5.0"}}`, "bun.lock": ""}, "nextjs"},
		{"bun without next stays bun", map[string]string{"package.json": `{"name":"shop"}`, "bun.lock": ""}, "bun"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, c.files)
			d, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if d.Type != c.want || d.Name != "shop" {
				t.Errorf("Detect = %q/%q, want %q/shop", d.Type, d.Name, c.want)
			}
		})
	}
}

// djangoManage returns a manage.py like django-admin startproject writes for settings module mod.
func djangoManage(mod string) string {
	return "import os\nimport sys\n\n\ndef main():\n    os.environ.setdefault('DJANGO_SETTINGS_MODULE', '" + mod +
		"')\n    from django.core.management import execute_from_command_line\n    execute_from_command_line(sys.argv)\n"
}

func TestDjangoTemplate(t *testing.T) {
	files, err := Render(newOpts(t, "django"))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	for _, p := range []string{
		"pyproject.toml", "Makefile", ".github/workflows/ci.yml", "docs/architecture.md", "Dockerfile", ".dockerignore",
		"manage.py", "my_proj/__init__.py", "my_proj/settings.py", "my_proj/urls.py", "my_proj/views.py",
		"my_proj/greeting.py", "my_proj/middleware.py", "my_proj/wsgi.py", "my_proj/asgi.py", "my_proj/templates/my_proj/index.html",
		"my_proj/static/my_proj/style.css", "tests/conftest.py", "tests/test_app.py",
	} {
		if _, ok := m[p]; !ok {
			t.Errorf("missing %s", p)
		}
	}
	if _, ok := m["src/my_proj/cli.py"]; ok {
		t.Error("django should not contain the python CLI")
	}
	checks := map[string][]string{
		"pyproject.toml":           {`requires-python = ">=3.12"`, `"django~=6.1"`, `DJANGO_SETTINGS_MODULE = "my_proj.settings"`, `plugins = ["mypy_django_plugin.main"]`, `packages = ["my_proj"]`},
		"manage.py":                {`"DJANGO_SETTINGS_MODULE", "my_proj.settings"`},
		"my_proj/settings.py":      {`ROOT_URLCONF = "my_proj.urls"`, `"my_proj.middleware.healthz",`, `"whitenoise.middleware.WhiteNoiseMiddleware"`, `os.environ.get("DJANGO_SECRET_KEY")`, `"my_proj",`},
		"my_proj/wsgi.py":          {"settings.SECRET_KEY == settings.DEV_SECRET_KEY"},
		"my_proj/asgi.py":          {"settings.SECRET_KEY == settings.DEV_SECRET_KEY"},
		"Dockerfile":               {"FROM python:3.13-slim", "USER nobody", "EXPOSE 8000", "collectstatic --noinput", "migrate --noinput", "exec gunicorn my_proj.wsgi"},
		"README.md":                {"http://localhost:8000/admin/"},
		".gitignore":               {".venv/", "db.sqlite3", "/staticfiles/"},
		".github/workflows/ci.yml": {"makemigrations --check --dry-run"},
	}
	for p, wants := range checks {
		for _, want := range wants {
			if f, ok := m[p]; !ok || !strings.Contains(string(f.Content), want) {
				t.Errorf("%s lacks %q", p, want)
			}
		}
	}
	for p, f := range m {
		if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

// TestDjangoDetectPackage: forge reads where an existing project keeps its settings, so a new Dockerfile
// starts the right wsgi module.
func TestDjangoDetectPackage(t *testing.T) {
	for mod, want := range map[string]string{
		"shop.settings":              "shop.wsgi",
		"config.settings":            "config.wsgi",
		"config.settings.production": "config.wsgi",
		"site.conf.settings":         "site.conf.wsgi",
		"mysite.prod":                "mysite.wsgi",
		"settings":                   "wsgi",
	} {
		for form, manage := range map[string]string{
			"setdefault": djangoManage(mod),
			"assignment": "import os\nos.environ[\"DJANGO_SETTINGS_MODULE\"] = \"" + mod + "\"\n",
			"multi-line": "import os\nos.environ.setdefault(\n    \"DJANGO_SETTINGS_MODULE\",\n    \"" + mod + "\",\n)\n",
		} {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"manage.py": manage, "pyproject.toml": "[project]\nname = \"shop\"\n"})
			d, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if d.Type != "django" || d.DjangoWSGI != want {
				t.Errorf("%s (%s): got type %q wsgi %q, want django %q", mod, form, d.Type, d.DjangoWSGI, want)
			}
		}
	}

	// A mention in a comment, or a commented-out line, is not a Django project.
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"manage.py":      "# DJANGO_SETTINGS_MODULE is not used\n# os.environ.setdefault('DJANGO_SETTINGS_MODULE', 'x.settings')\nprint('hi')\n",
		"pyproject.toml": "[project]\nname = \"shop\"\ndependencies = [\"fastapi\"]\n",
	})
	if d, _ := Detect(dir); d.Type != "fastapi" {
		t.Errorf("manage.py mentioning DJANGO_SETTINGS_MODULE in comments: got %q, want fastapi", d.Type)
	}

	// forge add dockerfile on a project laid out as config/ serves config.wsgi.
	o := Options{Name: "shop", Type: "django", DjangoWSGI: "config.wsgi", License: "MIT"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := RenderExtra(o, "dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if df := string(paths(files)["Dockerfile"].Content); !strings.Contains(df, "exec gunicorn config.wsgi") {
		t.Errorf("Dockerfile does not serve config.wsgi:\n%s", df)
	}
}

func TestWebTypesReservedNames(t *testing.T) {
	for _, c := range []struct{ typ, name string }{
		{"fastapi", "fastapi"}, {"fastapi", "pydantic"}, {"fastapi", "rich"}, {"fastapi", "python-multipart"},
		{"fastapi", "Typing_Extensions"}, {"fastapi", "class"}, {"fastapi", "json"}, {"fastapi", "test"},
		{"python", "json"}, {"python", "import"}, {"python", "shop-"}, {"fastapi", "shop."}, {"fastapi", "yaml"},
		{"fastapi", "dotenv"}, {"nextjs", "next"}, {"nextjs", "react-dom"},
		{"django", "django"}, {"django", "Django"}, {"django", "whitenoise"}, {"django", "gunicorn"}, {"django", "pytest-django"},
		{"django", "django_stubs"}, {"django", "mypy_django_plugin"}, {"django", "admin"}, {"django", "auth"},
		{"django", "staticfiles"}, {"django", "tests"}, {"django", "manage"}, {"django", "docs"}, {"django", "media"}, {"django", "venv"}, {"django", "json"}, {"django", "site"}, {"django", "shop-"},
	} {
		o := Options{Name: c.name, Type: c.typ, License: "MIT"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("%s project named %q was accepted", c.typ, c.name)
		}
	}
	for _, typ := range []string{"fastapi", "django"} {
		o := Options{Name: "shop", Type: typ, License: "MIT"}
		if err := o.Normalize(); err != nil || o.CheckNewProject() != nil {
			t.Errorf("%s project named shop was refused", typ)
		}
	}
}

// TestKeepExisting: forge add agents writes CLAUDE.md only when there is none, also with --force.
func TestKeepExisting(t *testing.T) {
	c, err := LookupComponent("agents")
	if err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(newOpts(t, "go-cli"), c)
	if err != nil {
		t.Fatal(err)
	}
	claude := paths(files)["CLAUDE.md"]
	if !claude.KeepExisting || !strings.Contains(string(claude.Content), "\n@AGENTS.md\n") {
		t.Fatalf("CLAUDE.md = %+v", claude)
	}

	fresh := t.TempDir()
	if err := Write(fresh, files, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(fresh, "CLAUDE.md")); !strings.Contains(string(b), "@AGENTS.md") {
		t.Error("CLAUDE.md not written into an empty project")
	}

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"CLAUDE.md": "# mine\n"})
	if conflicts, _ := Conflicts(dir, files); len(conflicts) != 0 {
		t.Errorf("an existing CLAUDE.md counted as a conflict: %v", conflicts)
	}
	if kept := Kept(dir, files); len(kept) != 1 || kept[0] != "CLAUDE.md" {
		t.Errorf("Kept = %v", kept)
	}
	for _, force := range []bool{false, true} {
		if err := Write(dir, files, force); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md")); string(b) != "# mine\n" {
			t.Errorf("force=%v overwrote CLAUDE.md: %q", force, b)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Error("AGENTS.md was not written next to an existing CLAUDE.md")
	}

	// A symlinked CLAUDE.md (also a dangling one) is kept too, and does not make the write fail.
	for _, target := range []string{"notes.md", "missing.md"} {
		d := t.TempDir()
		writeFiles(t, d, map[string]string{"notes.md": "# shared\n"})
		if err := os.Symlink(target, filepath.Join(d, "CLAUDE.md")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if err := Write(d, files, true); err != nil {
			t.Errorf("CLAUDE.md -> %s: %v", target, err)
		}
		if got, err := os.Readlink(filepath.Join(d, "CLAUDE.md")); err != nil || got != target {
			t.Errorf("CLAUDE.md -> %s replaced: %q %v", target, got, err)
		}
		if KeptNote(d, "CLAUDE.md") == "" {
			t.Errorf("CLAUDE.md -> %s: no hint to add @AGENTS.md", target)
		}
	}
	// A CLAUDE.md pointing at a device must not be read (it would never end).
	d := t.TempDir()
	if err := os.Symlink("/dev/zero", filepath.Join(d, "CLAUDE.md")); err == nil {
		done := make(chan string, 1)
		go func() { done <- KeptNote(d, "CLAUDE.md") }()
		select {
		case n := <-done:
			if n == "" {
				t.Error("CLAUDE.md -> /dev/zero: no hint")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("KeptNote read /dev/zero without limit")
		}
	}
}

// TestDoctorIgnoresOwnClaudeMD: a CLAUDE.md the user wrote does not make the agents component present.
func TestDoctorIgnoresOwnClaudeMD(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"go.mod": "module example.com/x\n\ngo 1.27\n", "CLAUDE.md": "# mine\n"})
	r, err := Diagnose(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.Missing, "agents") {
		t.Errorf("agents not reported missing with only CLAUDE.md: missing = %v", r.Missing)
	}
	writeFiles(t, dir, map[string]string{"AGENTS.md": "# agents\n"})
	if r, _ := Diagnose(dir, ""); slices.Contains(r.Missing, "agents") {
		t.Error("agents reported missing although AGENTS.md exists")
	}
}

func TestGoWebTemplate(t *testing.T) {
	files, err := Render(newOpts(t, "go-web"))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	for _, p := range []string{
		"go.mod", "Makefile", ".github/workflows/ci.yml", ".golangci.yml", "Dockerfile", ".dockerignore", "docs/architecture.md",
		"cmd/my-proj/main.go", "internal/web/web.go", "internal/web/web_test.go", "internal/web/templates/index.html",
		"internal/web/templates/greeting.html", "internal/web/static/style.css", "internal/web/static/favicon.svg",
		"internal/greeting/greeting.go", "internal/greeting/greeting_test.go",
	} {
		if _, ok := m[p]; !ok {
			t.Errorf("missing %s", p)
		}
	}
	if df := string(m["Dockerfile"].Content); !strings.Contains(df, "EXPOSE 8080") || !strings.Contains(df, "distroless") {
		t.Errorf("Dockerfile does not serve on 8080 from distroless:\n%s", df)
	}
	// The bundled htmx is the unmodified htmx.org 2.0.11 dist/htmx.min.js (npm tarball verified by its
	// sha512 integrity). Update this hash only together with a new, verified htmx file.
	htmx, ok := m["internal/web/static/htmx-2.0.11.min.js"]
	if !ok {
		t.Fatal("missing internal/web/static/htmx-2.0.11.min.js")
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(htmx.Content)); got != "d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717" {
		t.Errorf("htmx-2.0.11.min.js sha256 = %s, changed from the verified upstream file", got)
	}
	if !strings.Contains(string(m["internal/web/templates/index.html"].Content), `src="/static/htmx-2.0.11.min.js"`) {
		t.Error("index.html does not load the bundled htmx")
	}
}
