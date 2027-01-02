package application

import (
	"fmt"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/spf13/cobra"
)

type Options interface {
	AddInstallFlags(*cobra.Command, cmd.Flags, InstallerType) cmd.Flags
	AddUninstallFlags(*cobra.Command, cmd.Flags, bool) cmd.Flags
	AssignCommonResourceOptions(*resource.Resource)
	Common() *ApplicationOptions
	KubeContext() string
	PreDependencies(Action) error
	PreInstall() error
	PostInstall(string, []*resource.Resource) error
}

type ApplicationOptions struct {
	ChartVersion string
	Version      string

	DefaultVersion
	IngressOptions

	DeleteDependencies           bool
	DisableNamespaceFlag         bool
	DisableServiceAccountFlag    bool
	DisableVersionFlag           bool
	ExposeIngressAndLoadBalancer bool
	ExposeIngressOnly            bool
	LockVersionFlag              bool
	// PodIdentitySupported gives the install the --pod-identity flag. It is set for an application that was
	// run with EKS Pod Identity on a real cluster, and not before: see docs/pod-identity.md.
	PodIdentitySupported bool
	// PodIdentity is the --pod-identity flag: the IAM roles of the application are of EKS Pod Identity.
	PodIdentity bool
	SetValues   []string
	UsePrevious bool

	// EksAddonName is the name of the EKS managed add-on that provides the same software as this application.
	// When the cluster already runs that add-on, the install stops before it creates anything.
	EksAddonName string
	// Addon is the --addon flag: install the EKS managed add-on of EksAddonName, and not the chart.
	Addon bool
	// AddonConfig is the --addon-config flag: the configuration values of the add-on.
	AddonConfig string

	// BuiltIntoAutoMode is set on an application whose job EKS Auto Mode does as part of the cluster. It says what
	// to use instead, and it is shown when the install stops on an Auto Mode cluster.
	BuiltIntoAutoMode string

	Account        string
	ClusterName    string
	DryRun         bool
	Namespace      string
	Partition      string
	Region         string
	ServiceAccount string
	Cluster        *types.Cluster
	kubeContext    string
}

type Action string

const Install Action = "install"
const Uninstall Action = "uninstall"

func (o *ApplicationOptions) AddInstallFlags(cobraCmd *cobra.Command, flags cmd.Flags, it InstallerType) cmd.Flags {
	// Cluster flag has to be ordered before Version flag as it depends on the EKS cluster version
	flags = append(cmd.Flags{o.NewClusterFlag(Install), o.NewDryRunFlag()}, flags...)

	if !o.DisableVersionFlag {
		flags = append(flags, o.NewVersionFlag(), o.NewUsePreviousFlag())
	}

	if !o.DisableNamespaceFlag {
		flags = append(flags, o.NewNamespaceFlag(Install))
	}

	if !o.DisableServiceAccountFlag {
		flags = append(flags, o.NewServiceAccountFlag())
	}

	if o.ExposeIngressAndLoadBalancer || o.ExposeIngressOnly {
		o.IngressOptions = NewIngressOptions(o.ExposeIngressOnly)
		flags = append(flags, o.NewIngressFlags()...)
	}

	if o.PodIdentitySupported {
		flags = append(flags, o.NewPodIdentityFlag())
	}

	if o.EksAddonName != "" {
		flags = append(flags, o.newAddonFlags()...)
	}

	if it == HelmInstaller {
		flags = append(flags, o.NewChartVersionFlag(), o.NewSetFlag())
	}

	for _, f := range flags {
		f.AddFlagToCommand(cobraCmd)
	}

	return flags
}

func (o *ApplicationOptions) AddUninstallFlags(cobraCmd *cobra.Command, _ cmd.Flags, iamPolicy bool) cmd.Flags {
	commonFlags := cmd.Flags{
		o.NewClusterFlag(Uninstall),
		o.NewNamespaceFlag(Uninstall),
	}

	if iamPolicy {
		commonFlags = append(commonFlags, o.NewDeleteRoleFlag())
	}

	flags := commonFlags

	for _, f := range flags {
		f.AddFlagToCommand(cobraCmd)
	}

	return flags
}

func (o *ApplicationOptions) AssignCommonResourceOptions(res *resource.Resource) {
	if o.DryRun {
		res.SetDryRun()
	}

	r := res.Common()

	r.Account = o.Account
	r.Cluster = o.Cluster
	r.ClusterName = o.ClusterName
	r.KubeContext = o.kubeContext
	r.Namespace = o.Namespace
	r.Partition = o.Partition
	r.Region = o.Region

	// Allow for multiple IRSA for an application
	// By default will use the application service account, unless already set on the IRSA resource
	if r.ServiceAccount == "" {
		r.ServiceAccount = o.ServiceAccount
	}

	if irsaOptions, ok := res.Options.(*irsa.IrsaOptions); ok {
		irsaOptions.PodIdentity = o.PodIdentity
	}
}

func (o *ApplicationOptions) Common() *ApplicationOptions {
	return o
}

func (o *ApplicationOptions) IrsaAnnotation() string {
	irsaOptions := irsa.IrsaOptions{
		CommonOptions: resource.CommonOptions{
			Account:        o.Account,
			ClusterName:    o.ClusterName,
			Namespace:      o.Namespace,
			Partition:      o.Partition,
			Region:         o.Region,
			ServiceAccount: o.ServiceAccount,
		},
	}
	if o.PodIdentity {
		return irsaOptions.PodIdentityAnnotation()
	}
	return irsaOptions.IrsaAnnotation()
}

func (o *ApplicationOptions) IrsaAnnotationFor(serviceAccount string) string {
	irsaOptions := irsa.IrsaOptions{
		CommonOptions: resource.CommonOptions{
			Account:        o.Account,
			ClusterName:    o.ClusterName,
			Namespace:      o.Namespace,
			Partition:      o.Partition,
			Region:         o.Region,
			ServiceAccount: serviceAccount,
		},
	}
	if o.PodIdentity {
		return irsaOptions.PodIdentityAnnotation()
	}
	return irsaOptions.IrsaAnnotation()
}

func (o *ApplicationOptions) KubeContext() string {
	return o.kubeContext
}

// PreDependencies runs before the dependencies of the application are created. On install it stops in two cases.
// The cluster runs EKS Auto Mode and the application does a job that Auto Mode already does: a second controller
// for the same job is a mistake in a demo. Or the cluster already runs the application as an EKS managed add-on:
// the Helm release and the add-on would own the same Kubernetes objects, and Helm refuses to adopt objects it did
// not create.
func (o *ApplicationOptions) PreDependencies(action Action) error {
	if action != Install {
		return nil
	}

	if err := autoModeConflict(o.BuiltIntoAutoMode, o.Cluster); err != nil {
		return err
	}

	if o.EksAddonName == "" {
		return nil
	}

	addons, err := aws.NewEKSClient().ListAddons(o.ClusterName)
	if err != nil {
		return fmt.Errorf("failed to list the EKS add-ons of cluster %q: %w", o.ClusterName, err)
	}

	return addonConflict(o.EksAddonName, o.ClusterName, addons)
}

// IsAutoMode reports whether the cluster runs EKS Auto Mode.
func IsAutoMode(cluster *types.Cluster) bool {
	return cluster != nil && cluster.ComputeConfig != nil && awssdk.ToBool(cluster.ComputeConfig.Enabled)
}

// autoModeConflict returns an error when the application is built into EKS Auto Mode and the cluster runs it.
func autoModeConflict(insteadUse string, cluster *types.Cluster) error {
	if insteadUse == "" || !IsAutoMode(cluster) {
		return nil
	}

	return fmt.Errorf("cluster %q runs EKS Auto Mode, which already does the job of this application, nothing to install. %s",
		awssdk.ToString(cluster.Name), insteadUse)
}

// addonConflict returns an error when addonName is one of the add-ons installed on the cluster.
func addonConflict(addonName, clusterName string, installed []string) error {
	for _, a := range installed {
		if a == addonName {
			return fmt.Errorf("cluster %q already runs this application as the EKS managed add-on %q, nothing to install. "+
				"To install it again, as the chart or as the add-on, uninstall it first", clusterName, addonName)
		}
	}

	return nil
}

func (o *ApplicationOptions) PreInstall() error {
	return nil
}

func (o *ApplicationOptions) PostInstall(name string, postInstallRes []*resource.Resource) error {
	if res := o.IngressOptions.PostInstallResources(name); res != nil {
		postInstallRes = append(postInstallRes, res...)
	}

	if len(postInstallRes) > 0 {
		fmt.Printf("Creating %d post-install resources for %s\n", len(postInstallRes), name)
	}

	for _, res := range postInstallRes {
		fmt.Printf("Creating post-install resource: %s\n", res.Common().Name)

		o.AssignCommonResourceOptions(res)

		if err := res.Create(); err != nil {
			return err
		}
	}
	return nil
}
