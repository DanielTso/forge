// Package check inspects a project's structure: file sizes and import rules.
package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// RulesPath is the project-relative location of the rules file.
const RulesPath = ".forge/check.json"

// maxRulesSize caps how much of the rules file is read.
const maxRulesSize = 1 << 20

// defaultMaxLines is the file-size limit used when the rules leave it unset.
const defaultMaxLines = 1000

// DefaultIgnore lists the paths every project skips by default: dependency
// and build folders that toolchains fill (also skipped through .gitignore
// when git can list the files) and generated code.
var DefaultIgnore = []string{
	"**/node_modules/**", "**/vendor/**", "**/dist/**", "**/build/**", "**/.next/**",
	"**/.venv/**", "**/venv/**", "**/target/**", "**/deps/**", "**/_build/**", "**/.build/**",
	"**/Pods/**", "**/.expo/**", "**/coverage/**", "**/dist-newstyle/**", "**/.zig-cache/**", "**/zig-cache/**",
	"**/*.min.js", "**/*.generated.*", "**/*_gen.go", "**/*.pb.go",
}

// Rules is the content of .forge/check.json.
type Rules struct {
	// MaxLines is the largest line count a source file may have.
	MaxLines int `json:"maxLines"`
	// Features are glob patterns for directories that are feature modules.
	Features []string `json:"features,omitempty"`
	// Forbid lists imports that must not cross from one path to another.
	Forbid []Forbid `json:"forbid,omitempty"`
	// Ignore lists glob patterns for paths that are not checked.
	Ignore []string `json:"ignore,omitempty"`
}

// Forbid is one import rule: files matching From must not import files matching To.
type Forbid struct {
	From string `json:"from"`
	To   string `json:"to"`
	Why  string `json:"why,omitempty"`
}

// DefaultRules returns the rules for a project of the given forge type.
func DefaultRules(projectType string) Rules {
	r := Rules{MaxLines: defaultMaxLines, Ignore: slices.Clone(DefaultIgnore)}
	switch {
	case slices.Contains([]string{"node", "typescript", "nextjs", "node-web", "bun", "deno"}, projectType):
		r.Features = []string{"src/modules/*", "src/features/*"}
	case strings.HasPrefix(projectType, "go-"):
		r.Features = []string{"internal/*"}
	}
	return r
}

// MarshalRules encodes r as indented JSON with a trailing newline.
func MarshalRules(r Rules) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	// Rules holds only strings and ints, so encoding cannot fail.
	_ = enc.Encode(r)
	return buf.Bytes()
}

// LoadRules reads .forge/check.json from root. A missing file yields
// DefaultRules("") and found == false.
func LoadRules(root *os.Root) (r Rules, found bool, err error) {
	data, err := readRulesFile(root)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultRules(""), false, nil
	}
	if err != nil {
		return Rules{}, false, fmt.Errorf("%s: %w", RulesPath, err)
	}
	// A top-level "$schema" (for editors) is read and dropped; any other
	// unknown key is an error, so a misspelt rule never passes silently.
	var file struct {
		Schema string `json:"$schema"`
		Rules
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return Rules{}, false, fmt.Errorf("%s: %w", RulesPath, err)
	}
	r = file.Rules
	if r.MaxLines <= 0 {
		r.MaxLines = defaultMaxLines
	}
	r.Ignore = withDefaultIgnore(r.Ignore)
	return r, true, nil
}

// readRulesFile reads the rules file if it is a regular file of at most maxRulesSize bytes.
func readRulesFile(root *os.Root) ([]byte, error) { return readRegular(root, RulesPath) }

// isRegular reports whether rel under root is a regular file (not a symlink, directory or device).
func isRegular(root *os.Root, rel string) bool {
	info, err := root.Lstat(rel)
	return err == nil && info.Mode().IsRegular()
}

// readRegular reads rel under root if it is a regular file of at most maxRulesSize bytes.
func readRegular(root *os.Root, rel string) ([]byte, error) {
	info, err := root.Lstat(rel)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush
	data, err := io.ReadAll(io.LimitReader(f, maxRulesSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxRulesSize {
		return nil, fmt.Errorf("larger than %d bytes", maxRulesSize)
	}
	return data, nil
}

// withDefaultIgnore returns DefaultIgnore followed by the entries of own that
// it does not already hold, so a rules file adds to the defaults.
func withDefaultIgnore(own []string) []string {
	out := slices.Clone(DefaultIgnore)
	for _, p := range own {
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}
