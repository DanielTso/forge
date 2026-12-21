package cmd

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestGeneratedDemoTapesValidate proves the tapes `forge add demo` writes parse under the VHS that
// the generated workflow installs (vhs-action's latest, v2 or later). A tape that does not parse
// would fail only on the first real run of the workflow, on three runners.
func TestGeneratedDemoTapesValidate(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow integration test in -short mode")
	}
	vhs, err := exec.LookPath("vhs")
	if err != nil {
		missingTool(t, "vhs not installed")
	}

	for _, typ := range []string{"go-cli", "rust"} {
		t.Run(typ, func(t *testing.T) {
			parent := t.TempDir()
			if out, err := run(t, "new", "sample-app", "-t", typ, "-o", parent, "--no-git", "-m", "example.com/sample-app"); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			proj := filepath.Join(parent, "sample-app")
			t.Chdir(proj)
			if out, err := run(t, "add", "demo"); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}

			// Source paths are relative to the working directory, so validate from the project root,
			// as the workflow records.
			c := exec.Command(vhs, "validate", "docs/demo/linux.tape", "docs/demo/macos.tape", "docs/demo/windows.tape")
			c.Dir = proj
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("vhs validate failed: %v\n%s", err, out)
			}
		})
	}
}
