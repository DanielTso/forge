package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeWebTemplate(t *testing.T) {
	files, err := Render(newOpts(t, "node-web"))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		return string(f.Content)
	}

	for _, p := range []string{
		"package.json", "eslint.config.js", "Makefile", ".github/workflows/ci.yml", "docs/architecture.md",
		"src/server.js", "src/lib/greeting.js", "public/index.html", "public/css/styles.css", "public/js/app.js",
		"test/greeting.test.js", "test/server.test.js", "Dockerfile", ".dockerignore",
	} {
		get(p)
	}
	for _, p := range []string{"bin/my-proj.js", "src/index.js", "test/index.test.js"} {
		if _, ok := m[p]; ok {
			t.Errorf("node-web should not contain the CLI file %s", p)
		}
	}

	var pkg struct {
		Name            string            `json:"name"`
		Private         bool              `json:"private"`
		Type            string            `json:"type"`
		Scripts         map[string]string `json:"scripts"`
		Engines         map[string]string `json:"engines"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Bin             any               `json:"bin"`
	}
	if err := json.Unmarshal([]byte(get("package.json")), &pkg); err != nil {
		t.Fatalf("package.json is not valid JSON: %v", err)
	}
	if pkg.Name != "my-proj" || !pkg.Private || pkg.Type != "module" || pkg.Bin != nil {
		t.Errorf("package.json name/private/type/bin = %q/%v/%q/%v", pkg.Name, pkg.Private, pkg.Type, pkg.Bin)
	}
	if pkg.Scripts["start"] != "node src/server.js" || pkg.Scripts["test"] != "node --test" {
		t.Errorf("scripts = %v", pkg.Scripts)
	}
	if pkg.Engines["node"] != ">=22" {
		t.Errorf("engines.node = %q, want >=22", pkg.Engines["node"])
	}
	if len(pkg.Dependencies) != 0 {
		t.Errorf("node-web should have no runtime dependencies, got %v", pkg.Dependencies)
	}

	df := get("Dockerfile")
	for _, want := range []string{"FROM node:24-slim", "COPY public ./public", "COPY src ./src", "EXPOSE 3000", "USER node", `CMD ["node", "src/server.js"]`} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q", want)
		}
	}
	if !strings.Contains(get(".github/workflows/ci.yml"), "node-version: [22, 24]") {
		t.Error("ci.yml does not test Node 22 and 24")
	}
	if strings.Contains(get("public/js/app.js"), "innerHTML") {
		t.Error("public/js/app.js must not use innerHTML with server data")
	}
	readme := get("README.md")
	if !strings.Contains(readme, "http://localhost:3000") || strings.Contains(readme, "run the CLI") {
		t.Error("README does not describe the web app")
	}
	for p, f := range m {
		if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

// TestNodeWebAddDockerfile: forge add dockerfile on node-web must give the web Dockerfile, not the node CLI one.
func TestNodeWebAddDockerfile(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(newOpts(t, "node-web"), c)
	if err != nil {
		t.Fatal(err)
	}
	df := string(paths(files)["Dockerfile"].Content)
	if !strings.Contains(df, "COPY public ./public") || strings.Contains(df, "ENTRYPOINT") {
		t.Errorf("forge add dockerfile on node-web gave:\n%s", df)
	}
	// The node CLI type keeps its own Dockerfile.
	files, err = RenderComponent(newOpts(t, "node"), c)
	if err != nil {
		t.Fatal(err)
	}
	if df := string(paths(files)["Dockerfile"].Content); !strings.Contains(df, "ENTRYPOINT") {
		t.Errorf("node Dockerfile changed:\n%s", df)
	}
}

func TestNodeWebDetect(t *testing.T) {
	write := func(t *testing.T, dir, rel, body string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkg := `{"name": "shop"}`
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"web app", map[string]string{"package.json": pkg, "public/index.html": "", "src/server.js": ""}, "node-web"},
		{"public/index.html alone stays node", map[string]string{"package.json": pkg, "public/index.html": ""}, "node"},
		{"server.js alone stays node", map[string]string{"package.json": pkg, "src/server.js": ""}, "node"},
		{"tsconfig wins", map[string]string{"package.json": pkg, "tsconfig.json": "{}", "public/index.html": "", "src/server.js": ""}, "typescript"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, body := range c.files {
				write(t, dir, rel, body)
			}
			d, err := Detect(dir)
			if err != nil {
				t.Fatal(err)
			}
			if d.Type != c.want {
				t.Errorf("type = %q, want %q", d.Type, c.want)
			}
			if c.want == "node-web" && d.Name != "shop" {
				t.Errorf("name = %q, want shop", d.Name)
			}
		})
	}
}

func TestDockerName(t *testing.T) {
	for name, want := range map[string]string{
		"sample-app": "sample-app", "MyShop": "myshop", "my..app": "my-app", "my_app": "my-app",
		"app-": "app", "a.b-c_d": "a-b-c-d", "x__y": "x-y",
	} {
		if got := (Options{Name: name}).DockerName(); got != want {
			t.Errorf("DockerName(%q) = %q, want %q", name, got, want)
		}
	}
}
