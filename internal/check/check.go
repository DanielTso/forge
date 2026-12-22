package check

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
)

// Violation is one broken rule in one file.
type Violation struct {
	Rule     string `json:"rule"` // "size", "front-door" or "forbid"
	File     string `json:"file"`
	Line     int    `json:"line,omitempty"`
	Text     string `json:"text,omitempty"`
	Target   string `json:"target,omitempty"`
	Problem  string `json:"problem"`
	Fix      string `json:"fix"`
	Why      string `json:"why"`
	Existing bool   `json:"existing"`
}

// Project is an opened project: its root, rules and import resolver.
type Project struct {
	Dir        string
	Root       *os.Root
	Rules      Rules
	RulesFound bool
	Resolver   *Resolver
}

// sourceExts are the extensions the size rule reads: the three import
// languages plus the other common source and markup languages.
var sourceExts = map[string]bool{}

func init() {
	for _, e := range strings.Fields(`.ts .tsx .js .jsx .mjs .cjs .mts .cts .go .py
		.rs .java .kt .kts .cs .cpp .cc .cxx .hpp .h .c .swift .rb .php .ex .exs .gleam .zig .hs .ml .mli
		.lua .nim .odin .tf .sh .bash .vue .svelte .css .scss .html .templ .sql`) {
		sourceExts[e] = true
	}
}

// IsSource reports whether the size rule applies to rel.
func IsSource(rel string) bool { return sourceExts[strings.ToLower(path.Ext(rel))] }

// Ignored reports whether rel matches one of the rules' ignore patterns.
func (r Rules) Ignored(rel string) bool {
	return slices.ContainsFunc(r.Ignore, func(p string) bool { return Match(p, rel) })
}

// lines counts the lines of b: each "\n", plus one for a final unterminated line.
func lines(b []byte) int {
	n := 0
	for _, c := range b {
		if c == '\n' {
			n++
		}
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	return n
}

// CheckFile returns every violation in now, each marked Existing when the
// base content (found == baseFound) already had it, so only new debt blocks.
func (p *Project) CheckFile(rel string, now, base []byte, baseFound bool) []Violation {
	if p.Rules.Ignored(rel) || !IsSource(rel) || len(now) > maxRulesSize {
		return nil
	}
	var out []Violation
	if v, ok := p.sizeViolation(rel, now, base, baseFound); ok {
		out = append(out, v)
	}
	return append(out, p.importViolations(rel, now, base, baseFound)...)
}

// sizeViolation applies the 1k-line rule as a ratchet: a file already over the
// limit is Existing unless this change makes it longer.
//
// The size rule follows pstack's thermo-nuclear code-quality rubric (MIT,
// Lauren Tan / Michael Denyer), which treats a file past 1k lines as a smell.
func (p *Project) sizeViolation(rel string, now, base []byte, baseFound bool) (Violation, bool) {
	n, limit := lines(now), p.Rules.MaxLines
	if n <= limit {
		return Violation{}, false
	}
	return Violation{
		Rule:     "size",
		File:     rel,
		Problem:  fmt.Sprintf("has %d lines, over the %d-line limit", n, limit),
		Fix:      fmt.Sprintf("split %s before adding more: move a self-contained part (a component, a group of helpers) into its own file next to it", rel),
		Why:      fmt.Sprintf("files past %d lines are hard to read and review (pstack's 1k-line rule)", limit),
		Existing: baseFound && n <= lines(base),
	}, true
}

// importViolations finds the front-door and forbid violations among rel's imports.
func (p *Project) importViolations(rel string, now, base []byte, baseFound bool) []Violation {
	lang := LangOf(rel)
	if lang == "" || (len(p.Rules.Features) == 0 && len(p.Rules.Forbid) == 0) {
		return nil
	}
	cur := p.importChecks(rel, lang, now)
	if len(cur) == 0 {
		return nil
	}
	old := map[[2]string]bool{}
	if baseFound {
		for _, v := range p.importChecks(rel, lang, base) {
			old[[2]string{v.Rule, v.Target}] = true
		}
	}
	for i := range cur {
		cur[i].Existing = old[[2]string{cur[i].Rule, cur[i].Target}]
	}
	return cur
}

// importChecks evaluates every import of src against the rules.
func (p *Project) importChecks(rel, lang string, src []byte) []Violation {
	var out []Violation
	seen := map[[2]string]bool{} // (rule, target): report an import once, at its first line
	add := func(v Violation) {
		if k := [2]string{v.Rule, v.Target}; !seen[k] {
			seen[k] = true
			out = append(out, v)
		}
	}
	for _, imp := range ParseImports(lang, src) {
		target, ok := p.Resolver.Resolve(rel, imp.Spec)
		if !ok {
			continue
		}
		at := Violation{File: rel, Line: imp.Line, Text: imp.Text, Target: target}
		if v, bad := p.frontDoor(at, lang, imp.Spec); bad {
			add(v)
		}
		for _, f := range p.Rules.Forbid {
			if Match(f.From, rel) && Match(f.To, target) {
				v := at
				v.Rule = "forbid"
				v.Problem = "has an import that is not allowed"
				v.Fix = fmt.Sprintf("remove this import; if %s needs it, move the shared part somewhere both may import", rel)
				v.Why = f.Why
				if v.Why == "" {
					v.Why = "this import is forbidden by " + RulesPath
				}
				add(v)
			}
		}
	}
	return out
}

// featureDir returns the feature folder that holds target, if any: the first
// ancestor directory matching a Features glob (target itself counts for a Go
// package directory).
func (p *Project) featureDir(target, lang string) (string, bool) {
	parts := strings.Split(target, "/")
	end := len(parts) - 1
	if lang == "go" {
		end = len(parts)
	}
	for i := 1; i <= end; i++ {
		dir := strings.Join(parts[:i], "/")
		if slices.ContainsFunc(p.Rules.Features, func(g string) bool { return Match(g, dir) }) {
			return dir, true
		}
	}
	return "", false
}

// TestFilePatterns match the test files the front-door rule leaves alone: a
// unit test reaches into the internals of the feature it tests, wherever it
// lives (next to the code, in __tests__, or in a top-level tests/ folder).
// Forbid rules and the size rule still apply to them.
var TestFilePatterns = []string{
	"**/*.test.*", "**/*.spec.*", "**/__tests__/**", "**/tests/**", "**/test/**",
	"**/*_test.go", "**/test_*.py", "**/*_test.py",
}

// IsTestFile reports whether rel matches one of TestFilePatterns.
func IsTestFile(rel string) bool {
	return slices.ContainsFunc(TestFilePatterns, func(p string) bool { return Match(p, rel) })
}

// frontDoor flags an import that reaches past a feature folder's front door.
// Test files may reach in (see TestFilePatterns).
func (p *Project) frontDoor(at Violation, lang, spec string) (Violation, bool) {
	if IsTestFile(at.File) {
		return Violation{}, false
	}
	dir, ok := p.featureDir(at.Target, lang)
	if !ok || strings.HasPrefix(at.File, dir+"/") || isFrontDoor(at.Target, dir) {
		return Violation{}, false
	}
	at.Rule = "front-door"
	at.Problem = "imports another feature's internals"
	at.Fix = p.frontDoorFix(dir, lang, spec)
	at.Why = "features talk through a front door, so one can change inside without breaking the others"
	return at, true
}

// isFrontDoor reports whether target is the folder itself or its index file.
func isFrontDoor(target, dir string) bool {
	if target == dir || target == dir+"/__init__.py" {
		return true
	}
	rest, ok := strings.CutPrefix(target, dir+"/index.")
	return ok && slices.Contains([]string{"ts", "tsx", "js", "jsx", "mjs"}, rest)
}

// frontDoorFix words the fix, spelling the front door the way the import was
// written (the spec cut right after the feature folder) when that resolves to it.
func (p *Project) frontDoorFix(dir, lang, spec string) string {
	switch lang {
	case "go":
		return fmt.Sprintf("move what you need into package %s", dir)
	case "python":
		return fmt.Sprintf(`import from "%s" and export what you need from %s/__init__.py`, spelled(dir, spec, "."), dir)
	}
	return fmt.Sprintf(`import from "%s" and export what you need from %s/index.ts`, spelled(dir, spec, "/"), dir)
}

// spelled cuts spec right after the feature folder's own name, so the fix
// reads the way the import was written (an alias stays an alias). The cut is
// used even when the folder has no index file yet, which is the usual case
// when someone reaches inside. It falls back to the project path only when
// the folder's name is not in the spec (a Go-style or unusual specifier).
func spelled(dir, spec, sep string) string {
	name := path.Base(dir)
	for i := 0; i+len(name) <= len(spec); i++ {
		if spec[i:i+len(name)] != name || (i > 0 && !strings.HasSuffix(spec[:i], sep)) {
			continue
		}
		end := i + len(name)
		if end < len(spec) && !strings.HasPrefix(spec[end:], sep) {
			continue
		}
		return spec[:end]
	}
	return dir
}
