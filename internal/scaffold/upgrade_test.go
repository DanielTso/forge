package scaffold

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestActionPinsComeFromTemplates(t *testing.T) {
	pins, err := ActionPins()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"actions/checkout", "actions/setup-go", "actions/setup-node", "actions/setup-python", "golangci/golangci-lint-action", "denoland/setup-deno", "mlugg/setup-zig"} {
		if p, ok := pins[a]; !ok || !strings.HasPrefix(p.Ref, "v") || p.Major < 1 {
			t.Errorf("missing or bad pin for %s: %+v", a, p)
		}
	}
}

func writeWorkflow(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, ".github", "workflows", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUpgradeChangesOnlyOldMajorPins(t *testing.T) {
	pins, _ := ActionPins()
	checkout := pins["actions/checkout"].Ref
	dir := t.TempDir()
	body := `jobs:
  a:
    steps:
      - uses: actions/checkout@v1   # a comment
      - uses: "actions/setup-go@v2.1.0"
      - uses: actions/checkout@v999
      - uses: actions/checkout@0123456789abcdef0123456789abcdef01234567
      - uses: actions/checkout@main
      - uses: someone/unknown-action@v1
      - uses: ./local-action
      - run: echo "uses: actions/checkout@v1 in a string is not a step"
`
	p := writeWorkflow(t, dir, "ci.yml", body)

	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 2 {
		t.Fatalf("want 2 changes, got %+v", plan.Changes)
	}
	if c := plan.Changes[0]; c.Action != "actions/checkout" || c.From != "v1" || c.To != checkout || c.Line != 4 {
		t.Errorf("first change: %+v", c)
	}
	if c := plan.Changes[1]; c.Action != "actions/setup-go" || c.From != "v2.1.0" || c.Line != 5 {
		t.Errorf("second change: %+v", c)
	}

	// Planning writes nothing.
	if b, _ := os.ReadFile(p); string(b) != body {
		t.Fatal("PlanUpgrade modified the file")
	}

	if err := ApplyUpgrade(dir, plan); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	want := strings.Replace(body, "actions/checkout@v1   # a comment", "actions/checkout@"+checkout+"   # a comment", 1)
	want = strings.Replace(want, `"actions/setup-go@v2.1.0"`, `"actions/setup-go@`+pins["actions/setup-go"].Ref+`"`, 1)
	if string(got) != want {
		t.Errorf("unexpected result:\n%s\nwant:\n%s", got, want)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
			t.Errorf("file mode changed to %v", info.Mode().Perm())
		}
	}

	// A second run finds nothing to do.
	again, _ := PlanUpgrade(dir)
	if len(again.Changes) != 0 {
		t.Errorf("not idempotent: %+v", again.Changes)
	}
}

func TestUpgradeSuggestions(t *testing.T) {
	genericDir := t.TempDir()
	plan, err := PlanUpgrade(genericDir)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Workflows != 0 || strings.Join(plan.Suggestions, ",") != "dependabot" {
		t.Errorf("generic project: %+v", plan)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err = PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Workflows != 0 || strings.Join(plan.Suggestions, ",") != "ci,dependabot" {
		t.Errorf("go project without workflows: %+v", plan)
	}

	writeWorkflow(t, dir, "ci.yaml", "jobs: {}\n")
	if err := os.WriteFile(filepath.Join(dir, ".github", "dependabot.yml"), []byte("version: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, _ = PlanUpgrade(dir)
	if plan.Workflows != 1 || len(plan.Suggestions) != 0 {
		t.Errorf("complete project: %+v", plan)
	}
}

func TestFreshProjectsAreAlreadyCurrent(t *testing.T) {
	dfComp, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	// Every project forge generates today (including optional Dockerfile) must need no upgrade.
	for _, pt := range Types() {
		dir := t.TempDir()
		opts := newOpts(t, pt.ID)
		files, err := Render(opts)
		if err != nil {
			t.Fatal(err)
		}
		if err := Write(dir, files, false); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(dfComp.ExcludeTypes, pt.ID) {
			dfFiles, err := RenderComponent(opts, dfComp)
			if err != nil {
				t.Fatalf("%s: RenderComponent(dockerfile): %v", pt.ID, err)
			}
			if err := Write(dir, dfFiles, true); err != nil {
				t.Fatal(err)
			}
		}
		plan, err := PlanUpgrade(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Changes) != 0 {
			t.Errorf("%s: freshly generated project needs upgrades: %+v", pt.ID, plan.Changes)
		}
		if len(plan.Advisories) != 0 {
			t.Errorf("%s: freshly generated project has advisories: %+v", pt.ID, plan.Advisories)
		}
	}
}

func TestUpgradeToolVersions(t *testing.T) {
	tools, err := ToolPins()
	if err != nil {
		t.Fatal(err)
	}
	gleam := tools["erlef/setup-beam"]["gleam-version"]
	if gleam == "" || tools["mlugg/setup-zig"]["version"] == "" || tools["actions/setup-java"]["java-version"] == "" {
		t.Fatalf("missing tool pins: %+v", tools)
	}
	dir := t.TempDir()
	body := `jobs:
  t:
    steps:
      - uses: erlef/setup-beam@v1
        with:
          otp-version: "1"
          gleam-version: "1.0.0"   # keep
      - uses: mlugg/setup-zig@v2
        with:
          version: 0.0.1
      - uses: goreleaser/goreleaser-action@v7
        with:
          version: 0.0.1
      - uses: erlef/setup-beam@v1
        with:
          gleam-version: "0.34.0"
`
	p := writeWorkflow(t, dir, "ci.yml", body)
	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Only gleam 1.0.0 is bumped: same major. 0.34 -> 1.x is a major jump, so it is advice.
	if len(plan.Changes) != 1 || plan.Changes[0].Line != 7 || plan.Changes[0].To != gleam {
		t.Fatalf("changes: %+v", plan.Changes)
	}
	if len(plan.Advisories) != 3 {
		t.Fatalf("want advice for otp, zig and gleam 0.34, got: %q", plan.Advisories)
	}
	for _, a := range plan.Advisories {
		if strings.Contains(a, "goreleaser") {
			t.Errorf("unrelated action's version key reported: %s", a)
		}
	}
	if err := ApplyUpgrade(dir, plan); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if !strings.Contains(string(got), `gleam-version: "`+gleam+`"   # keep`) || !strings.Contains(string(got), "version: 0.0.1") {
		t.Errorf("unexpected file:\n%s", got)
	}
}

func TestUpgradeNestedListAndSHAPinnedTools(t *testing.T) {
	tools, err := ToolPins()
	if err != nil {
		t.Fatal(err)
	}
	gleam := tools["erlef/setup-beam"]["gleam-version"]
	if gleam == "" {
		t.Fatalf("missing gleam tool pin: %+v", tools)
	}

	t.Run("nested list under with keeps step action", func(t *testing.T) {
		dir := t.TempDir()
		body := `jobs:
  t:
    steps:
      - uses: erlef/setup-beam@v1
        with:
          paths:
            - src/
          gleam-version: "1.0.0"
`
		p := writeWorkflow(t, dir, "ci.yml", body)
		plan, err := PlanUpgrade(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Changes) != 1 || plan.Changes[0].Action != "erlef/setup-beam gleam-version" || plan.Changes[0].From != "1.0.0" || plan.Changes[0].To != gleam {
			t.Fatalf("want gleam-version bump, got changes: %+v", plan.Changes)
		}
		if err := ApplyUpgrade(dir, plan); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(p)
		if !strings.Contains(string(got), `gleam-version: "`+gleam+`"`) {
			t.Errorf("unexpected file:\n%s", got)
		}
	})

	t.Run("sha-pinned actions still check tool versions", func(t *testing.T) {
		dir := t.TempDir()
		beamSHA := "0123456789abcdef0123456789abcdef01234567"
		zigSHA := "0123456789abcdef0123456789abcdef01234567"
		body := `jobs:
  t:
    steps:
      - uses: erlef/setup-beam@` + beamSHA + `
        with:
          gleam-version: "1.0.0"
      - uses: mlugg/setup-zig@` + zigSHA + `
        with:
          version: 0.0.1
`
		p := writeWorkflow(t, dir, "ci.yml", body)
		plan, err := PlanUpgrade(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Changes) != 1 || plan.Changes[0].Action != "erlef/setup-beam gleam-version" || plan.Changes[0].To != gleam {
			t.Fatalf("want only gleam-version bump (SHA pins untouched), got changes: %+v", plan.Changes)
		}
		if len(plan.Advisories) != 1 || !strings.Contains(plan.Advisories[0], "mlugg/setup-zig version") {
			t.Fatalf("want Zig advisory, got: %q", plan.Advisories)
		}
		if err := ApplyUpgrade(dir, plan); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(p)
		s := string(got)
		if !strings.Contains(s, "erlef/setup-beam@"+beamSHA) || !strings.Contains(s, "mlugg/setup-zig@"+zigSHA) {
			t.Errorf("SHA pins were modified:\n%s", s)
		}
		if !strings.Contains(s, `gleam-version: "`+gleam+`"`) {
			t.Errorf("gleam-version not bumped:\n%s", s)
		}
	})
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{{"1.19.2", "1.19.2", 0}, {"1.9", "1.19", -1}, {"2", "1.99.9", 1}, {"0.17.1", "0.17", 1}}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestApplyUpgradeRejectsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require elevated privileges on windows")
	}

	outside := filepath.Join(t.TempDir(), "outside.yml")
	if err := os.WriteFile(outside, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	wfDir := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wfDir, "ci.yml")); err != nil {
		t.Fatal(err)
	}

	plan := UpgradePlan{
		Updated: map[string][]byte{
			".github/workflows/ci.yml": []byte("overwritten\n"),
		},
	}
	if err := ApplyUpgrade(dir, plan); err == nil {
		t.Fatal("ApplyUpgrade succeeded through symlink, want error")
	}

	got, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "keep\n" {
		t.Fatalf("outside file modified: got %q, want %q", got, "keep\n")
	}
}

func TestToolPinsIncludesAllRuntimes(t *testing.T) {
	tools, err := ToolPins()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		action string
		key    string
		ver    string
	}{
		{"actions/setup-go", "go-version", DefaultGoVersion()},
		{"actions/setup-node", "node-version", "24"},
		{"actions/setup-python", "python-version", "3.13"},
		{"denoland/setup-deno", "deno-version", "2.9.8"},
		{"oven-sh/setup-bun", "bun-version", "1.4.4"},
		{"erlef/setup-beam", "elixir-version", "1.20.5"},
		{"actions/setup-dotnet", "dotnet-version", "10.0"},
		{"ruby/setup-ruby", "ruby-version", DefaultRubyVersion},
		{"shivammathur/setup-php", "php-version", "8.5"},
		{"gradle/actions/setup-gradle", "gradle-version", "9.9.3"},
		{"actions/setup-java", "java-version", DefaultJavaVersion},
		{"opentofu/setup-opentofu", "tofu_version", "1.13"},
		{"leafo/gh-actions-lua", "luaVersion", "5.4"},
		{"JohnnyMorganz/stylua-action", "version", "2.6.0"},
		{"haskell-actions/hlint-setup", "version", "3.10"},
		{"haskell-actions/run-ormolu", "version", "0.9.0.0"},
		{"ocaml/setup-ocaml", "ocaml-compiler", "5.5"},
		{"jiro4989/setup-nim-action", "nim-version", "2.4"},
	}
	for _, w := range want {
		if got := tools[w.action][w.key]; got != w.ver {
			t.Errorf("ToolPins()[%q][%q] = %q, want %q", w.action, w.key, got, w.ver)
		}
	}
}

func TestUpgradeWorkflowAllToolchains(t *testing.T) {
	dir := t.TempDir()
	body := `jobs:
  t:
    steps:
      - uses: actions/setup-go@v7
        with:
          go-version: "1.22"
      - uses: actions/setup-node@v7
        with:
          node-version: 20
      - uses: actions/setup-python@v7
        with:
          python-version: "3.10"
      - uses: actions/setup-python@v7
        with:
          python-version: ${{ matrix.python-version }}
      - uses: denoland/setup-deno@v2
        with:
          deno-version: v2.1.0
      - uses: denoland/setup-deno@v2
        with:
          deno-version: v2.x
      - uses: oven-sh/setup-bun@v2
        with:
          bun-version: "1.1.0"
`
	p := writeWorkflow(t, dir, "ci.yml", body)

	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Changes) != 2 {
		t.Fatalf("want 2 changes (deno, bun), got %+v", plan.Changes)
	}
	if c := plan.Changes[0]; c.Action != "denoland/setup-deno deno-version" || c.From != "2.1.0" || c.To != "2.9.8" {
		t.Errorf("first change: %+v", c)
	}
	if c := plan.Changes[1]; c.Action != "oven-sh/setup-bun bun-version" || c.From != "1.1.0" || c.To != "1.4.4" {
		t.Errorf("second change: %+v", c)
	}

	if len(plan.Advisories) != 3 {
		t.Fatalf("want 3 advisories (go, node, python), got %q", plan.Advisories)
	}
	wantAdvice := []string{
		"actions/setup-go go-version",
		"actions/setup-node node-version",
		"actions/setup-python python-version",
	}
	for i, sub := range wantAdvice {
		if !strings.Contains(plan.Advisories[i], sub) {
			t.Errorf("advisory[%d] = %q, want substring %q", i, plan.Advisories[i], sub)
		}
	}

	if err := ApplyUpgrade(dir, plan); err != nil {
		t.Fatal(err)
	}
	gotBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	for _, wantLine := range []string{
		`go-version: "1.22"`,
		`node-version: 20`,
		`python-version: "3.10"`,
		`python-version: ${{ matrix.python-version }}`,
		`deno-version: v2.9.8`,
		`deno-version: v2.x`,
		`bun-version: "1.4.4"`,
	} {
		if !strings.Contains(got, wantLine) {
			t.Errorf("updated workflow missing %q:\n%s", wantLine, got)
		}
	}
}

func TestImagePinsFromTemplates(t *testing.T) {
	pins, err := ImagePins()
	if err != nil {
		t.Fatal(err)
	}
	want := []ImagePin{
		{Image: "alpine", Version: "3.25", Suffix: ""},
		{Image: "debian", Version: "13", Suffix: "-slim"},
		{Image: "denoland/deno", Version: "2.9.8", Suffix: ""},
		{Image: "eclipse-temurin", Version: "25", Suffix: "-jre"},
		{Image: "golang", Version: DefaultGoVersion(), Suffix: ""},
		{Image: "gradle", Version: "9.9.3", Suffix: ""},
		{Image: "haskell", Version: "9.12", Suffix: "-slim-bookworm"},
		{Image: "maven", Version: "25", Suffix: ""},
		{Image: "mcr.microsoft.com/dotnet/runtime", Version: "10.0", Suffix: ""},
		{Image: "mcr.microsoft.com/dotnet/sdk", Version: "10.0", Suffix: ""},
		{Image: "nimlang/nim", Version: "2.4", Suffix: ""},
		{Image: "node", Version: "24", Suffix: "-slim"},
		{Image: "ocaml/opam", Version: "5.5", Suffix: ""},
		{Image: "oven/bun", Version: "1.4.4", Suffix: ""},
		{Image: "php", Version: "8.5", Suffix: "-cli"},
		{Image: "python", Version: "3.13", Suffix: "-slim"},
		{Image: "ruby", Version: DefaultRubyVersion, Suffix: "-slim"},
		{Image: "swift", Version: "6.4", Suffix: ""},
	}
	if len(pins) != len(want) {
		t.Fatalf("ImagePins() returned %d pins: %+v, want %d: %+v", len(pins), pins, len(want), want)
	}
	for i := range want {
		if pins[i] != want[i] {
			t.Errorf("ImagePins()[%d] = %+v, want %+v", i, pins[i], want[i])
		}
	}
}

func TestUpgradeDockerfiles(t *testing.T) {
	dir := t.TempDir()
	df := strings.Join([]string{
		"# syntax=docker/dockerfile:1",
		"FROM --platform=$BUILDPLATFORM golang:1.22 AS build # go builder",
		"FROM denoland/deno:2.1.0",
		"FROM oven/bun:1.1.0 AS runtime",
		"FROM python:3.11-slim",
		"FROM node:20-slim",
		"FROM eclipse-temurin:21-jre",
		"FROM maven:3-eclipse-temurin-21 AS java-build",
		// Must be ignored:
		"FROM golang:1.22@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"FROM denoland/deno:latest",
		"FROM python:3.11-alpine",
		"FROM rust:1 AS rust-build",
		"FROM golang:1.99",
		"FROM node:99-slim",
		"FROM maven:3-eclipse-temurin-99",
		"FROM golang:1",
		"",
	}, "\r\n")

	dfPath := filepath.Join(dir, "Dockerfile")
	if err := os.WriteFile(dfPath, []byte(df), 0o600); err != nil {
		t.Fatal(err)
	}

	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Dockerfiles != 1 {
		t.Fatalf("plan.Dockerfiles = %d, want 1", plan.Dockerfiles)
	}
	if len(plan.Changes) != 3 {
		t.Fatalf("want 3 changes (golang, deno, bun), got %+v", plan.Changes)
	}
	wantChanges := []ActionChange{
		{File: "Dockerfile", Line: 2, Action: "golang", From: "1.22", To: DefaultGoVersion()},
		{File: "Dockerfile", Line: 3, Action: "denoland/deno", From: "2.1.0", To: "2.9.8"},
		{File: "Dockerfile", Line: 4, Action: "oven/bun", From: "1.1.0", To: "1.4.4"},
	}
	for i, w := range wantChanges {
		if plan.Changes[i] != w {
			t.Errorf("change[%d] = %+v, want %+v", i, plan.Changes[i], w)
		}
	}

	if len(plan.Advisories) != 4 {
		t.Fatalf("want 4 advisories (python, node, eclipse-temurin, maven), got %q", plan.Advisories)
	}
	wantAdvisories := []string{
		"Dockerfile:5  python 3.11-slim -> 3.13-slim",
		"Dockerfile:6  node 20-slim -> 24-slim",
		"Dockerfile:7  eclipse-temurin 21-jre -> 25-jre",
		"Dockerfile:8  maven 3-eclipse-temurin-21 -> 3-eclipse-temurin-25",
	}
	for i, sub := range wantAdvisories {
		if !strings.Contains(plan.Advisories[i], sub) {
			t.Errorf("advisory[%d] = %q, want substring %q", i, plan.Advisories[i], sub)
		}
	}

	if err := ApplyUpgrade(dir, plan); err != nil {
		t.Fatal(err)
	}
	gotBytes, err := os.ReadFile(dfPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	wantDF := strings.Replace(df, "golang:1.22 AS build # go builder", "golang:"+DefaultGoVersion()+" AS build # go builder", 1)
	wantDF = strings.Replace(wantDF, "denoland/deno:2.1.0", "denoland/deno:2.9.8", 1)
	wantDF = strings.Replace(wantDF, "oven/bun:1.1.0 AS runtime", "oven/bun:1.4.4 AS runtime", 1)
	if got != wantDF {
		t.Errorf("unexpected Dockerfile:\n%q\nwant:\n%q", got, wantDF)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(dfPath); info.Mode().Perm() != 0o600 {
			t.Errorf("file mode changed to %v", info.Mode().Perm())
		}
	}

	// Idempotent: second plan has 0 changes and same 4 advisories.
	again, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Changes) != 0 {
		t.Errorf("not idempotent: %+v", again.Changes)
	}
	if len(again.Advisories) != 4 {
		t.Errorf("second plan advisories = %d, want 4", len(again.Advisories))
	}
}

func TestUpgradeWildcardAndAdvisoryToolPins(t *testing.T) {
	dir := t.TempDir()
	body := `jobs:
  t:
    steps:
      - uses: erlef/setup-beam@v1
        with:
          otp-version: "28"
          elixir-version: "1.15.0"
      - uses: actions/setup-dotnet@v6
        with:
          dotnet-version: "9.0.x"
      - uses: actions/setup-dotnet@v6
        with:
          dotnet-version: "10.0.x"
      - uses: actions/setup-dotnet@v6
        with:
          dotnet-version: 10.x
      - uses: denoland/setup-deno@v2
        with:
          deno-version: v2.1.x # keep this comment
`
	p := writeWorkflow(t, dir, "ci.yml", body)

	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 1 {
		t.Fatalf("want 1 change (deno wildcard), got %+v", plan.Changes)
	}
	if c := plan.Changes[0]; c.Action != "denoland/setup-deno deno-version" || c.From != "2.1.x" || c.To != "2.9.x" {
		t.Errorf("change: %+v", c)
	}
	wantAdvice := []string{
		"erlef/setup-beam elixir-version 1.15.0 -> 1.20.5",
		"actions/setup-dotnet dotnet-version 9.0.x -> 10.0.x",
	}
	if len(plan.Advisories) != len(wantAdvice) {
		t.Fatalf("want %d advisories, got %q", len(wantAdvice), plan.Advisories)
	}
	for i, sub := range wantAdvice {
		if !strings.Contains(plan.Advisories[i], sub) {
			t.Errorf("advisory[%d] = %q, want substring %q", i, plan.Advisories[i], sub)
		}
	}

	if err := ApplyUpgrade(dir, plan); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(body, "deno-version: v2.1.x # keep", "deno-version: v2.9.x # keep", 1)
	if string(got) != want {
		t.Errorf("updated workflow:\n%s\nwant:\n%s", got, want)
	}
}

func TestUpgradeAdvisoryImagePins(t *testing.T) {
	dir := t.TempDir()
	df := strings.Join([]string{
		"FROM alpine:3.19",
		"FROM debian:bookworm-slim AS build",
		"FROM debian:12-slim",
		"FROM mcr.microsoft.com/dotnet/sdk:9.0 AS build",
		"FROM mcr.microsoft.com/dotnet/runtime:9.0",
		// Must be ignored: floating, current, unsuffixed or variant tags, and untracked images.
		"FROM alpine:3",
		"FROM alpine:3.25",
		"FROM debian:trixie-slim",
		"FROM debian:13-slim",
		"FROM debian:bookworm",
		"FROM mcr.microsoft.com/dotnet/sdk:9.0-alpine",
		"FROM gcr.io/distroless/cc-debian12:nonroot",
		"",
	}, "\n")
	dfPath := filepath.Join(dir, "Dockerfile")
	if err := os.WriteFile(dfPath, []byte(df), 0o600); err != nil {
		t.Fatal(err)
	}

	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 0 {
		t.Fatalf("advisory images must never be rewritten, got %+v", plan.Changes)
	}
	wantAdvice := []string{
		"Dockerfile:1  alpine 3.19 -> 3.25",
		"Dockerfile:2  debian bookworm-slim -> 13-slim",
		"Dockerfile:3  debian 12-slim -> 13-slim",
		"Dockerfile:4  mcr.microsoft.com/dotnet/sdk 9.0 -> 10.0",
		"Dockerfile:5  mcr.microsoft.com/dotnet/runtime 9.0 -> 10.0",
	}
	if len(plan.Advisories) != len(wantAdvice) {
		t.Fatalf("want %d advisories, got %q", len(wantAdvice), plan.Advisories)
	}
	for i, sub := range wantAdvice {
		if !strings.Contains(plan.Advisories[i], sub) {
			t.Errorf("advisory[%d] = %q, want substring %q", i, plan.Advisories[i], sub)
		}
	}
}

func TestTruncateVersion(t *testing.T) {
	for _, tc := range []struct {
		in   string
		n    int
		want string
	}{
		{"10.0.404", 2, "10.0"},
		{"2.9.8", 1, "2"},
		{"1.4", 3, "1.4"},
	} {
		if got := truncateVersion(tc.in, tc.n); got != tc.want {
			t.Errorf("truncateVersion(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}

func TestUpgradeV090LanguagePins(t *testing.T) {
	dir := t.TempDir()
	writeWorkflow(t, dir, "ci.yml", `jobs:
  t:
    steps:
      - uses: ruby/setup-ruby@v1
        with:
          ruby-version: "3.3"
      - uses: shivammathur/setup-php@v2
        with:
          php-version: "8.3"
      - uses: gradle/actions/setup-gradle@v6
        with:
          gradle-version: "8.14"
`)
	df := strings.Join([]string{
		"FROM ruby:3.3-slim",
		"FROM php:8.3-cli",
		"FROM gradle:8.14-jdk21 AS build",
		"FROM swift:6.1 AS swift-build",
		"FROM swift:6.1-slim",
		"FROM haskell:9.10-slim-bookworm AS build",
		"FROM ocaml/opam:ubuntu-24.04-ocaml-5.3 AS ocaml",
		"FROM nimlang/nim:2.2 AS nim",
		// Ignored: floating, current, or variant tags.
		"FROM composer:2 AS deps",
		"FROM ruby:3.3-alpine",
		"FROM php:8.5-cli",
		"FROM swift:6.4-slim",
		"FROM haskell:9.12-slim-bookworm",
		"FROM haskell:9.10",
		"FROM ocaml/opam:debian-13-ocaml-5.5",
		"FROM ocaml/opam:alpine",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(df), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 0 {
		t.Fatalf("these pins are advise-only, got changes %+v", plan.Changes)
	}
	want := []string{
		"ruby/setup-ruby ruby-version 3.3 -> " + DefaultRubyVersion,
		"shivammathur/setup-php php-version 8.3 -> 8.5",
		"gradle/actions/setup-gradle gradle-version 8.14 -> 9.9.3",
		"Dockerfile:1  ruby 3.3-slim -> " + DefaultRubyVersion + "-slim",
		"Dockerfile:2  php 8.3-cli -> 8.5-cli",
		"Dockerfile:3  gradle 8.14-jdk21 -> 9.9.3-jdk21",
		"Dockerfile:4  swift 6.1 -> 6.4",
		"Dockerfile:5  swift 6.1-slim -> 6.4-slim",
		"Dockerfile:6  haskell 9.10-slim-bookworm -> 9.12-slim-bookworm",
		"Dockerfile:7  ocaml/opam ubuntu-24.04-ocaml-5.3 -> ubuntu-24.04-ocaml-5.5",
		"Dockerfile:8  nimlang/nim 2.2 -> 2.4",
	}
	all := strings.Join(plan.Advisories, "\n")
	if len(plan.Advisories) != len(want) {
		t.Fatalf("want %d advisories, got %d:\n%s", len(want), len(plan.Advisories), all)
	}
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("missing advisory %q in:\n%s", w, all)
		}
	}
}

// TestUpgradeReportsTofuVersion: tofu_version has an underscore, unlike every other tracked key.
func TestUpgradeReportsTofuVersion(t *testing.T) {
	dir := t.TempDir()
	writeWorkflow(t, dir, "ci.yml", `jobs:
  t:
    steps:
      - uses: opentofu/setup-opentofu@v2
        with:
          tofu_version: "1.6.x"
          tofu_wrapper: false
      - uses: opentofu/setup-opentofu@v2
        with:
          tofu_version: 1.13.2
`)
	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 0 {
		t.Fatalf("tofu_version is advise-only, got changes %+v", plan.Changes)
	}
	all := strings.Join(plan.Advisories, "\n")
	if len(plan.Advisories) != 1 || !strings.Contains(all, "opentofu/setup-opentofu tofu_version 1.6.x -> 1.13.x") {
		t.Fatalf("want one advisory 1.6.x -> 1.13.x, got:\n%s", all)
	}
}

// TestUpgradeReportsLuaVersions: luaVersion is camelCase, and both it and the StyLua version are
// advise-only (a new Lua is a new language version; a new StyLua can reformat code). A matrix
// expression (${{ matrix.lua }}) is not a version and is left alone.
func TestUpgradeReportsLuaVersions(t *testing.T) {
	dir := t.TempDir()
	writeWorkflow(t, dir, "ci.yml", `jobs:
  t:
    steps:
      - uses: leafo/gh-actions-lua@v13
        with:
          luaVersion: ${{ matrix.lua }}
      - uses: leafo/gh-actions-lua@v13
        with:
          luaVersion: "5.3"
      - uses: JohnnyMorganz/stylua-action@v5
        with:
          token: ${{ secrets.GITHUB_TOKEN }}
          version: "2.0.1"
          args: --check src
`)
	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 0 {
		t.Fatalf("lua versions are advise-only, got changes %+v", plan.Changes)
	}
	all := strings.Join(plan.Advisories, "\n")
	for _, w := range []string{"leafo/gh-actions-lua luaVersion 5.3 -> 5.4", "JohnnyMorganz/stylua-action version 2.0.1 -> 2.6.0"} {
		if !strings.Contains(all, w) {
			t.Errorf("missing advisory %q in:\n%s", w, all)
		}
	}
	if len(plan.Advisories) != 2 {
		t.Errorf("want 2 advisories, got:\n%s", all)
	}
}

// TestUpgradeBumpsForgeAction: forge's own action is pinned to a full release, so an older release
// with the same major (v0.21.0 -> v0.22.0) is upgraded too.
func TestUpgradeBumpsForgeAction(t *testing.T) {
	dir := t.TempDir()
	body := "jobs:\n  check:\n    steps:\n      - uses: actions/checkout@v7\n      - uses: DanielTso/forge@v0.21.0\n      - run: forge check\n"
	p := writeWorkflow(t, dir, "forge-check.yml", body)
	plan, err := PlanUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := "v" + ForgeActionVersion
	if len(plan.Changes) != 1 {
		t.Fatalf("want 1 change, got %+v", plan.Changes)
	}
	if c := plan.Changes[0]; c.Action != "DanielTso/forge" || c.From != "v0.21.0" || c.To != want || c.Line != 5 {
		t.Errorf("change = %+v, want DanielTso/forge v0.21.0 -> %s on line 5", c, want)
	}
	if err := ApplyUpgrade(dir, plan); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != strings.Replace(body, "@v0.21.0", "@"+want, 1) {
		t.Errorf("upgraded workflow:\n%s", got)
	}

	// The current release, and a newer one, are left alone.
	for _, ref := range []string{want, "v0.99.0", "v1.0.0"} {
		writeWorkflow(t, dir, "forge-check.yml", "jobs:\n  check:\n    steps:\n      - uses: DanielTso/forge@"+ref+"\n")
		plan, err := PlanUpgrade(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Changes) != 0 {
			t.Errorf("%s: unexpected changes %+v", ref, plan.Changes)
		}
	}
}
