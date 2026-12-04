package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DanielTso/forge/internal/scaffold"
)

func TestNewGuideWebAPIGoService(t *testing.T) {
	dir := t.TempDir()
	// Goal 2 (Web API), option 1 (go-service), name, blank description, module path.
	in := "2\n1\nmy-api\n\ngithub.com/me/my-api\n"
	out, err := runWithInput(t, in, "new", "--guide", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	proj := filepath.Join(dir, "my-api")
	for _, wantFile := range []string{
		"go.mod",
		"cmd/my-api/main.go",
		"internal/server/server.go",
		"internal/server/server_test.go",
		"Dockerfile",
		"Makefile",
		".github/workflows/ci.yml",
		"LICENSE",
	} {
		if _, err := os.Stat(filepath.Join(proj, wantFile)); err != nil {
			t.Errorf("expected %s: %v", wantFile, err)
		}
	}

	gomod, err := os.ReadFile(filepath.Join(proj, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(gomod), "module github.com/me/my-api\n") {
		t.Errorf("unexpected go.mod:\n%s", gomod)
	}

	for _, wantText := range []string{
		"What are you building?",
		"What was created",
		"cmd/my-api/main.go",
		"internal/server/server_test.go",
		"Makefile",
		".github/workflows/ci.yml",
		"forge doctor",
		"forge add -i",
	} {
		if !strings.Contains(out, wantText) {
			t.Errorf("output missing %q:\n%s", wantText, out)
		}
	}

	if strings.Contains(out, "License (") {
		t.Errorf("guide mode should reuse default MIT license without prompting:\n%s", out)
	}
}

func TestNewGuideGeneralGeneric(t *testing.T) {
	dir := t.TempDir()
	// Goal 5 (General / docs / notes) skips type/language step; then name and blank description.
	in := "5\nmy-notes\n\n"
	out, err := runWithInput(t, in, "new", "--guide", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	proj := filepath.Join(dir, "my-notes")
	for _, wantFile := range []string{"README.md", "docs/architecture.md", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(proj, wantFile)); err != nil {
			t.Errorf("expected %s: %v", wantFile, err)
		}
	}
	for _, unwanted := range []string{"go.mod", "package.json", "Makefile"} {
		if _, err := os.Stat(filepath.Join(proj, unwanted)); err == nil {
			t.Errorf("generic project should not create %s", unwanted)
		}
	}
	if strings.Contains(out, "Which language or stack") {
		t.Errorf("goal 5 should skip language/stack step:\n%s", out)
	}
	if !strings.Contains(out, "What was created") {
		t.Errorf("expected tour in output:\n%s", out)
	}
}

func TestNewGuideRejectsYesFlag(t *testing.T) {
	if _, err := run(t, "new", "--guide", "--yes"); err == nil {
		t.Fatal("expected error when combining --guide and --yes")
	}
	if _, err := run(t, "new", "my-app", "--guide", "-y", "-o", t.TempDir()); err == nil {
		t.Fatal("expected error when combining --guide and -y")
	}
}

func TestNewGuideDryRunAndPositionalName(t *testing.T) {
	dir := t.TempDir()
	// Goal 1 (CLI), Enter picks #1 (go-cli), positional name skips name prompt, blank description, blank module.
	in := "1\n\n\n\n"
	out, err := runWithInput(t, in, "new", "my-cli", "--guide", "--dry-run", "-o", dir, "--no-git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Would create go-cli project \"my-cli\"") {
		t.Errorf("expected dry-run summary:\n%s", out)
	}
	if strings.Contains(out, "What was created") {
		t.Errorf("--dry-run should not print project tour:\n%s", out)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("dry-run wrote files: %v", entries)
	}
}

func TestNewGuideTourCoversAllTypes(t *testing.T) {
	for _, pt := range scaffold.Types() {
		t.Run(pt.ID, func(t *testing.T) {
			opts := scaffold.Options{
				Name:   "sample-app",
				Module: "github.com/me/sample-app",
				Type:   pt.ID,
			}
			if err := opts.Normalize(); err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			printProjectTour(&buf, opts)
			tour := strings.TrimSpace(buf.String())
			if !strings.Contains(tour, "What was created") {
				t.Fatalf("missing header:\n%s", tour)
			}
			lines := strings.Split(tour, "\n")
			// Header + 4 to 6 tour lines.
			bodyLines := len(lines) - 1
			if bodyLines < 4 || bodyLines > 6 {
				t.Errorf("expected 4-6 tour lines, got %d:\n%s", bodyLines, tour)
			}
			if !strings.Contains(tour, "forge doctor") || !strings.Contains(tour, "forge add -i") {
				t.Errorf("tour should mention forge doctor and forge add -i:\n%s", tour)
			}
		})
	}
}
