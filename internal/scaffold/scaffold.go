// Package scaffold renders project templates and writes them to disk.
package scaffold

import (
	"bytes"
	crand "crypto/rand"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"text/template"
	"time"
	"unicode"

	"github.com/DanielTso/forge/internal/check"
)

// Options holds everything templates may reference.
type Options struct {
	Name        string // project name, e.g. "my-tool"
	Pkg         string // Go-identifier-safe package name derived from Name (lowercase, no separators)
	Snake       string // snake_case identifier derived from Name (Python package, Rust crate)
	Pascal      string // PascalCase identifier derived from Name (Elixir module, C# project)
	Module      string // Go module path
	Description string
	Author      string
	License     string // license ID, or "none"
	Type        string // project type ID
	GoVersion   string // e.g. "1.27"
	// ForgeVersion is the forge release the check component's workflow installs with forge's
	// GitHub Action (default ForgeActionVersion).
	ForgeVersion string
	// DotnetVersion is the .NET major.minor a C# project targets, e.g. "10.0" (net10.0). forge add
	// reads it from an existing project so a new Dockerfile uses a runtime the app can start on.
	DotnetVersion string
	// DotnetWorkspace is the solution or project passed to `dotnet format` in the generated CI
	// workflow and Makefile (slash-relative), or "" for a bare `dotnet format`. forge add detects
	// it from an existing project whose root has no single solution or project file.
	DotnetWorkspace string
	// RubyVersion is the Ruby major.minor a Ruby project uses, e.g. "4.0" (from .ruby-version or
	// the Gemfile's ruby directive in an existing project).
	RubyVersion string
	// JavaVersion is the JDK a Kotlin project builds with, e.g. "25" (from jvmToolchain(N)).
	JavaVersion string
	// DjangoWSGI is the WSGI module gunicorn serves in a Django project, e.g. "config.wsgi" (next to
	// the settings module manage.py names, in an existing project; default "<Snake>.wsgi").
	DjangoWSGI string
	// LuaRockspec is the rockspec file a Lua project builds (default "<rock>-dev-1.rockspec"; forge add
	// takes the one an existing project has, which may be a release such as "tool-1.2.0-1.rockspec").
	LuaRockspec string
	// HaskellExe is the Cabal executable a Haskell project's Makefile, CI and Dockerfile build and run
	// (default HaskellPackage; forge add takes the first executable an existing cabal file declares).
	HaskellExe string
	// HaskellNoExe is set for an existing Haskell project whose cabal files declare no executable (a
	// library): its CI and Makefile get no run step, and it gets no Dockerfile.
	HaskellNoExe bool
	// HaskellPackageDirs are an existing Haskell project's package directories ("." for the top level),
	// where cabal check must run; empty for forge's own one-package layout.
	HaskellPackageDirs []string
	// OCamlExe is the public executable an OCaml project's Makefile, CI and Dockerfile build and run
	// (default OCamlPackage; forge add takes the first public executable an existing dune file declares).
	OCamlExe string
	// OCamlNoExe is set for an existing OCaml project whose dune files declare no public executable (a
	// library): its CI and Makefile get no run step, and it gets no Dockerfile.
	OCamlNoExe bool
	// NimBin is the command a Nim project's Makefile, CI and Dockerfile build and run (default Snake;
	// forge add takes the first bin, or namedBin output, an existing nimble file declares).
	NimBin string
	// NimNoBin is set for an existing Nim project whose nimble file declares no command (a library):
	// its CI and Makefile get no run step, and it gets no Dockerfile.
	NimNoBin bool
	// NimBinDir is the folder nimble builds commands into (the nimble file's binDir; default: the
	// project folder).
	NimBinDir string
	// OdinSrc is the folder holding an Odin project's main package (default "src"; "." when the
	// package is the project root). forge add takes it from the existing layout.
	OdinSrc string
	// OdinTests is the folder of an Odin project's test package (default "tests"). OdinNoTests is set
	// for an existing project whose tests live in the main package: its Makefile and CI run
	// `odin test <OdinSrc>` and check no separate test package.
	OdinTests   string
	OdinNoTests bool
	// OdinNoMain is set for an existing Odin library (no main proc): its Makefile and CI build and run
	// nothing, check the package with -no-entry-point, and forge add dockerfile is refused.
	OdinNoMain bool
	// GoMain is the Go main package as a path for `go build` ("./cmd/<name>" or "."). forge add
	// reads it from an existing repo; Normalize defaults it to ./cmd/<name> for the Go types.
	GoMain string
	Year   int
	// ZigFingerprint is build.zig.zon's package fingerprint: CRC32 of the package name in the
	// high 32 bits and a random id in the low 32, as `zig init` makes it. Set for Zig projects only.
	ZigFingerprint string
}

// File is a rendered file ready to be written.
type File struct {
	Path    string // slash-separated, relative to the project root
	Content []byte
	Mode    fs.FileMode
	// KeepExisting marks a file the user is likely to have written already (CLAUDE.md): if it exists,
	// it is left as it is, also with --force, and it does not count as a conflict.
	KeepExisting bool
}

// keepExistingPaths are the rendered paths that get File.KeepExisting.
var keepExistingPaths = map[string]bool{"CLAUDE.md": true}

// Kept returns the paths of the KeepExisting files in files that already exist in dir, which Write
// leaves alone.
func Kept(dir string, files []File) []string {
	var kept []string
	for _, f := range files {
		if f.KeepExisting && exists(dir, f.Path) {
			kept = append(kept, f.Path)
		}
	}
	return kept
}

// KeptNote explains a kept file: for a CLAUDE.md that does not mention AGENTS.md (or cannot be read,
// e.g. a dangling symlink), how to make Claude Code read AGENTS.md too; otherwise "".
func KeptNote(dir, rel string) string {
	if rel != "CLAUDE.md" {
		return ""
	}
	const hint = "add a line @AGENTS.md to CLAUDE.md so Claude Code also reads AGENTS.md"
	// Read only a regular file (also through a symlink), and only its start: a CLAUDE.md that points at
	// /dev/zero or a FIFO must not hang forge.
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
		return hint
	}
	f, err := os.Open(p)
	if err != nil {
		return hint
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err == nil && strings.Contains(string(data), "AGENTS.md") {
		return ""
	}
	return hint
}

func exists(dir, rel string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// The methods below are used by templates for conditional content.

// IsGo reports whether the project type is a Go project.
func (o Options) IsGo() bool { return o.Lang() == "go" }

// IsPython reports whether the project type is a Python project.
func (o Options) IsPython() bool { return o.Lang() == "python" }

// IsNodeWeb reports whether the project type is the Node.js web app (frontend in public/, server in src/).
func (o Options) IsNodeWeb() bool { return o.Type == "node-web" }

// IsNextjs reports whether the project type is the Next.js app.
func (o Options) IsNextjs() bool { return o.Type == "nextjs" }

// IsFastAPI reports whether the project type is the FastAPI web API.
func (o Options) IsFastAPI() bool { return o.Type == "fastapi" }

// IsDjango reports whether the project type is the Django web app.
func (o Options) IsDjango() bool { return o.Type == "django" }

// IsNode reports whether the project type is a Node.js project.
func (o Options) IsNode() bool { return o.Lang() == "node" }

// IsRust reports whether the project type is a Rust project.
func (o Options) IsRust() bool { return o.Lang() == "rust" }

// IsTypeScript reports whether the project type is a Node + TypeScript project.
func (o Options) IsTypeScript() bool { return o.Lang() == "typescript" }

// IsDeno reports whether the project type is a Deno project.
func (o Options) IsDeno() bool { return o.Lang() == "deno" }

// IsGleam reports whether the project type is a Gleam project.
func (o Options) IsGleam() bool { return o.Lang() == "gleam" }

// IsZig reports whether the project type is a Zig project.
func (o Options) IsZig() bool { return o.Lang() == "zig" }

// IsJava reports whether the project type is a Java (Maven) project.
func (o Options) IsJava() bool { return o.Lang() == "java" }

// IsBun reports whether the project type is a Bun project.
func (o Options) IsBun() bool { return o.Lang() == "bun" }

// IsShell reports whether the project type is a Bash/Shell project.
func (o Options) IsShell() bool { return o.Lang() == "shell" }

// IsElixir reports whether the project type is an Elixir project.
func (o Options) IsElixir() bool { return o.Lang() == "elixir" }

// IsCSharp reports whether the project type is a C# (.NET) project.
func (o Options) IsCSharp() bool { return o.Lang() == "csharp" }

// IsCPP reports whether the project type is a C++ project.
func (o Options) IsCPP() bool { return o.Lang() == "cpp" }

// IsRuby reports whether the project type is a Ruby project.
func (o Options) IsRuby() bool { return o.Lang() == "ruby" }

// IsPHP reports whether the project type is a PHP project.
func (o Options) IsPHP() bool { return o.Lang() == "php" }

// IsKotlin reports whether the project type is a Kotlin project.
func (o Options) IsKotlin() bool { return o.Lang() == "kotlin" }

// IsSwift reports whether the project type is a Swift project.
func (o Options) IsSwift() bool { return o.Lang() == "swift" }

// IsOpenTofu reports whether the project type is an OpenTofu/Terraform module.
func (o Options) IsOpenTofu() bool { return o.Lang() == "opentofu" }

// IsLua reports whether the project type is a Lua project.
func (o Options) IsLua() bool { return o.Lang() == "lua" }

// IsHaskell reports whether the project type is a Haskell project.
func (o Options) IsHaskell() bool { return o.Lang() == "haskell" }

// IsOCaml reports whether the project type is an OCaml project.
func (o Options) IsOCaml() bool { return o.Lang() == "ocaml" }

// IsNim reports whether the project type is a Nim project.
func (o Options) IsNim() bool { return o.Lang() == "nim" }

// IsOdin reports whether the project type is an Odin project.
func (o Options) IsOdin() bool { return o.Lang() == "odin" }

// OdinBinPath is where the Makefile, CI and Dockerfile build an Odin project's command, relative to
// the project folder.
func (o Options) OdinBinPath() string { return "bin/" + o.Name }

// OdinDirs are the folders the Odin Makefile and CI check and format: the main package and, when the
// tests are a package of their own, that one.
func (o Options) OdinDirs() []string {
	if o.OdinNoTests {
		return []string{o.OdinSrc}
	}
	return []string{o.OdinSrc, o.OdinTests}
}

// NimBinPath is where nimble build puts the command, relative to the project folder.
func (o Options) NimBinPath() string {
	if o.NimBinDir == "" {
		return o.NimBin
	}
	return o.NimBinDir + "/" + o.NimBin
}

// PHPVendor is the Composer vendor: the GitHub user for a github.com/<user>/... module, else "app".
func (o Options) PHPVendor() string {
	parts := strings.Split(o.Module, "/")
	if len(parts) >= 3 && parts[0] == "github.com" {
		if v := composerSegment(parts[1]); v != "" {
			return v
		}
	}
	return "app"
}

// PHPPackage is the Composer package name, e.g. "me/my-tool". It matches Composer's name rules:
// lowercase alphanumerics separated by single '-' characters.
func (o Options) PHPPackage() string { return o.PHPVendor() + "/" + composerSegment(o.Name) }

// PHPNamespace is the PSR-4 namespace, e.g. `Me\MyTool` (written with single backslashes).
func (o Options) PHPNamespace() string {
	vendor := toPascal(o.PHPVendor())
	if vendor == "" || unicode.IsDigit(rune(vendor[0])) {
		vendor = "V" + vendor
	}
	return vendor + "\\" + o.Pascal
}

// PHPNamespaceJSON is PHPNamespace with its backslashes escaped for a JSON string.
func (o Options) PHPNamespaceJSON() string { return strings.ReplaceAll(o.PHPNamespace(), "\\", "\\\\") }

// composerSegment lowercases s and joins its alphanumeric runs with single '-' characters.
func composerSegment(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), "-")
}

// UsesNpm reports whether the project installs dependencies with npm.
func (o Options) UsesNpm() bool { return o.IsNode() || o.IsTypeScript() }

// UsesNodeModules reports whether the project keeps dependencies in node_modules/ (npm or Bun).
func (o Options) UsesNodeModules() bool { return o.UsesNpm() || o.IsBun() }

// JavaGroup is the Maven groupId: io.github.<user> for a github.com/<user>/... module, else com.example.
func (o Options) JavaGroup() string {
	parts := strings.Split(o.Module, "/")
	if len(parts) >= 3 && parts[0] == "github.com" {
		if user := javaIdent(parts[1]); user != "" {
			return "io.github." + user
		}
	}
	return "com.example"
}

// JavaPackageHasUnderscore reports whether JavaPackage contains an underscore (e.g. a GitHub user
// that starts with a digit becomes "_1user"); ktlint's package-name rule rejects that, so the Kotlin
// template suppresses it.
func (o Options) JavaPackageHasUnderscore() bool { return strings.Contains(o.JavaPackage(), "_") }

// JavaPackage is the project's Java package, e.g. io.github.me.mytool.
func (o Options) JavaPackage() string { return o.JavaGroup() + "." + javaIdent(o.Pkg) }

// JavaPath is JavaPackage as a directory path, e.g. io/github/me/mytool.
func (o Options) JavaPath() string { return strings.ReplaceAll(o.JavaPackage(), ".", "/") }

// javaIdent makes s a lowercase Java identifier segment: letters, digits and _, not starting with a digit.
func javaIdent(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out != "" && out[0] >= '0' && out[0] <= '9' {
		out = "_" + out
	}
	return out
}

// HasMakefile reports whether the project type ships a Makefile.
func (o Options) HasMakefile() bool { return o.Lang() != "" }

// NpmName is the project name as a valid (lowercase) npm package name.
func (o Options) NpmName() string { return strings.ToLower(o.Name) }

// LuaRock is the project's LuaRocks package name. LuaRocks lowercases package names and refuses a
// rockspec whose file name differs from its contents, so the rock (and its rockspec file) is lowercase.
func (o Options) LuaRock() string { return strings.ToLower(o.Name) }

// HaskellPackage is the project's Cabal package name, also used for its executable: the name with each
// run of '.', '_' and '-' turned into one '-' (Cabal allows letters, digits and single hyphens), e.g.
// "My.Cool-App" -> "My-Cool-App". CheckNewProject refuses a name whose hyphen-separated parts are not
// all valid (each needs a letter).
func (o Options) HaskellPackage() string {
	return strings.Join(strings.FieldsFunc(o.Name, func(r rune) bool { return r == '.' || r == '_' || r == '-' }), "-")
}

// OCamlPackage is the project's opam package name, also its dune public library and executable name:
// the name lowercased, with each '.' turned into '-' (opam names allow letters, digits, '_' and '-';
// a '.' would start the version), e.g. "My.Cool-App" -> "my-cool-app".
func (o Options) OCamlPackage() string {
	return strings.ToLower(strings.ReplaceAll(o.Name, ".", "-"))
}

// OCamlModule is the OCaml module of the project's library: Snake capitalized, as dune names the
// wrapper module of a library called Snake, e.g. "my_cool_app" -> "My_cool_app".
func (o Options) OCamlModule() string {
	if o.Snake == "" {
		return ""
	}
	return strings.ToUpper(o.Snake[:1]) + o.Snake[1:]
}

// HaskellCheckDirs are the directories to run cabal check in when they are not just the top level (a
// cabal.project with packages in subfolders), or nil.
func (o Options) HaskellCheckDirs() []string {
	if len(o.HaskellPackageDirs) == 0 || (len(o.HaskellPackageDirs) == 1 && o.HaskellPackageDirs[0] == ".") {
		return nil
	}
	return o.HaskellPackageDirs
}

// RepoURL is "https://" + Module when Module looks like a repository path (a host with a dot, then a
// path, e.g. github.com/me/tool), or "" when it is a bare name (forge's default Module for non-Go projects)
// or holds characters a URL path does not need (spaces, line breaks, quotes, ...): manifests such as the
// cabal file write it unquoted.
func (o Options) RepoURL() string {
	host, rest, ok := strings.Cut(o.Module, "/")
	if !ok || !strings.Contains(host, ".") || strings.Trim(rest, "/") == "" || !repoPathRe.MatchString(o.Module) {
		return ""
	}
	return "https://" + strings.TrimRight(o.Module, "/")
}

// DockerName is a valid Docker image name for the project: lowercase letters and digits, with each run
// of other characters ("." "_" "-", which Docker restricts) turned into one "-", e.g. "My..App" -> "my-app".
func (o Options) DockerName() string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(o.Name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// Lang returns the programming language of the project type, or "" for language-agnostic types.
func (o Options) Lang() string {
	pt, err := Lookup(o.Type)
	if err != nil {
		return ""
	}
	return pt.Lang
}

// repoPathRe is the characters RepoURL accepts in a module path: host and path characters only.
var repoPathRe = regexp.MustCompile(`^[A-Za-z0-9.-]+(?:/[A-Za-z0-9._~-]+)+/?$`)

// cabalNameRe is a valid Cabal package or component name as forge writes it: letters and digits in
// parts joined by single hyphens (Cabal also needs a letter in each part; CheckNewProject checks that
// for new projects).
var cabalNameRe = regexp.MustCompile(`^[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*$`)

var nameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)

// rockspecFileRe is the rockspec file names forge writes into a Makefile, CI workflow and Dockerfile:
// plain characters only, so a crafted file name such as "x-dev-$(shell ...).rockspec" cannot inject make,
// shell or YAML syntax.
var rockspecFileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.rockspec$`)

// ValidateName reports whether name is usable as a project name.
func ValidateName(name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("invalid project name %q: must start with a letter and contain only letters, digits, '.', '_' or '-'", name)
	}
	return nil
}

// SnakeName derives a snake_case identifier from a project name (e.g. "my-tool" -> "my_tool").
func SnakeName(name string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	out := strings.TrimRight(b.String(), "_")
	if out == "" || unicode.IsDigit(rune(out[0])) {
		out = "p" + out
	}
	return out
}

// csharpReservedNames are C# project names (compared case-insensitively) that clash with a NuGet
// package or framework assembly the generated project references, so the build cannot succeed.
var csharpReservedNames = []string{"xunit", "system", "mscorlib", "netstandard"}

// CheckNewProject reports names that Normalize accepts but that would produce a new project that
// cannot build. It applies only when creating a project (forge new / init), not to forge add or
// forge doctor on a project that already exists under that name. Call it after Normalize.
func (o Options) CheckNewProject() error {
	if o.IsCSharp() && slices.ContainsFunc(csharpReservedNames, func(n string) bool { return strings.EqualFold(n, o.Pascal) }) {
		return fmt.Errorf("invalid project name %q for a C# project: %q clashes with a package or assembly the project uses", o.Name, o.Pascal)
	}
	if o.IsRuby() && (slices.Contains(rubyReservedModules, o.Pascal) || slices.Contains(rubyReservedGems, o.Snake)) {
		return fmt.Errorf("invalid project name %q for a Ruby project: module %q or gem %q clashes with Ruby or a gem the project uses", o.Name, o.Pascal, o.Snake)
	}
	if o.IsKotlin() {
		for _, seg := range strings.Split(o.JavaPackage(), ".") {
			if slices.Contains(kotlinKeywords, seg) {
				return fmt.Errorf("invalid project name %q for a Kotlin project: package segment %q is a Kotlin keyword", o.Name, seg)
			}
		}
	}
	if o.IsSwift() && slices.ContainsFunc(swiftReservedModules, func(n string) bool { return strings.EqualFold(n, o.Pascal) }) {
		return fmt.Errorf("invalid project name %q for a Swift project: module %q clashes with a module the toolchain provides", o.Name, o.Pascal)
	}
	if o.IsPython() {
		// Python project names must start and end with a letter or digit (PEP 508 / packaging specs).
		if last := rune(o.Name[len(o.Name)-1]); !unicode.IsLetter(last) && !unicode.IsDigit(last) {
			return fmt.Errorf("invalid project name %q for a Python project: it must end with a letter or digit", o.Name)
		}
		if slices.Contains(pythonKeywords, o.Snake) {
			return fmt.Errorf("invalid project name %q for a Python project: package %q is a Python keyword", o.Name, o.Snake)
		}
		if slices.Contains(pythonStdlibModules, o.Snake) {
			return fmt.Errorf("invalid project name %q for a Python project: package %q is hidden by the standard library module of that name", o.Name, o.Snake)
		}
	}
	if o.IsFastAPI() && (slices.Contains(fastapiReservedDists, pep503(o.Name)) || slices.Contains(fastapiReservedDists, pep503(o.Snake)) ||
		slices.Contains(fastapiReservedImports, o.Snake)) {
		return fmt.Errorf("invalid project name %q for a FastAPI project: it is the name of a package the app installs (fastapi[standard] or its dev tools)", o.Name)
	}
	if o.IsDjango() && (slices.Contains(djangoReservedDists, pep503(o.Name)) || slices.Contains(djangoReservedDists, pep503(o.Snake)) ||
		slices.Contains(djangoReservedImports, o.Snake)) {
		return fmt.Errorf("invalid project name %q for a Django project: it is the name of a package the app installs (Django, its server or its dev tools)", o.Name)
	}
	if o.IsDjango() && slices.Contains(djangoReservedLabels, o.Snake) {
		return fmt.Errorf("invalid project name %q for a Django project: package %q clashes with a built-in Django app or a folder of the project", o.Name, o.Snake)
	}
	if o.IsLua() && (slices.Contains(luaReservedModules, o.Snake) || slices.Contains(luaReservedRocks, o.LuaRock())) {
		return fmt.Errorf("invalid project name %q for a Lua project: module %q or rock %q clashes with a Lua standard library module or a rock the project's tools use", o.Name, o.Snake, o.LuaRock())
	}
	if o.IsHaskell() {
		for _, part := range strings.Split(o.HaskellPackage(), "-") {
			if !strings.ContainsFunc(part, unicode.IsLetter) {
				return fmt.Errorf("invalid project name %q for a Haskell package: each part between '-', '.' or '_' needs a letter (%q has none)", o.Name, part)
			}
		}
	}
	if o.IsHaskell() && (slices.Contains(haskellReservedModules, o.Pascal) ||
		slices.ContainsFunc(haskellReservedPackages, func(n string) bool { return strings.EqualFold(n, o.HaskellPackage()) })) {
		return fmt.Errorf("invalid project name %q for a Haskell project: module %q or package %q clashes with a module of base or a package GHC or hspec uses", o.Name, o.Pascal, o.HaskellPackage())
	}
	if o.IsOCaml() && (slices.Contains(ocamlReservedModules, o.Snake) || slices.Contains(ocamlReservedPackages, o.OCamlPackage()) ||
		slices.Contains(ocamlReservedPackages, o.Snake)) {
		return fmt.Errorf("invalid project name %q for an OCaml project: library %q or package %q clashes with a standard library module or a package the project's tools use", o.Name, o.Snake, o.OCamlPackage())
	}
	// Nim ignores underscores when comparing identifiers (not_in is notin), so compare without them.
	if nimID := strings.ReplaceAll(o.Snake, "_", ""); o.IsNim() && (slices.Contains(nimKeywords, nimID) ||
		slices.ContainsFunc(nimReservedModules, func(m string) bool { return strings.ReplaceAll(m, "_", "") == nimID })) {
		return fmt.Errorf("invalid project name %q for a Nim project: module %q is a Nim keyword or a standard library module", o.Name, o.Snake)
	}
	if o.IsNim() && slices.Contains(nimReservedFolders, o.Snake) {
		return fmt.Errorf("invalid project name %q for a Nim project: the command %q would be built over the project's %s/ folder", o.Name, o.Snake, o.Snake)
	}
	if o.IsOdin() && (slices.Contains(odinKeywords, o.Snake) || slices.Contains(odinReservedPackages, o.Snake)) {
		return fmt.Errorf("invalid project name %q for an Odin project: package %q is an Odin keyword or the name of a package the project loads (the compiler refuses two packages of one name)", o.Name, o.Snake)
	}
	if o.IsNextjs() && slices.Contains(nextjsReservedPackages, o.NpmName()) {
		return fmt.Errorf("invalid project name %q for a Next.js project: npm refuses a package named like one of its dependencies (%s)", o.Name, o.NpmName())
	}
	return nil
}

// ocamlReservedModules are library names (Snake) whose wrapper module would hide a module the
// project's code uses: the standard library's modules (OCaml 5.5), the libraries shipped with the
// compiler, and Main (the command's own module).
var ocamlReservedModules = strings.Fields(`arg array arraylabels atomic bigarray bool buffer bytes byteslabels
	callback char complex condition digest domain dynarray effect either ephemeron filename float format fun
	gc hashtbl iarray in_channel int int32 int64 lazy lexing list listlabels map marshal morelabels mutex
	nativeint obj oo option out_channel pair parsing pqueue printexc printf queue random repr result scanf
	semaphore seq set stack stdlabels string stringlabels sys type uchar unit weak
	stdlib std_exit dynlink event runtime_events str thread threads unix main`)

// ocamlReservedPackages are opam packages and findlib libraries the project's switch has (OCaml, dune,
// alcotest, ocamlformat and their dependencies): opam cannot install the project under one of these
// names, and dune refuses a second library of the same name.
var ocamlReservedPackages = strings.Fields(`alcotest astring base bytes camlp-streams cmdliner compiler-cloning
	compiler-libs csexp dune dune-build-info dune-configurator dynlink either findlib fix fmt fpath menhir
	menhircst menhirglr menhirlib menhirsdk ocaml ocaml-version ocaml_intrinsics_kernel ocamlbuild ocamldoc
	ocamlfind ocamlformat ocamlformat-lib ocp-indent opam re result runtime_events seq sexplib0 stdio stdlib
	stdlib-shims str threads topkg unix uucp uuseg uutf`)

// nimKeywords are Nim's keywords, which cannot name a module (`import let` does not parse).
var nimKeywords = strings.Fields(`addr and as asm bind block break case cast concept const continue converter
	defer discard distinct div do elif else end enum except export finally for from func if import in include
	interface is isnot iterator let macro method mixin mod nil not notin object of or out proc ptr raise ref
	return shl shr static template try tuple type using var when while xor yield`)

// nimReservedModules are the standard library's modules (Nim 2.4) and system: a project module of the
// same name is ambiguous, and `import <name>` can pick the standard library's.
var nimReservedModules = strings.Fields(`algorithm appdirs assertions async asyncdispatch asyncfile asyncfutures
	asynchttpserver asyncmacro asyncnet asyncstreams atomics base64 bitops browsers cgi cmdline colors complex
	cookies coro cpuinfo cpuload critbits cstrutils ctypes decls deques dirs distros dynlib editdistance
	effecttraits encodings endians enumerate enumutils envvars exitprocs files formatfloat genasts hashes
	heapqueue htmlgen htmlparser httpclient httpcore importutils intsets isolation iterators json jsonutils
	lenientops lexbase lists locks logging macrocache macros marshal math md5 memfiles mimetypes monotimes
	nativesockets net nimprof nimscript nre objectdollar oids options os oserrors osproc outparams packedsets
	parsecfg parsecsv parsejson parseopt parsesql parseutils parsexml pathnorm paths pegs prelude random
	rationals rdstdin re rlocks ropes segfaults selectors sequtils setutils sets sha1 sharedlist sharedtables
	stackframes staticos stats strbasics streams streamwrapper strformat strmisc strscans strtabs strutils sugar
	symlinks syncio sysatomics sysrand system tables tasks tempfiles terminal threadpool times typedthreads
	typeinfo typetraits unicode unittest uri varints volatile widestrs with wordwrap wrapnils xmlparser xmltree
	nimble nim`)

// nimReservedFolders are folders a new Nim project has: nimble builds the command (named Snake) into
// the project folder, where it cannot share a name with one of them.
var nimReservedFolders = []string{"src", "tests", "docs"}

// odinKeywords are Odin's keywords, which cannot name a package (true, false and nil can).
var odinKeywords = strings.Fields(`asm auto_cast bit_field bit_set break case cast context continue defer
	distinct do dynamic else enum fallthrough for foreign if import in map matrix not_in or_break
	or_continue or_else or_return package proc return struct switch transmute typeid union using when
	where`)

// odinReservedPackages are the package names a new Odin project's package (Snake) cannot take: the
// compiler refuses two packages of one name, and the project loads base:runtime, core:fmt, core:os and
// core:testing with everything they import. These are the names that failed a build or `odin test` with
// Odin dev-2026-12 on Linux, plus the system packages other platforms load.
var odinReservedPackages = strings.Fields(`ansi bufio builtin bytes c datetime filepath fmt intrinsics io libc linux log math mem os posix rand
	reflect runtime simd slashpath slice strconv strings sync terminal testing thread time unicode utf16
	utf8 darwin freebsd kqueue unix windows wasm js wasi orca`)

// pythonKeywords are Python's hard keywords (lowercase ones; project names are lowercased into Snake),
// which cannot be package names: `from class import ...` is a syntax error.
var pythonKeywords = strings.Fields(`and as assert async await break class continue def del elif else except
	finally for from global if import in is lambda nonlocal not or pass raise return try while with yield`)

// pythonStdlibModules are the standard library's public top-level modules (sys.stdlib_module_names of
// Python 3.12, plus test). The standard library comes first on sys.path, so a package of the same name
// is never imported.
var pythonStdlibModules = strings.Fields(`abc aifc antigravity argparse array ast asyncio atexit audioop base64
	bdb binascii bisect builtins bz2 calendar cgi cgitb chunk cmath cmd code codecs codeop collections
	colorsys compileall concurrent configparser contextlib contextvars copy copyreg cprofile crypt csv ctypes
	curses dataclasses datetime dbm decimal difflib dis doctest email encodings ensurepip enum errno
	faulthandler fcntl filecmp fileinput fnmatch fractions ftplib functools gc genericpath getopt getpass
	gettext glob graphlib grp gzip hashlib heapq hmac html http idlelib imaplib imghdr importlib inspect io
	ipaddress itertools json keyword lib2to3 linecache locale logging lzma mailbox mailcap marshal math
	mimetypes mmap modulefinder msilib msvcrt multiprocessing netrc nis nntplib nt ntpath nturl2path
	numbers opcode operator optparse os ossaudiodev pathlib pdb pickle pickletools pipes pkgutil platform
	plistlib poplib posix posixpath pprint profile pstats pty pwd py_compile pyclbr pydoc pydoc_data
	pyexpat queue quopri random re readline reprlib resource rlcompleter runpy sched secrets select
	selectors shelve shlex shutil signal site smtplib sndhdr socket socketserver spwd sqlite3 sre_compile
	sre_constants sre_parse ssl stat statistics string stringprep struct subprocess sunau symtable sys
	sysconfig syslog tabnanny tarfile telnetlib tempfile termios test textwrap this threading time timeit
	tkinter token tokenize tomllib trace traceback tracemalloc tty turtle turtledemo types typing
	unicodedata unittest urllib uu uuid venv warnings wave weakref webbrowser winreg winsound wsgiref
	xdrlib xml xmlrpc zipapp zipfile zipimport zlib zoneinfo`)

// fastapiReservedDists are the distributions a new FastAPI project installs (fastapi[standard] and its
// dependencies, plus pytest, ruff and mypy), as PEP 503 names. A project of the same name makes pip's
// resolver fail, or hides the real package.
var fastapiReservedDists = strings.Fields(`agent-detector annotated-doc annotated-types anyio ast-serialize
	certifi charset-normalizer click detect-installer dnspython email-validator fastapi fastapi-cli
	fastapi-cloud-cli fastar googleapis-common-protos h11 httpcore httpcore2 httptools httpx httpx2 idna
	iniconfig jinja2 librt markdown-it-py markupsafe mdurl multipart mypy mypy-extensions opentelemetry-api
	opentelemetry-exporter-http-transport opentelemetry-exporter-otlp-common
	opentelemetry-exporter-otlp-proto-common opentelemetry-exporter-otlp-proto-http opentelemetry-proto
	opentelemetry-sdk opentelemetry-semantic-conventions packaging pathspec pip pluggy protobuf pydantic
	pydantic-core pydantic-extra-types pydantic-settings pygments pytest python-dotenv python-multipart
	pyyaml requests rich rich-toolkit rignore ruff sentry-sdk setuptools shellingham starlette truststore
	typer typing-extensions typing-inspection urllib3 uvicorn uvloop watchfiles websockets`)

// fastapiReservedImports are top-level import names those distributions install that differ from their
// distribution names (PyYAML installs yaml, python-dotenv dotenv, ...). An editable install would let them
// hide the app's own package.
var fastapiReservedImports = strings.Fields(`dns dotenv google markdown_it multipart mypyc opentelemetry py yaml`)

// djangoReservedDists are the distributions a new Django project installs (Django, WhiteNoise, gunicorn
// and the dev tools, with their dependencies); a project of the same name would be refused or shadowed.
var djangoReservedDists = strings.Fields(`asgiref ast-serialize django django-stubs django-stubs-ext gunicorn
	iniconfig librt mypy mypy-extensions packaging pathspec pip pluggy pygments pytest pytest-django ruff sqlparse
	types-pyyaml typing-extensions whitenoise`)

// djangoReservedImports are top-level modules those distributions install under other names.
var djangoReservedImports = strings.Fields(`mypy_django_plugin mypyc py`)

// djangoReservedLabels are package names that clash inside a Django project: the labels of the
// contrib apps in INSTALLED_APPS (labels must be unique), manage.py, the tests and docs folders, and the
// folders the Docker image leaves out (STATIC_ROOT, media, venv).
var djangoReservedLabels = strings.Fields(`admin auth contenttypes docs manage media messages sessions staticfiles tests venv`)

// pep503 normalizes a Python distribution name: lowercase, with runs of "-", "_" and "." as one "-".
func pep503(name string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(name) {
		if r == '-' || r == '_' || r == '.' {
			sep = true
			continue
		}
		if sep && b.Len() > 0 {
			b.WriteByte('-')
		}
		sep = false
		b.WriteRune(r)
	}
	return b.String()
}

// nextjsReservedPackages are the Next.js template's dependencies; npm will not install a dependency into
// a package of the same name.
var nextjsReservedPackages = strings.Fields(`next react react-dom typescript eslint eslint-config-next vitest jsdom
	@vitejs/plugin-react @testing-library/react`)

// rubyReservedModules are Ruby core constants (plus RubyGems and the gems the template uses) that a
// generated `module <Pascal>` would collide with.
var rubyReservedModules = strings.Fields(`ARGF ARGV ArgumentError Array BasicObject Binding Bundler Class
	ClosedQueueError Comparable Complex ConditionVariable Data Dir ENV EOFError Encoding EncodingError
	Enumerable Enumerator Errno Exception FalseClass Fiber FiberError File FileTest Float FloatDomainError
	FrozenError GC Gem Hash IO IOError IndexError Integer Interrupt Kernel KeyError LoadError
	LocalJumpError Marshal MatchData Math Method Minitest Module Mutex NameError NilClass NoMemoryError
	NoMethodError NotImplementedError Numeric Object ObjectSpace Pathname Proc Process Queue Ractor Rake
	Random Range RangeError Rational Refinement Regexp RegexpError Ruby RubyVM RuntimeError ScriptError
	SecurityError Set Signal SignalException SizedQueue StandardError StopIteration String Struct Symbol
	SyntaxError SystemCallError SystemExit SystemStackError Thread ThreadError ThreadGroup Time
	TracePoint TrueClass TypeError UnboundMethod UncaughtThrowError UnicodeNormalize Warning
	ZeroDivisionError`)

// rubyReservedGems are gem names a generated gem must not take: the project depends on them.
var rubyReservedGems = []string{"bundler", "minitest", "rake", "rubocop"}

// kotlinKeywords are Kotlin's hard keywords, which cannot be package name segments.
var kotlinKeywords = strings.Fields(`as break class continue do else false for fun if in interface is
	null object package return super this throw true try typealias typeof val var when while`)

// haskellReservedModules are module names the library must not take: base's top-level modules (an
// import of them would be ambiguous) and Main (the executable's and the test suite's module).
var haskellReservedModules = strings.Fields(`Foreign Main Numeric Prelude`)

// haskellReservedPackages are the packages that ship with GHC and those hspec depends on (from a build
// plan with GHC 9.10 to 9.14, plus Win32 for Windows): a local package of the same name would replace
// them for the whole build. Compared case-insensitively, as Hackage does.
var haskellReservedPackages = strings.Fields(`Cabal Cabal-syntax HUnit QuickCheck Win32 ansi-terminal
	ansi-terminal-types array base binary bytestring call-stack colour containers deepseq directory exceptions
	file-io filepath ghc ghc-bignum ghc-boot ghc-boot-th ghc-compact ghc-experimental ghc-heap ghc-internal
	ghc-platform ghc-prim ghc-toolchain ghci haddock-api haddock-library haskeline haskell-lexer hpc hspec
	hspec-core hspec-discover hspec-expectations integer-gmp mtl os-string parsec pretty process quickcheck-io
	random rts semaphore-compat splitmix stm system-cxx-std-lib template-haskell terminfo text time
	transformers unix xhtml`)

// luaReservedModules are module names a Lua project must not take: the standard library (plus LuaJIT's
// bit, ffi and jit) is already in package.loaded, so require would return it instead of the project's
// module, and busted (with luacheck) loads the others before running the specs.
var luaReservedModules = strings.Fields(`bit bit32 coroutine debug ffi io jit math os package string table utf8
	argparse busted cliargs dkjson lfs luacheck luarocks luassert mediator pl say system term`)

// luaReservedRocks are the rocks the project's tools install (busted, luacheck and their dependencies);
// LuaRocks cannot install a test dependency with the project's own name.
var luaReservedRocks = strings.Fields(`argparse busted dkjson lua lua-term lua_cliargs luacheck luafilesystem
	luarocks luassert luasystem mediator_lua penlight say`)

// swiftReservedModules are modules the Swift toolchain provides; a target with the same name
// would shadow them.
var swiftReservedModules = []string{"Swift", "Foundation", "XCTest", "Testing", "Dispatch"}

// toPascal derives a PascalCase identifier from a project name by splitting on '-', '_', and '.'
// and capitalizing the first ASCII letter of each non-empty segment (e.g. "my-app" -> "MyApp").
func toPascal(name string) string {
	var b strings.Builder
	for _, seg := range strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == '.'
	}) {
		if seg == "" {
			continue
		}
		if seg[0] >= 'a' && seg[0] <= 'z' {
			b.WriteByte(seg[0] - 'a' + 'A')
			b.WriteString(seg[1:])
		} else {
			b.WriteString(seg)
		}
	}
	return b.String()
}

// zigFingerprint returns a build.zig.zon fingerprint for package name: the name's CRC32 in the
// high 32 bits (Zig checks this) and a random id in the low 32, never 0 or 0xffffffff.
func zigFingerprint(name string) (string, error) {
	var b [4]byte
	for {
		if _, err := crand.Read(b[:]); err != nil {
			return "", fmt.Errorf("generating zig fingerprint: %w", err)
		}
		if id := binary.BigEndian.Uint32(b[:]); id != 0 && id != 0xffffffff {
			return fmt.Sprintf("0x%08x%08x", crc32.ChecksumIEEE([]byte(name)), id), nil
		}
	}
}

// PackageName derives a valid, lowercase Go package name from a project name.
func PackageName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	pkg := b.String()
	if pkg == "" || unicode.IsDigit(rune(pkg[0])) {
		pkg = "p" + pkg
	}
	return pkg
}

// DefaultDotnetVersion is the .NET version new C# projects target (the current LTS).
const DefaultDotnetVersion = "10.0"

// DefaultRubyVersion is the Ruby version new Ruby projects use.
const DefaultRubyVersion = "4.0"

// DefaultJavaVersion is the JDK new Kotlin projects build with; it matches the java template.
const DefaultJavaVersion = "25"

// DefaultGoVersion returns the major.minor of the Go toolchain forge was built with.
func DefaultGoVersion() string {
	v := strings.TrimPrefix(runtime.Version(), "go")
	parts := strings.Split(v, ".")
	if len(parts) >= 2 && parts[0] == "1" {
		return parts[0] + "." + parts[1]
	}
	return "1.24"
}

// ForgeActionVersion is the forge release that generated workflows install with forge's own GitHub
// Action (DanielTso/forge@v<version>). Bump it when cutting a release, so new projects and forge
// upgrade move to that release.
const ForgeActionVersion = "0.22.0"

// Normalize validates opts and fills in derived/default values.
func (o *Options) Normalize() error {
	if err := ValidateName(o.Name); err != nil {
		return err
	}
	if _, err := Lookup(o.Type); err != nil {
		return err
	}
	if o.IsRust() && strings.Contains(o.Name, ".") {
		return fmt.Errorf("invalid project name %q for a Rust crate: '.' is not allowed", o.Name)
	}
	if o.License == "" {
		o.License = "MIT"
	}
	if o.License != "none" {
		// Exact IDs only: a path such as "x/../MIT" would find the template yet reach manifests raw.
		if !slices.Contains(Licenses(), o.License) {
			return fmt.Errorf("unknown license %q (available: %s, none)", o.License, strings.Join(Licenses(), ", "))
		}
	}
	if o.Pkg == "" {
		o.Pkg = PackageName(o.Name)
	}
	if o.Snake == "" {
		o.Snake = SnakeName(o.Name)
	}
	if o.Pascal == "" {
		o.Pascal = toPascal(o.Name)
	}
	if o.IsZig() && o.ZigFingerprint == "" {
		fp, err := zigFingerprint(o.Snake)
		if err != nil {
			return err
		}
		o.ZigFingerprint = fp
	}
	if o.Module == "" {
		o.Module = o.Name
	}
	if o.Author == "" {
		o.Author = "The " + o.Name + " Authors"
	}
	if o.Description == "" {
		o.Description = "TODO: describe " + o.Name
	}
	if o.DotnetVersion == "" {
		o.DotnetVersion = DefaultDotnetVersion
	}
	if o.LuaRockspec == "" {
		o.LuaRockspec = o.LuaRock() + "-dev-1.rockspec"
	}
	if !rockspecFileRe.MatchString(o.LuaRockspec) {
		return fmt.Errorf("invalid rockspec file name %q: only letters, digits, '.', '_' and '-' are allowed", o.LuaRockspec)
	}
	if o.HaskellExe == "" {
		o.HaskellExe = o.HaskellPackage()
	}
	for _, d := range o.HaskellPackageDirs {
		if !validPackageDir(d) {
			return fmt.Errorf("invalid Haskell package directory %q", d)
		}
	}
	if o.IsHaskell() && !cabalNameRe.MatchString(o.HaskellExe) {
		return fmt.Errorf("invalid Haskell executable name %q: only letters, digits and single '-' are allowed", o.HaskellExe)
	}
	if o.OCamlExe == "" {
		o.OCamlExe = o.OCamlPackage()
	}
	if o.IsOCaml() && !ocamlExeRe.MatchString(o.OCamlExe) {
		return fmt.Errorf("invalid OCaml executable name %q: only letters, digits, '.', '_' and '-' are allowed", o.OCamlExe)
	}
	if o.NimBin == "" {
		o.NimBin = o.Snake
	}
	if o.IsNim() && !ocamlExeRe.MatchString(o.NimBin) {
		return fmt.Errorf("invalid Nim command name %q: only letters, digits, '.', '_' and '-' are allowed", o.NimBin)
	}
	if o.NimBinDir != "" && (o.NimBinDir == "." || !validPackageDir(o.NimBinDir)) {
		return fmt.Errorf("invalid Nim binDir %q", o.NimBinDir)
	}
	if o.OdinSrc == "" {
		o.OdinSrc = "src"
	}
	if o.OdinTests == "" && !o.OdinNoTests {
		o.OdinTests = "tests"
	}
	if !validPackageDir(o.OdinSrc) {
		return fmt.Errorf("invalid Odin source folder %q", o.OdinSrc)
	}
	if o.OdinTests != "" && (o.OdinTests == "." || !validPackageDir(o.OdinTests)) {
		return fmt.Errorf("invalid Odin tests folder %q", o.OdinTests)
	}
	if o.DjangoWSGI == "" {
		o.DjangoWSGI = o.Snake + ".wsgi"
	}
	if o.RubyVersion == "" {
		o.RubyVersion = DefaultRubyVersion
	}
	if o.JavaVersion == "" {
		o.JavaVersion = DefaultJavaVersion
	}
	if o.GoVersion == "" {
		o.GoVersion = DefaultGoVersion()
	}
	if o.ForgeVersion == "" {
		o.ForgeVersion = ForgeActionVersion
	}
	if o.GoMain == "" && o.IsGo() {
		o.GoMain = "./cmd/" + o.Name
	}
	if o.Year == 0 {
		o.Year = time.Now().Year()
	}
	return nil
}

// Render produces every file for the project described by opts, sorted by path.
// opts must already be normalized.
func Render(opts Options) ([]File, error) {
	pt, err := Lookup(opts.Type)
	if err != nil {
		return nil, err
	}

	byPath := map[string]File{}
	// Later template sets override earlier ones, so type-specific files win over common ones.
	for _, set := range pt.Sets {
		files, err := renderSet(set, opts)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			byPath[f.Path] = f
		}
	}

	if opts.License != "none" {
		src, err := fs.ReadFile(templateFS, path.Join("templates", "licenses", opts.License+".tmpl"))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("unknown license %q (available: %s, none)", opts.License, strings.Join(Licenses(), ", "))
			}
			return nil, err
		}
		content, err := renderTemplate("license", src, opts)
		if err != nil {
			return nil, err
		}
		byPath["LICENSE"] = File{Path: "LICENSE", Content: content, Mode: 0o644}
	}

	out := make([]File, 0, len(byPath))
	for _, f := range byPath {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// RenderExtra renders an optional extra (e.g. "dockerfile", "agents") for opts, which must already
// be normalized. The extra's "common" set, if any, is laid down first, then the first set that
// exists of the project type's and the language's; a file at the same path in the later set wins.
// An extra with neither a common nor a matching set is not available for the type.
func RenderExtra(opts Options, name string) ([]File, error) {
	var sets []string
	if common := path.Join("extras", name, "common"); templateSetExists(common) {
		sets = append(sets, common)
	}
	// A type-specific set (e.g. extras/dockerfile/node-web) wins over the language's (extras/dockerfile/node).
	for _, key := range []string{opts.Type, opts.Lang()} {
		if key == "" {
			continue
		}
		if set := path.Join("extras", name, key); templateSetExists(set) {
			sets = append(sets, set)
			break
		}
	}
	if len(sets) == 0 {
		return nil, fmt.Errorf("extra %q is not available for project type %q", name, opts.Type)
	}

	var files []File
	at := map[string]int{}
	for _, set := range sets {
		rendered, err := renderSet(set, opts)
		if err != nil {
			return nil, err
		}
		for _, f := range rendered {
			if i, ok := at[f.Path]; ok {
				files[i] = f
				continue
			}
			at[f.Path] = len(files)
			files = append(files, f)
		}
	}
	return files, nil
}

func templateSetExists(set string) bool {
	_, err := fs.Stat(templateFS, path.Join("templates", set))
	return err == nil
}

func renderSet(set string, opts Options) ([]File, error) {
	root := path.Join("templates", set)
	var files []File
	err := fs.WalkDir(templateFS, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, root+"/")
		raw, err := fs.ReadFile(templateFS, p)
		if err != nil {
			return err
		}

		dest := strings.NewReplacer("__name__", opts.Name, "__pkg__", opts.Pkg, "__snake__", opts.Snake, "__pascal__", opts.Pascal, "__javapath__", opts.JavaPath(), "__rock__", opts.LuaRock(), "__hspkg__", opts.HaskellPackage(), "__opampkg__", opts.OCamlPackage()).Replace(rel)
		content := raw
		if strings.HasSuffix(dest, ".tmpl") {
			dest = strings.TrimSuffix(dest, ".tmpl")
			content, err = renderTemplate(rel, raw, opts)
			if err != nil {
				return err
			}
		}

		mode := fs.FileMode(0o644)
		if strings.HasSuffix(dest, ".sh") || bytes.HasPrefix(content, []byte("#!")) {
			mode = 0o755
		}
		files = append(files, File{Path: dest, Content: content, Mode: mode, KeepExisting: keepExistingPaths[dest]})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("rendering template set %q: %w", set, err)
	}
	return files, nil
}

// templateFuncs encode free text (description, author) for the manifest that holds it, so quotes,
// backslashes and control characters stay data instead of breaking (or injecting into) the file.
var templateFuncs = template.FuncMap{
	// quote is a double-quoted string literal valid in JSON and TOML (quotes included).
	"quote": quoteString,
	// rubystr is a double-quoted Ruby string literal that does not interpolate.
	"rubystr": func(s string) string {
		q := quoteString(s)
		for _, c := range []string{"#{", "#$", "#@"} {
			q = strings.ReplaceAll(q, c, `\`+c)
		}
		return q
	},
	// luastr is a double-quoted Lua string literal valid from Lua 5.1 on: control bytes use the decimal
	// \ddd escape (always three digits, so a following digit cannot extend it).
	"luastr": luaString,
	// cabaltext is free text for a one-line Cabal field (synopsis, author): see cabalText.
	"cabaltext": cabalText,
	// opamstr is a double-quoted one-line opam string.
	"opamstr": opamString,
	// nimstr is a double-quoted one-line Nim string literal.
	"nimstr": nimString,
	// checkRules is the .forge/check.json forge check starts a project of the given type with.
	"checkRules": func(projectType string) string {
		return string(check.MarshalRules(check.DefaultRules(projectType)))
	},
	// xml escapes text for an XML element.
	"xml": func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	},
}

// quoteString returns s as a double-quoted literal using only the escapes JSON, TOML and Ruby share.
func quoteString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// cabalText makes s safe as the value of a Cabal field. Cabal fields have no escapes: a line break
// would end the field, a control character is a parse error and a leading '{' opens a layout block. So
// every run of whitespace and control characters becomes one space, invalid UTF-8 is replaced, and
// leading braces are dropped. An empty result becomes "TODO".
func cabalText(s string) string {
	s = strings.Join(strings.FieldsFunc(strings.ToValidUTF8(s, "\uFFFD"), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
	s = strings.TrimLeft(s, "{ ")
	if s == "" {
		return "TODO"
	}
	return s
}

// opamString returns s as a double-quoted opam string on one line: runs of whitespace and control
// characters become one space, invalid UTF-8 is replaced, and the quote and the backslash are escaped.
// An empty value becomes "TODO" (opam lint rejects an empty synopsis or author).
func opamString(s string) string {
	s = strings.Join(strings.FieldsFunc(strings.ToValidUTF8(s, "\uFFFD"), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
	if s == "" {
		s = "TODO"
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// nimString returns s as a double-quoted Nim string literal on one line: runs of whitespace and control
// characters become one space, invalid UTF-8 is replaced, and the quote and the backslash are escaped.
// An empty value becomes "TODO".
func nimString(s string) string { return opamString(s) }

// luaString returns s as a double-quoted Lua string literal. Lua strings are bytes, so UTF-8 text is
// kept as is; only the quote, the backslash and control bytes are escaped.
func luaString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\t':
			b.WriteString(`\t`)
		case c == '\r':
			b.WriteString(`\r`)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\%03d`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func renderTemplate(name string, src []byte, opts Options) ([]byte, error) {
	// Custom delimiters so templates can contain GitHub Actions' ${{ }} and Go braces untouched.
	t, err := template.New(name).Delims("<%", "%>").Option("missingkey=error").Funcs(templateFuncs).Parse(string(src))
	if err != nil {
		return nil, fmt.Errorf("parsing template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, opts); err != nil {
		return nil, fmt.Errorf("executing template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// Conflicts returns the paths in files that already exist under dir (KeepExisting files excepted).
// It fails on a path that Write would refuse: a non-directory parent or a symlink or junction on the
// way (see rejectSymlinksUnder), so --dry-run reports what the real run does.
func Conflicts(dir string, files []File) ([]string, error) {
	var conflicts []string
	for _, f := range files {
		_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f.Path)))
		switch {
		case err == nil && f.KeepExisting:
		case err == nil:
			conflicts = append(conflicts, f.Path)
		default:
			// Linux reports a file parent as ENOTDIR, Windows as not-exist; check the path itself
			// on both so the error is the same.
			if perr := rejectSymlinksUnder(dir, f.Path); perr != nil {
				return nil, perr
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}
	}
	return conflicts, nil
}

// linkModes marks a path segment Write must not write through. Go reports Windows junctions (and other
// name-surrogate reparse points) as ModeIrregular, not ModeSymlink. A junction is also refused without
// it, as a non-directory parent or a non-regular target; listing it here makes the refusal name the link.
const linkModes = os.ModeSymlink | os.ModeIrregular

// checkParentDirs fails when a parent segment of rel under dir exists and is neither a
// directory nor a link (see linkModes), so nothing may be written beneath it. It stops at the
// first missing or link segment; links are rejectSymlinksUnder's job.
func checkParentDirs(dir, rel string) error {
	segs := strings.Split(filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel))), "/")
	cur := dir
	for i, seg := range segs[:len(segs)-1] {
		cur = filepath.Join(cur, seg)
		info, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if info.Mode()&linkModes != 0 {
			return nil
		}
		if !info.IsDir() {
			return fmt.Errorf("%s exists and is not a directory", strings.Join(segs[:i+1], "/"))
		}
	}
	return nil
}

// rejectSymlinksUnder rejects any symlink or junction along the path segments of rel under dir,
// any parent segment that is not a directory (checkParentDirs), and anything but a regular file at rel
// itself (a directory, FIFO, socket or device).
func rejectSymlinksUnder(dir, rel string) error {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("invalid relative path %q", rel)
	}
	if err := checkParentDirs(dir, rel); err != nil {
		return err
	}
	cur := dir
	var info fs.FileInfo
	for _, seg := range strings.Split(clean, string(filepath.Separator)) {
		if seg == "" || seg == "." {
			continue
		}
		cur = filepath.Join(cur, seg)
		var err error
		info, err = os.Lstat(cur)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if info.Mode()&linkModes != 0 {
			return fmt.Errorf("refusing to write through symlink or junction %q", cur)
		}
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s exists and is not a regular file", filepath.ToSlash(clean))
	}
	return nil
}

// writeFileAtomic writes content to dir/rel via a temp file in the target directory and rename.
func writeFileAtomic(dir, rel string, content []byte, mode fs.FileMode) error {
	if err := rejectSymlinksUnder(dir, rel); err != nil {
		return err
	}
	target := filepath.Join(dir, filepath.FromSlash(rel))
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(parent, ".forge-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// Write writes files beneath dir, creating directories as needed. Existing files are
// never overwritten unless force is true. Existing KeepExisting files are skipped, also when
// force is true. Every refusal (a conflict without force, a symlink or junction on a path, a
// non-directory parent, a non-regular file at a target) happens before the first write, so a
// refused Write leaves dir untouched, with or without force. An I/O error while writing (a
// read-only or locked file, a full disk) can still leave earlier files written.
func Write(dir string, files []File, force bool) error {
	if !force {
		conflicts, err := Conflicts(dir, files)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			return &ConflictError{Paths: conflicts}
		}
	}
	// Existing KeepExisting files (also symlinks, dangling or not) are left alone, so they are neither
	// checked for symlinks nor written.
	var write []File
	for _, f := range files {
		if f.KeepExisting && exists(dir, f.Path) {
			continue
		}
		if err := rejectSymlinksUnder(dir, f.Path); err != nil {
			return err
		}
		write = append(write, f)
	}
	for _, f := range write {
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		if err := writeFileAtomic(dir, f.Path, f.Content, mode); err != nil {
			return err
		}
	}
	return nil
}

// ConflictError is returned by Write when files already exist.
type ConflictError struct{ Paths []string }

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%d file(s) already exist: %s (use --force to overwrite)", len(e.Paths), strings.Join(e.Paths, ", "))
}
