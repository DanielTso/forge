package cmd

import (
	"github.com/spf13/cobra"

	"github.com/DanielTso/forge/internal/mcp"
)

func newMCPCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run forge as an MCP (Model Context Protocol) stdio server",
		Long: `Run forge as a Model Context Protocol (MCP) server over stdin/stdout using
newline-delimited JSON-RPC 2.0 messages. Exposes forge's scaffolding,
component addition, diagnostics, and upgrade operations as MCP tools.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return mcp.NewServer(versionString()).Serve(cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
}
