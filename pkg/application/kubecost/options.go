package kubecost

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

// Options are the options of the two applications that install Kubecost 3, the EKS bundle and the vendor one.
type Options struct {
	application.ApplicationOptions

	// What Kubecost reads of the AWS account: the Cost and Usage Report and the Spot data feed.
	Cloud *CloudIntegration
	// The cloud-integration.json of Kubecost, written from the flags before the install.
	CloudIntegrationJSON string
}

// NewOptions returns the options of the Kubecost release with this name, and its flags.
func NewOptions(release string) (*Options, cmd.Flags) {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "kubecost",
			ServiceAccount:               "kubecost",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "3.3.2",
				Latest:        "3.3.2",
				PreviousChart: "3.3.1",
				Previous:      "3.3.1",
			},
		},
		Cloud: NewCloudIntegration(release),
	}

	return options, options.Cloud.Flags()
}

// PreDependencies checks the flags of the cloud integration and writes the policies of its roles, before the
// roles are created.
func (o *Options) PreDependencies(action application.Action) error {
	if err := o.ApplicationOptions.PreDependencies(action); err != nil {
		return err
	}
	if action != application.Install {
		return nil
	}
	if err := o.Cloud.Prepare(&o.ApplicationOptions); err != nil {
		return err
	}

	var err error
	o.CloudIntegrationJSON, err = o.Cloud.IntegrationJSON()

	return err
}

// PreInstall stops on a cluster with no default StorageClass, where the volumes of Kubecost would stay Pending.
func (o *Options) PreInstall() error {
	return RequireDefaultStorageClass(&o.ApplicationOptions)
}
