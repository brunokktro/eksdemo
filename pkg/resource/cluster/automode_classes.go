package cluster

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/manifest"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// autoModeClasses are the two objects that connect the applications of the catalog to what EKS Auto Mode
// provides. Auto Mode creates load balancers and volumes, but it ships no IngressClass and no StorageClass of its
// own, and the StorageClass "gp2" that EKS creates belongs to a provisioner that an Auto Mode cluster does not run.
//
// The names are the ones a cluster with node groups gets from `eksdemo install aws-lb-controller` ("alb") and
// from `eksdemo install storage ebs-csi` ("gp3", the default class), so that the same install commands work on
// both kinds of cluster.
const autoModeClasses = `---
apiVersion: networking.k8s.io/v1
kind: IngressClass
metadata:
  name: alb
spec:
  controller: eks.amazonaws.com/alb
---
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: gp3
  annotations:
    storageclass.kubernetes.io/is-default-class: "true"
allowVolumeExpansion: true
provisioner: ebs.csi.eks.amazonaws.com
volumeBindingMode: WaitForFirstConsumer
parameters:
  type: gp3
  encrypted: "true"
`

// PostCreate runs after `eksctl create cluster` returned. On an Auto Mode cluster it creates the IngressClass and
// the StorageClass that the applications of the catalog expect.
func (o *ClusterOptions) PostCreate() error {
	// First of all: with --regional-nat the cluster has no way out to the internet, and no node group, until this.
	if o.RegionalNAT {
		if err := o.createRegionalNAT(); err != nil {
			return err
		}
	}

	if len(o.HybridNodeCIDRs) > 0 {
		if err := o.allowHybridNodesToListAccessEntries(); err != nil {
			return err
		}
	}

	if !o.AutoMode {
		return nil
	}

	res := &resource.Resource{
		Options: &resource.CommonOptions{Name: "auto-mode-classes"},
		Manager: &manifest.ResourceManager{
			Template: &template.TextTemplate{Template: autoModeClasses},
		},
	}

	if o.DryRun {
		res.SetDryRun()
		return res.Create()
	}

	cluster, err := aws.NewEKSClient().DescribeCluster(o.ClusterName)
	if err != nil {
		return fmt.Errorf("the cluster is up, but describing it to create the IngressClass and the StorageClass failed: %w", err)
	}

	kubeContext, err := kubernetes.KubeContextForCluster(cluster)
	if err != nil || kubeContext == "" {
		return fmt.Errorf("the cluster is up, but no kubeconfig context points to it, so the IngressClass %q and the "+
			"StorageClass %q were not created; run `eksdemo use-cluster %s` and apply the manifest that "+
			"`eksdemo create cluster %s --auto-mode --dry-run` prints", "alb", "gp3", o.ClusterName, o.ClusterName)
	}
	res.Common().KubeContext = kubeContext

	fmt.Printf("Creating IngressClass %q and default StorageClass %q for EKS Auto Mode\n", "alb", "gp3")

	return res.Create()
}
