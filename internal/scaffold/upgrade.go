package scaffold

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// usesRe matches a workflow step's `uses: owner/repo[/path]@vN[.N...]` line. Only version tags are
// matched: commit SHAs, branches and local actions (./) are never touched.
var usesRe = regexp.MustCompile(`(?m)^(\s*-?\s*uses:\s*["']?)([A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+)@(v(\d+)(?:\.\d+)*)(["']?)`)

// ActionPin is the version forge's templates pin a GitHub Action to.
type ActionPin struct {
	Action string // e.g. "actions/checkout"
	Ref    string // e.g. "v7"
	Major  int
}

// ActionPins returns, for every GitHub Action used by forge's workflow templates, the newest
// version they pin. These are the versions `forge upgrade` moves a project's workflows to.
func ActionPins() (map[string]ActionPin, error) {
	pins := map[string]ActionPin{}
	err := fs.WalkDir(templateFS, "templates", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.Contains(p, "/.github/workflows/") {
			return nil
		}
		b, err := fs.ReadFile(templateFS, p)
		if err != nil {
			return err
		}
		for _, m := range usesRe.FindAllStringSubmatch(templateVersionVars().Replace(string(b)), -1) {
			major, _ := strconv.Atoi(m[4])
			if cur, ok := pins[m[2]]; !ok || olderRef(cur.Major, cur.Ref, major, m[3]) {
				pins[m[2]] = ActionPin{Action: m[2], Ref: m[3], Major: major}
			}
		}
		return nil
	})
	return pins, err
}

// olderRef reports whether the action ref aRef (major aMajor) is older than bRef (major bMajor). Refs
// with the same major compare in full, so a full-release pin (v0.21.0 < v0.22.0) is older too.
// Missing components count as 0: v7 equals v7.0.
func olderRef(aMajor int, aRef string, bMajor int, bRef string) bool {
	if aMajor != bMajor {
		return aMajor < bMajor
	}
	return compareVersions(strings.TrimPrefix(aRef, "v"), strings.TrimPrefix(bRef, "v")) < 0
}

// ActionChange is one `uses:` pin that `forge upgrade` changes.
type ActionChange struct {
	File   string // slash-separated, relative to the project root
	Line   int
	Action string
	From   string
	To     string
}

// UpgradePlan is everything `forge upgrade` would do in a project.
type UpgradePlan struct {
	Changes []ActionChange
	// Updated maps each file that changes to its new content.
	Updated map[string][]byte
	// Workflows is how many workflow files were inspected.
	Workflows int
	// Dockerfiles is how many Dockerfiles were inspected (0 or 1).
	Dockerfiles int
	// Suggestions name components the project lacks, e.g. "dependabot".
	Suggestions []string
	// Advisories describe newer tool or base image versions that upgrade reports but does not apply.
	Advisories []string
}

// PlanUpgrade inspects the workflows under dir/.github/workflows and any Dockerfile at the
// project root, working out which action, tool, or base image pins are older than forge's
// templates. It reads only; ApplyUpgrade writes.
func PlanUpgrade(dir string) (UpgradePlan, error) {
	plan := UpgradePlan{Updated: map[string][]byte{}}
	pins, err := ActionPins()
	if err != nil {
		return plan, err
	}
	tools, err := ToolPins()
	if err != nil {
		return plan, err
	}
	imagePins, err := ImagePins()
	if err != nil {
		return plan, err
	}

	wfDir := filepath.Join(dir, ".github", "workflows")
	names, err := workflowFiles(dir)
	if err != nil {
		return plan, err
	}
	for _, name := range names {
		plan.Workflows++
		rel := path.Join(".github", "workflows", name)
		src, err := os.ReadFile(filepath.Join(wfDir, name))
		if err != nil {
			return plan, err
		}
		out, changes, advice := upgradeWorkflow(rel, src, pins, tools)
		plan.Advisories = append(plan.Advisories, advice...)
		if len(changes) > 0 {
			plan.Changes = append(plan.Changes, changes...)
			plan.Updated[rel] = out
		}
	}

	dfPath := filepath.Join(dir, "Dockerfile")
	if info, err := os.Stat(dfPath); err == nil && !info.IsDir() {
		plan.Dockerfiles++
		src, err := os.ReadFile(dfPath)
		if err != nil {
			return plan, err
		}
		out, changes, advice := upgradeDockerfile("Dockerfile", src, imagePins)
		plan.Advisories = append(plan.Advisories, advice...)
		if len(changes) > 0 {
			plan.Changes = append(plan.Changes, changes...)
			plan.Updated["Dockerfile"] = out
		}
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return plan, err
	}

	if _, err := os.Stat(filepath.Join(dir, ".github", "dependabot.yml")); errors.Is(err, fs.ErrNotExist) {
		if _, err2 := os.Stat(filepath.Join(dir, ".github", "dependabot.yaml")); errors.Is(err2, fs.ErrNotExist) {
			plan.Suggestions = append(plan.Suggestions, "dependabot")
		}
	}
	if plan.Workflows == 0 {
		if det, err := Detect(dir); err == nil && det.Type != "generic" {
			plan.Suggestions = append(plan.Suggestions, "ci")
		}
	}
	sort.Strings(plan.Suggestions)
	return plan, nil
}

// workflowFiles returns the names of the workflow files in dir/.github/workflows: entries ending in
// .yml or .yaml that are not directories. A missing folder has none.
func workflowFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, ".github", "workflows"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && (strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")) {
			names = append(names, name)
		}
	}
	return names, nil
}

// toolPolicy says what `forge upgrade` does with a tool version set in a step's `with:` block.
type toolPolicy int

const (
	toolBump   toolPolicy = iota // update it when the major version is the same (a compatible update)
	toolAdvise                   // only report a newer version; updating may need code changes
)

// toolKeys lists, per action, the `with:` keys holding a tool version and what upgrade does with them.
var toolKeys = map[string]map[string]toolPolicy{
	"actions/setup-go":     {"go-version": toolAdvise},
	"actions/setup-node":   {"node-version": toolAdvise},
	"actions/setup-python": {"python-version": toolAdvise},
	"denoland/setup-deno":  {"deno-version": toolBump},
	"oven-sh/setup-bun":    {"bun-version": toolBump},
	"erlef/setup-beam":     {"gleam-version": toolBump, "otp-version": toolAdvise, "elixir-version": toolAdvise},
	// A new Ruby, PHP or Gradle release can need code or build changes: report, never rewrite.
	"ruby/setup-ruby":             {"ruby-version": toolAdvise},
	"shivammathur/setup-php":      {"php-version": toolAdvise},
	"gradle/actions/setup-gradle": {"gradle-version": toolAdvise},
	"mlugg/setup-zig":             {"version": toolAdvise},
	"actions/setup-java":          {"java-version": toolAdvise},
	"actions/setup-dotnet":        {"dotnet-version": toolAdvise},
	"opentofu/setup-opentofu":     {"tofu_version": toolAdvise},
	// A new Lua minor is a different language version, and a new StyLua can reformat code (failing
	// stylua --check): report both, never rewrite.
	"leafo/gh-actions-lua":        {"luaVersion": toolAdvise},
	"JohnnyMorganz/stylua-action": {"version": toolAdvise},
	// A new HLint can add hints and a new Ormolu can format differently, failing CI: report, never rewrite.
	"haskell-actions/hlint-setup": {"version": toolAdvise},
	"haskell-actions/run-ormolu":  {"version": toolAdvise},
	// A new OCaml can need code changes: report, never rewrite.
	"ocaml/setup-ocaml": {"ocaml-compiler": toolAdvise},
	// A new Nim can deprecate or change APIs: report, never rewrite.
	"jiro4989/setup-nim-action": {"nim-version": toolAdvise},
	// Not tracked: laytan/setup-odin's release (and the Dockerfile's ODIN_VERSION) is a dev-YYYY-MM tag,
	// not a numeric version, so withKeyRe never matches it.
}

var (
	stepStartRe = regexp.MustCompile(`^\s*-\s`)
	anyUsesRe   = regexp.MustCompile(`^\s*(?:-\s*)?uses:\s*["']?([A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+)@`)
	// withKeyRe groups: 1 indent, 2 key, 3 spacing, 4 opening quote and "v", 5 version,
	// 6 wildcard suffix (".x", as in "10.0.x" or "v2.x"), 7 closing quote, 8 trailing comment.
	withKeyRe        = regexp.MustCompile(`^(\s+)([A-Za-z_-]+):(\s*)(["']?v?)(\d+(?:\.\d+)*)((?:\.x)?)(["']?)(\s*(?:#.*)?)$`)
	matrixKeyRe      = regexp.MustCompile(`^\s+(node-version|python-version):\s*\[([^\]]+)\]`)
	versionTokenRe   = regexp.MustCompile(`\d+(?:\.\d+)*`)
	dockerFromRe     = regexp.MustCompile(`(?m)^FROM\s+([^\s:]+):(\d+(?:\.\d+)*)`)
	dockerFromLineRe = regexp.MustCompile(`^(\s*(?i:FROM)\s+(?:--[A-Za-z0-9_-]+=\S+\s+)*)([^\s#]+)(.*)$`)
	numericVersionRe = regexp.MustCompile(`^\d+(?:\.\d+)*$`)
	mavenTagRe       = regexp.MustCompile(`^(\d+(?:\.\d+)*)-eclipse-temurin-(\d+)$`)
	gradleTagRe      = regexp.MustCompile(`^(\d+(?:\.\d+)*)(-jdk\d+)$`)
)

// ImagePin is the base image version forge's Dockerfile templates pin to.
type ImagePin struct {
	Image   string // e.g. "golang", "python", "maven"
	Version string // e.g. "1.27", "3.13", "25"
	Suffix  string // e.g. "", "-slim", "-jre"
}

type imagePolicy struct {
	policy toolPolicy
	suffix string
	maven  bool
	// gradle tags look like 9.9.3-jdk25: the Gradle version is tracked and the -jdkNN part is kept.
	gradle bool
	// optionalSuffix is a variant suffix (e.g. swift's "-slim") that a tag may carry; it is kept.
	optionalSuffix string
	// prefixed tags carry a variant before the version, which is kept: group 1 is that prefix, group 2
	// the tracked version (ocaml/opam:debian-13-ocaml-5.5).
	prefixed *regexp.Regexp
	// aliases maps codename tags (after the suffix is removed) to their version, e.g. "bookworm" -> "12".
	aliases map[string]string
}

var imagePolicies = map[string]imagePolicy{
	"golang":          {policy: toolBump, suffix: ""},
	"denoland/deno":   {policy: toolBump, suffix: ""},
	"oven/bun":        {policy: toolBump, suffix: ""},
	"python":          {policy: toolAdvise, suffix: "-slim"},
	"node":            {policy: toolAdvise, suffix: "-slim"},
	"eclipse-temurin": {policy: toolAdvise, suffix: "-jre"},
	"maven":           {policy: toolAdvise, maven: true},
	// Each Alpine "minor" is a separate distro release, and a .NET major needs a TargetFramework edit,
	// so these are only reported, never rewritten.
	"alpine":                           {policy: toolAdvise, suffix: ""},
	"debian":                           {policy: toolAdvise, suffix: "-slim", aliases: map[string]string{"bullseye": "11", "bookworm": "12", "trixie": "13"}},
	"mcr.microsoft.com/dotnet/sdk":     {policy: toolAdvise, suffix: ""},
	"mcr.microsoft.com/dotnet/runtime": {policy: toolAdvise, suffix: ""},
	"ruby":                             {policy: toolAdvise, suffix: "-slim"},
	"php":                              {policy: toolAdvise, suffix: "-cli"},
	"swift":                            {policy: toolAdvise, suffix: "", optionalSuffix: "-slim"},
	"gradle":                           {policy: toolAdvise, gradle: true},
	// A new GHC can need code changes (and the tag names its Debian release).
	"haskell": {policy: toolAdvise, suffix: "-slim-bookworm"},
	// A new OCaml can need code changes; the tag's distro part (debian-13-ocaml-) is kept.
	"nimlang/nim": {policy: toolAdvise, suffix: ""},
	"ocaml/opam":  {policy: toolAdvise, prefixed: regexp.MustCompile(`^(.+-ocaml-)(\d+(?:\.\d+)*)$`)},
	// Not tracked: gcr.io/distroless/* carries its Debian version in the image name, not the tag;
	// rust:1 and composer:2 are floating major tags.
}

// parseImageTag returns the tracked version in tag and, for maven and gradle images, the part of
// the tag to keep around a newer version (the maven prefix, or the gradle -jdkNN suffix).
func parseImageTag(pol imagePolicy, tag string) (ver, keep string, ok bool) {
	if pol.gradle {
		m := gradleTagRe.FindStringSubmatch(tag)
		if m == nil {
			return "", "", false
		}
		return m[1], m[2], true
	}
	if pol.prefixed != nil {
		m := pol.prefixed.FindStringSubmatch(tag)
		if m == nil {
			return "", "", false
		}
		return m[2], m[1], true
	}
	if pol.maven {
		m := mavenTagRe.FindStringSubmatch(tag)
		if m == nil {
			return "", "", false
		}
		return m[2], m[1] + "-eclipse-temurin-", true
	}
	if pol.optionalSuffix != "" && strings.HasSuffix(tag, pol.optionalSuffix) {
		keep = pol.optionalSuffix
		tag = strings.TrimSuffix(tag, pol.optionalSuffix)
	}
	if pol.suffix != "" && !strings.HasSuffix(tag, pol.suffix) {
		return "", "", false
	}
	ver = strings.TrimSuffix(tag, pol.suffix)
	if alias, ok := pol.aliases[ver]; ok {
		ver = alias
	}
	if !numericVersionRe.MatchString(ver) {
		return "", "", false
	}
	return ver, keep, true
}

// ImagePins returns a deterministically sorted slice of tracked Dockerfile base image pins
// parsed from forge's Dockerfile templates.
func ImagePins() ([]ImagePin, error) {
	byImage := map[string]ImagePin{}
	err := fs.WalkDir(templateFS, "templates/extras/dockerfile", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, "/Dockerfile.tmpl") {
			return err
		}
		b, err := fs.ReadFile(templateFS, p)
		if err != nil {
			return err
		}
		text := templateVersionVars().Replace(string(b))
		for _, line := range strings.Split(text, "\n") {
			m := dockerFromLineRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			ref := m[2]
			if strings.Contains(ref, "@") {
				continue
			}
			image, tag, ok := strings.Cut(ref, ":")
			if !ok {
				continue
			}
			pol, ok := imagePolicies[image]
			if !ok {
				continue
			}
			ver, _, ok := parseImageTag(pol, tag)
			if !ok {
				continue
			}
			if cur, exists := byImage[image]; !exists || compareVersions(ver, cur.Version) > 0 {
				byImage[image] = ImagePin{Image: image, Version: ver, Suffix: pol.suffix}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	images := make([]string, 0, len(byImage))
	for img := range byImage {
		images = append(images, img)
	}
	sort.Strings(images)
	out := make([]ImagePin, 0, len(images))
	for _, img := range images {
		out = append(out, byImage[img])
	}
	return out, nil
}

var matrixToolActions = map[string]string{
	"node-version":   "actions/setup-node",
	"python-version": "actions/setup-python",
}

var dockerfileToolSources = []struct {
	path   string
	image  string
	action string
	key    string
}{
	{"templates/extras/dockerfile/deno/Dockerfile.tmpl", "denoland/deno", "denoland/setup-deno", "deno-version"},
	{"templates/extras/dockerfile/bun/Dockerfile.tmpl", "oven/bun", "oven-sh/setup-bun", "bun-version"},
}

func recordToolPin(pins map[string]map[string]string, action, key, ver string) {
	if ver == "" {
		return
	}
	if pins[action] == nil {
		pins[action] = map[string]string{}
	}
	if cur := pins[action][key]; cur == "" || compareVersions(ver, cur) > 0 {
		pins[action][key] = ver
	}
}

// blockScalarRe matches a YAML block scalar header: the whole value of a `key:` or a bare `- ` is
// `|` or `>`, with optional chomping/indent indicators and a trailing comment. Group 1 is the
// line's indentation plus any `- ` markers, group 2 the `key: ` (empty for a bare `- |`).
var blockScalarRe = regexp.MustCompile(`^(\s*(?:-\s+)*)([^\s#:][^#:]*:\s+)?[|>][0-9+-]{0,2}(?:\s+#.*)?\s*$`)

// blockScalar tracks whether the line being read is inside a YAML block scalar (a `run: |` script,
// say), whose text is data: a `- uses: x@v3` there must not be mistaken for a workflow step.
type blockScalar struct {
	active bool
	col    int // indentation of the owning key; the block holds the lines indented deeper
}

// inside reports whether line is part of a block scalar's text, and starts tracking one when line
// is itself a block scalar header (the header is not part of the text).
func (b *blockScalar) inside(line string) bool {
	if b.active {
		if strings.TrimSpace(line) == "" || leadingIndent(line) > b.col {
			return true
		}
		b.active = false
	}
	if m := blockScalarRe.FindStringSubmatch(line); m != nil && (m[2] != "" || strings.Contains(m[1], "-")) {
		b.active = true
		b.col = len(m[1])
		if m[2] == "" {
			b.col = leadingIndent(line) // `- |` text only has to be deeper than the dash
		}
	}
	return false
}

func leadingIndent(line string) int {
	n := 0
	for i := 0; i < len(line); i++ {
		if line[i] != ' ' && line[i] != '\t' {
			break
		}
		n++
	}
	return n
}

// templateVersionVars replaces the version variables templates use in pins (image tags, workflow
// tool versions, forge's own action) with the versions a new project gets.
func templateVersionVars() *strings.Replacer {
	return strings.NewReplacer(
		"<% .GoVersion %>", DefaultGoVersion(),
		"<% .DotnetVersion %>", DefaultDotnetVersion,
		"<% .RubyVersion %>", DefaultRubyVersion,
		"<% .JavaVersion %>", DefaultJavaVersion,
		"<% .ForgeVersion %>", ForgeActionVersion,
	)
}

// ToolPins returns the tool versions forge's templates set, keyed by action and `with:` key.
func ToolPins() (map[string]map[string]string, error) {
	pins := map[string]map[string]string{}
	recordToolPin(pins, "actions/setup-go", "go-version", DefaultGoVersion())

	err := fs.WalkDir(templateFS, "templates", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(p, "/.github/workflows/") {
			return err
		}
		b, err := fs.ReadFile(templateFS, p)
		if err != nil {
			return err
		}
		action := ""
		stepIndent := -1
		var block blockScalar
		for _, line := range strings.Split(templateVersionVars().Replace(string(b)), "\n") {
			if block.inside(line) {
				continue
			}
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if mm := matrixKeyRe.FindStringSubmatch(line); mm != nil {
				if matAction, ok := matrixToolActions[mm[1]]; ok {
					for _, ver := range versionTokenRe.FindAllString(mm[2], -1) {
						recordToolPin(pins, matAction, mm[1], ver)
					}
				}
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
			m := withKeyRe.FindStringSubmatch(line)
			if m == nil || toolKeys[action] == nil {
				continue
			}
			if _, ok := toolKeys[action][m[2]]; !ok {
				continue
			}
			recordToolPin(pins, action, m[2], m[5])
		}
		return nil
	})
	if err != nil {
		return pins, err
	}

	for _, src := range dockerfileToolSources {
		b, err := fs.ReadFile(templateFS, src.path)
		if err != nil {
			return pins, err
		}
		for _, m := range dockerFromRe.FindAllStringSubmatch(string(b), -1) {
			if m[1] == src.image {
				recordToolPin(pins, src.action, src.key, m[2])
			}
		}
	}

	return pins, nil
}

// truncateVersion keeps the first n dot-separated components of a version ("10.0.404", 2 -> "10.0").
func truncateVersion(v string, n int) string {
	parts := strings.Split(v, ".")
	if len(parts) > n {
		parts = parts[:n]
	}
	return strings.Join(parts, ".")
}

// compareVersions compares dotted numeric versions ("1.19.2" vs "1.20"): -1, 0 or 1.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// upgradeWorkflow rewrites older action pins, and compatible tool versions, in one workflow file,
// leaving every other byte as it was. It also returns advice about tool versions it won't change.
func upgradeWorkflow(rel string, src []byte, pins map[string]ActionPin, tools map[string]map[string]string) ([]byte, []ActionChange, []string) {
	var (
		changes    []ActionChange
		advice     []string
		action     string
		stepIndent = -1
		lines      = strings.Split(string(src), "\n")
		modified   bool
		block      blockScalar
	)
	for i, line := range lines {
		if block.inside(line) {
			continue
		}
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
			if um := usesRe.FindStringSubmatch(line); um != nil {
				pin, ok := pins[um[2]]
				if major, _ := strconv.Atoi(um[4]); ok && olderRef(major, um[3], pin.Major, pin.Ref) {
					changes = append(changes, ActionChange{File: rel, Line: i + 1, Action: um[2], From: um[3], To: pin.Ref})
					lines[i] = strings.Replace(line, um[2]+"@"+um[3], um[2]+"@"+pin.Ref, 1)
					modified = true
				}
			}
			continue
		}
		m := withKeyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		policy, ok := toolKeys[action][m[2]]
		want := tools[action][m[2]]
		if m[6] != "" {
			// A wildcard pin ("10.0.x", "v2.x") only states its leading components: compare and
			// rewrite just those, and keep the wildcard.
			want = truncateVersion(want, strings.Count(m[5], ".")+1)
		}
		if !ok || want == "" || compareVersions(m[5], want) >= 0 {
			continue
		}
		label := action + " " + m[2]
		from, to := m[5]+m[6], want+m[6]
		if policy == toolBump && strings.SplitN(m[5], ".", 2)[0] == strings.SplitN(want, ".", 2)[0] {
			changes = append(changes, ActionChange{File: rel, Line: i + 1, Action: label, From: from, To: to})
			lines[i] = m[1] + m[2] + ":" + m[3] + m[4] + to + m[7] + m[8]
			modified = true
			continue
		}
		advice = append(advice, fmt.Sprintf("%s:%d  %s %s -> %s is available; update it by hand (it can need code changes)", rel, i+1, label, from, to))
	}
	if !modified {
		return src, nil, advice
	}
	return []byte(strings.Join(lines, "\n")), changes, advice
}

// upgradeDockerfile rewrites compatible base image pins in a Dockerfile, preserving flags,
// stage aliases, comments, and line endings. Incompatible or advisory images are reported
// without modifying the file.
func upgradeDockerfile(rel string, src []byte, pins []ImagePin) ([]byte, []ActionChange, []string) {
	pinByImage := make(map[string]ImagePin, len(pins))
	for _, p := range pins {
		pinByImage[p.Image] = p
	}

	var (
		changes  []ActionChange
		advice   []string
		lines    = strings.Split(string(src), "\n")
		modified bool
	)
	for i, line := range lines {
		m := dockerFromLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		ref := m[2]
		if strings.Contains(ref, "@") {
			continue
		}
		image, tag, ok := strings.Cut(ref, ":")
		if !ok {
			continue
		}
		pol, ok := imagePolicies[image]
		if !ok {
			continue
		}
		pin, ok := pinByImage[image]
		if !ok || pin.Version == "" {
			continue
		}
		ver, keep, ok := parseImageTag(pol, tag)
		if !ok {
			continue
		}
		// Never touch single-major floating tags (e.g. golang:1) when the template pins a minor/patch.
		if !strings.Contains(ver, ".") && strings.Contains(pin.Version, ".") && ver == strings.SplitN(pin.Version, ".", 2)[0] {
			continue
		}
		if compareVersions(ver, pin.Version) >= 0 {
			continue
		}
		if pol.policy == toolBump && strings.SplitN(ver, ".", 2)[0] == strings.SplitN(pin.Version, ".", 2)[0] {
			newTag := pin.Version + pin.Suffix
			changes = append(changes, ActionChange{File: rel, Line: i + 1, Action: image, From: tag, To: newTag})
			lines[i] = m[1] + image + ":" + newTag + m[3]
			modified = true
			continue
		}
		wantTag := pin.Version + pin.Suffix
		switch {
		case pol.maven, pol.prefixed != nil:
			wantTag = keep + pin.Version
		case pol.gradle, pol.optionalSuffix != "":
			wantTag = pin.Version + keep
		}
		advice = append(advice, fmt.Sprintf("%s:%d  %s %s -> %s is available; update it by hand (it can need code changes)", rel, i+1, image, tag, wantTag))
	}
	if !modified {
		return src, nil, advice
	}
	return []byte(strings.Join(lines, "\n")), changes, advice
}

// ApplyUpgrade writes the plan's updated workflow files, keeping each file's permissions.
func ApplyUpgrade(dir string, plan UpgradePlan) error {
	files := make([]string, 0, len(plan.Updated))
	for f := range plan.Updated {
		files = append(files, f)
	}
	sort.Strings(files)

	modes := make(map[string]fs.FileMode, len(files))
	for _, f := range files {
		if err := rejectSymlinksUnder(dir, f); err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		} else if p := info.Mode().Perm(); p != 0 {
			mode = p
		}
		modes[f] = mode
	}
	for _, f := range files {
		if err := writeFileAtomic(dir, f, plan.Updated[f], modes[f]); err != nil {
			return fmt.Errorf("writing %s: %w", f, err)
		}
	}
	return nil
}
