package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/DanielTso/forge/internal/scaffold"
)

func newAddCmd() *cobra.Command {
	var (
		projectType string
		name        string
		module      string
		author      string
		license     string
		force       bool
		dryRun      bool
		interactive bool
	)

	cmd := &cobra.Command{
		Use:   "add [component...]",
		Short: "Add standard pieces (CI, Dockerfile, ...) to an existing project",
		Long: `Add individual components to the project in the current directory. The project
type is detected from its files (go.mod, pyproject.toml, tsconfig.json, deno.json,
bun.lock, package.json, Cargo.toml, pom.xml, gleam.toml, build.zig, mix.exs, *.csproj,
CMakeLists.txt, Gemfile, composer.json, build.gradle.kts, Package.swift, *.cabal,
cabal.project, dune-project, *.nimble, *.rockspec, .luacheckrc, *.odin files in src/ or the
project folder, *.tf, *.tofu;
package.json with src/server.js and public/index.html is node-web, with next.config.*
or a next dependency nextjs; pyproject.toml with [tool.fastapi] or a fastapi
dependency is fastapi; a Django manage.py is django) unless --type is given, so each
component is tailored to it.

Existing files are never overwritten unless --force is passed; if any would be,
nothing is written. "agents" writes AGENTS.md and a CLAUDE.md that imports it; an
existing CLAUDE.md is always kept. "release" writes a tag-triggered release workflow
(GoReleaser for go-cli, go-service and go-web; a build matrix for rust) and is refused
for other types, and also with --force where a GoReleaser config already exists under
another name (.goreleaser.yml or .config/goreleaser.y[a]ml). "demo" writes per-OS VHS reels
(docs/demo/) and a hand-started workflow that records and checks them, for go-cli and rust. forge
add never edits an existing file, so it prints what you still do by hand (a README line, .gitignore).
Run "forge add" with no arguments to list the components.`,
		Example: `  forge add ci
  forge add -i
  forge add dockerfile docs --dry-run
  forge add release
  forge add demo
  forge add license --license Apache-2.0 --author "Jane Doe"`,
		ValidArgs: scaffold.ComponentNames(),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			if interactive && len(args) > 0 {
				return errors.New("--interactive cannot be combined with component arguments")
			}
			if !interactive && len(args) == 0 {
				return printComponents(cmd)
			}

			dir, err := os.Getwd()
			if err != nil {
				return err
			}

			if interactive {
				report, err := scaffold.Diagnose(dir, projectType)
				if err != nil {
					return err
				}
				var missing []scaffold.ComponentStatus
				for _, c := range report.Compatible {
					if !c.Present {
						missing = append(missing, c)
					}
				}
				if len(missing) == 0 {
					fmt.Fprintln(out, "All compatible components are already present.")
					return nil
				}
				selected, err := promptComponents(cmd.InOrStdin(), out, missing)
				if err != nil {
					return err
				}
				if len(selected) == 0 {
					fmt.Fprintln(out, "Cancelled.")
					return nil
				}
				args = selected
			}

			// Resolve all components first so a typo doesn't leave a half-applied add.
			comps := make([]scaffold.Component, 0, len(args))
			for _, a := range args {
				c, err := scaffold.LookupComponent(a)
				if err != nil {
					return err
				}
				comps = append(comps, c)
			}

			det, err := scaffold.Detect(dir)
			if err != nil {
				return err
			}

			opts := scaffold.Options{
				Type:               firstNonEmpty(projectType, det.Type),
				Name:               firstNonEmpty(name, det.Name, filepath.Base(dir)),
				Module:             firstNonEmpty(module, det.Module),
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
				Author:             firstNonEmpty(author, gitConfig("user.name")),
				License:            license,
			}
			if err := opts.Normalize(); err != nil {
				return fmt.Errorf("%w (use --name to set the project name)", err)
			}

			var files []scaffold.File
			seen := map[string]bool{}
			for _, c := range comps {
				fs, err := scaffold.RenderComponent(opts, c)
				if err != nil {
					return err
				}
				if err := scaffold.CheckNotSetUp(dir, c); err != nil {
					return err
				}
				for _, f := range fs {
					if !seen[f.Path] {
						seen[f.Path] = true
						files = append(files, f)
					}
				}
			}

			kept := scaffold.Kept(dir, files)
			if dryRun {
				conflicts, err := scaffold.Conflicts(dir, files)
				if err != nil {
					return err
				}
				existing := map[string]bool{}
				for _, c := range conflicts {
					existing[c] = true
				}
				fmt.Fprintf(out, "Would add %s to this %s project:\n", strings.Join(args, ", "), opts.Type)
				for _, f := range files {
					note := ""
					switch {
					case slices.Contains(kept, f.Path):
						note = "  (exists: kept as is)"
					case existing[f.Path]:
						note = "  (exists: would need --force)"
					}
					fmt.Fprintf(out, "  %s%s\n", f.Path, note)
				}
				printComponentNextSteps(out, comps)
				return nil
			}

			if err := scaffold.Write(dir, files, force); err != nil {
				return err
			}
			fmt.Fprintf(out, "Added %s to this %s project:\n", strings.Join(args, ", "), opts.Type)
			printFiles(out, slices.DeleteFunc(slices.Clone(files), func(f scaffold.File) bool { return slices.Contains(kept, f.Path) }))
			for _, p := range kept {
				if note := scaffold.KeptNote(dir, p); note != "" {
					fmt.Fprintf(out, "Kept your existing %s: %s\n", p, note)
				} else {
					fmt.Fprintf(out, "Kept your existing %s (unchanged)\n", p)
				}
			}
			printComponentNextSteps(out, comps)
			return nil
		},
	}

	f := cmd.Flags()
	f.StringVarP(&projectType, "type", "t", "", "project type (default: detected from the directory)")
	f.StringVar(&name, "name", "", "project name (default: detected, else the directory name)")
	f.StringVarP(&module, "module", "m", "", "Go module path (default: read from go.mod)")
	f.StringVarP(&author, "author", "a", "", "author / copyright holder (default: git user.name)")
	f.StringVarP(&license, "license", "l", "MIT", "license for the license component")
	f.BoolVarP(&force, "force", "f", false, "overwrite files that already exist")
	f.BoolVar(&dryRun, "dry-run", false, "print what would be added without writing anything")
	f.BoolVarP(&interactive, "interactive", "i", false, "interactively choose missing components to add")
	_ = cmd.RegisterFlagCompletionFunc("type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return scaffold.TypeIDs(), cobra.ShellCompDirectiveNoFileComp
	})
	_ = cmd.RegisterFlagCompletionFunc("license", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return append(scaffold.Licenses(), "none"), cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

// printComponentNextSteps lists what the added components leave to do by hand.
func printComponentNextSteps(out io.Writer, comps []scaffold.Component) {
	steps := scaffold.NextSteps(comps)
	if len(steps) == 0 {
		return
	}
	fmt.Fprintln(out, "\nNext steps:")
	for _, s := range steps {
		fmt.Fprintf(out, "  - %s\n", s)
	}
}

func printComponents(cmd *cobra.Command) error {
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "COMPONENT\tDESCRIPTION")
	for _, c := range scaffold.Components() {
		fmt.Fprintf(w, "%s\t%s\n", c.Name, c.Description)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "\nUsage: forge add <component>...")
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
