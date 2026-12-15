// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/mcp"

	"github.com/githugt/flowi/cli/internal/buildinfo"
)

const mcpInstructions = "Flowi tools for an API collection: flowi_validate checks it, flowi_impact says what a request change would break, " +
	"flowi_send and flowi_run_flow call the API for real, flowi_drift compares live responses with the stored schemas. " +
	"Secrets are masked in every result. Files of the collection are not changed unless the server was started with --allow-writes."

func newMCPCommand(i do.Injector) *cobra.Command {
	var allowWrites bool
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run an MCP server on standard input and output (send, run, validate, impact, drift)",
		Long: "Serve Flowi's tools to an MCP client (an AI assistant or editor) over standard input and output, using the Model Context\n" +
			"Protocol: JSON-RPC 2.0, one message per line. Register it in the client as the command `flowi mcp`.\n\n" +
			"Tools: flowi_send, flowi_run_flow, flowi_validate, flowi_impact and flowi_drift. They call the same library as the\n" +
			"other commands, with the workspace and settings you would get from the command line. Secrets are masked in every\n" +
			"result. By default nothing in the collection's files is changed: --allow-writes lets a send keep its response and\n" +
			"learn schemas, and a drift check accept the drift as the new baseline. Sending and running still call the API.\n\n" +
			"Standard output carries protocol messages only; logs go to standard error. A vault that needs a passphrase cannot ask\n" +
			"for it here: set FLOWI_VAULT_KEY or use the OS keychain.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			tools := s.Workspace.Serving().MCPTools(flowi.MCPOptions{AllowWrites: allowWrites, Environ: do.MustInvoke[Env](i).Environ})
			srv, err := mcp.New(mcp.Info{Name: "flowi", Version: buildinfo.Version(), Instructions: mcpInstructions}, tools)
			if err != nil {
				return err
			}
			return srv.Serve(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&allowWrites, "allow-writes", false, "let tools change the collection's files (save responses, learn schemas, accept drift)")
	return cmd
}
