package scaffold

import (
	"encoding/json"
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

func TestWebTypesReservedNames(t *testing.T) {
	for _, c := range []struct{ typ, name string }{
		{"fastapi", "fastapi"}, {"fastapi", "pydantic"}, {"fastapi", "rich"}, {"fastapi", "python-multipart"},
		{"fastapi", "Typing_Extensions"}, {"fastapi", "class"}, {"fastapi", "json"}, {"fastapi", "test"},
		{"python", "json"}, {"python", "import"}, {"python", "shop-"}, {"fastapi", "shop."}, {"fastapi", "yaml"},
		{"fastapi", "dotenv"}, {"nextjs", "next"}, {"nextjs", "react-dom"},
	} {
		o := Options{Name: c.name, Type: c.typ, License: "MIT"}
		if err := o.Normalize(); err != nil {
			t.Fatal(err)
		}
		if err := o.CheckNewProject(); err == nil {
			t.Errorf("%s project named %q was accepted", c.typ, c.name)
		}
	}
	o := Options{Name: "shop", Type: "fastapi", License: "MIT"}
	if err := o.Normalize(); err != nil || o.CheckNewProject() != nil {
		t.Error("fastapi project named shop was refused")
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
