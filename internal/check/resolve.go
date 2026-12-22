package check

import (
	"encoding/json"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Resolver turns an import specifier into a project-relative file or Go
// package directory. It reads tsconfig.json and go.mod lazily, once.
// Anything it cannot place inside the project resolves to ok == false.
type Resolver struct {
	root *os.Root

	tsOnce sync.Once
	ts     tsAliases

	goOnce sync.Once
	goMod  string

	// regular caches isRegular: checking a project resolves the same
	// candidates from many files, and each Lstat is slow on Windows.
	mu      sync.Mutex
	regular map[string]bool
}

// isRegular is isRegular(r.root, p), asked of the disk once per path.
func (r *Resolver) isRegular(p string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	ok, seen := r.regular[p]
	if !seen {
		if r.regular == nil {
			r.regular = map[string]bool{}
		}
		ok = isRegular(r.root, p)
		r.regular[p] = ok
	}
	return ok
}

// NewResolver returns a Resolver for the project at root.
func NewResolver(root *os.Root) *Resolver { return &Resolver{root: root} }

// Resolve maps spec, as written in the file fromRel, to a root-relative slash
// path: an existing file, or a directory for a Go package import.
func (r *Resolver) Resolve(fromRel, spec string) (string, bool) {
	from, ok := cleanRel(fromRel)
	if !ok || spec == "" || strings.ContainsAny(spec, "\\\x00") {
		return "", false
	}
	switch LangOf(from) {
	case "js":
		return r.resolveJS(from, spec)
	case "go":
		return r.resolveGo(spec)
	case "python":
		return r.resolvePython(from, spec)
	}
	return "", false
}

// cleanRel normalizes p to a clean root-relative path, refusing paths that leave the root.
func cleanRel(p string) (string, bool) {
	if strings.ContainsAny(p, "\\\x00") || path.IsAbs(p) {
		return "", false
	}
	p = path.Clean(p)
	if p == ".." || strings.HasPrefix(p, "../") || strings.Contains(p, ":") {
		return "", false
	}
	return p, true
}

// ---- JS / TS ----

var (
	jsExts      = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}
	jsIndexExts = []string{".ts", ".tsx", ".js", ".jsx", ".mjs"}
	// TypeScript lets "./x.js" name x.ts.
	jsSwap = map[string][]string{
		".js": {".ts", ".tsx"}, ".jsx": {".tsx"}, ".mjs": {".mts"}, ".cjs": {".cts"},
	}
)

func (r *Resolver) resolveJS(from, spec string) (string, bool) {
	if strings.HasPrefix(spec, "/") {
		return "", false // absolute path: never project-relative
	}
	if strings.ContainsAny(spec, "?#") {
		return "", false // bundler query or fragment: not a plain file reference
	}
	if spec == "." || spec == ".." || strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") {
		p, ok := cleanRel(path.Join(path.Dir(from), spec))
		if !ok {
			return "", false
		}
		return r.jsCandidate(p)
	}
	r.tsOnce.Do(func() { r.ts = loadTSAliases(r.root) })
	for _, p := range r.ts.candidates(spec) {
		if p, ok := cleanRel(p); ok {
			if got, ok := r.jsCandidate(p); ok {
				return got, true
			}
		}
	}
	return "", false
}

// jsCandidate tries P, P with each extension, then P/index.*.
func (r *Resolver) jsCandidate(p string) (string, bool) {
	if r.isRegular(p) {
		return p, true
	}
	ext := path.Ext(p)
	for _, e := range jsSwap[ext] {
		if q := strings.TrimSuffix(p, ext) + e; r.isRegular(q) {
			return q, true
		}
	}
	for _, e := range jsExts {
		if r.isRegular(p + e) {
			return p + e, true
		}
	}
	for _, e := range jsIndexExts {
		if q := path.Join(p, "index"+e); r.isRegular(q) {
			return q, true
		}
	}
	return "", false
}

type tsAliases struct {
	baseURL string // root-relative; "" when unset
	hasBase bool
	pathsAt string // directory the paths targets are relative to
	paths   map[string][]string
}

type tsConfig struct {
	Extends         json.RawMessage `json:"extends"`
	CompilerOptions struct {
		BaseURL *string             `json:"baseUrl"`
		Paths   map[string][]string `json:"paths"`
	} `json:"compilerOptions"`
}

const maxExtends = 5

// loadTSAliases reads tsconfig.json, following relative "extends" up to
// maxExtends levels. A child's baseUrl and paths replace the parent's.
func loadTSAliases(root *os.Root) tsAliases {
	var a tsAliases
	var pathsCfgDir string
	cfgPath := "tsconfig.json"
	seen := map[string]bool{}
	for level := 0; level <= maxExtends && cfgPath != "" && !seen[cfgPath]; level++ {
		seen[cfgPath] = true
		data, err := readRegular(root, cfgPath)
		if err != nil {
			break
		}
		var c tsConfig
		if json.Unmarshal(stripJSONC(data), &c) != nil {
			if level == 0 {
				return tsAliases{}
			}
			break
		}
		dir := path.Dir(cfgPath)
		if !a.hasBase && c.CompilerOptions.BaseURL != nil {
			if b, ok := cleanRel(path.Join(dir, *c.CompilerOptions.BaseURL)); ok {
				a.baseURL, a.hasBase = b, true
			}
		}
		if a.paths == nil && c.CompilerOptions.Paths != nil {
			a.paths, pathsCfgDir = c.CompilerOptions.Paths, dir
		}
		cfgPath = ""
		var ext string
		if json.Unmarshal(c.Extends, &ext) == nil && (strings.HasPrefix(ext, "./") || strings.HasPrefix(ext, "../")) {
			if !strings.HasSuffix(ext, ".json") {
				ext += ".json"
			}
			if p, ok := cleanRel(path.Join(dir, ext)); ok {
				cfgPath = p
			}
		}
	}
	a.pathsAt = pathsCfgDir
	if a.hasBase {
		a.pathsAt = a.baseURL
	}
	return a
}

// candidates lists root-relative paths that spec may name, in priority order.
func (a tsAliases) candidates(spec string) []string {
	var out []string
	// Longest matching prefix wins, as in TypeScript.
	type match struct {
		pat    string
		prefix int
		star   string
	}
	var ms []match
	for pat := range a.paths {
		if i := strings.IndexByte(pat, '*'); i >= 0 {
			pre, suf := pat[:i], pat[i+1:]
			if len(spec) >= len(pre)+len(suf) && strings.HasPrefix(spec, pre) && strings.HasSuffix(spec, suf) {
				ms = append(ms, match{pat, len(pre), spec[len(pre) : len(spec)-len(suf)]})
			}
		} else if pat == spec {
			ms = append(ms, match{pat, len(pat) + 1, ""})
		}
	}
	sort.Slice(ms, func(i, j int) bool {
		if ms[i].prefix != ms[j].prefix {
			return ms[i].prefix > ms[j].prefix
		}
		return ms[i].pat < ms[j].pat
	})
	for _, m := range ms {
		for _, t := range a.paths[m.pat] {
			if strings.HasPrefix(t, "/") || (len(t) > 1 && t[1] == ':') {
				continue // absolute target: outside the project's control
			}
			out = append(out, path.Join(a.pathsAt, strings.Replace(t, "*", m.star, 1)))
		}
		break
	}
	if len(out) == 0 && a.hasBase {
		out = append(out, path.Join(a.baseURL, spec))
	}
	return out
}

// ---- Go ----

var goModule = regexp.MustCompile(`(?m)^\s*module\s+("[^"\n]+"|[^\s/][^\s]*)`)

func (r *Resolver) resolveGo(spec string) (string, bool) {
	r.goOnce.Do(func() {
		data, err := readRegular(r.root, "go.mod")
		if err != nil {
			return
		}
		if m := goModule.FindSubmatch(data); m != nil {
			r.goMod = strings.Trim(string(m[1]), `"`)
		}
	})
	if r.goMod == "" || !strings.HasPrefix(spec, r.goMod+"/") {
		return "", false
	}
	dir, ok := cleanRel(strings.TrimPrefix(spec, r.goMod+"/"))
	if !ok || dir == "." {
		return "", false
	}
	if info, err := r.root.Lstat(dir); err != nil || !info.IsDir() {
		return "", false
	}
	return dir, true
}

// ---- Python ----

var pyIdent = regexp.MustCompile(`^[A-Za-z_]\w*$`)

var pythonRoots = []string{".", "src"}

func (r *Resolver) resolvePython(from, spec string) (string, bool) {
	dots := len(spec) - len(strings.TrimLeft(spec, "."))
	name := spec[dots:]
	var parts []string
	if name != "" {
		parts = strings.Split(name, ".")
		for _, p := range parts {
			if !pyIdent.MatchString(p) {
				return "", false
			}
		}
	}
	if dots == 0 {
		if len(parts) == 0 {
			return "", false
		}
		for _, root := range pythonRoots {
			if p, ok := r.pyModule(path.Join(root, path.Join(parts...))); ok {
				return p, true
			}
		}
		return "", false
	}
	dir := path.Dir(from)
	for i := 1; i < dots; i++ {
		if dir == "." {
			return "", false // above the project root
		}
		dir = path.Dir(dir)
	}
	if len(parts) == 0 {
		if p := path.Join(dir, "__init__.py"); r.isRegular(p) {
			return p, true
		}
		return "", false
	}
	return r.pyModule(path.Join(dir, path.Join(parts...)))
}

// pyModule resolves base to base/__init__.py or base.py; a package wins, as in Python.
func (r *Resolver) pyModule(base string) (string, bool) {
	for _, p := range []string{path.Join(base, "__init__.py"), base + ".py"} {
		if r.isRegular(p) {
			return p, true
		}
	}
	return "", false
}
