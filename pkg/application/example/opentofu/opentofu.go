package opentofu

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
)

// The name of the GitRepository and of the Terraform object of the example.
const objectName = "example-opentofu"

// The Secret in which tofu-controller keeps the OpenTofu state of the object, in the workspace "default".
const stateSecretName = "tfstate-default-" + objectName

var (
	terraformsGVR = schema.GroupVersionResource{Group: "infra.contrib.fluxcd.io", Version: "v1alpha2", Resource: "terraforms"}
	secretsGVR    = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}
)

// Docs: https://flux-iac.github.io/tofu-controller/use-tf-controller/
// Docs: https://opentofu.org/docs/

type Options struct {
	application.ApplicationOptions

	GitURL       string
	GitBranch    string
	ModulePath   string
	ManualAccept bool
}

// PreDependencies on uninstall deletes the Terraform object and waits until tofu-controller has destroyed what the
// module created. The uninstall that follows removes the GitRepository, and without the module the controller
// cannot run the destroy: the object would stay with its finalizer and the bucket would stay in the account.
func (o *Options) PreDependencies(action application.Action) error {
	if action != application.Uninstall {
		return o.ApplicationOptions.PreDependencies(action)
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return destroyFirst(client, o.Namespace, 5*time.Minute, 10*time.Minute, 3*time.Second)
}

// IgnoreRules keep in the artifact of the GitRepository only the directory of the module, with its archives.
func (o *Options) IgnoreRules() []string {
	rules := []string{"/*"}
	dir := ""
	parts := strings.Split(strings.Trim(strings.TrimPrefix(o.ModulePath, "./"), "/"), "/")
	for i, part := range parts {
		dir += "/" + part
		rules = append(rules, "!"+dir+"/")
		if i < len(parts)-1 {
			rules = append(rules, dir+"/*")
		}
	}
	return append(rules, "!*.zip")
}

func destroyFirst(client dynamic.Interface, namespace string, settle, timeout, interval time.Duration) error {
	terraforms := client.Resource(terraformsGVR).Namespace(namespace)

	// A module that never created anything is deleted with its destroy turned off: the controller would try a
	// destroy that cannot work, and the object would never go away. The state Secret is no signal here: the
	// controller writes it even when the plan fails.
	obj, err := terraforms.Get(context.Background(), objectName, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return deleteState(client, namespace)
	}
	if err != nil {
		return fmt.Errorf("failed to read Terraform object %q: %w", objectName, err)
	}
	destroy, err := somethingToDestroy(terraforms, obj, settle, interval)
	if err != nil {
		return err
	}
	if !destroy {
		patch := []byte(`{"spec":{"destroyResourcesOnDeletion":false}}`)
		_, err = terraforms.Patch(context.Background(), objectName, types.MergePatchType, patch, metav1.PatchOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to update Terraform object %q: %w", objectName, err)
		}
		fmt.Println("The module was never applied, so there is nothing to destroy")
	}

	err = terraforms.Delete(context.Background(), objectName, metav1.DeleteOptions{})
	if api_errors.IsNotFound(err) {
		return deleteState(client, namespace)
	}
	if err != nil {
		return fmt.Errorf("failed to delete Terraform object %q: %w", objectName, err)
	}

	fmt.Printf("Waiting up to %s for tofu-controller to destroy what the module created...", timeout)
	deadline := time.Now().Add(timeout)

	for {
		_, err := terraforms.Get(context.Background(), objectName, metav1.GetOptions{})
		if api_errors.IsNotFound(err) {
			fmt.Println("done")
			return deleteState(client, namespace)
		}

		if time.Now().After(deadline) {
			fmt.Println()
			return fmt.Errorf("the Terraform object %q still exists after %s, so the resources of the module were not "+
				"destroyed. The GitRepository was kept, because the destroy needs it. See what the controller says with "+
				"`kubectl -n %s describe terraform %s`, then run the uninstall again", objectName, timeout, namespace, objectName)
		}

		time.Sleep(interval)
	}
}

// somethingToDestroy says whether the module may have created something in the account, which decides whether the
// object is deleted with its destroy on.
//
// An applied revision is a yes. A plan that waits for an approval is a no: nothing was applied and nothing will be.
// In between is a module that the controller is still planning or applying, which is what an uninstall right after
// the install finds, as a script or an agent does. Seen on 2026-12-24: the uninstall came seconds after the
// apply had started, read "never applied", turned the destroy off, and the function, the API, the table, the role
// and the log group stayed in the account. So this waits until the controller has settled: an applied revision, or
// a failure. A plan that failed created nothing. An apply that failed may have created a part, so it is destroyed.
// When the wait ends with neither, the destroy stays on: an object that is slow to go is better than resources
// that nobody knows about.
func somethingToDestroy(terraforms dynamic.ResourceInterface, obj *unstructured.Unstructured, settle, interval time.Duration) (bool, error) {
	deadline := time.Now().Add(settle)
	waiting := false

	for {
		if applied, _, _ := unstructured.NestedString(obj.Object, "status", "lastAppliedRevision"); applied != "" {
			return true, nil
		}
		// An empty approvePlan is a plan that waits for a person. "auto", or the name of an approved plan, is not.
		if approve, _, _ := unstructured.NestedString(obj.Object, "spec", "approvePlan"); approve == "" {
			return false, nil
		}
		if readyIs(obj.Object, "False") {
			planned, _, _ := unstructured.NestedString(obj.Object, "status", "lastPlannedRevision")
			return planned != "", nil
		}
		if time.Now().After(deadline) {
			return true, nil
		}
		if !waiting {
			fmt.Printf("tofu-controller is still working on the module. Waiting up to %s for it to settle...\n", settle)
			waiting = true
		}
		time.Sleep(interval)

		var err error
		obj, err = terraforms.Get(context.Background(), objectName, metav1.GetOptions{})
		if api_errors.IsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("failed to read Terraform object %q: %w", objectName, err)
		}
	}
}

// readyIs says whether the Ready condition of the object has the given status.
func readyIs(object map[string]interface{}, status string) bool {
	conditions, _, _ := unstructured.NestedSlice(object, "status", "conditions")
	for _, c := range conditions {
		condition, ok := c.(map[string]interface{})
		if ok && condition["type"] == "Ready" && condition["status"] == status {
			return true
		}
	}
	return false
}

// deleteState removes the state that tofu-controller leaves behind. It runs only when the Terraform object is gone,
// which means that the destroy ended and the state describes nothing.
func deleteState(client dynamic.Interface, namespace string) error {
	err := client.Resource(secretsGVR).Namespace(namespace).Delete(context.Background(), stateSecretName, metav1.DeleteOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete the state Secret %q: %w", stateSecretName, err)
	}
	return nil
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "flux-system",
		},
		GitURL:     "https://github.com/brunokktro/eksdemo",
		GitBranch:  "main",
		ModulePath: "./examples/opentofu/serverless",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "opentofu",
			Description: "Serverless app (API Gateway, Lambda, DynamoDB) that OpenTofu creates from a module in Git",
			Aliases:     []string{"tofu"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-tofu-controller",
				},
				Manager: &core.CheckResourceManager{
					Name:     "tofu-controller",
					Message:  "please install \"flux-controllers\" and \"flux-tofu-controller\" first",
					Group:    "infra.contrib.fluxcd.io",
					Resource: "terraforms",
					Version:  "v1alpha2",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "git-url",
					Description: "Git repository that has the OpenTofu module",
				},
				Option: &options.GitURL,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "git-branch",
					Description: "branch of the Git repository",
				},
				Option: &options.GitBranch,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "module-path",
					Description: "directory of the module in the repository (only this directory is fetched)",
				},
				Option: &options.ModulePath,
			},
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "manual-approval",
					Description: "stop after the plan and wait for an approval, instead of applying it",
				},
				Option: &options.ManualAccept,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-opentofu",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// The GitRepository is the source of the module, the Terraform object is the request to plan and apply it.
// The name of the resources starts with the prefix that the IAM role of the runner allows. The state is kept in
// a Secret of the cluster.
const manifestTemplate = `---
apiVersion: source.toolkit.fluxcd.io/v1
kind: GitRepository
metadata:
  name: example-opentofu
  namespace: {{ .Namespace }}
spec:
  interval: 1m
  url: {{ .GitURL }}
  ref:
    branch: {{ .GitBranch }}
  # Only the directory of the module: the whole repository would pass the 4 MB that the controller can send to
  # its runner. And the archives of the module, which Flux leaves out by default (the Lambda function is one).
  ignore: |
{{- range .IgnoreRules }}
    {{ . }}
{{- end }}
---
apiVersion: infra.contrib.fluxcd.io/v1alpha2
kind: Terraform
metadata:
  name: example-opentofu
  namespace: {{ .Namespace }}
spec:
  interval: 1m
  retryInterval: 20s
{{- if .ManualAccept }}
  approvePlan: ""
{{- else }}
  approvePlan: auto
{{- end }}
  destroyResourcesOnDeletion: true
  path: {{ .ModulePath }}
  sourceRef:
    kind: GitRepository
    name: example-opentofu
    namespace: {{ .Namespace }}
  vars:
  - name: name
    value: eksdemo-tofu-{{ .ClusterName }}
  - name: region
    value: {{ .Region }}
  - name: cluster
    value: {{ .ClusterName }}
  writeOutputsToSecret:
    name: example-opentofu-outputs
`
