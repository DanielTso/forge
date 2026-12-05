package scaffold

import (
	"bufio"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Detected describes what forge could infer about an existing project directory.
type Detected struct {
	Type      string // project type ID
	Name      string // suggested project name ("" if unknown)
	Module    string // Go module path, if any
	GoVersion string // from go.mod, if any
	// DotnetVersion is the .NET major.minor from a C# project's <TargetFramework>, e.g. "9.0".
	DotnetVersion string
}

// Detect inspects dir and infers the project type and related defaults.
// Directories with no recognised project file are reported as "generic".
func Detect(dir string) (Detected, error) {
	d := Detected{Type: "generic"}

	switch {
	case fileExists(dir, "go.mod"):
		mod, goVer, err := readGoMod(filepath.Join(dir, "go.mod"))
		if err != nil {
			return d, err
		}
		d.Module, d.GoVersion = mod, goVer
		d.Type = "go-lib"
		if cmds := cmdDirs(dir); len(cmds) > 0 {
			d.Type = "go-cli"
			if len(cmds) == 1 {
				d.Name = cmds[0]
			}
		} else if hasRootMainGo(dir) {
			d.Type = "go-cli"
			if base := path.Base(d.Module); d.Module != "" && !isMajorVersionSegment(base) && ValidateName(base) == nil {
				d.Name = base
			}
		}
	// Python comes before the JS/TS runtimes: a Python app with a TypeScript or Deno frontend is a
	// Python project (and was detected as one before those types existed).
	case fileExists(dir, "pyproject.toml"):
		d.Type = "python"
		d.Name = tomlName(filepath.Join(dir, "pyproject.toml"), "project")
	case fileExists(dir, "deno.json") || fileExists(dir, "deno.jsonc"):
		d.Type = "deno"
		for _, f := range []string{"deno.json", "deno.jsonc"} {
			if n := packageJSONName(filepath.Join(dir, f)); n != "" {
				d.Name = n
				break
			}
		}
	case fileExists(dir, "bun.lock") || fileExists(dir, "bun.lockb") || fileExists(dir, "bunfig.toml") ||
		usesBun(filepath.Join(dir, "package.json")):
		d.Type = "bun"
		d.Name = packageJSONName(filepath.Join(dir, "package.json"))
	case fileExists(dir, "pom.xml"):
		d.Type = "java"
		d.Name = pomArtifactID(filepath.Join(dir, "pom.xml"))
	case fileExists(dir, "gleam.toml"):
		d.Type = "gleam"
		d.Name = tomlName(filepath.Join(dir, "gleam.toml"), "")
	case fileExists(dir, "build.zig"):
		d.Type = "zig"
		d.Name = zonName(filepath.Join(dir, "build.zig.zon"))
	case fileExists(dir, "package.json") && fileExists(dir, "tsconfig.json"):
		d.Type = "typescript"
		d.Name = packageJSONName(filepath.Join(dir, "package.json"))
	case fileExists(dir, "package.json"):
		d.Type = "node"
		d.Name = packageJSONName(filepath.Join(dir, "package.json"))
	case fileExists(dir, "Cargo.toml"):
		d.Type = "rust"
		d.Name = tomlName(filepath.Join(dir, "Cargo.toml"), "package")
	case fileExists(dir, "mix.exs"):
		d.Type = "elixir"
		d.Name = mixAppName(filepath.Join(dir, "mix.exs"))
	case func() bool {
		name, ok := detectCSharp(dir)
		if ok {
			d.Type = "csharp"
			d.Name = name
			d.DotnetVersion = csharpTargetFramework(dir, name)
		}
		return ok
	}():
	case fileExists(dir, "CMakeLists.txt"):
		d.Type = "cpp"
		d.Name = cmakeProjectName(filepath.Join(dir, "CMakeLists.txt"))
	case fileExists(dir, ".shellcheckrc"):
		d.Type = "shell"
	}
	return d, nil
}

// tomlName returns the value of `name = "..."` inside [section], or "" if not found.
// It is a deliberately tiny parser: enough for the well-known manifest layouts.
func tomlName(file, section string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush

	in := section == "" // "" means the top-level table, before any [section]
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(stripTOMLComment(sc.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			in = line == "["+section+"]"
			continue
		}
		if !in {
			continue
		}
		if key, val, ok := strings.Cut(line, "="); ok && strings.TrimSpace(key) == "name" {
			return strings.Trim(strings.TrimSpace(val), `"'`)
		}
	}
	return ""
}

// stripTOMLComment removes any `# ...` comment outside single- or double-quoted strings.
func stripTOMLComment(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if quote == '"' && c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '#':
			return line[:i]
		}
	}
	return line
}

// zonName returns the package name from a build.zig.zon (`.name = .foo,`), or "".
func zonName(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	m := zonNameRe.FindSubmatch(b)
	if m == nil {
		return ""
	}
	if len(m[1]) > 0 { // quoted form: .name = .@"my-lib"
		return string(m[1])
	}
	return string(m[2])
}

var zonNameRe = regexp.MustCompile(`\.name\s*=\s*\.(?:@"([^"]+)"|([A-Za-z_][A-Za-z0-9_]*))`)

// usesBun reports whether a package.json is a Bun project's: `"packageManager": "bun@…"` or a
// dependency on @types/bun. A new Bun project has no bun.lock until `bun install` has run.
func usesBun(file string) bool {
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	var pkg struct {
		PackageManager  string            `json:"packageManager"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(b, &pkg) != nil {
		return false
	}
	_, dep := pkg.Dependencies["@types/bun"]
	_, devDep := pkg.DevDependencies["@types/bun"]
	return strings.HasPrefix(pkg.PackageManager, "bun@") || dep || devDep
}

func packageJSONName(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var pkg struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(stripJSONC(b), &pkg) != nil {
		return ""
	}
	// A scoped name ("@me/tool") is not a valid project name; its last part is.
	if i := strings.LastIndex(pkg.Name, "/"); i >= 0 {
		return pkg.Name[i+1:]
	}
	return pkg.Name
}

// stripJSONC strips // line comments, /* ... */ block comments, and trailing commas before } or ]
// outside quoted JSON strings.
func stripJSONC(b []byte) []byte {
	noComments := make([]byte, 0, len(b))
	inString := false
	for i := 0; i < len(b); i++ {
		if inString {
			noComments = append(noComments, b[i])
			if b[i] == '\\' && i+1 < len(b) {
				i++
				noComments = append(noComments, b[i])
			} else if b[i] == '"' {
				inString = false
			}
			continue
		}
		if b[i] == '"' {
			inString = true
			noComments = append(noComments, b[i])
			continue
		}
		if b[i] == '/' && i+1 < len(b) {
			if b[i+1] == '/' {
				i += 2
				for i < len(b) && b[i] != '\n' {
					i++
				}
				if i < len(b) {
					noComments = append(noComments, '\n')
				}
				continue
			}
			if b[i+1] == '*' {
				i += 2
				for i+1 < len(b) && (b[i] != '*' || b[i+1] != '/') {
					i++
				}
				if i+1 < len(b) {
					i++
				} else {
					i = len(b)
				}
				noComments = append(noComments, ' ')
				continue
			}
		}
		noComments = append(noComments, b[i])
	}

	out := make([]byte, 0, len(noComments))
	inString = false
	for i := 0; i < len(noComments); i++ {
		if inString {
			out = append(out, noComments[i])
			if noComments[i] == '\\' && i+1 < len(noComments) {
				i++
				out = append(out, noComments[i])
			} else if noComments[i] == '"' {
				inString = false
			}
			continue
		}
		if noComments[i] == '"' {
			inString = true
			out = append(out, noComments[i])
			continue
		}
		if noComments[i] == ',' {
			j := i + 1
			for j < len(noComments) && (noComments[j] == ' ' || noComments[j] == '\t' || noComments[j] == '\r' || noComments[j] == '\n') {
				j++
			}
			if j < len(noComments) && (noComments[j] == '}' || noComments[j] == ']') {
				continue
			}
		}
		out = append(out, noComments[i])
	}
	return out
}

func pomArtifactID(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var pom struct {
		ArtifactID string `xml:"artifactId"`
	}
	if xml.Unmarshal(b, &pom) != nil {
		return ""
	}
	return strings.TrimSpace(pom.ArtifactID)
}

var (
	mixAppRe       = regexp.MustCompile(`\bapp:\s*:([A-Za-z_][A-Za-z0-9_]*)`)
	cmakeProjectRe = regexp.MustCompile(`(?i)\bproject\(\s*"?([A-Za-z][A-Za-z0-9._-]*)"?`)
)

func mixAppName(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	m := mixAppRe.FindSubmatch(b)
	if m == nil {
		return ""
	}
	return string(m[1])
}

func detectCSharp(dir string) (string, bool) {
	patterns := []string{
		filepath.Join(dir, "*.slnx"),
		filepath.Join(dir, "*.sln"),
		filepath.Join(dir, "*.csproj"),
		filepath.Join(dir, "src", "*", "*.csproj"),
	}
	for _, pat := range patterns {
		matches, err := filepath.Glob(pat)
		if err != nil {
			continue
		}
		for _, match := range matches {
			info, err := os.Stat(match)
			if err != nil || info.IsDir() {
				continue
			}
			stem := strings.TrimSuffix(filepath.Base(match), filepath.Ext(match))
			if ValidateName(stem) == nil {
				return stem, true
			}
			return "", true
		}
	}
	return "", false
}

// targetFrameworkRe matches a single modern .NET target such as net9.0 or net10.0 (not
// netstandard2.0, net48, or a multi-target <TargetFrameworks> list).
var targetFrameworkRe = regexp.MustCompile(`<TargetFramework>\s*net(\d+\.\d+)\s*</TargetFramework>`)

// maxProjectFileSize bounds how much of a detected project file forge reads.
const maxProjectFileSize = 1 << 20

// csharpTargetFramework returns the .NET version a C# project targets, or "". It prefers the
// project named after the detected name (src/<name>/<name>.csproj in the forge layout, which is
// what the generated Dockerfile publishes), then any project file at the root or under src/*/.
func csharpTargetFramework(dir, name string) string {
	var candidates []string
	if name != "" {
		candidates = append(candidates,
			filepath.Join(dir, "src", name, name+".csproj"),
			filepath.Join(dir, name+".csproj"))
	}
	for _, pat := range []string{filepath.Join(dir, "*.csproj"), filepath.Join(dir, "src", "*", "*.csproj")} {
		matches, _ := filepath.Glob(pat)
		candidates = append(candidates, matches...)
	}
	for _, c := range candidates {
		b, ok := readSmallRegularFile(c)
		if !ok {
			continue
		}
		if m := targetFrameworkRe.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// readSmallRegularFile reads a regular file of at most maxProjectFileSize bytes. Anything else
// (a directory, pipe, device, or oversized file) is skipped so detection can never block on it.
func readSmallRegularFile(path string) ([]byte, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxProjectFileSize {
		return nil, false
	}
	b, err := os.ReadFile(path)
	return b, err == nil
}

func cmakeProjectName(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	m := cmakeProjectRe.FindSubmatch(b)
	if m == nil {
		return ""
	}
	return string(m[1])
}

func fileExists(dir, name string) bool {
	info, err := os.Stat(filepath.Join(dir, name))
	return err == nil && !info.IsDir()
}

// isMajorVersionSegment reports whether s is a Go module major-version path
// suffix such as "v2" or "v10" (not a regular name like "vault").
func isMajorVersionSegment(s string) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// hasRootMainGo reports whether dir/main.go exists and declares `package main`.
func hasRootMainGo(dir string) bool {
	if !fileExists(dir, "main.go") {
		return false
	}
	b, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		return false
	}
	s := string(b)
	i := 0
	for i < len(s) {
		switch {
		case s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n':
			i++
		case strings.HasPrefix(s[i:], "//"):
			if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 {
				i += nl + 1
			} else {
				return false
			}
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return false
			}
			i += 2 + end + 2
		default:
			rest := s[i:]
			if !strings.HasPrefix(rest, "package") {
				return false
			}
			rest = rest[len("package"):]
			if len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
				return false
			}
			rest = strings.TrimLeft(rest, " \t")
			if !strings.HasPrefix(rest, "main") {
				return false
			}
			after := rest[len("main"):]
			return len(after) == 0 || after[0] == ' ' || after[0] == '\t' || after[0] == '\r' || after[0] == '\n' || after[0] == ';' || after[0] == '/'
		}
	}
	return false
}

// cmdDirs lists the subdirectories of dir/cmd.
func cmdDirs(dir string) []string {
	entries, err := os.ReadDir(filepath.Join(dir, "cmd"))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

func readGoMod(file string) (module, goVersion string, err error) {
	f, err := os.Open(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", "", nil
		}
		return "", "", err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "module":
			module = strings.Trim(fields[1], `"`)
		case "go":
			// "1.27.4" -> "1.27"
			parts := strings.Split(fields[1], ".")
			if len(parts) >= 2 {
				goVersion = parts[0] + "." + parts[1]
			} else {
				goVersion = fields[1]
			}
		}
	}
	return module, goVersion, sc.Err()
}
