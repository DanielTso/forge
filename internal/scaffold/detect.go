package scaffold

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Detected describes what forge could infer about an existing project directory.
type Detected struct {
	Type      string // project type ID
	Name      string // suggested project name ("" if unknown)
	Module    string // Go module path, if any
	GoVersion string // from go.mod, if any
	// DotnetVersion is the .NET major.minor from a C# project's <TargetFramework>, e.g. "9.0".
	DotnetVersion string
	// DotnetWorkspace is the solution or project `dotnet format` needs as its workspace argument
	// (slash-relative, e.g. "App.sln" or "src/App/App.csproj"), or "" when a bare `dotnet format`
	// finds the project on its own.
	DotnetWorkspace string
	// RubyVersion is the Ruby major.minor from .ruby-version or the Gemfile's ruby directive.
	RubyVersion string
	// JavaVersion is the JDK from a Kotlin build's jvmToolchain(N) or JavaLanguageVersion.of(N).
	JavaVersion string
	// DjangoWSGI is the WSGI module next to the settings module manage.py names, e.g. "config.wsgi".
	DjangoWSGI string
	// LuaRockspec is the rockspec a Lua project's Makefile, CI and Dockerfile build, e.g. "tool-dev-1.rockspec".
	LuaRockspec string
	// HaskellExe is the first executable a Haskell project's cabal files declare; HaskellNoExe is set
	// when they declare none (a library).
	HaskellExe   string
	HaskellNoExe bool
	// HaskellPackageDirs are the directories of a Haskell project's packages ("." for the top level).
	HaskellPackageDirs []string
	// OCamlExe is the first public executable an OCaml project's dune files declare; OCamlNoExe is set
	// when they declare none (a library).
	OCamlExe   string
	OCamlNoExe bool
	// NimBin is the first command a Nim project's nimble file declares (bin or namedBin); NimNoBin is
	// set when it declares none (a library); NimBinDir is its binDir.
	NimBin    string
	NimNoBin  bool
	NimBinDir string
	// OdinSrc is the folder of an Odin project's main package ("src", or "." for the project root),
	// OdinTests its test package's folder ("tests"), and OdinNoTests is set when there is none (the
	// tests, if any, are in the main package).
	OdinSrc     string
	OdinTests   string
	OdinNoTests bool
	// OdinNoMain is set when the main package declares no main proc (a library): nothing to build or run.
	OdinNoMain bool
	// GoMain is where a Go project's main package lives: "./cmd/<name>" or "." (a root main.go).
	// It is "" when neither is found.
	GoMain string
}

// Detect inspects dir and infers the project type and related defaults.
// Directories with no recognised project file are reported as "generic".
func Detect(dir string) (Detected, error) {
	d := Detected{Type: "generic"}

	switch {
	case fileExists(dir, "go.mod"):
		mod, goVer, err := readGoMod(dir)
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
			d.GoMain = cmdMain(dir, d.Name)
		} else if hasRootMainGo(dir) {
			d.Type = "go-cli"
			d.GoMain = "."
			if base := path.Base(d.Module); d.Module != "" && !isMajorVersionSegment(base) && ValidateName(base) == nil {
				d.Name = base
			}
		}
	// Python comes before the JS/TS runtimes: a Python app with a TypeScript or Deno frontend is a
	// Python project (and was detected as one before those types existed). A manage.py that sets
	// DJANGO_SETTINGS_MODULE makes it a Django project, also without a pyproject.toml.
	case djangoSettings(dir) != "":
		d.Type = "django"
		pkg := djangoSettingsPackage(djangoSettings(dir))
		d.DjangoWSGI = "wsgi"
		if pkg != "" {
			d.DjangoWSGI = pkg + ".wsgi"
		}
		d.Name = tomlName(dir, "pyproject.toml", "project")
		// Without a pyproject.toml, `startproject shop` names its settings package after the project; a
		// config/ package (cookiecutter-django's layout) says nothing, so the folder name is used then.
		if d.Name == "" && pkg != "" && pkg != "config" && !strings.Contains(pkg, ".") {
			d.Name = pkg
		}
	case fileExists(dir, "pyproject.toml"):
		d.Type = "python"
		if usesFastAPI(dir) {
			d.Type = "fastapi"
		}
		d.Name = tomlName(dir, "pyproject.toml", "project")
	// A gemspec, or a Gemfile with a Rakefile or config.ru, is a Ruby project even next to a
	// package.json (Rails apps ship one). A Gemfile alone is checked much later: React Native and
	// fastlane repos carry a root Gemfile too.
	case rubyStrong(dir):
		d.Type = "ruby"
		d.Name, d.RubyVersion = rubyName(dir), rubyVersion(dir)
	// composer.json beats package.json: a Laravel app with frontend tooling is a PHP project.
	case fileExists(dir, "composer.json"):
		d.Type = "php"
		d.Name = composerName(dir)
	case fileExists(dir, "deno.json") || fileExists(dir, "deno.jsonc"):
		d.Type = "deno"
		for _, f := range []string{"deno.json", "deno.jsonc"} {
			if n := packageJSONName(dir, f); n != "" {
				d.Name = n
				break
			}
		}
	// A Next.js app run with Bun is still a Next.js app (checked further down).
	case (fileExists(dir, "bun.lock") || fileExists(dir, "bun.lockb") || fileExists(dir, "bunfig.toml") ||
		usesBun(dir)) && !isNextjs(dir):
		d.Type = "bun"
		d.Name = packageJSONName(dir, "package.json")
	case fileExists(dir, "pom.xml"):
		d.Type = "java"
		d.Name = pomArtifactID(dir)
	// Gradle builds that apply Kotlin; Gradle without Kotlin stays generic (the java type is Maven).
	case kotlinGradle(dir):
		d.Type = "kotlin"
		d.Name, d.JavaVersion = gradleRootName(dir), javaToolchain(dir)
	case fileExists(dir, "gleam.toml"):
		d.Type = "gleam"
		d.Name = tomlName(dir, "gleam.toml", "")
	case fileExists(dir, "build.zig"):
		d.Type = "zig"
		d.Name = zonName(dir)
	// Next.js before TypeScript: a Next app has a tsconfig.json too.
	case isNextjs(dir):
		d.Type = "nextjs"
		d.Name = packageJSONName(dir, "package.json")
	case fileExists(dir, "package.json") && fileExists(dir, "tsconfig.json"):
		d.Type = "typescript"
		d.Name = packageJSONName(dir, "package.json")
	// A web app laid out like forge's node-web: a server in src/ and a static frontend in public/.
	case fileExists(dir, "package.json") && fileExists(dir, "src/server.js") && fileExists(dir, "public/index.html"):
		d.Type = "node-web"
		d.Name = packageJSONName(dir, "package.json")
	case fileExists(dir, "package.json"):
		d.Type = "node"
		d.Name = packageJSONName(dir, "package.json")
	case fileExists(dir, "Cargo.toml"):
		d.Type = "rust"
		d.Name = tomlName(dir, "Cargo.toml", "package")
	case fileExists(dir, "mix.exs"):
		d.Type = "elixir"
		d.Name = mixAppName(dir)
	case func() bool {
		name, ok := detectCSharp(dir)
		if ok {
			d.Type = "csharp"
			d.Name = name
			d.DotnetVersion = csharpTargetFramework(dir, name)
			d.DotnetWorkspace = csharpWorkspace(dir, name)
		}
		return ok
	}():
	case fileExists(dir, "Package.swift"):
		d.Type = "swift"
		d.Name = swiftPackageName(dir)
	// A Cabal package, or a cabal.project naming packages in subfolders, is a Haskell project. (A Stack
	// project without a .cabal file, generated from package.yaml by hpack, is not: cabal cannot build it.)
	case cabalFile(dir) != "" || fileExists(dir, "cabal.project"):
		d.Type = "haskell"
		h := detectHaskell(dir)
		d.Name, d.HaskellExe, d.HaskellNoExe, d.HaskellPackageDirs = h.name, h.exe, h.noExe, h.dirs
	// A dune-project file is an OCaml project built with dune.
	case fileExists(dir, "dune-project"):
		d.Type = "ocaml"
		d.Name = duneProjectName(dir)
		d.OCamlExe = duneExecutable(dir)
		d.OCamlNoExe = d.OCamlExe == ""
	// A top-level .nimble file is a Nim project.
	case nimbleFile(dir) != "":
		d.Type = "nim"
		d.Name, d.NimBin, d.NimBinDir = detectNimble(dir)
		d.NimNoBin = d.NimBin == ""
	// A rockspec (or luacheck/busted config) is a Lua project; checked before CMake, since a rock with a
	// C module can carry a CMakeLists.txt too. Haskell and Lua come before a lone Gemfile, which many
	// repositories carry for tooling.
	case luaRockspec(dir) != "" || fileExists(dir, ".luacheckrc") || fileExists(dir, ".busted"):
		d.Type = "lua"
		d.Name, d.LuaRockspec = luaRockName(dir), luaRockspec(dir)
	// Odin has no manifest: a project is a src/ folder (or the project root) holding .odin files. A *.tf
	// file beside them keeps the folder an OpenTofu project (the last case below).
	case (odinFolder(dir, "src") || odinFolder(dir, ".")) && !hasTofuFiles(dir):
		d.Type = "odin"
		d.OdinSrc = "."
		if odinFolder(dir, "src") {
			d.OdinSrc = "src"
		}
		if odinFolder(dir, "tests") {
			d.OdinTests = "tests"
		}
		d.OdinNoTests = d.OdinTests == ""
		d.OdinNoMain = !odinHasMain(dir, d.OdinSrc)
	case fileExists(dir, "Gemfile"):
		d.Type = "ruby"
		d.Name, d.RubyVersion = rubyName(dir), rubyVersion(dir)
	case fileExists(dir, "CMakeLists.txt"):
		d.Type = "cpp"
		d.Name = cmakeProjectName(dir)
	case fileExists(dir, ".shellcheckrc"):
		d.Type = "shell"
	// Last: a *.tf file beside a manifest (or .shellcheckrc) is that project's infrastructure code.
	case hasTofuFiles(dir):
		d.Type = "opentofu"
	}
	return d, nil
}

// tomlName returns the value of `name = "..."` inside [section], or "" if not found.
// It is a deliberately tiny parser: enough for the well-known manifest layouts.
func tomlName(dir, file, section string) string {
	b, ok := readSmallRegularFile(dir, file)
	if !ok {
		return ""
	}
	in := section == "" // "" means the top-level table, before any [section]
	sc := bufio.NewScanner(bytes.NewReader(b))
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
func zonName(dir string) string {
	b, ok := readSmallRegularFile(dir, "build.zig.zon")
	if !ok {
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
func usesBun(dir string) bool {
	b, ok := readSmallRegularFile(dir, "package.json")
	if !ok {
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

// isNextjs reports whether dir has a package.json and is a Next.js app.
func isNextjs(dir string) bool { return fileExists(dir, "package.json") && nextjsApp(dir) }

// nextjsApp reports whether dir is a Next.js app: a next.config.* file, or "next" among the
// package.json dependencies.
func nextjsApp(dir string) bool {
	for _, ext := range []string{"ts", "mts", "js", "mjs", "cjs"} {
		if fileExists(dir, "next.config."+ext) {
			return true
		}
	}
	b, ok := readSmallRegularFile(dir, "package.json")
	if !ok {
		return false
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(b, &pkg) != nil {
		return false
	}
	_, dep := pkg.Dependencies["next"]
	_, devDep := pkg.DevDependencies["next"]
	return dep || devDep
}

// djangoSettingsRe reads the settings module manage.py selects, with os.environ.setdefault(...) or
// os.environ[...] = ....
var djangoSettingsRe = regexp.MustCompile(`DJANGO_SETTINGS_MODULE["']\s*(?:,|\]\s*=)\s*["']([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*)["']`)

// djangoSettings returns the settings module manage.py in dir selects ("config.settings"), or "" when
// dir has no Django manage.py. Comment lines do not count.
func djangoSettings(dir string) string {
	b, ok := readSmallRegularFile(dir, "manage.py")
	if !ok {
		return ""
	}
	// Drop comment lines, then match the whole file: the call may span lines.
	var code strings.Builder
	for line := range strings.Lines(string(b)) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code.WriteString(line)
		}
	}
	if m := djangoSettingsRe.FindStringSubmatch(code.String()); m != nil {
		return m[1]
	}
	return ""
}

// djangoSettingsPackage returns the package holding a settings module, where Django keeps wsgi.py: for
// "config.settings" or "config.settings.production" it is "config", for a top-level "settings" "".
func djangoSettingsPackage(mod string) string {
	parts := strings.Split(mod, ".")
	if i := slices.Index(parts, "settings"); i >= 0 {
		return strings.Join(parts[:i], ".")
	}
	return strings.Join(parts[:len(parts)-1], ".")
}

// scanTOMLLine removes the comment from one line of TOML, tracking strings of every kind: basic ("),
// literal ('), and multi-line (three double or three single quotes), which may start or end on other lines. ml is the delimiter
// of a multi-line string open before this line. It returns the line's code, in which a multi-line string
// that spans lines is replaced by "" (one that opens and closes on this line becomes a basic string), and
// the delimiter still open after it.
func scanTOMLLine(line, ml string) (code, open string) {
	var b strings.Builder
	start := -1 // where a multi-line string opened on this line begins, else -1
	for i := 0; i < len(line); {
		if ml != "" {
			switch {
			case ml == `"""` && line[i] == '\\':
				i += 2
			case strings.HasPrefix(line[i:], ml):
				// A multi-line string that also ends on this line keeps its text, as a basic string
				// (dependencies = ["""fastapi"""]); one that spans lines is masked.
				text := ""
				if start >= 0 {
					text = strings.NewReplacer(`"`, "", `\`, "").Replace(line[start:i])
				}
				i += len(ml)
				ml, start = "", -1
				b.WriteString(`"` + text + `"`)
			default:
				i++
			}
			continue
		}
		c := line[i]
		switch {
		case c == '#':
			return b.String(), ""
		case strings.HasPrefix(line[i:], `"""`), strings.HasPrefix(line[i:], "'''"):
			ml = line[i : i+3]
			i += 3
			start = i
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(line) && line[j] != c {
				if c == '"' && line[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(line))
			b.WriteString(line[i:j])
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), ml
}

// quotedTOMLStringRe matches a basic or literal TOML string on one line.
var quotedTOMLStringRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|'([^']*)'`)

// inlineTableRe matches a one-line TOML inline table ({ include-group = "dev" }).
var inlineTableRe = regexp.MustCompile(`\{[^{}]*\}`)

// requirementNameRe reads the distribution name at the start of a PEP 508 requirement.
var requirementNameRe = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)`)

// usesFastAPI reports whether pyproject.toml configures fastapi-cli ([tool.fastapi]) or lists FastAPI as a
// dependency: in [project] dependencies, [project.optional-dependencies], [dependency-groups], or as a
// key of a Poetry dependency table. Names compare as pip does (case-insensitive, PEP 503), and quoted
// "fastapi" elsewhere (keywords, tool settings) does not count.
func usesFastAPI(dir string) bool {
	b, ok := readSmallRegularFile(dir, "pyproject.toml")
	if !ok {
		return false
	}
	isFastAPI := func(req string) bool {
		m := requirementNameRe.FindStringSubmatch(req)
		return m != nil && pep503(m[1]) == "fastapi"
	}
	table, inArray := "", false
	multiline := "" // the delimiter of a multi-line string still open at the end of the last line, else ""
	for line := range strings.Lines(string(b)) {
		// code is the line without its comment, with multi-line string contents replaced by "".
		var code string
		code, multiline = scanTOMLLine(line, multiline)
		t := strings.TrimSpace(code)
		if t == "" {
			continue
		}
		if !inArray && strings.HasPrefix(t, "[") {
			table = strings.TrimSpace(strings.Trim(t, "[]"))
			if table == "tool.fastapi" {
				return true
			}
			continue
		}
		if !inArray {
			key, value, ok := strings.Cut(t, "=")
			if !ok {
				continue
			}
			key = strings.Trim(strings.TrimSpace(key), `"'`)
			if table == "tool.poetry.dependencies" ||
				(strings.HasPrefix(table, "tool.poetry.group.") && strings.HasSuffix(table, ".dependencies")) {
				if pep503(key) == "fastapi" {
					return true
				}
				continue
			}
			depArray := (table == "project" && key == "dependencies") ||
				table == "project.optional-dependencies" || table == "dependency-groups"
			if !depArray {
				continue
			}
			t = strings.TrimSpace(value)
			if !strings.HasPrefix(t, "[") {
				continue
			}
			inArray = true
		}
		// Inline tables in a dependency group ({ include-group = "x" }) name groups, not packages.
		t = inlineTableRe.ReplaceAllString(t, "")
		for _, m := range quotedTOMLStringRe.FindAllStringSubmatch(t, -1) {
			if isFastAPI(m[1] + m[2]) {
				return true
			}
		}
		// The array ends at a "]" outside the strings ("fastapi[standard]" has one inside).
		if strings.Contains(quotedTOMLStringRe.ReplaceAllString(t, ""), "]") {
			inArray = false
		}
	}
	return false
}

func packageJSONName(dir, file string) string {
	b, ok := readSmallRegularFile(dir, file)
	if !ok {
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

func pomArtifactID(dir string) string {
	b, ok := readSmallRegularFile(dir, "pom.xml")
	if !ok {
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

func mixAppName(dir string) string {
	b, ok := readSmallRegularFile(dir, "mix.exs")
	if !ok {
		return ""
	}
	m := mixAppRe.FindSubmatch(b)
	if m == nil {
		return ""
	}
	return string(m[1])
}

func detectCSharp(dir string) (string, bool) {
	for _, pat := range []string{"*.slnx", "*.sln", "*.csproj", "src/*/*.csproj"} {
		for _, match := range projectGlob(dir, pat) {
			if !projectIsFile(dir, match) {
				continue
			}
			stem := strings.TrimSuffix(path.Base(match), path.Ext(match))
			if ValidateName(stem) == nil {
				return stem, true
			}
			return "", true
		}
	}
	return "", false
}

// safeWorkspaceRe limits a workspace path to characters that are safe in a generated `run:` line
// and Makefile recipe: no spaces, quotes, shell metacharacters or `$`.
var safeWorkspaceRe = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// csharpWorkspace returns the workspace argument `dotnet format` needs, or "" when a bare
// `dotnet format` already works. dotnet format searches only the current folder, and it fails when
// that holds more than one solution or project file (a .sln next to a .csproj counts as two) as
// well as when it holds none. So:
//   - exactly one root *.slnx, *.sln or *.csproj: "" (forge's own layout is this case);
//   - several: the first of the .slnx files, then the .sln files, then the .csproj files;
//   - none: src/<name>/<name>.csproj, else the first src/*/*.csproj.
//
// A path that is not made of [A-Za-z0-9._/-] (or starts with "-") is dropped, so a hostile file
// name can never reach a generated command line.
func csharpWorkspace(dir, name string) string {
	var root []string
	for _, pat := range []string{"*.slnx", "*.sln", "*.csproj"} {
		for _, m := range projectGlob(dir, pat) {
			if projectIsFile(dir, m) {
				root = append(root, m)
			}
		}
	}
	var ws string
	switch {
	case len(root) == 1:
		return ""
	case len(root) > 1:
		ws = root[0] // already in slnx, sln, csproj priority order, each sorted
	default:
		if name != "" {
			if p := "src/" + name + "/" + name + ".csproj"; projectIsFile(dir, p) {
				ws = p
			}
		}
		if ws == "" {
			for _, m := range projectGlob(dir, "src/*/*.csproj") {
				if projectIsFile(dir, m) {
					ws = m
					break
				}
			}
		}
	}
	if !safeWorkspaceRe.MatchString(ws) || strings.HasPrefix(ws, "-") {
		return ""
	}
	return ws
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
			"src/"+name+"/"+name+".csproj",
			name+".csproj")
	}
	for _, pat := range []string{"*.csproj", "src/*/*.csproj"} {
		candidates = append(candidates, projectGlob(dir, pat)...)
	}
	for _, c := range candidates {
		b, ok := readSmallRegularFile(dir, c)
		if !ok {
			continue
		}
		if m := targetFrameworkRe.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// Detection reads project files through an os.Root, so a symlink is followed only while its
// target stays inside the project directory: a link to /etc/passwd, or to a file in a sibling
// repository, counts as absent. rel is slash- or OS-separated and relative to dir.

// readProjectFile reads a regular file of at most maxProjectFileSize bytes inside dir. Anything
// else (a directory, pipe, device, oversized file, or a path that leaves dir) is an error, so
// detection can never block on it or be steered outside the project.
func readProjectFile(dir, rel string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }() // read-only: nothing to flush
	info, err := root.Stat(rel)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxProjectFileSize {
		return nil, fmt.Errorf("%s: not a regular file of at most %d bytes", rel, maxProjectFileSize)
	}
	return root.ReadFile(rel)
}

// readSmallRegularFile is readProjectFile with the reason dropped: the file is read or skipped.
func readSmallRegularFile(dir, rel string) ([]byte, bool) {
	b, err := readProjectFile(dir, rel)
	return b, err == nil
}

// projectIsFile reports whether rel inside dir is a non-directory that stays inside dir.
func projectIsFile(dir, rel string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }() // read-only: nothing to flush
	info, err := root.Stat(rel)
	return err == nil && info.Mode().IsRegular() // not a dir, FIFO, socket or device
}

// projectIsDir reports whether rel inside dir is a directory that stays inside dir.
func projectIsDir(dir, rel string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }() // read-only: nothing to flush
	info, err := root.Stat(rel)
	return err == nil && info.IsDir()
}

// projectGlob returns the sorted, slash-separated paths under dir that match pattern (fs.Glob
// syntax). The walk is confined to dir like every other detection read.
// projectGlob matches a slash-separated pattern (e.g. "src/*/*.csproj") inside dir, confined to it
// like readProjectFile. It walks one segment at a time through projectReadDir, which checks that
// each directory is one before opening it, so a FIFO named like a directory never blocks it.
func projectGlob(dir, pattern string) []string {
	cur := []string{"."}
	for _, part := range strings.Split(pattern, "/") {
		var next []string
		for _, d := range cur {
			for _, e := range projectReadDir(dir, d) {
				if ok, _ := path.Match(part, e.Name()); ok {
					next = append(next, path.Join(d, e.Name()))
				}
			}
		}
		cur = next
	}
	sort.Strings(cur)
	return cur
}

// projectReadDir lists the directory rel inside dir, or nil if it is not a directory that stays
// inside dir.
func projectReadDir(dir, rel string) []fs.DirEntry {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }() // read-only: nothing to flush
	// Stat first: opening a FIFO named like the directory would block.
	if info, err := root.Stat(rel); err != nil || !info.IsDir() {
		return nil
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush
	entries, _ := f.ReadDir(-1)
	return entries
}

var (
	rubyVersionFileRe = regexp.MustCompile(`^\s*(?:ruby-)?(\d+\.\d+)`)
	gemfileRubyRe     = regexp.MustCompile(`(?m)^\s*ruby\s+["'](?:~>\s*|>=\s*)?(\d+\.\d+)`)
	composerPackageRe = regexp.MustCompile(`^[^/]+/(.+)$`)
	kotlinPluginRe    = regexp.MustCompile(`kotlin\("jvm"\)|org\.jetbrains\.kotlin|libs\.plugins\.kotlin`)
	gradleRootNameRe  = regexp.MustCompile(`rootProject\.name\s*=\s*["']([^"']+)["']`)
	androidPluginRe   = regexp.MustCompile(`com\.android\.|kotlin\("android"\)|org\.jetbrains\.kotlin\.android|kotlin-android|libs\.plugins\.android`)
	javaToolchainRe   = regexp.MustCompile(`jvmToolchain\(\s*(\d+)\s*\)|JavaLanguageVersion\.of\(\s*(\d+)\s*\)`)
	swiftNameRe       = regexp.MustCompile(`name:\s*"([^"]+)"`)
)

// validName returns s if it is a valid forge project name, else "".
func validName(s string) string {
	if ValidateName(s) == nil {
		return s
	}
	return ""
}

// rubyStrong reports a root *.gemspec, or a Gemfile next to a Rakefile or config.ru.
func rubyStrong(dir string) bool {
	if len(projectGlob(dir, "*.gemspec")) > 0 {
		return true
	}
	return fileExists(dir, "Gemfile") && (fileExists(dir, "Rakefile") || fileExists(dir, "config.ru"))
}

// rubyName is the single executable in exe/ (the gem's command), else the gemspec's stem.
func rubyName(dir string) string {
	var names []string
	for _, e := range projectReadDir(dir, "exe") {
		if e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	if len(names) == 1 {
		if n := validName(names[0]); n != "" {
			return n
		}
	}
	if matches := projectGlob(dir, "*.gemspec"); len(matches) == 1 {
		return validName(strings.TrimSuffix(matches[0], ".gemspec"))
	}
	return ""
}

// rubyVersion reads the Ruby major.minor from .ruby-version, else the Gemfile's ruby directive.
func rubyVersion(dir string) string {
	if b, ok := readSmallRegularFile(dir, ".ruby-version"); ok {
		if m := rubyVersionFileRe.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	if b, ok := readSmallRegularFile(dir, "Gemfile"); ok {
		if m := gemfileRubyRe.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// composerName is the package part of composer.json's "vendor/package" name.
func composerName(dir string) string {
	b, ok := readSmallRegularFile(dir, "composer.json")
	if !ok {
		return ""
	}
	// Only the root "name": a nested one (e.g. under "repositories") is another package.
	var manifest struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(b, &manifest) != nil {
		return ""
	}
	if m := composerPackageRe.FindStringSubmatch(manifest.Name); m != nil {
		return validName(m[1])
	}
	return ""
}

// gradleScript reads a Gradle build file without its comments, so a commented-out plugin or
// toolchain line is not taken for a real one.
func gradleScript(dir, file string) ([]byte, bool) {
	b, ok := readSmallRegularFile(dir, file)
	if !ok {
		return nil, false
	}
	return stripCComments(b), true
}

// stripCComments removes // and /* */ comments from Kotlin or Groovy source, leaving string
// literals (which can hold "https://...") intact.
func stripCComments(b []byte) []byte {
	out := make([]byte, 0, len(b))
	var quote byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case quote != 0:
			out = append(out, c)
			if c == '\\' && i+1 < len(b) {
				i++
				out = append(out, b[i])
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
			out = append(out, c)
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			if i < len(b) {
				out = append(out, '\n')
			}
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return out
			}
			i += 2 + end + 1
			out = append(out, ' ')
		default:
			out = append(out, c)
		}
	}
	return out
}

// gradleBuildFiles lists the build scripts (relative to the project) a Kotlin Gradle project may
// keep at the root or in app/.
func gradleBuildFiles() []string {
	var out []string
	for _, sub := range []string{"", "app"} {
		for _, f := range []string{"build.gradle.kts", "build.gradle"} {
			out = append(out, path.Join(sub, f))
		}
	}
	return out
}

// kotlinGradle reports a Gradle build that applies the Kotlin plugin, or keeps Kotlin sources.
func kotlinGradle(dir string) bool {
	gradle, kotlin := false, false
	for _, f := range gradleBuildFiles() {
		b, ok := gradleScript(dir, f)
		if !ok {
			continue
		}
		gradle = true
		// Android apps build with the Android Gradle plugin, not the JVM application layout the
		// kotlin templates (installDist, Dockerfile) expect: leave them generic.
		if androidPluginRe.Match(b) {
			return false
		}
		if kotlinPluginRe.Match(b) {
			kotlin = true
		}
	}
	if kotlin {
		return true
	}
	if !gradle && !fileExists(dir, "settings.gradle.kts") && !fileExists(dir, "settings.gradle") {
		return false
	}
	for _, src := range []string{"src/main/kotlin", "app/src/main/kotlin"} {
		if projectIsDir(dir, src) {
			return true
		}
	}
	return false
}

// gradleRootName reads rootProject.name from settings.gradle(.kts).
func gradleRootName(dir string) string {
	for _, f := range []string{"settings.gradle.kts", "settings.gradle"} {
		if b, ok := readSmallRegularFile(dir, f); ok {
			if m := gradleRootNameRe.FindSubmatch(b); m != nil {
				return validName(string(m[1]))
			}
		}
	}
	return ""
}

// javaToolchain reads the JDK version a Kotlin build targets.
func javaToolchain(dir string) string {
	for _, f := range gradleBuildFiles() {
		if b, ok := gradleScript(dir, f); ok {
			if m := javaToolchainRe.FindSubmatch(b); m != nil {
				if len(m[1]) > 0 {
					return string(m[1])
				}
				return string(m[2])
			}
		}
	}
	return ""
}

// swiftPackageName reads the first name: "..." in Package.swift (the package's own name).
func swiftPackageName(dir string) string {
	b, ok := readSmallRegularFile(dir, "Package.swift")
	if !ok {
		return ""
	}
	if m := swiftNameRe.FindSubmatch(b); m != nil {
		return validName(string(m[1]))
	}
	return ""
}

func cmakeProjectName(dir string) string {
	b, ok := readSmallRegularFile(dir, "CMakeLists.txt")
	if !ok {
		return ""
	}
	m := cmakeProjectRe.FindSubmatch(b)
	if m == nil {
		return ""
	}
	return string(m[1])
}

// hasTofuFiles reports whether dir holds a regular *.tf or *.tofu file at its top level (an
// OpenTofu/Terraform module). *.tfvars alone is only input values, not a module.
func hasTofuFiles(dir string) bool {
	for _, e := range projectReadDir(dir, ".") {
		n := e.Name()
		if (strings.HasSuffix(n, ".tf") || strings.HasSuffix(n, ".tofu")) && projectIsFile(dir, n) {
			return true
		}
	}
	return false
}

// luaRockspec returns the regular *.rockspec file at the top of dir that the project builds, or "": a
// development rockspec (version dev or scm, as `luarocks make` from a checkout expects) if there is one,
// otherwise the release with the highest version.
func luaRockspec(dir string) string {
	var specs []string
	for _, e := range projectReadDir(dir, ".") {
		// A name forge could not safely write into a Makefile or workflow is ignored (rockspecFileRe).
		if n := e.Name(); rockspecFileRe.MatchString(n) && projectIsFile(dir, n) {
			specs = append(specs, n)
		}
	}
	sort.Strings(specs)
	best, bestVer := "", ""
	for _, n := range specs {
		ver := rockspecVersion(n)
		if ver == "dev" || ver == "scm" {
			return n
		}
		if best == "" || (numericVersionRe.MatchString(ver) && (!numericVersionRe.MatchString(bestVer) || compareVersions(ver, bestVer) > 0)) {
			best, bestVer = n, ver
		}
	}
	return best
}

// rockspecVersion returns the version part of <package>-<version>-<revision>.rockspec, or "".
func rockspecVersion(file string) string {
	parts := strings.Split(strings.TrimSuffix(file, ".rockspec"), "-")
	if len(parts) < 3 {
		return ""
	}
	return parts[len(parts)-2]
}

// luaRockName returns the package name from the rockspec's file name (<package>-<version>-<revision>.rockspec,
// which LuaRocks requires to match its contents), or "" when there is none or it is not a valid project name.
func luaRockName(dir string) string {
	stem := strings.TrimSuffix(luaRockspec(dir), ".rockspec")
	i := strings.LastIndex(stem, "-")
	if i < 0 {
		return ""
	}
	j := strings.LastIndex(stem[:i], "-")
	if j <= 0 {
		return ""
	}
	name := stem[:j]
	if ValidateName(name) != nil {
		return ""
	}
	// LuaRocks lowercases the package name; the command in bin/ keeps the project's own spelling
	// (forge names it bin/<Name>.lua), which forge add needs to point a Dockerfile at it.
	for _, e := range projectReadDir(dir, "bin") {
		if cmd, ok := strings.CutSuffix(e.Name(), ".lua"); ok && strings.ToLower(cmd) == name && cmd != name &&
			ValidateName(cmd) == nil && projectIsFile(dir, "bin/"+e.Name()) {
			return cmd
		}
	}
	return name
}

// cabalFile returns the first (by name) regular *.cabal file at the top of dir, or "".
func cabalFile(dir string) string {
	var files []string
	for _, e := range projectReadDir(dir, ".") {
		if n := e.Name(); strings.HasSuffix(n, ".cabal") && len(n) > len(".cabal") && projectIsFile(dir, n) {
			files = append(files, n)
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return ""
	}
	return files[0]
}

// cabalNameFieldRe matches a Cabal package's top-level name field (field names are case-insensitive).
var cabalNameFieldRe = regexp.MustCompile(`(?mi)^name[ \t]*:[ \t]*([A-Za-z0-9-]+)[ \t]*\r?$`)

// cabalExecutableRe matches an executable section header (section names are case-insensitive), also
// with an explicit opening brace.
var cabalExecutableRe = regexp.MustCompile(`(?mi)^executable[ \t]+([A-Za-z0-9-]+)(?:[ \t]*\{)?[ \t]*\r?$`)

// cabalPackagesFieldRe matches the start of cabal.project's packages or optional-packages field; its
// value continues on the following indented lines.
var cabalPackagesFieldRe = regexp.MustCompile(`(?i)^(?:optional-)?packages[ \t]*:(.*)$`)

// Limits on the package search, so a crafted cabal.project cannot make detection slow: entries read,
// brace alternatives per entry, path segments per entry, and package files kept.
const (
	maxCabalEntries   = 64
	maxCabalBraceAlts = 16
	maxCabalBraces    = 4
	maxCabalSegments  = 4
	maxCabalPackages  = 64
)

// cabalProjectEntries returns the entries of cabal.project's packages and optional-packages fields, in
// order: split at whitespace and at commas outside {a,b} braces, with surrounding quotes removed.
func cabalProjectEntries(dir string) []string {
	b, ok := readSmallRegularFile(dir, "cabal.project")
	if !ok {
		return nil
	}
	var entries []string
	in := false
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		if m := cabalPackagesFieldRe.FindStringSubmatch(line); m != nil {
			in = true
			line = m[1]
		} else if !in || trimmed == "" || (line[0] != ' ' && line[0] != '\t') {
			in = false
			continue
		}
		depth, cur := 0, strings.Builder{}
		flush := func() {
			if e := strings.Trim(cur.String(), `"`); e != "" && len(entries) < maxCabalEntries {
				entries = append(entries, e)
			}
			cur.Reset()
		}
		for _, r := range line {
			switch {
			case r == '{':
				depth++
			case r == '}' && depth > 0:
				depth--
			case unicode.IsSpace(r) || (r == ',' && depth == 0):
				flush()
				continue
			}
			cur.WriteRune(r)
		}
		flush()
	}
	return entries
}

// expandBraces expands Cabal's {a,b} alternatives in a glob (not nested), returning at most
// maxCabalBraceAlts patterns. A pattern with more than maxCabalBraces groups is not expanded, and each
// group's suffix is expanded once, so the work stays bounded too.
func expandBraces(p string) []string {
	if strings.Count(p, "{") > maxCabalBraces {
		return nil
	}
	open := strings.IndexByte(p, '{')
	if open < 0 {
		return []string{p}
	}
	end := strings.IndexByte(p[open:], '}')
	if end < 0 {
		return []string{p}
	}
	var out []string
	rests := expandBraces(p[open+end+1:])
	for _, alt := range strings.Split(p[open+1:open+end], ",") {
		for _, rest := range rests {
			if len(out) == maxCabalBraceAlts {
				return out
			}
			out = append(out, p[:open]+alt+rest)
		}
	}
	return out
}

// cabalPackageFiles returns the project's package manifests: the ones cabal.project's packages and
// optional-packages fields name (a directory, a .cabal file, or a glob of either with {a,b}
// alternatives, in field order), else cabal's default, every top-level *.cabal file. Remote packages,
// paths leaving the project and entries deeper than maxCabalSegments are ignored.
func cabalPackageFiles(dir string) []string {
	entries := cabalProjectEntries(dir)
	if len(entries) == 0 {
		entries = []string{"*.cabal"}
	}
	var files []string
	seen := map[string]bool{}
	for _, e := range entries {
		e = strings.TrimPrefix(path.Clean(strings.TrimSuffix(e, "/")), "./")
		if strings.Contains(e, "://") || strings.HasSuffix(e, ".tar.gz") || path.IsAbs(e) || e == ".." || strings.HasPrefix(e, "../") ||
			strings.Count(e, "/") >= maxCabalSegments {
			continue
		}
		for _, alt := range expandBraces(e) {
			pattern := alt
			if !strings.HasSuffix(alt, ".cabal") {
				pattern = path.Join(alt, "*.cabal")
			}
			matches := projectGlob(dir, pattern)
			sort.Strings(matches)
			for _, f := range matches {
				if len(files) == maxCabalPackages {
					return files
				}
				if !seen[f] && strings.HasSuffix(f, ".cabal") && len(path.Base(f)) > len(".cabal") && projectIsFile(dir, f) {
					seen[f] = true
					files = append(files, f)
				}
			}
		}
	}
	return files
}

// haskellProject is what detection reads from a Haskell project's package manifests.
type haskellProject struct {
	name  string   // package name, for the project name
	exe   string   // first executable
	noExe bool     // packages found, none with an executable
	dirs  []string // package directories ("." for the top level)
}

// detectHaskell reads the project's package manifests once (cabalPackageFiles order). The name comes
// from the top-level .cabal file if there is one, else the first package: its name field, else its file
// name ("" when that is not a valid project name).
func detectHaskell(dir string) haskellProject {
	var h haskellProject
	files := cabalPackageFiles(dir)
	nameFile := cabalFile(dir)
	if nameFile == "" && len(files) > 0 {
		nameFile = files[0]
	}
	if nameFile != "" {
		if b, ok := readSmallRegularFile(dir, nameFile); ok {
			if m := cabalNameFieldRe.FindSubmatch(b); m != nil && ValidateName(string(m[1])) == nil {
				h.name = string(m[1])
			}
		}
		if n := strings.TrimSuffix(path.Base(nameFile), ".cabal"); h.name == "" && ValidateName(n) == nil {
			h.name = n
		}
	}
	for _, f := range files {
		if d := path.Dir(f); !slices.Contains(h.dirs, d) && validPackageDir(d) {
			h.dirs = append(h.dirs, d)
		}
		if h.exe != "" {
			continue
		}
		if b, ok := readSmallRegularFile(dir, f); ok {
			if m := cabalExecutableRe.FindSubmatch(b); m != nil && cabalNameRe.Match(m[1]) {
				h.exe = string(m[1])
			}
		}
	}
	h.noExe = h.exe == "" && len(files) > 0
	return h
}

// duneProjectNameRe matches dune-project's top-level (name ...) field; the package stanzas' names are
// indented.
var duneProjectNameRe = regexp.MustCompile(`(?m)^\(name[ \t]+"?([^\s()"]+)"?[ \t]*\)`)

// duneProjectName is an OCaml project's name: dune-project's (name ...), else the first top-level
// *.opam file's name ("" when neither is a valid project name).
func duneProjectName(dir string) string {
	if b, ok := readSmallRegularFile(dir, "dune-project"); ok {
		if m := duneProjectNameRe.FindSubmatch(b); m != nil && ValidateName(string(m[1])) == nil {
			return string(m[1])
		}
	}
	files := projectGlob(dir, "*.opam")
	sort.Strings(files)
	for _, f := range files {
		if n := strings.TrimSuffix(f, ".opam"); ValidateName(n) == nil && projectIsFile(dir, f) {
			return n
		}
	}
	return ""
}

// ocamlExeRe is an executable name forge can write into a Makefile, a workflow and a Dockerfile.
var ocamlExeRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// maxDuneDirs bounds how many folders duneExecutable reads a dune file from.
const maxDuneDirs = 64

// sexp is a parsed dune S-expression: an atom (quoted strings decoded) or a list.
type sexp struct {
	atom   string
	list   []sexp
	isList bool
}

// parseDune parses a dune file into its top-level S-expressions. It skips ; line comments, #| |# block
// comments and #; datum comments, and decodes "quoted" atoms (\n, \t, \", \\ and \ddd escapes). Input it
// cannot parse ends the result early; what was read before stays.
func parseDune(src string) []sexp {
	p := duneParser{src: src}
	var out []sexp
	for {
		e, ok := p.next(0)
		if !ok {
			return out
		}
		out = append(out, e)
	}
}

type duneParser struct {
	src string
	pos int
}

// maxDuneDepth bounds list nesting, so a crafted file cannot exhaust the stack.
const maxDuneDepth = 64

// skip moves past whitespace and comments; a #; datum comment is read at depth+1, so nesting stays bounded.
func (p *duneParser) skip(depth int) {
	for p.pos < len(p.src) {
		switch c := p.src[p.pos]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			p.pos++
		case c == ';':
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
		case strings.HasPrefix(p.src[p.pos:], "#|"):
			if end := strings.Index(p.src[p.pos+2:], "|#"); end >= 0 {
				p.pos += end + 4
			} else {
				p.pos = len(p.src)
			}
		case strings.HasPrefix(p.src[p.pos:], "#;"):
			p.pos += 2
			if _, ok := p.next(depth + 1); !ok {
				p.pos = len(p.src)
			}
		default:
			return
		}
	}
}

// next reads one S-expression at the given nesting depth; ok is false at the end of the input, at a ')'
// that closes the enclosing list, or on input it cannot parse.
func (p *duneParser) next(depth int) (sexp, bool) {
	if depth > maxDuneDepth {
		p.pos = len(p.src)
		return sexp{}, false
	}
	p.skip(depth)
	if p.pos >= len(p.src) {
		return sexp{}, false
	}
	switch c := p.src[p.pos]; c {
	case ')':
		return sexp{}, false
	case '(':
		p.pos++
		e := sexp{isList: true}
		for {
			child, ok := p.next(depth + 1)
			if !ok {
				break
			}
			e.list = append(e.list, child)
		}
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return sexp{}, false
		}
		p.pos++
		return e, true
	case '"':
		// "\| and "\> start a string that runs to the end of the line (dune's multi-line strings).
		if rest := p.src[p.pos:]; strings.HasPrefix(rest, `"\|`) || strings.HasPrefix(rest, `"\>`) {
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			p.pos += end
			return sexp{atom: rest[3:end]}, true
		}
		p.pos++
		var b strings.Builder
		for p.pos < len(p.src) {
			c := p.src[p.pos]
			p.pos++
			switch {
			case c == '"':
				return sexp{atom: b.String()}, true
			case c == '\\' && p.pos < len(p.src):
				e := p.src[p.pos]
				p.pos++
				switch {
				case e == 'n':
					b.WriteByte('\n')
				case e == 't':
					b.WriteByte('\t')
				case e >= '0' && e <= '9' && p.pos+1 < len(p.src):
					n, err := strconv.Atoi(p.src[p.pos-1 : p.pos+2])
					if err != nil || n > 255 {
						return sexp{}, false
					}
					b.WriteByte(byte(n))
					p.pos += 2
				default:
					b.WriteByte(e)
				}
			default:
				b.WriteByte(c)
			}
		}
		return sexp{}, false
	default:
		start := p.pos
		for p.pos < len(p.src) && !strings.ContainsRune(" \t\n\r\f();\"", rune(p.src[p.pos])) {
			p.pos++
		}
		return sexp{atom: p.src[start:p.pos]}, true
	}
}

// duneExecutable is the first public executable the project's dune files declare: in an executable
// stanza's (public_name x), or the first entry of an executables stanza's (public_names ...) that is not
// "-" (private). A stanza with (enabled_if ...) may not build everywhere, so it is taken only when no
// unconditional one exists. It reads the top-level dune file, then those one folder down (in name
// order, at most maxDuneDirs), and returns "" when there is none.
func duneExecutable(dir string) string {
	files := []string{"dune"}
	subdirs := projectGlob(dir, "*/dune")
	sort.Strings(subdirs)
	if len(subdirs) > maxDuneDirs {
		subdirs = subdirs[:maxDuneDirs]
	}
	files = append(files, subdirs...)
	conditional := ""
	for _, f := range files {
		b, ok := readSmallRegularFile(dir, f)
		if !ok {
			continue
		}
	stanzas:
		for _, stanza := range parseDune(string(b)) {
			if !stanza.isList || len(stanza.list) == 0 || stanza.list[0].isList {
				continue
			}
			kind := stanza.list[0].atom
			if kind != "executable" && kind != "executables" {
				continue
			}
			name, enabledIf := "", false
			for _, field := range stanza.list[1:] {
				if !field.isList || len(field.list) < 2 || field.list[0].isList {
					continue
				}
				switch field.list[0].atom {
				case "enabled_if":
					enabledIf = true
				case "public_name", "public_names":
					for _, v := range field.list[1:] {
						if name == "" && !v.isList && v.atom != "-" && ocamlExeRe.MatchString(v.atom) {
							name = v.atom
						}
					}
				}
			}
			switch {
			case name == "":
			case !enabledIf:
				return name
			case conditional == "":
				conditional = name
			default:
				continue stanzas
			}
		}
	}
	return conditional
}

// odinFolder reports whether the folder rel of dir (an Odin package) holds a regular .odin file.
func odinFolder(dir, rel string) bool {
	for _, f := range projectGlob(dir, path.Join(rel, "*.odin")) {
		if path.Base(f) != ".odin" && projectIsFile(dir, f) {
			return true
		}
	}
	return false
}

// odinMainRe matches the declaration of an Odin package's entry point at the start of a line; Odin
// allows a newline between `::` and `proc`.
var odinMainRe = regexp.MustCompile(`(?m)^[ \t]*main[ \t]*::\s*proc\b`)

// odinHasMain reports whether a regular .odin file in the folder rel of dir declares `main :: proc`.
func odinHasMain(dir, rel string) bool {
	for _, f := range projectGlob(dir, path.Join(rel, "*.odin")) {
		if path.Base(f) == ".odin" || !projectIsFile(dir, f) {
			continue
		}
		if b, err := readProjectFile(dir, f); err == nil && odinMainRe.Match(odinCode(b)) {
			return true
		}
	}
	return false
}

// odinCode returns Odin source with comments (// and nestable /* */) and the contents of string and rune
// literals ("...", `raw`, 'r', and triple-quoted """...""" or ```...```) replaced by spaces. Newlines are kept, so line-based patterns see only code.
func odinCode(b []byte) []byte {
	out := make([]byte, len(b))
	blank := func(c byte) byte {
		if c == '\n' {
			return c
		}
		return ' '
	}
	for i := 0; i < len(b); {
		switch c := b[i]; {
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for ; i < len(b) && b[i] != '\n'; i++ {
				out[i] = ' '
			}
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			depth := 0
			for i < len(b) {
				switch {
				case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
					depth++
					out[i], out[i+1] = ' ', ' '
					i += 2
				case b[i] == '*' && i+1 < len(b) && b[i+1] == '/':
					depth--
					out[i], out[i+1] = ' ', ' '
					i += 2
				default:
					out[i] = blank(b[i])
					i++
				}
				if depth == 0 {
					break
				}
			}
		case (c == '"' || c == '`') && i+2 < len(b) && b[i+1] == c && b[i+2] == c:
			// A triple-quoted (multi-line) literal ends only at the next matching triple delimiter.
			out[i], out[i+1], out[i+2] = c, c, c
			i += 3
			for i < len(b) && (i+2 >= len(b) || b[i] != c || b[i+1] != c || b[i+2] != c) {
				if c == '"' && b[i] == '\\' && i+1 < len(b) {
					out[i] = ' '
					i++
				}
				out[i] = blank(b[i])
				i++
			}
			for k := 0; k < 3 && i < len(b); k++ {
				out[i] = c
				i++
			}
		case c == '"' || c == '\'' || c == '`':
			out[i] = c
			i++
			for i < len(b) && b[i] != c {
				if c != '`' && b[i] == '\\' && i+1 < len(b) {
					out[i] = ' '
					i++
				}
				out[i] = blank(b[i])
				i++
			}
			if i < len(b) {
				out[i] = c
				i++
			}
		default:
			out[i] = c
			i++
		}
	}
	return out
}

// nimbleFile returns the first top-level *.nimble file (in name order), or "".
func nimbleFile(dir string) string {
	files := projectGlob(dir, "*.nimble")
	sort.Strings(files)
	for _, f := range files {
		if len(f) > len(".nimble") && projectIsFile(dir, f) {
			return f
		}
	}
	return ""
}

var (
	// nimbleBinRe matches the first entry of `bin = @["a", ...]` (also `bin = @[ "a" ]`).
	nimbleBinRe = regexp.MustCompile(`(?m)^[ \t]*bin[ \t]*=[ \t]*@\[\s*"([^"]*)"`)
	// nimbleNamedBinRe matches the first output name of `namedBin = {"src": "name", ...}.toTable`
	// or `namedBin["src"] = "name"`.
	nimbleNamedBinRe = regexp.MustCompile(`(?m)^[ \t]*namedBin(?:[ \t]*=[ \t]*\{\s*"[^"]*"\s*:|\[[ \t]*"[^"]*"[ \t]*\][ \t]*=)\s*"([^"]*)"`)
	// nimbleBinDirRe matches `binDir = "bin"`.
	nimbleBinDirRe = regexp.MustCompile(`(?m)^[ \t]*binDir[ \t]*=[ \t]*"([^"]*)"`)
)

// detectNimble reads a Nim project's nimble file: the project name (the file name), the first command
// (namedBin's output name, else the first bin entry; "" when neither is a plain file name) and binDir
// ("" for the project folder, or when it is not a plain relative folder).
func detectNimble(dir string) (name, bin, binDir string) {
	f := nimbleFile(dir)
	if n := strings.TrimSuffix(f, ".nimble"); ValidateName(n) == nil {
		name = n
	}
	b, ok := readSmallRegularFile(dir, f)
	if !ok {
		return name, "", ""
	}
	text := stripNimComments(string(b))
	if m := nimbleNamedBinRe.FindStringSubmatch(text); m != nil && ocamlExeRe.MatchString(m[1]) {
		bin = m[1]
	} else if m := nimbleBinRe.FindStringSubmatch(text); m != nil && ocamlExeRe.MatchString(m[1]) {
		bin = m[1]
	}
	if m := nimbleBinDirRe.FindStringSubmatch(text); m != nil {
		if d := strings.TrimSuffix(strings.TrimPrefix(m[1], "./"), "/"); d != "." && d != "" && validPackageDir(d) {
			binDir = d
		}
	}
	return name, bin, binDir
}

// stripNimComments removes Nim comments: # to the end of the line and (nestable) #[ ... ]# blocks,
// leaving "strings" (with \" escapes) intact and emptying """multi-line strings""" (newlines kept); a newline inside a block comment is kept, so line
// starts stay where they were.
func stripNimComments(src string) string {
	var b strings.Builder
	depth, inString, inTriple := 0, false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case depth > 0:
			switch {
			case strings.HasPrefix(src[i:], "#["):
				depth++
				i++
			case strings.HasPrefix(src[i:], "]#"):
				depth--
				i++
			case c == '\n':
				b.WriteByte(c)
			}
		case inTriple:
			// The contents are dropped (newlines kept): a declaration written inside such a string is text.
			if strings.HasPrefix(src[i:], `"""`) {
				b.WriteString(`"""`)
				i += 2
				inTriple = false
			} else if c == '\n' {
				b.WriteByte(c)
			}
		case inString:
			b.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				i++
				b.WriteByte(src[i])
			} else if c == '"' || c == '\n' {
				inString = false
			}
		case strings.HasPrefix(src[i:], "#["):
			depth = 1
			i++
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
		case strings.HasPrefix(src[i:], `"""`):
			// A """triple-quoted""" string may span lines and has no escapes.
			b.WriteString(`"""`)
			i += 2
			inTriple = true
		default:
			if c == '"' {
				inString = true
			}
			b.WriteByte(c)
		}
	}
	return b.String()
}

// cabalPackageDirRe is the characters of a package directory forge writes into a Makefile and workflow.
var cabalPackageDirRe = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9._/-]*$`)

// validPackageDir reports whether d is "." or a relative package directory forge can write into a
// Makefile and a workflow: plain characters (dot-prefixed folders such as .packages/core included),
// no empty, "." or ".." segments.
func validPackageDir(d string) bool {
	if d == "." {
		return true
	}
	if !cabalPackageDirRe.MatchString(d) {
		return false
	}
	for _, seg := range strings.Split(d, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// fileExists reports whether name is a regular file inside dir; a symlink that leaves dir counts as
// absent.
func fileExists(dir, name string) bool { return projectIsFile(dir, name) }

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
	b, ok := readSmallRegularFile(dir, "main.go")
	if !ok {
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

// cmdMain returns "./cmd/<name>" when dir/cmd/<name>/main.go exists, trying name and then the
// directory's own name (what forge add uses when the repo has several commands), else "".
func cmdMain(dir, name string) string {
	candidates := []string{name}
	if abs, err := filepath.Abs(dir); err == nil {
		candidates = append(candidates, filepath.Base(abs))
	}
	for _, c := range candidates {
		if c != "" && ValidateName(c) == nil && projectIsFile(dir, path.Join("cmd", c, "main.go")) {
			return "./cmd/" + c
		}
	}
	return ""
}

// cmdDirs lists the subdirectories of dir/cmd.
func cmdDirs(dir string) []string {
	var out []string
	for _, e := range projectReadDir(dir, "cmd") {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// readGoMod reads dir/go.mod. A go.mod that is missing, not a regular file, or a symlink leaving
// dir counts as absent (empty module, no error); a permission error is returned.
func readGoMod(dir string) (module, goVersion string, err error) {
	b, err := readProjectFile(dir, "go.mod")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return "", "", err
		}
		return "", "", nil
	}

	sc := bufio.NewScanner(bytes.NewReader(b))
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
