package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/brunokktro/eksdemo/pkg/mcpserver"
	"github.com/brunokktro/eksdemo/pkg/version"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

func newCmdMcp(root *cobra.Command) *cobra.Command {
	var allowChanges bool

	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run eksdemo as a Model Context Protocol (MCP) server, for AI agents",
		Long: `Run eksdemo as a Model Context Protocol (MCP) server on standard input and output.

An AI agent that speaks MCP can then list the application catalog, read AWS and Kubernetes
resources, and see what an install or a cluster creation would do, with --dry-run.

By default the server changes nothing. With --allow-changes it also offers tools that
create and delete clusters and install and uninstall applications. Those run in the
background and the agent polls their status.

You do not run this command by hand: the agent starts it. 'eksdemo mcp config' prints
the configuration to paste into the agent.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true

			cacheDir, err := os.UserCacheDir()
			if err != nil {
				cacheDir = os.TempDir()
			}

			server, err := mcpserver.New(mcpserver.Options{
				Version:      version.GetVersion(),
				AllowChanges: allowChanges,
				Root:         root,
				Runner:       mcpserver.Self{},
				JobDir:       filepath.Join(cacheDir, "eksdemo", "mcp-jobs"),
			})
			if err != nil {
				return err
			}

			return server.Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
	cmd.Flags().BoolVar(&allowChanges, "allow-changes", false,
		"also offer the tools that create and delete clusters and install and uninstall applications")

	cmd.AddCommand(newCmdMcpConfig())

	return cmd
}

func newCmdMcpConfig() *cobra.Command {
	var allowChanges bool

	cmd := &cobra.Command{
		Use:   "config",
		Short: "Print the MCP server configuration to paste into an AI agent",
		Long: `Print the "mcpServers" entry that makes an AI agent start this eksdemo as an MCP server.

Most agents read it from a JSON file, for example ~/.kiro/settings/mcp.json for Kiro,
.mcp.json for Claude Code and .cursor/mcp.json for Cursor.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true

			self, err := os.Executable()
			if err != nil {
				return fmt.Errorf("failed to find the path of eksdemo: %w", err)
			}
			// Prefer the path a shell finds, when it is this same binary: a package manager keeps that path
			// across upgrades, while the path of the executable itself may name one version.
			if onPath, err := exec.LookPath("eksdemo"); err == nil {
				if a, errA := os.Stat(onPath); errA == nil {
					if b, errB := os.Stat(self); errB == nil && os.SameFile(a, b) {
						self = onPath
					}
				}
			}

			serverArgs := []string{"mcp"}
			if allowChanges {
				serverArgs = append(serverArgs, "--allow-changes")
			}

			config := map[string]any{
				"mcpServers": map[string]any{
					"eksdemo": map[string]any{"command": self, "args": serverArgs},
				},
			}

			out, err := json.MarshalIndent(config, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(out))

			return nil
		},
	}
	cmd.Flags().BoolVar(&allowChanges, "allow-changes", false,
		"configuration of a server that may create, install, uninstall and delete")

	return cmd
}
