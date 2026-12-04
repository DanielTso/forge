package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/DanielTso/forge/internal/scaffold"
)

func newDoctorCmd() *cobra.Command {
	var (
		projectType string
		jsonOutput  bool
	)

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Audit the current project for missing components and outdated versions",
		Long: `Inspect the project in the current directory and report its detected type,
missing forge components that can be added with "forge add", and outdated GitHub Actions,
tool versions, or Dockerfile base images that can be updated with "forge upgrade".

This command is read-only and never modifies any files.`,
		Example: `  forge doctor
  forge doctor --type go-service
  forge doctor --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			dir, err := os.Getwd()
			if err != nil {
				return err
			}

			report, err := scaffold.Diagnose(dir, projectType)
			if err != nil {
				return err
			}

			if jsonOutput {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(report)
			}

			printDoctorReport(out, report)
			return nil
		},
	}

	f := cmd.Flags()
	f.StringVarP(&projectType, "type", "t", "", "override the detected project type")
	f.BoolVar(&jsonOutput, "json", false, "output the audit report as JSON")
	_ = cmd.RegisterFlagCompletionFunc("type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return scaffold.TypeIDs(), cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func printDoctorReport(out io.Writer, report scaffold.DoctorReport) {
	if report.Type != report.Detected.Type {
		fmt.Fprintf(out, "Project type: %s (detected: %s)\n", report.Type, report.Detected.Type)
	} else {
		fmt.Fprintf(out, "Project type: %s\n", report.Type)
	}
	if report.Detected.Name != "" {
		fmt.Fprintf(out, "Name:         %s\n", report.Detected.Name)
	}
	if report.Detected.Module != "" {
		fmt.Fprintf(out, "Module:       %s\n", report.Detected.Module)
	}
	if report.Detected.GoVersion != "" {
		fmt.Fprintf(out, "Go version:   %s\n", report.Detected.GoVersion)
	}

	total := len(report.Compatible)
	present := total - len(report.Missing)
	if len(report.Missing) == 0 {
		fmt.Fprintf(out, "\nAll %d compatible components are present.\n", total)
	} else {
		fmt.Fprintf(out, "\nComponents (%d/%d present):\n", present, total)
		fmt.Fprintf(out, "  Missing: %s\n", strings.Join(report.Missing, ", "))
		fmt.Fprintf(out, "  Run:     forge add %s\n", strings.Join(report.Missing, " "))
	}

	if len(report.Upgrade.Changes) > 0 {
		fmt.Fprintf(out, "\nOutdated versions (%d):\n", len(report.Upgrade.Changes))
		for _, c := range report.Upgrade.Changes {
			fmt.Fprintf(out, "  %s:%d  %s  %s -> %s\n", c.File, c.Line, c.Action, c.From, c.To)
		}
		fmt.Fprintln(out, "  Run:     forge upgrade")
	}
	if len(report.Upgrade.Advisories) > 0 {
		fmt.Fprintln(out, "\nAdvisories (update by hand):")
		for _, a := range report.Upgrade.Advisories {
			fmt.Fprintf(out, "  %s\n", a)
		}
	}
	if len(report.Upgrade.Changes) == 0 && len(report.Upgrade.Advisories) == 0 && report.Upgrade.Workflows+report.Upgrade.Dockerfiles > 0 {
		fmt.Fprintln(out, "\nAll workflow actions, tool versions, and Dockerfile base images are up to date.")
	}
}
