package cmd

import (
	"github.com/brunokktro/eksdemo/pkg/resource/vscode"
	"github.com/spf13/cobra"
)

func newCmdConnect() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connect",
		Short: "Connect to resource(s)",
	}

	// Don't show flag errors for connect without a subcommand
	cmd.DisableFlagParsing = true

	cmd.AddCommand(newCmdConnectVscode())

	return cmd
}

func newCmdConnectVscode() *cobra.Command {
	localPort := 8080

	cmd := &cobra.Command{
		Use:     "vscode NAME",
		Short:   "Open a tunnel to a VS Code IDE and print the URL that signs you in",
		Long:    "Open an AWS Systems Manager port forwarding session to a VS Code IDE created with \"eksdemo create vscode\".\nA stopped IDE is started first. The tunnel stays open until you press Ctrl+C.",
		Aliases: []string{"ide"},
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true

			manager := &vscode.Manager{}
			manager.Init()

			return manager.Connect(args[0], localPort)
		},
	}

	cmd.Flags().IntVarP(&localPort, "local-port", "L", localPort, "local port of the tunnel")

	return cmd
}
