package scaffold

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var bunPackageManagerRe = regexp.MustCompile(`"packageManager":\s*"bun@([^"]+)"`)

func TestTemplateAndCIVersionsInSync(t *testing.T) {
	ciPath := filepath.Join("..", "..", ".github", "workflows", "ci.yml")
	ciBytes, err := os.ReadFile(ciPath)
	if err != nil {
		t.Fatalf("read %s: %v", ciPath, err)
	}
	ciContent := strings.ReplaceAll(string(ciBytes), "\r\n", "\n")

	actionPins, err := ActionPins()
	if err != nil {
		t.Fatalf("ActionPins(): %v", err)
	}
	// forge's own release and demo workflows share action majors with the release and demo templates too.
	workflows := []struct{ path, content string }{{ciPath, ciContent}}
	for _, name := range []string{"release.yml", "demo.yml"} {
		wfPath := filepath.Join("..", "..", ".github", "workflows", name)
		wfBytes, err := os.ReadFile(wfPath)
		if err != nil {
			t.Fatalf("read %s: %v", wfPath, err)
		}
		workflows = append(workflows, struct{ path, content string }{wfPath, strings.ReplaceAll(string(wfBytes), "\r\n", "\n")})
	}
	for _, wf := range workflows {
		usesMatches := usesRe.FindAllStringSubmatch(wf.content, -1)
		if len(usesMatches) == 0 {
			t.Fatalf("no uses: action pins found in %s", wf.path)
		}
		for _, m := range usesMatches {
			action, ref := m[2], m[3]
			major, _ := strconv.Atoi(m[4])
			pin, ok := actionPins[action]
			if !ok {
				continue
			}
			if major != pin.Major {
				t.Errorf("%s pins %s@%s (major v%d), but template ActionPins() pins %s@%s (major v%d)",
					wf.path, action, ref, major, action, pin.Ref, pin.Major)
			}
		}
	}

	toolPins, err := ToolPins()
	if err != nil {
		t.Fatalf("ToolPins(): %v", err)
	}
	ciWith := parseWorkflowWithKeys(ciContent)

	checks := []struct {
		action string
		key    string
	}{
		{"actions/setup-python", "python-version"},
		{"erlef/setup-beam", "gleam-version"},
		{"erlef/setup-beam", "otp-version"},
		{"mlugg/setup-zig", "version"},
		{"actions/setup-java", "java-version"},
		{"oven-sh/setup-bun", "bun-version"},
		{"erlef/setup-beam", "elixir-version"},
		{"actions/setup-dotnet", "dotnet-version"},
		{"ruby/setup-ruby", "ruby-version"},
		{"shivammathur/setup-php", "php-version"},
		{"gradle/actions/setup-gradle", "gradle-version"},
		{"opentofu/setup-opentofu", "tofu_version"},
		{"leafo/gh-actions-lua", "luaVersion"},
		{"JohnnyMorganz/stylua-action", "version"},
		{"haskell-actions/hlint-setup", "version"},
		{"ocaml/setup-ocaml", "ocaml-compiler"},
		{"jiro4989/setup-nim-action", "nim-version"},
	}
	// forge's CI installs ocamlformat with opam, at the version the ocaml template's .ocamlformat names
	// (dune build @fmt refuses any other).
	if b, err := templateFS.ReadFile("templates/ocaml/.ocamlformat"); err != nil {
		t.Error(err)
	} else if m := regexp.MustCompile(`(?m)^version = (\S+)$`).FindSubmatch(b); m == nil {
		t.Errorf("templates/ocaml/.ocamlformat names no version")
	} else if !strings.Contains(ciContent, "ocamlformat."+string(m[1])) {
		t.Errorf("%s does not install ocamlformat %s", ciPath, m[1])
	}
	// forge's CI installs Ormolu itself (run-ormolu only formats, it cannot just install), pinned to the
	// version the haskell template's run-ormolu step uses.
	if want := toolPins["haskell-actions/run-ormolu"]["version"]; want == "" || !strings.Contains(ciContent, `ORMOLU_VERSION: "`+want+`"`) {
		t.Errorf("%s does not install Ormolu %q (ORMOLU_VERSION)", ciPath, want)
	}
	for _, c := range checks {
		want := toolPins[c.action][c.key]
		if want == "" {
			t.Errorf("ToolPins()[%q][%q] is empty", c.action, c.key)
			continue
		}
		gotList := ciWith[c.action][c.key]
		if len(gotList) == 0 {
			t.Errorf("%s is missing %s %s (ToolPins() wants %q)", ciPath, c.action, c.key, want)
			continue
		}
		for _, got := range gotList {
			if got != want {
				t.Errorf("%s %s %s = %q, want %q from ToolPins()", ciPath, c.action, c.key, got, want)
			}
		}
	}

	bunPkgBytes, err := fs.ReadFile(templateFS, "templates/bun/package.json.tmpl")
	if err != nil {
		t.Fatalf("read templates/bun/package.json.tmpl: %v", err)
	}
	bunMatch := bunPackageManagerRe.FindSubmatch(bunPkgBytes)
	if bunMatch == nil {
		t.Fatalf("templates/bun/package.json.tmpl missing \"packageManager\": \"bun@<ver>\"")
	}
	wantBun := toolPins["oven-sh/setup-bun"]["bun-version"]
	if gotBun := string(bunMatch[1]); gotBun != wantBun {
		t.Errorf("templates/bun/package.json.tmpl packageManager = bun@%s, want bun@%s from ToolPins()", gotBun, wantBun)
	}

	ciNodeVersions := ciWith["actions/setup-node"]["node-version"]
	if len(ciNodeVersions) == 0 {
		t.Fatalf("%s is missing actions/setup-node node-version", ciPath)
	}
	for _, tmplPath := range []string{
		"templates/node/.github/workflows/ci.yml",
		"templates/node-web/.github/workflows/ci.yml",
		"templates/nextjs/.github/workflows/ci.yml",
		"templates/typescript/.github/workflows/ci.yml",
	} {
		matrixVers := readMatrixVersions(t, tmplPath, "node-version")
		for _, ciNode := range ciNodeVersions {
			if !slices.Contains(matrixVers, ciNode) {
				t.Errorf("%s matrix node-version %v does not include %s node-version %q",
					tmplPath, matrixVers, ciPath, ciNode)
			}
		}
	}
}

func parseWorkflowWithKeys(src string) map[string]map[string][]string {
	out := map[string]map[string][]string{}
	action := ""
	stepIndent := -1
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		ind := leadingIndent(line)
		if stepStartRe.MatchString(line) {
			if stepIndent < 0 || ind <= stepIndent {
				stepIndent = ind
				action = ""
			}
		} else if stepIndent >= 0 && ind <= stepIndent {
			action = ""
			stepIndent = -1
		}
		if m := anyUsesRe.FindStringSubmatch(line); m != nil {
			action = m[1]
			if stepIndent < 0 {
				stepIndent = ind
			}
			continue
		}
		if action == "" {
			continue
		}
		m := withKeyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if out[action] == nil {
			out[action] = map[string][]string{}
		}
		out[action][m[2]] = append(out[action][m[2]], m[5])
	}
	return out
}

func readMatrixVersions(t *testing.T, tmplPath, key string) []string {
	t.Helper()
	b, err := fs.ReadFile(templateFS, tmplPath)
	if err != nil {
		t.Fatalf("read %s: %v", tmplPath, err)
	}
	content := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, line := range strings.Split(content, "\n") {
		mm := matrixKeyRe.FindStringSubmatch(line)
		if mm != nil && mm[1] == key {
			vers := versionTokenRe.FindAllString(mm[2], -1)
			if len(vers) == 0 {
				t.Fatalf("%s has empty matrix for %s", tmplPath, key)
			}
			return vers
		}
	}
	t.Fatalf("%s is missing matrix key %s", tmplPath, key)
	return nil
}

// TestRootDockerfileAlpineMatchesTemplates keeps forge's own image on the Alpine release the
// generated shell Dockerfile uses, so one bump updates both.
func TestRootDockerfileAlpineMatchesTemplates(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^FROM\s+alpine:(\S+)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("root Dockerfile has no FROM alpine:<ver> line")
	}
	pins, err := ImagePins()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pins {
		if p.Image == "alpine" {
			if got := string(m[1]); got != p.Version {
				t.Errorf("root Dockerfile uses alpine:%s, templates pin alpine:%s", got, p.Version)
			}
			return
		}
	}
	t.Error("ImagePins() has no alpine pin")
}

// TestSwiftCIContainerMatchesImagePin keeps the swift CI container (generated projects' and
// forge's own) on the Swift release the Dockerfile template pins; forge upgrade does not track
// container: lines, so this test does.
func TestSwiftCIContainerMatchesImagePin(t *testing.T) {
	pins, err := ImagePins()
	if err != nil {
		t.Fatal(err)
	}
	want := ""
	for _, p := range pins {
		if p.Image == "swift" {
			want = "swift:" + p.Version
		}
	}
	if want == "" {
		t.Fatal("ImagePins() has no swift pin")
	}
	tmpl, err := fs.ReadFile(templateFS, "templates/swift/.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	own, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"swift template CI": tmpl, "forge CI": own} {
		if !strings.Contains(string(b), "container: "+want+"\n") {
			t.Errorf("%s does not run in container %s", name, want)
		}
	}
}

// TestOdinVersionsAgree: Odin has no semantic versions, so the pin is a release tag (dev-YYYY-MM) written
// in forge's CI, the template's CI and the template's Dockerfile, and the odinfmt pin (the ols release
// and the sha256 of its archive) in forge's CI and the template's lint job. They move together.
func TestOdinVersionsAgree(t *testing.T) {
	forgeCI, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	m := renderOdin(t, Options{Name: "tool"})
	templateCI := string(m[".github/workflows/ci.yml"].Content)
	df, err := templateFS.ReadFile("templates/extras/dockerfile/odin/Dockerfile.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	releaseRe := regexp.MustCompile(`release: (dev-\d{4}-\d{2})\b`)
	sources := map[string][]string{
		"forge's ci.yml":        releaseRe.FindAllString(string(forgeCI), -1),
		"the template's ci.yml": releaseRe.FindAllString(templateCI, -1),
		"the Dockerfile":        regexp.MustCompile(`ARG ODIN_VERSION=(dev-\d{4}-\d{2})\b`).FindAllString(string(df), -1),
	}
	pins := map[string]string{}
	for src, found := range sources {
		if len(found) == 0 {
			t.Fatalf("%s pins no Odin release", src)
		}
		for _, f := range found {
			pins[f[strings.Index(f, "dev-"):]] = src
		}
	}
	if len(pins) != 1 {
		t.Errorf("the Odin release pins differ: %v", pins)
	}

	olsRe := regexp.MustCompile(`OLS_VERSION: (\S+)\n(?:\s*#.*\n)?\s*OLS_SHA256: ([0-9a-f]{64})\n`)
	forgeOLS, tmplOLS := olsRe.FindStringSubmatch(string(forgeCI)), olsRe.FindStringSubmatch(templateCI)
	if forgeOLS == nil || tmplOLS == nil {
		t.Fatalf("OLS_VERSION and OLS_SHA256 not found in both ci.yml files (forge: %v, template: %v)", forgeOLS != nil, tmplOLS != nil)
	}
	if forgeOLS[1] != tmplOLS[1] || forgeOLS[2] != tmplOLS[2] {
		t.Errorf("forge's CI installs odinfmt from ols %s (%s...), the template's lint job from %s (%s...)",
			forgeOLS[1], forgeOLS[2][:8], tmplOLS[1], tmplOLS[2][:8])
	}
}
