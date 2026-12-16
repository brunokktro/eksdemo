package k8sgpt

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/manifest"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Docs:    https://docs.k8sgpt.ai/getting-started/in-cluster-operator/
// GitHub:  https://github.com/k8sgpt-ai/k8sgpt-operator
// Helm:    https://github.com/k8sgpt-ai/k8sgpt-operator/tree/main/chart/operator
// Repo:    ghcr.io/k8sgpt-ai/k8sgpt-operator, ghcr.io/k8sgpt-ai/k8sgpt
// Version: Latest is Chart 0.2.29, operator v0.2.29, K8sGPT v0.4.41 (as of 12/16/26)

var k8sgptsGVR = schema.GroupVersionResource{Group: "core.k8sgpt.ai", Version: "v1alpha1", Resource: "k8sgpts"}

type Options struct {
	application.ApplicationOptions

	BedrockModel string
}

// The operator does nothing until it gets a K8sGPT object. Since operator 0.2 it creates the service account of
// the analysis workload itself, so the IAM role for Amazon Bedrock is no longer a value of the chart: it is a
// field of the K8sGPT object. "--bedrock-model" creates that object, with the role in it.
func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			Namespace: "k8sgpt",
			// This isn't the SA of the operator, it's the SA of the k8sgpt instance created by the operator
			// This is for IRSA to give permission to the k8sgpt instance to access Bedrock APIs
			// The operator decides its name, see workloadServiceAccount.
			DisableServiceAccountFlag: true,
			ServiceAccount:            workloadServiceAccount("k8sgpt"),
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.2.29",
				Latest:        "v0.2.29",
				PreviousChart: "0.1.7",
				Previous:      "v0.1.7",
			},
		},
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "k8sgpt-operator",
			Description: "K8sGPT Operator",
			Aliases:     []string{"k8sgpt"},
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "k8sgpt-operator-irsa",
				},
				PolicyType: irsa.PolicyDocument,
				PolicyDocTemplate: &template.TextTemplate{
					Template: policyDocument,
				},
			}),
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "bedrock-model",
					Description: "also create a K8sGPT object that analyzes the cluster with this Amazon Bedrock model, " +
						"for example us.anthropic.claude-haiku-4-5-20251001-v1:0",
				},
				Option: &options.BedrockModel,
			},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "k8sgpt-operator",
			ReleaseName:   "k8sgpt-operator",
			RepositoryURL: "https://charts.k8sgpt.ai",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: options,

		PostInstallResources: []*resource.Resource{
			{
				Options: &instanceOptions{
					IrsaOptions: irsa.IrsaOptions{
						CommonOptions: resource.CommonOptions{
							Name: "k8sgpt-bedrock",
						},
					},
					Model: &options.BedrockModel,
				},
				Manager: &manifest.ResourceManager{
					Template: &template.TextTemplate{
						Template: instanceTemplate,
					},
				},
			},
		},
	}
}

type instanceOptions struct {
	irsa.IrsaOptions

	Model *string
}

// PostInstall creates the K8sGPT object only when a model was asked for.
func (o *Options) PostInstall(name string, postInstallRes []*resource.Resource) error {
	if o.BedrockModel == "" {
		return nil
	}
	return o.ApplicationOptions.PostInstall(name, postInstallRes)
}

// workloadServiceAccount is the name that the operator gives to the service account of the analysis workload:
// "k8sgpt-" and the namespace of the K8sGPT object. The IAM role has to trust exactly that name.
func workloadServiceAccount(namespace string) string {
	return "k8sgpt-" + namespace
}

// PreDependencies on uninstall deletes the K8sGPT objects of the namespace while the operator still runs. They
// have a finalizer that only the operator removes, and it deletes the analysis workload with them.
func (o *Options) PreDependencies(action application.Action) error {
	// Before the IAM role is created or deleted: its name and its trust policy come from the service account.
	o.ServiceAccount = workloadServiceAccount(o.Namespace)

	if action != application.Uninstall {
		return o.ApplicationOptions.PreDependencies(action)
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return deleteInstances(client, o.Namespace, 2*time.Minute, 2*time.Second)
}

func deleteInstances(client dynamic.Interface, namespace string, timeout, interval time.Duration) error {
	instances := client.Resource(k8sgptsGVR).Namespace(namespace)

	list, err := instances.List(context.Background(), metav1.ListOptions{})
	if api_errors.IsNotFound(err) || (err == nil && len(list.Items) == 0) {
		return nil // the definition is not there, or there is no object
	}
	if err != nil {
		return fmt.Errorf("failed to list K8sGPT objects in namespace %q: %w", namespace, err)
	}

	for _, item := range list.Items {
		fmt.Printf("Deleting K8sGPT object %q\n", item.GetName())
		err := instances.Delete(context.Background(), item.GetName(), metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete K8sGPT object %q: %w", item.GetName(), err)
		}
	}

	deadline := time.Now().Add(timeout)
	for {
		list, err := instances.List(context.Background(), metav1.ListOptions{})
		if api_errors.IsNotFound(err) || (err == nil && len(list.Items) == 0) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s the K8sGPT objects of namespace %q are still being deleted. See why with "+
				"`kubectl -n %s describe k8sgpt`, then run the uninstall again", timeout, namespace, namespace)
		}
		time.Sleep(interval)
	}
}

const policyDocument = `
Version: '2012-10-17'
Statement:
- Effect: Allow
  Action:
  - bedrock:InvokeModel
  - bedrock:InvokeModelWithResponseStream
  Resource: "*"
`

// https://github.com/k8sgpt-ai/k8sgpt-operator/blob/main/chart/operator/values.yaml
const valuesTemplate = `---
controllerManager:
  manager:
    image:
      tag: {{ .Version }}
`

// The operator creates the service account of the workload and gives it the role of serviceAccountIRSA. The role
// created by eksdemo trusts that service account in this namespace.
//
// "backstage" is set on purpose. Operator 0.2.29 reads extraOptions.backstage.enabled without a nil check, so a
// K8sGPT object that sets extraOptions and not backstage makes every reconcile panic and no Result is ever created.
const instanceTemplate = `---
apiVersion: core.k8sgpt.ai/v1alpha1
kind: K8sGPT
metadata:
  name: k8sgpt-bedrock
  namespace: {{ .Namespace }}
spec:
  ai:
    enabled: true
    backend: amazonbedrock
    model: {{ .Model }}
    region: {{ .Region }}
  extraOptions:
    backstage:
      enabled: false
    serviceAccountIRSA: arn:{{ .Partition }}:iam::{{ .Account }}:role/{{ .RoleName }}
  noCache: false
  repository: ghcr.io/k8sgpt-ai/k8sgpt
  version: v0.4.41
`
