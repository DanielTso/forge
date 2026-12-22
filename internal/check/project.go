package check

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// OpenProject opens dir as a project and loads its rules. Close it when done.
func OpenProject(dir string) (*Project, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	rules, found, err := LoadRules(root)
	if err != nil {
		root.Close()
		return nil, err
	}
	return &Project{Dir: abs, Root: root, Rules: rules, RulesFound: found, Resolver: NewResolver(root)}, nil
}

// Close releases the project's root.
func (p *Project) Close() error { return p.Root.Close() }

// Report is the result of checking a project.
type Report struct {
	Root       string `json:"root"`
	Base       string `json:"base"`
	RulesFound bool   `json:"rulesFound"`
	// Note explains a base that could not be used as given (a force-pushed
	// SHA); callers set it from ResolveBase.
	Note       string      `json:"note,omitempty"`
	Violations []Violation `json:"violations"`
}

// New returns the violations that are not existing debt.
func (r Report) New() []Violation {
	var out []Violation
	for _, v := range r.Violations {
		if !v.Existing {
			out = append(out, v)
		}
	}
	return out
}

// Options tunes CheckProject.
type Options struct {
	// Base is the git ref to compare against, taken literally: "" means no
	// baseline, so every file and violation is new. Callers pass the base
	// ResolveBase(dir, flagValue) returns: "HEAD" for an empty flag, "" only
	// when there is nothing to compare with, and an error for an unknown ref.
	Base string
	// All checks every file instead of only the changed ones.
	All bool
	// Defaults replaces the rules when the project has no .forge/check.json.
	Defaults *Rules
}

// CheckProject checks dir against its rules. Without All it reads only the
// files git reports as changed since Options.Base; with All, or when Base is
// empty or git cannot say what changed, every file git does not ignore (every
// file on disk without git). Existing debt is reported but marked, never new.
func CheckProject(dir string, opts Options) (Report, error) {
	p, err := OpenProject(dir)
	if err != nil {
		return Report{}, err
	}
	defer p.Close()
	if !p.RulesFound && opts.Defaults != nil {
		p.Rules = *opts.Defaults
		if p.Rules.MaxLines <= 0 {
			p.Rules.MaxLines = defaultMaxLines
		}
	}
	base := opts.Base
	report := Report{Root: p.Dir, Base: base, RulesFound: p.RulesFound, Violations: []Violation{}}

	var files []string
	changed, renamedFrom, ok := ChangedFiles(p.Dir, base)
	switch {
	case ok && !opts.All:
		files = changed
	default:
		// Every file git does not ignore; walk only when git cannot say,
		// so an ignored .venv or target/ never reads as new debt.
		var listed bool
		if files, listed = gitFiles(p.Dir); !listed {
			if files, err = p.walk(); err != nil {
				return Report{}, err
			}
		}
	}
	// Only a file with something to report needs its baseline: its own
	// content at base, or that of the path it was renamed from. They are all
	// read at once, as a git process per file is slow on Windows.
	type violating struct {
		rel string
		now []byte
	}
	var todo []violating
	var paths []string
	for _, rel := range files {
		if p.Rules.Ignored(rel) || !IsSource(rel) {
			continue
		}
		now, err := readRegular(p.Root, rel)
		if err != nil {
			continue // deleted, not a regular file, or over 1 MiB
		}
		if len(p.CheckFile(rel, now, nil, false)) > 0 {
			todo = append(todo, violating{rel, now})
			paths = append(paths, rel)
			if from := renamedFrom[rel]; from != "" {
				paths = append(paths, from)
			}
		}
	}
	olds := Baselines(p.Dir, base, paths)
	for _, f := range todo {
		old, found := olds[f.rel]
		if from := renamedFrom[f.rel]; !found && from != "" {
			old, found = olds[from]
		}
		report.Violations = append(report.Violations, p.CheckFile(f.rel, f.now, old, found)...)
	}
	slices.SortStableFunc(report.Violations, func(a, b Violation) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	return report, nil
}

// walk lists every file in the project that the rules do not ignore, as
// slash paths. It is the fallback when git cannot list the files.
func (p *Project) walk() ([]string, error) {
	var files []string
	err := fs.WalkDir(p.Root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil // unreadable entries are skipped, never fatal
		case d.IsDir():
			if rel == ".git" || (rel != "." && p.Rules.Ignored(rel)) {
				return fs.SkipDir
			}
		case !strings.HasPrefix(rel, ".git/"):
			files = append(files, rel)
		}
		return nil
	})
	return files, err
}
