package ebs_csi

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type EbsCsiOptions struct {
	application.ApplicationOptions

	NoStorageClasses bool
	Replicas         int
}

const IsDefaultStorageClassAnnotation = "storageclass.kubernetes.io/is-default-class"

// The Helm release of this application, and the annotation Helm puts on what a release owns.
const (
	releaseName           = "storage-ebs-csi"
	helmReleaseAnnotation = "meta.helm.sh/release-name"
)

func newOptions() (options *EbsCsiOptions, flags cmd.Flags) {
	options = &EbsCsiOptions{
		ApplicationOptions: application.ApplicationOptions{
			PodIdentitySupported: true,
			Namespace:            "kube-system",
			ServiceAccount:       "ebs-csi-controller-sa",
			EksAddonName:         "aws-ebs-csi-driver",
			BuiltIntoAutoMode: "Auto Mode creates the EBS volumes itself. Use a StorageClass with provisioner " +
				"\"ebs.csi.eks.amazonaws.com\"",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.70.0",
				Latest:        "v1.70.0",
				PreviousChart: "2.69.0",
				Previous:      "v1.69.0",
			},
		},
		NoStorageClasses: false,
		Replicas:         1,
	}

	flags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "no-storageclasses",
				Description: "don't create the gp3 Storage Classes",
			},
			Option: &options.NoStorageClasses,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "number of replicas for the controller deployment",
			},
			Option: &options.Replicas,
		},
	}
	return
}

func (o *EbsCsiOptions) PreInstall() error {
	if o.NoStorageClasses {
		return nil
	}

	if o.DryRun {
		fmt.Println("\nPreInstall Dry Run:")
		fmt.Println("Mark the current default StorageClass as non-default")
		return nil
	}

	fmt.Println("Checking for default StorageClass")
	k8sclient, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return err
	}

	scList, err := k8sclient.StorageV1().StorageClasses().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return err
	}

	for _, sc := range otherDefaultClasses(scList.Items, releaseName) {
		fmt.Printf("Marking StorageClass %q as non-default...", sc.Name)

		sc.Annotations[IsDefaultStorageClassAnnotation] = "false"
		if _, err := k8sclient.StorageV1().StorageClasses().Update(context.Background(), &sc, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("failed to mark StorageClass %q as non-default: %w", sc.Name, err)
		}

		fmt.Println("done")
	}

	return nil
}

// otherDefaultClasses returns the default StorageClasses that are not of this release. The class "gp3" of an
// earlier install is left alone: a second install stops at Helm ("cannot re-use a name"), and when this step had
// already taken the default from "gp3", the cluster was left with no default StorageClass at all.
func otherDefaultClasses(classes []storagev1.StorageClass, release string) []storagev1.StorageClass {
	out := []storagev1.StorageClass{}
	for _, sc := range classes {
		if sc.Annotations[IsDefaultStorageClassAnnotation] != "true" || sc.Annotations[helmReleaseAnnotation] == release {
			continue
		}
		out = append(out, sc)
	}
	return out
}
