package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/DanielTso/forge/internal/scaffold"
)

func newUpgradeCmd() *cobra.Command {
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Update an existing project's GitHub Actions, safe tool versions, and Dockerfile base images",
		Long: `Update the GitHub Actions pinned in .github/workflows/ and base images in Dockerfile
to the versions forge's templates use today (for example actions/checkout@v4 -> @v7 or
golang:1.22 -> golang:1.27).

Only the version on each "uses:" or "FROM" line changes; the rest of every file stays as
you wrote it. Pins that are already as new or newer, commit SHAs, branches, image digests
(@sha256:...), and :latest tags are never touched. Compatible tool and base image updates
(such as Go, Deno, Bun, or Gleam within the same major version) are applied automatically;
others (Node, Python, Java, Zig, Erlang/OTP) are reported as advisories since moving to
them can need code changes. It also points out missing pieces you can add with
"forge add" (such as Dependabot, which keeps these versions current from then on).`,
		Example: `  forge upgrade --dry-run   # show what would change
  forge upgrade`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			dir, err := os.Getwd()
			if err != nil {
				return err
			}
			plan, err := scaffold.PlanUpgrade(dir)
			if err != nil {
				return err
			}

			switch {
			case plan.Workflows == 0 && plan.Dockerfiles == 0:
				fmt.Fprintln(out, "No GitHub Actions workflows or Dockerfile found.")
			case len(plan.Changes) == 0:
				fmt.Fprintf(out, "Everything in %d file(s) is up to date.\n", plan.Workflows+plan.Dockerfiles)
			default:
				verb := "Updated"
				if dryRun {
					verb = "Would update"
				}
				fmt.Fprintf(out, "%s %d version(s):\n", verb, len(plan.Changes))
				for _, c := range plan.Changes {
					fmt.Fprintf(out, "  %s:%d  %s  %s -> %s\n", c.File, c.Line, c.Action, c.From, c.To)
				}
				if !dryRun {
					if err := scaffold.ApplyUpgrade(dir, plan); err != nil {
						return err
					}
				}
			}

			if len(plan.Advisories) > 0 {
				fmt.Fprintln(out, "\nNewer versions available (not changed):")
				for _, a := range plan.Advisories {
					fmt.Fprintf(out, "  %s\n", a)
				}
			}
			if len(plan.Suggestions) > 0 {
				fmt.Fprintf(out, "\nSuggested: forge add %s\n", strings.Join(plan.Suggestions, " "))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without writing anything")
	return cmd
}
