package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDoctorFreshGoCLI(t *testing.T) {
	dir := t.TempDir()
	opts := Options{
		Name:   "demo",
		Type:   "go-cli",
		Module: "example.com/demo",
	}
	if err := opts.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := RenderNew(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, files, false); err != nil {
		t.Fatal(err)
	}

	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if report.Type != "go-cli" || report.Detected.Type != "go-cli" {
		t.Errorf("Type = %q (detected %q), want go-cli", report.Type, report.Detected.Type)
	}
	if len(report.Upgrade.Changes) != 0 {
		t.Errorf("expected 0 upgrade changes, got %+v", report.Upgrade.Changes)
	}
	if len(report.Upgrade.Advisories) != 0 {
		t.Errorf("expected 0 upgrade advisories, got %+v", report.Upgrade.Advisories)
	}
	if !slices.Equal(report.Missing, []string{"dockerfile", "agents", "release", "demo"}) {
		t.Errorf("Missing = %v, want [dockerfile agents release demo]", report.Missing)
	}

	// Once the release files are written, doctor reports release as present.
	rel, err := LookupComponent("release")
	if err != nil {
		t.Fatal(err)
	}
	relFiles, err := RenderComponent(opts, rel)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, relFiles, false); err != nil {
		t.Fatal(err)
	}
	report, err = Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose after release: %v", err)
	}
	if slices.Contains(report.Missing, "release") {
		t.Errorf("release still missing after it was written: %v", report.Missing)
	}
	found := false
	for _, c := range report.Compatible {
		if c.Name == "release" && c.Present {
			found = true
		}
	}
	if !found {
		t.Errorf("release not reported present: %+v", report.Compatible)
	}
}

func TestDoctorSkipsReleaseWhereItDoesNotApply(t *testing.T) {
	for _, typ := range []string{"python", "go-lib"} {
		t.Run(typ, func(t *testing.T) {
			dir := t.TempDir()
			opts := Options{Name: "demo", Type: typ, Module: "example.com/demo"}
			if err := opts.Normalize(); err != nil {
				t.Fatal(err)
			}
			files, err := Render(opts)
			if err != nil {
				t.Fatal(err)
			}
			if err := Write(dir, files, false); err != nil {
				t.Fatal(err)
			}
			report, err := Diagnose(dir, "")
			if err != nil {
				t.Fatalf("Diagnose: %v", err)
			}
			if report.Type != typ {
				t.Fatalf("Type = %q, want %q", report.Type, typ)
			}
			if slices.Contains(report.Missing, "release") {
				t.Errorf("release listed as missing for %s: %v", typ, report.Missing)
			}
			for _, c := range report.Compatible {
				if c.Name == "release" {
					t.Errorf("release listed as compatible for %s", typ)
				}
			}
		})
	}
}

func TestDoctorBareGoRepoAndCustomWorkflow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/bare\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if report.Type != "go-cli" {
		t.Errorf("Type = %q, want go-cli", report.Type)
	}
	for _, wantMissing := range []string{"ci", "dependabot", "license", "gitignore", "dockerfile"} {
		if !slices.Contains(report.Missing, wantMissing) {
			t.Errorf("expected %q in Missing (%v)", wantMissing, report.Missing)
		}
	}

	// Custom workflow filename should still count CI as present.
	wf := filepath.Join(dir, ".github", "workflows", "test.yml")
	if err := os.MkdirAll(filepath.Dir(wf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wf, []byte("name: test\non: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err = Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose with custom workflow: %v", err)
	}
	if slices.Contains(report.Missing, "ci") {
		t.Errorf("ci should not be missing when custom workflow exists: %v", report.Missing)
	}
	var ciFound bool
	for _, c := range report.Compatible {
		if c.Name == "ci" {
			ciFound = true
			if !c.Present {
				t.Errorf("expected ci Present=true, got false")
			}
		}
	}
	if !ciFound {
		t.Error("expected ci in Compatible")
	}
}

func TestDoctorEmptyGenericExcludesLanguageComponents(t *testing.T) {
	dir := t.TempDir()
	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if report.Type != "generic" {
		t.Errorf("Type = %q, want generic", report.Type)
	}
	for _, excluded := range []string{"ci", "dockerfile"} {
		if slices.Contains(report.Missing, excluded) {
			t.Errorf("%q should not be in Missing for generic: %v", excluded, report.Missing)
		}
		for _, c := range report.Compatible {
			if c.Name == excluded {
				t.Errorf("%q should not be in Compatible for generic", excluded)
			}
		}
	}
}

func TestDoctorReportsOutdatedWorkflowAndDockerfile(t *testing.T) {
	dir := t.TempDir()
	wf := filepath.Join(dir, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(wf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wf, []byte("jobs:\n  t:\n    steps:\n      - uses: actions/checkout@v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM golang:1.22 AS build\nFROM python:3.11-slim\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if len(report.Upgrade.Changes) != 2 {
		t.Fatalf("expected 2 upgrade changes (workflow + Dockerfile), got %+v", report.Upgrade.Changes)
	}
	if len(report.Upgrade.Advisories) != 1 {
		t.Fatalf("expected 1 advisory, got %+v", report.Upgrade.Advisories)
	}

	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if strings.Contains(string(raw), `"updated"`) || strings.Contains(string(raw), `"Updated"`) {
		t.Errorf("JSON output must not contain Updated raw file bytes:\n%s", raw)
	}
	var decoded DoctorReport
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if len(decoded.Upgrade.Changes) != 2 || len(decoded.Upgrade.Advisories) != 1 {
		t.Errorf("round-trip decoded upgrade mismatch: %+v", decoded.Upgrade)
	}
}

func TestDoctorTypeOverrideAndInvalidType(t *testing.T) {
	dir := t.TempDir()

	report, err := Diagnose(dir, "python")
	if err != nil {
		t.Fatalf("Diagnose with override: %v", err)
	}
	if report.Detected.Type != "generic" {
		t.Errorf("Detected.Type = %q, want generic", report.Detected.Type)
	}
	if report.Type != "python" {
		t.Errorf("Type = %q, want python", report.Type)
	}
	if !slices.Contains(report.Missing, "ci") || !slices.Contains(report.Missing, "dockerfile") {
		t.Errorf("python override should include ci and dockerfile in Missing: %v", report.Missing)
	}

	if _, err := Diagnose(dir, "cobol"); err == nil {
		t.Error("expected error for unknown type override")
	}
}

func TestDoctorWeirdDirectoryName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "123 invalid name")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose should handle invalid directory name cleanly: %v", err)
	}
	if report.Type != "generic" {
		t.Errorf("Type = %q, want generic", report.Type)
	}
	if len(report.Compatible) == 0 {
		t.Error("expected compatible components even with weird directory name")
	}
}

// A C# project whose detected name is reserved (it clashes with a package the template uses)
// must still get a report: doctor falls back to a placeholder name.
func TestDoctorReservedCSharpNameFallsBack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "xunit.csproj"), []byte("<Project/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if report.Type != "csharp" {
		t.Errorf("Type = %q, want csharp", report.Type)
	}
	if len(report.Compatible) == 0 {
		t.Error("expected component checks in the report")
	}
}

// newGoCLIProject writes a fresh go-cli project into a temp dir and returns the dir and its options.
func newGoCLIProject(t *testing.T) (string, Options) {
	t.Helper()
	dir := t.TempDir()
	opts := Options{Name: "demo", Type: "go-cli", Module: "example.com/demo"}
	if err := opts.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := Render(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, files, false); err != nil {
		t.Fatal(err)
	}
	return dir, opts
}

func TestDoctorReleaseWorkflowDoesNotCountAsCI(t *testing.T) {
	dir, opts := newGoCLIProject(t)
	if err := os.Remove(filepath.Join(dir, ".github", "workflows", "ci.yml")); err != nil {
		t.Fatal(err)
	}
	rel, err := LookupComponent("release")
	if err != nil {
		t.Fatal(err)
	}
	relFiles, err := RenderComponent(opts, rel)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, relFiles, false); err != nil {
		t.Fatal(err)
	}

	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if !slices.Contains(report.Missing, "ci") {
		t.Errorf("ci should be missing when the only workflow is forge's release.yml: %v", report.Missing)
	}
	if slices.Contains(report.Missing, "release") {
		t.Errorf("release should be present: %v", report.Missing)
	}

	// A workflow the user wrote under any other name still counts as CI.
	if err := os.WriteFile(filepath.Join(dir, ".github", "workflows", "test.yml"), []byte("name: test\non: push\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err = Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose with test.yml: %v", err)
	}
	if slices.Contains(report.Missing, "ci") {
		t.Errorf("ci should be present once test.yml exists: %v", report.Missing)
	}
}

func TestDoctorCountsGoReleaserConfigUnderAnotherName(t *testing.T) {
	for _, name := range []string{".goreleaser.yml", ".config/goreleaser.yml", ".config/goreleaser.yaml"} {
		t.Run(name, func(t *testing.T) {
			dir, _ := newGoCLIProject(t)
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("version: 2\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			report, err := Diagnose(dir, "")
			if err != nil {
				t.Fatalf("Diagnose: %v", err)
			}
			if slices.Contains(report.Missing, "release") {
				t.Errorf("release listed missing with %s present: %v", name, report.Missing)
			}
		})
	}
}

func TestDoctorConfigFileIsNotAGoReleaserSetup(t *testing.T) {
	dir, _ := newGoCLIProject(t)
	// A file named .config, not a folder: nothing can live under it.
	if err := os.WriteFile(filepath.Join(dir, ".config"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if !slices.Contains(report.Missing, "release") {
		t.Errorf("release should still be missing: %v", report.Missing)
	}
}

func TestDoctorDemoWorkflowDoesNotCountAsCI(t *testing.T) {
	dir, opts := newGoCLIProject(t)
	if err := os.Remove(filepath.Join(dir, ".github", "workflows", "ci.yml")); err != nil {
		t.Fatal(err)
	}
	demo, err := LookupComponent("demo")
	if err != nil {
		t.Fatal(err)
	}
	demoFiles, err := RenderComponent(opts, demo)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, demoFiles, false); err != nil {
		t.Fatal(err)
	}

	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if !slices.Contains(report.Missing, "ci") {
		t.Errorf("ci should be missing when the only workflow is forge's demo.yml: %v", report.Missing)
	}
	if slices.Contains(report.Missing, "demo") {
		t.Errorf("demo should be present: %v", report.Missing)
	}
}

func TestDoctorListsDemoMissingForGoCLIAndRust(t *testing.T) {
	for _, typ := range []string{"go-cli", "rust"} {
		t.Run(typ, func(t *testing.T) {
			dir := t.TempDir()
			opts := Options{Name: "demo", Type: typ, Module: "example.com/demo"}
			if err := opts.Normalize(); err != nil {
				t.Fatal(err)
			}
			files, err := Render(opts)
			if err != nil {
				t.Fatal(err)
			}
			if err := Write(dir, files, false); err != nil {
				t.Fatal(err)
			}
			report, err := Diagnose(dir, "")
			if err != nil {
				t.Fatalf("Diagnose: %v", err)
			}
			if !slices.Contains(report.Missing, "demo") {
				t.Fatalf("demo should be missing from a fresh project: %v", report.Missing)
			}

			demo, err := LookupComponent("demo")
			if err != nil {
				t.Fatal(err)
			}
			demoFiles, err := RenderComponent(opts, demo)
			if err != nil {
				t.Fatal(err)
			}
			if err := Write(dir, demoFiles, false); err != nil {
				t.Fatal(err)
			}
			report, err = Diagnose(dir, "")
			if err != nil {
				t.Fatalf("Diagnose after demo: %v", err)
			}
			if slices.Contains(report.Missing, "demo") {
				t.Errorf("demo still missing after it was written: %v", report.Missing)
			}
		})
	}
}

// TestDoctorListsMissingCheck: a project without .forge/check.json misses the check component, and
// the forge-check.yml it writes is not a CI workflow.
func TestDoctorListsMissingCheck(t *testing.T) {
	dir := t.TempDir()
	opts := newOpts(t, "go-cli")
	files, err := Render(opts)
	if err != nil {
		t.Fatal(err)
	}
	var withoutCI []File
	for _, f := range files {
		if !strings.HasPrefix(f.Path, ".github/workflows/") {
			withoutCI = append(withoutCI, f)
		}
	}
	if err := Write(dir, withoutCI, false); err != nil {
		t.Fatal(err)
	}
	report, err := Diagnose(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(report.Missing, "check") {
		t.Errorf("Missing = %v, want it to include check", report.Missing)
	}

	// The check workflow is not CI.
	writeWorkflow(t, dir, "forge-check.yml", "name: forge check\n")
	report, err = Diagnose(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(report.Missing, "ci") {
		t.Errorf("forge-check.yml counted as CI: Missing = %v", report.Missing)
	}
}
