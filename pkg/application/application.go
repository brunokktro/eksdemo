package application

import (
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

type Application struct {
	cmd.Command
	cmd.Flags
	Options

	Dependencies []*resource.Resource
	Installer
	PostInstallResources []*resource.Resource

	// AddonConfigTemplate renders the configuration values of the EKS add-on of the application, for an install
	// with --addon, from the same options as the values of the chart. Nil when the add-on needs none.
	AddonConfigTemplate template.Template
}

func (a *Application) NewInstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     a.Name,
		Short:   a.Description,
		Long:    "Install " + a.Name,
		Aliases: a.Aliases,
		Hidden:  a.Hidden,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.ValidateFlags(cmd, args); err != nil {
				return err
			}
			cmd.SilenceUsage = true

			if a.Common().DryRun {
				a.SetDryRun()
			}

			if err := a.Common().waitForPreviousUninstall(); err != nil {
				return err
			}

			if err := a.PreDependencies(Install); err != nil {
				return err
			}

			if err := a.CreateDependencies(); err != nil {
				return err
			}

			if err := a.PreInstall(); err != nil {
				return err
			}

			install := a.Install
			if a.Common().Addon {
				install = func(Options) error { return a.installAddon() }
			}
			if err := install(a.Options); err != nil {
				return err
			}

			return a.PostInstall(a.Name, a.PostInstallResources)
		},
	}
	a.Flags = a.Options.AddInstallFlags(cmd, a.Flags, a.Installer.Type())

	return cmd
}

func (a *Application) NewUninstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     a.Name,
		Short:   a.Description,
		Long:    "Uninstall " + a.Name,
		Aliases: a.Aliases,
		Hidden:  a.Hidden,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.ValidateFlags(cmd, args); err != nil {
				return err
			}
			cmd.SilenceUsage = true

			if err := a.PreDependencies(Uninstall); err != nil {
				return err
			}

			if a.Options.Common().DeleteDependencies {
				if err := a.DeleteDependencies(); err != nil {
					return err
				}
			}

			// An application cannot be in the cluster both ways: the install of the chart stops when the cluster
			// has the add-on. So an add-on that is there is how the application was installed.
			asAddon, err := a.installedAsAddon()
			if err != nil {
				return err
			}
			if asAddon {
				return a.uninstallAddon()
			}

			return a.Uninstall(a.Options)
		},
	}
	a.Flags = a.Options.AddUninstallFlags(cmd, a.Flags, a.Dependencies != nil)

	return cmd
}
