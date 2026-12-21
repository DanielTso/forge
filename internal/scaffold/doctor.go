package scaffold

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
)

// ComponentStatus describes whether a compatible component is present in a project.
type ComponentStatus struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Present     bool     `json:"present"`
	Files       []string `json:"files"`
}

// DoctorReport is the result of auditing a project directory with Diagnose.
type DoctorReport struct {
	Detected   Detected          `json:"detected"`
	Type       string            `json:"type"`
	Compatible []ComponentStatus `json:"compatible"`
	Missing    []string          `json:"missing"`
	Upgrade    UpgradePlan       `json:"upgrade"`
}

// MarshalJSON serializes DoctorReport cleanly without UpgradePlan.Updated raw file bytes.
func (r DoctorReport) MarshalJSON() ([]byte, error) {
	type detectedJSON struct {
		Type               string   `json:"type"`
		Name               string   `json:"name,omitempty"`
		Module             string   `json:"module,omitempty"`
		GoVersion          string   `json:"goVersion,omitempty"`
		DotnetVersion      string   `json:"dotnetVersion,omitempty"`
		DotnetWorkspace    string   `json:"dotnetWorkspace,omitempty"`
		RubyVersion        string   `json:"rubyVersion,omitempty"`
		JavaVersion        string   `json:"javaVersion,omitempty"`
		DjangoWSGI         string   `json:"djangoWsgi,omitempty"`
		LuaRockspec        string   `json:"luaRockspec,omitempty"`
		HaskellExe         string   `json:"haskellExe,omitempty"`
		HaskellNoExe       bool     `json:"haskellNoExe,omitempty"`
		HaskellPackageDirs []string `json:"haskellPackageDirs,omitempty"`
		OCamlExe           string   `json:"ocamlExe,omitempty"`
		OCamlNoExe         bool     `json:"ocamlNoExe,omitempty"`
		NimBin             string   `json:"nimBin,omitempty"`
		NimNoBin           bool     `json:"nimNoBin,omitempty"`
		NimBinDir          string   `json:"nimBinDir,omitempty"`
		OdinSrc            string   `json:"odinSrc,omitempty"`
		OdinTests          string   `json:"odinTests,omitempty"`
		OdinNoTests        bool     `json:"odinNoTests,omitempty"`
		OdinNoMain         bool     `json:"odinNoMain,omitempty"`
		GoMain             string   `json:"goMain,omitempty"`
	}
	type actionChangeJSON struct {
		File   string `json:"file"`
		Line   int    `json:"line"`
		Action string `json:"action"`
		From   string `json:"from"`
		To     string `json:"to"`
	}
	type upgradeJSON struct {
		Changes     []actionChangeJSON `json:"changes"`
		Workflows   int                `json:"workflows"`
		Dockerfiles int                `json:"dockerfiles"`
		Suggestions []string           `json:"suggestions,omitempty"`
		Advisories  []string           `json:"advisories,omitempty"`
	}
	type reportJSON struct {
		Detected   detectedJSON      `json:"detected"`
		Type       string            `json:"type"`
		Compatible []ComponentStatus `json:"compatible"`
		Missing    []string          `json:"missing"`
		Upgrade    upgradeJSON       `json:"upgrade"`
	}

	changes := make([]actionChangeJSON, len(r.Upgrade.Changes))
	for i, c := range r.Upgrade.Changes {
		changes[i] = actionChangeJSON(c)
	}
	compatible := r.Compatible
	if compatible == nil {
		compatible = []ComponentStatus{}
	}
	missing := r.Missing
	if missing == nil {
		missing = []string{}
	}

	return json.Marshal(reportJSON{
		Detected:   detectedJSON(r.Detected),
		Type:       r.Type,
		Compatible: compatible,
		Missing:    missing,
		Upgrade: upgradeJSON{
			Changes:     changes,
			Workflows:   r.Upgrade.Workflows,
			Dockerfiles: r.Upgrade.Dockerfiles,
			Suggestions: r.Upgrade.Suggestions,
			Advisories:  r.Upgrade.Advisories,
		},
	})
}

// Diagnose audits dir for missing compatible components and outdated workflow/Dockerfile versions.
// If typeOverride is non-empty, it is validated and used instead of the detected project type.
// Diagnose is strictly read-only and never modifies files on disk.
func Diagnose(dir string, typeOverride string) (DoctorReport, error) {
	det, err := Detect(dir)
	if err != nil {
		return DoctorReport{}, err
	}

	projectType := det.Type
	if typeOverride != "" {
		if _, err := Lookup(typeOverride); err != nil {
			return DoctorReport{}, err
		}
		projectType = typeOverride
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}
	name := "app"
	switch {
	case det.Name != "" && ValidateName(det.Name) == nil:
		name = det.Name
	case ValidateName(filepath.Base(absDir)) == nil:
		name = filepath.Base(absDir)
	}

	base := Options{
		Name:               name,
		Type:               projectType,
		Module:             det.Module,
		GoVersion:          det.GoVersion,
		DotnetVersion:      det.DotnetVersion,
		DotnetWorkspace:    det.DotnetWorkspace,
		RubyVersion:        det.RubyVersion,
		JavaVersion:        det.JavaVersion,
		DjangoWSGI:         det.DjangoWSGI,
		LuaRockspec:        det.LuaRockspec,
		HaskellExe:         det.HaskellExe,
		HaskellNoExe:       det.HaskellNoExe,
		HaskellPackageDirs: det.HaskellPackageDirs,
		OCamlExe:           det.OCamlExe,
		OCamlNoExe:         det.OCamlNoExe,
		NimBin:             det.NimBin,
		NimNoBin:           det.NimNoBin,
		NimBinDir:          det.NimBinDir,
		OdinSrc:            det.OdinSrc,
		OdinTests:          det.OdinTests,
		OdinNoTests:        det.OdinNoTests,
		OdinNoMain:         det.OdinNoMain,
		GoMain:             det.GoMain,
		License:            "MIT",
	}
	opts := base
	if err := opts.Normalize(); err != nil {
		if base.Name == "app" {
			return DoctorReport{}, err
		}
		// Retry from the undecorated options: Normalize may already have derived Pkg, Snake or
		// Pascal from the rejected name, and those would be kept otherwise.
		opts = base
		opts.Name = "app"
		if err := opts.Normalize(); err != nil {
			return DoctorReport{}, err
		}
	}

	upgrade, err := PlanUpgrade(dir)
	if err != nil {
		return DoctorReport{}, err
	}

	allFiles, err := Render(opts)
	if err != nil {
		return DoctorReport{}, err
	}

	report := DoctorReport{
		Detected:   det,
		Type:       projectType,
		Compatible: []ComponentStatus{},
		Missing:    []string{},
		Upgrade:    upgrade,
	}

	// Render every applicable component first: whether ci is present depends on which workflow
	// files the other components write.
	type rendered struct {
		c     Component
		files []File
	}
	var comps []rendered
	for _, c := range Components() {
		if !c.AppliesTo(projectType) {
			continue
		}
		// A Haskell, OCaml or Nim library has nothing for a Dockerfile to run.
		if c.Name == "dockerfile" && ((opts.IsHaskell() && opts.HaskellNoExe) || (opts.IsOCaml() && opts.OCamlNoExe) || (opts.IsNim() && opts.NimNoBin)) {
			continue
		}

		var files []File
		if c.Extra != "" {
			files, err = RenderExtra(opts, c.Extra)
			if err != nil {
				return DoctorReport{}, err
			}
		} else {
			for _, f := range allFiles {
				if matchesAny(c.Patterns, f.Path) {
					files = append(files, f)
				}
			}
		}
		if len(files) > 0 {
			comps = append(comps, rendered{c, files})
		}
	}

	// Any workflow counts as CI, whatever its name, except one another component writes
	// (release.yml), which does not test anything.
	otherWorkflows := map[string]bool{}
	for _, rc := range comps {
		if rc.c.Name == "ci" {
			continue
		}
		for _, f := range rc.files {
			if path.Dir(f.Path) == ".github/workflows" {
				otherWorkflows[path.Base(f.Path)] = true
			}
		}
	}
	workflows, err := workflowFiles(dir)
	if err != nil {
		return DoctorReport{}, err
	}
	hasCI := slices.ContainsFunc(workflows, func(name string) bool { return !otherWorkflows[name] })

	for _, rc := range comps {
		c, files := rc.c, rc.files
		relPaths := make([]string, len(files))
		for i, f := range files {
			relPaths[i] = f.Path
		}
		sort.Strings(relPaths)

		present := c.Name == "ci" && hasCI
		keep := map[string]bool{}
		for _, f := range files {
			keep[f.Path] = f.KeepExisting
		}
		if !present {
			for _, rel := range relPaths {
				// A file the user may have written themselves (CLAUDE.md) does not make the component present.
				if keep[rel] {
					continue
				}
				_, statErr := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
				if statErr == nil {
					present = true
					break
				}
				if !errors.Is(statErr, fs.ErrNotExist) {
					return DoctorReport{}, statErr
				}
			}
		}
		if !present {
			existing, err := existingEquivalent(dir, c)
			if err != nil {
				return DoctorReport{}, err
			}
			present = existing != ""
		}

		report.Compatible = append(report.Compatible, ComponentStatus{
			Name:        c.Name,
			Description: c.Description,
			Present:     present,
			Files:       relPaths,
		})
		if !present {
			report.Missing = append(report.Missing, c.Name)
		}
	}

	return report, nil
}
