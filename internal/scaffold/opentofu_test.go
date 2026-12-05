package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenTofuTemplate(t *testing.T) {
	o := newOpts(t, "opentofu")
	files, err := Render(o)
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
		"versions.tf", "variables.tf", "main.tf", "outputs.tf", "tests/greeting.tftest.hcl",
		"Makefile", ".github/workflows/ci.yml", "docs/architecture.md",
	} {
		get(p)
	}
	for _, p := range []string{"Dockerfile", ".dockerignore"} {
		if _, ok := m[p]; ok {
			t.Errorf("an opentofu module should not get %s", p)
		}
	}

	ci := get(".github/workflows/ci.yml")
	for _, want := range []string{"opentofu/setup-opentofu@v2", `tofu_version: "1.13.x"`, "tofu fmt -check -recursive", "tofu init -backend=false", "tofu validate", "tofu test"} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q", want)
		}
	}
	if !strings.Contains(get("versions.tf"), `required_version = ">= 1.6.0"`) {
		t.Error("versions.tf lacks the required_version floor")
	}
	gi := get(".gitignore")
	for _, want := range []string{".terraform/", "*.tfstate", "*.tfstate.*", "crash.log"} {
		if !strings.Contains(gi, want) {
			t.Errorf(".gitignore lacks %q", want)
		}
	}
	for line := range strings.SplitSeq(gi, "\n") {
		if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "#") && strings.Contains(l, "lock.hcl") {
			t.Errorf(".gitignore line %q ignores the lock file (it should be committed)", l)
		}
	}
	if !strings.Contains(get("tests/greeting.tftest.hcl"), `"Hello, Ada!"`) {
		t.Error("tests do not check the greeting")
	}
	for p, f := range m {
		if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
			t.Errorf("%s contains an unrendered template delimiter", p)
		}
	}
}

// TestOpenTofuDescriptionStaysOutOfHCL: free text must not be able to break the HCL.
func TestOpenTofuDescriptionStaysOutOfHCL(t *testing.T) {
	o := newOpts(t, "opentofu")
	o.Description = "a \"quoted\" ${interp} \n line"
	files, err := Render(o)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for p, f := range paths(files) {
		if strings.HasSuffix(p, ".tf") || strings.HasSuffix(p, ".hcl") {
			if strings.Contains(string(f.Content), "${interp}") {
				t.Errorf("%s embeds the description", p)
			}
		}
	}
}

func TestOpenTofuNoDockerfileComponent(t *testing.T) {
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	_, err = RenderComponent(newOpts(t, "opentofu"), c)
	if err == nil || !strings.Contains(err.Error(), "does not apply") {
		t.Fatalf("RenderComponent(dockerfile) on opentofu: err = %v, want 'does not apply'", err)
	}
}

func TestOpenTofuDetect(t *testing.T) {
	write := func(t *testing.T, dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"main.tf only", map[string]string{"main.tf": "locals {}\n"}, "opentofu"},
		{"any .tf file", map[string]string{"network.tf": "locals {}\n"}, "opentofu"},
		{".tofu file", map[string]string{"main.tofu": "locals {}\n"}, "opentofu"},
		{"go.mod wins", map[string]string{"main.tf": "", "go.mod": "module example.com/x\n\ngo 1.27\n"}, "go-lib"},
		{"package.json wins", map[string]string{"main.tf": "", "package.json": `{"name":"x"}`}, "node"},
		{".shellcheckrc wins", map[string]string{"main.tf": "", ".shellcheckrc": ""}, "shell"},
		{"tfvars alone is not a module", map[string]string{"prod.tfvars": ""}, "generic"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for n, body := range c.files {
				write(t, dir, n, body)
			}
			d, err := Detect(dir)
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}
			got := d.Type
			if c.want == "go-lib" && strings.HasPrefix(got, "go-") {
				got = "go-lib"
			}
			if got != c.want {
				t.Errorf("Detect type = %q, want %q", d.Type, c.want)
			}
		})
	}

	t.Run("a .tf directory or symlink does not count", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "modules.tf"), 0o755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "real.tf")
		write(t, filepath.Dir(outside), "real.tf", "")
		if err := os.Symlink(outside, filepath.Join(dir, "link.tf")); err != nil {
			t.Skipf("symlink: %v", err)
		}
		d, err := Detect(dir)
		if err != nil {
			t.Fatalf("Detect: %v", err)
		}
		if d.Type == "opentofu" {
			t.Error("a directory or symlink named *.tf was detected as an opentofu module")
		}
	})
}
