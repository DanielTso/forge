package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/DanielTso/forge/internal/check"
	"github.com/DanielTso/forge/internal/scaffold"
)

// exitFunc ends the process for --hook; tests replace it.
var exitFunc = os.Exit

// errViolations makes main exit 1 after check has already printed its report.
var errViolations = errors.New("new structure violations found")

func newCheckCmd() *cobra.Command {
	var (
		hook       bool
		base       string
		all        bool
		jsonOutput bool
	)

	cmd := &cobra.Command{
		Use:   "check [dir]",
		Short: "Report new file-size and import-rule violations",
		Long: `Inspect a project's structure against its .forge/check.json rules and report
violations that are new since a git ref. Existing debt is listed but never blocks.

By default only files changed since HEAD are checked; --all checks every file.
Exit status is 1 when there is at least one new violation.

With --hook, forge check reads a Claude Code PostToolUse event from stdin and
exits 2 with the message on stderr when the edit introduced a violation.`,
		Example: `  forge check
  forge check ./my-project --all
  forge check --base origin/main
  forge check --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if hook {
				if code := check.RunHook(cmd.InOrStdin(), cmd.ErrOrStderr()); code != 0 {
					exitFunc(code)
				}
				return nil
			}
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			out := cmd.OutOrStdout()

			rules := check.DefaultRules("")
			typeName := ""
			if det, err := scaffold.Detect(dir); err == nil {
				typeName = det.Type
				rules = check.DefaultRules(det.Type)
			}
			resolved, note, err := check.ResolveBase(dir, base)
			if err != nil {
				return err
			}
			if note != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), note)
			}
			report, err := check.CheckProject(dir, check.Options{
				Base:     resolved,
				All:      all,
				Defaults: &rules,
			})
			if err != nil {
				return err
			}
			report.Note = note

			if jsonOutput {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				if err := enc.Encode(report); err != nil {
					return err
				}
			} else {
				printCheckReport(out, report, typeName)
			}
			if len(report.New()) > 0 {
				cmd.SilenceErrors = true
				return errViolations
			}
			return nil
		},
	}

	f := cmd.Flags()
	f.BoolVar(&hook, "hook", false, "run as a Claude Code PostToolUse hook (reads the event from stdin)")
	f.StringVar(&base, "base", "", "git ref to compare against (default HEAD)")
	f.BoolVar(&all, "all", false, "check every file, not only the changed ones")
	f.BoolVar(&jsonOutput, "json", false, "output the report as JSON")
	return cmd
}

func printCheckReport(out io.Writer, report check.Report, typeName string) {
	if !report.RulesFound {
		if typeName != "" {
			fmt.Fprintf(out, "No .forge/check.json here: using the defaults for %s (forge add check turns the inspector on).\n", typeName)
		} else {
			fmt.Fprintln(out, "No .forge/check.json here: using the default rules (forge add check turns the inspector on).")
		}
	}
	newCount, existing := 0, 0
	for _, v := range report.Violations {
		if v.Existing {
			existing++
			continue
		}
		newCount++
		fmt.Fprintln(out, check.Format(v))
	}
	if existing > 0 {
		fmt.Fprintln(out, "\nExisting (not blocking):")
		for _, v := range report.Violations {
			if v.Existing {
				fmt.Fprintln(out, check.Format(v))
			}
		}
	}
	fmt.Fprintf(out, "%d new, %d existing\n", newCount, existing)
}
