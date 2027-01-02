package application

import (
	"errors"
	"fmt"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/spf13/cobra"
)

// Docs: https://docs.aws.amazon.com/eks/latest/userguide/eks-add-ons.html
//       https://docs.aws.amazon.com/eks/latest/APIReference/API_CreateAddon.html

// An application that EKS also has as a managed add-on can be installed as that add-on, with --addon. The
// dependencies are the same as with the chart: the IAM role is created first, and the add-on is created with
// it. What changes is who runs the software: EKS installs it, patches it and shows it in the console, and its
// settings are the configuration values of the add-on and not the values of a chart.

const addonTimeout = 15 * time.Minute

func (o *ApplicationOptions) newAddonFlags() cmd.Flags {
	return cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "addon",
				Description: fmt.Sprintf("install the EKS managed add-on %q, in the place of the chart: EKS installs and "+
					"patches it", o.EksAddonName),
			},
			Option: &o.Addon,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "addon-config",
				Description: "configuration values of the add-on, as JSON or YAML (see eksdemo get addon-versions); " +
					"only with --addon",
				Validate: func(_ *cobra.Command, _ []string) error {
					if o.AddonConfig != "" && !o.Addon {
						return fmt.Errorf("%q flag can only be used with %q flag", "addon-config", "addon")
					}
					return nil
				},
			},
			Option: &o.AddonConfig,
		},
	}
}

// addonRoleARN is the IAM role that the add-on is created with: the one of the dependency for the service
// account of the application. It is "" when the application has no such role, and with EKS Pod Identity,
// where the association of the dependency gives the role to the service account and the add-on is not told.
func (a *Application) addonRoleARN() string {
	o := a.Common()
	if o.PodIdentity {
		return ""
	}

	for _, res := range a.Dependencies {
		irsaOptions, ok := res.Options.(*irsa.IrsaOptions)
		if !ok || irsaOptions.ServiceAccount != o.ServiceAccount {
			continue
		}
		return fmt.Sprintf("arn:%s:iam::%s:role/%s", o.Partition, o.Account, irsaOptions.RoleName())
	}

	return ""
}

// addonConfig is the configuration of the add-on: what the user gave, or what the application has for it.
func (a *Application) addonConfig() (string, error) {
	o := a.Common()
	if o.AddonConfig != "" {
		return o.AddonConfig, nil
	}
	if a.AddonConfigTemplate == nil {
		return "", nil
	}

	config, err := a.AddonConfigTemplate.Render(a.Options)

	return strings.TrimSpace(config), err
}

func (a *Application) installAddon() error {
	o := a.Common()
	roleARN := a.addonRoleARN()

	config, err := a.addonConfig()
	if err != nil {
		return err
	}

	if o.DryRun {
		fmt.Printf("\nEKS Add-on Installer Dry Run:\nEKS API Call %q with request parameters:\n", "CreateAddon")
		fmt.Printf("clusterName: %q\naddonName: %q\naddonVersion: %q\n", o.ClusterName, o.EksAddonName, a.defaultAddonVersion())
		if roleARN != "" {
			fmt.Printf("serviceAccountRoleArn: %q\n", roleARN)
		}
		if config != "" {
			fmt.Printf("configurationValues: %q\n", config)
		}
		return nil
	}

	input := &eks.CreateAddonInput{
		AddonName:   awssdk.String(o.EksAddonName),
		ClusterName: awssdk.String(o.ClusterName),
		// What the add-on finds in the cluster with its own names is taken over by it.
		ResolveConflicts: types.ResolveConflictsOverwrite,
		Tags:             map[string]string{"eksdemo.io/application": a.Name},
	}
	if roleARN != "" {
		input.ServiceAccountRoleArn = awssdk.String(roleARN)
	}
	if config != "" {
		input.ConfigurationValues = awssdk.String(config)
	}

	client := aws.NewEKSClient()

	fmt.Printf("Creating the EKS add-on %q", o.EksAddonName)
	// A role created a moment ago may not be seen by EKS yet.
	for attempt := 1; ; attempt++ {
		err = client.CreateAddonWithInput(input)

		var invalid *types.InvalidParameterException
		if err == nil || attempt == 6 || !errors.As(err, &invalid) || !strings.Contains(err.Error(), "role") {
			break
		}
		time.Sleep(5 * time.Second)
	}
	if err != nil {
		fmt.Println()
		return fmt.Errorf("failed to create the EKS add-on %q: %w", o.EksAddonName, aws.FormatErrorAsMessageOnly(err))
	}

	for deadline := time.Now().Add(addonTimeout); time.Now().Before(deadline); time.Sleep(5 * time.Second) {
		fmt.Print(".")
		addon, err := client.DescribeAddon(o.ClusterName, o.EksAddonName)
		if err != nil {
			continue
		}
		switch addon.Status {
		case types.AddonStatusActive:
			fmt.Printf("done\nEKS add-on %q is active, version %s\n", o.EksAddonName, awssdk.ToString(addon.AddonVersion))
			return nil
		case types.AddonStatusCreateFailed, types.AddonStatusDegraded:
			fmt.Println()
			return fmt.Errorf("the EKS add-on %q is %s%s. Remove it with: eksdemo uninstall %s -c %s",
				o.EksAddonName, addon.Status, addonIssues(addon), a.Name, o.ClusterName)
		}
	}

	fmt.Println()
	return fmt.Errorf("the EKS add-on %q is not active after %s: look at it with `eksdemo get addon -c %s`",
		o.EksAddonName, addonTimeout, o.ClusterName)
}

// addonIssues is what EKS says is wrong with an add-on, for an error message.
func addonIssues(addon *types.Addon) string {
	if addon.Health == nil || len(addon.Health.Issues) == 0 {
		return ""
	}

	issues := make([]string, 0, len(addon.Health.Issues))
	for _, issue := range addon.Health.Issues {
		issues = append(issues, fmt.Sprintf("%s: %s", issue.Code, awssdk.ToString(issue.Message)))
	}

	return " (" + strings.Join(issues, "; ") + ")"
}

// defaultAddonVersion is the version that EKS installs for the Kubernetes version of the cluster when none is
// asked for. It is read for the dry run only, and "" when it cannot be read.
func (a *Application) defaultAddonVersion() string {
	o := a.Common()
	if o.Cluster == nil {
		return ""
	}

	infos, err := aws.NewEKSClient().DescribeAddonVersions(o.EksAddonName, awssdk.ToString(o.Cluster.Version))
	if err != nil {
		return ""
	}
	for _, info := range infos {
		for _, version := range info.AddonVersions {
			for _, compatibility := range version.Compatibilities {
				if compatibility.DefaultVersion {
					return awssdk.ToString(version.AddonVersion)
				}
			}
		}
	}

	return ""
}

// installedAsAddon reports whether the cluster has the add-on of the application.
func (a *Application) installedAsAddon() (bool, error) {
	o := a.Common()
	if o.EksAddonName == "" {
		return false, nil
	}

	addons, err := aws.NewEKSClient().ListAddons(o.ClusterName)
	if err != nil {
		return false, fmt.Errorf("failed to list the EKS add-ons of cluster %q: %w", o.ClusterName, err)
	}
	for _, addon := range addons {
		if addon == o.EksAddonName {
			return true, nil
		}
	}

	return false, nil
}

// uninstallAddon deletes the add-on and the Kubernetes objects it created, and waits until it is gone.
func (a *Application) uninstallAddon() error {
	o := a.Common()
	client := aws.NewEKSClient()

	fmt.Printf("Deleting the EKS add-on %q, and what it created in the cluster", o.EksAddonName)
	if err := client.DeleteAddon(o.ClusterName, o.EksAddonName, false); err != nil {
		fmt.Println()
		return fmt.Errorf("failed to delete the EKS add-on %q: %w", o.EksAddonName, aws.FormatErrorAsMessageOnly(err))
	}

	for deadline := time.Now().Add(addonTimeout); time.Now().Before(deadline); time.Sleep(5 * time.Second) {
		fmt.Print(".")
		addon, err := client.DescribeAddon(o.ClusterName, o.EksAddonName)

		var notFound *types.ResourceNotFoundException
		if errors.As(err, &notFound) {
			fmt.Println("done")
			return nil
		}
		if err == nil && addon.Status == types.AddonStatusDeleteFailed {
			fmt.Println()
			return fmt.Errorf("the delete of the EKS add-on %q failed%s", o.EksAddonName, addonIssues(addon))
		}
	}

	fmt.Println()
	return fmt.Errorf("the EKS add-on %q is still there after %s", o.EksAddonName, addonTimeout)
}
