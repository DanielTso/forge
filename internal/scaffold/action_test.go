package scaffold

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// actionScript returns the `run: |` block of the install step in the repo's action.yml.
func actionScript(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_, block, ok := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "run: |\n")
	if !ok {
		t.Fatal("action.yml has no `run: |` block")
	}
	var lines []string
	for _, l := range strings.Split(block, "\n") {
		if l != "" && !strings.HasPrefix(l, "        ") {
			break
		}
		lines = append(lines, strings.TrimPrefix(l, "        "))
	}
	return strings.Join(lines, "\n")
}

// TestActionVersionFromPath: github.action_ref can be empty in a composite
// action, so the version also comes from the folder the runner checked the
// action out to (_actions/<owner>/<repo>/<ref>). A ref that is not vX.Y.Z
// fails closed either way.
func TestActionVersionFromPath(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	script := actionScript(t)
	cases := []struct {
		name, ref, path, want string
	}{
		{"action_ref", "v0.22.0", "/runner/_actions/DanielTso/forge/main", "runs on Linux runners"},
		{"empty action_ref, path", "", "/runner/_actions/DanielTso/forge/v0.22.0", "runs on Linux runners"},
		{"empty action_ref, branch path", "", "/runner/_actions/DanielTso/forge/main", "use DanielTso/forge@vX.Y.Z (got @main)"},
		{"bad action_ref", "main", "/runner/_actions/DanielTso/forge/v0.22.0", "use DanielTso/forge@vX.Y.Z (got @main)"},
		{"nothing", "", "", "use DanielTso/forge@vX.Y.Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command(bash, "-c", script)
			// FORGE_OS=Windows stops the script right after the version check,
			// before any download.
			cmd.Env = append(os.Environ(), "FORGE_REF="+c.ref, "GITHUB_ACTION_PATH="+c.path,
				"FORGE_OS=Windows", "FORGE_ARCH=X64")
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("script succeeded, want it to stop:\n%s", out)
			}
			if !strings.Contains(string(out), c.want) {
				t.Errorf("output %q, want %q", out, c.want)
			}
		})
	}
}
