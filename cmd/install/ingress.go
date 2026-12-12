package install

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/ingress/contour"
	"github.com/brunokktro/eksdemo/pkg/application/ingress/emissary"
	"github.com/brunokktro/eksdemo/pkg/application/ingress/nginx"
	"github.com/spf13/cobra"
)

var ingressControllers []func() *application.Application

func NewInstallIngressCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ingress",
		Short: "Ingress Controllers",
	}

	// Don't show flag errors for `install ingress` without a subcommand
	cmd.DisableFlagParsing = true

	for _, a := range ingressControllers {
		cmd.AddCommand(a().NewInstallCmd())
	}

	return cmd
}

func NewUninstallIngressCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ingress",
		Short: "Ingress Controllers",
	}

	// Don't show flag errors for `uninstall ingress` without a subcommand
	cmd.DisableFlagParsing = true

	for _, a := range ingressControllers {
		cmd.AddCommand(a().NewUninstallCmd())
	}

	return cmd
}

func init() {
	ingressControllers = []func() *application.Application{
		contour.NewApp,
		emissary.NewApp,
		nginx.NewApp,
	}
}
