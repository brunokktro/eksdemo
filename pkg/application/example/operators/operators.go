package operators

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Source: https://github.com/brunokktro/eksdemo/tree/main/examples/operators
// Repo:   https://github.com/brunokktro/eksdemo/pkgs/container/eksdemo-labs-operator
// Version: Latest is 0.1.0 (as of 12/26/26), the content of examples/operators/VERSION

// The image that the workflow operators-image builds from examples/operators.
const image = "ghcr.io/brunokktro/eksdemo-labs-operator"

// The namespace of the manager, as the kustomization of the operator names it.
const operatorNamespace = "labs-operator-system"

// The CRDs, the service account, the roles and the Deployment of the manager: what `make deploy` creates. Written
// by `make eksdemo-manifest` in examples/operators, and a test fails when it is behind the CRDs or the role there.
//
//go:embed manifest.yaml
var operatorManifest string

const imagePlaceholder = "image: controller:latest"

type Options struct {
	application.ApplicationOptions

	EndOfDay string
	TimeZone string
	TTL      string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "0.1.0",
				Previous: "0.1.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "labs",
		},
		TimeZone: "UTC",
		TTL:      "2h",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "operators",
			Description: "Two small operators: one breaks an application for you to fix, the other lends a namespace for a few hours",
			Aliases:     []string{"operator", "labs-operator"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "ttl",
					Description: "how long the sample workspace lives, as 30m or 2h",
				},
				Option: &options.TTL,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "end-of-day",
					Description: "time of day, as HH:MM, when the sample workspace ends if that comes before its TTL",
				},
				Option: &options.EndOfDay,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "time-zone",
					Description: "time zone of --end-of-day, as America/Sao_Paulo",
				},
				Option: &options.TimeZone,
			},
		},

		// Two releases, and a wait between them: the samples are objects of the two CRDs, which the API server has
		// to know first, and the manager has to be running to act on them. The uninstall goes the other way, and
		// goes on when the samples are not there: an install that stopped half way has only the first release.
		// What the manager created for a sample belongs to the sample, so Kubernetes deletes it with it.
		Installer: &installer.Sequence{
			Installers: []application.Installer{
				&installer.ManifestInstaller{
					AppName:          "example-operators",
					ResourceTemplate: &template.TextTemplate{Template: operatorTemplate()},
				},
				&untilRunning{},
				&installer.ManifestInstaller{
					AppName:          "example-operators-samples",
					ResourceTemplate: &template.TextTemplate{Template: samplesTemplate},
				},
			},
		},

		Options: options,
	}
}

// operatorTemplate is the manifest of the operator with the image of this version in place of the placeholder
// that the Operator SDK leaves in the Deployment.
func operatorTemplate() string {
	return strings.Replace(operatorManifest, imagePlaceholder, "image: "+image+":{{ .Version }}", 1)
}

func (o *Options) PreInstall() error {
	if _, err := time.ParseDuration(o.TTL); err != nil {
		return fmt.Errorf("--ttl %q is not a duration as 30m or 2h", o.TTL)
	}
	if o.EndOfDay != "" {
		if _, err := time.Parse("15:04", o.EndOfDay); err != nil {
			return fmt.Errorf("--end-of-day %q is not a time of day as HH:MM", o.EndOfDay)
		}
		if _, err := time.LoadLocation(o.TimeZone); err != nil {
			return fmt.Errorf("--time-zone %q is not a time zone as America/Sao_Paulo", o.TimeZone)
		}
	}

	return nil
}

var (
	crdsGVR        = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
	deploymentsGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	crdNames       = []string{"challengescenarios.labs.eksdemo.io", "ephemeralworkspaces.labs.eksdemo.io"}
)

const managerName = "labs-operator-controller-manager"

// untilRunning is the step between the operator and the samples: it waits until the API server serves the two
// CRDs and the manager is available.
type untilRunning struct {
	dryRun bool
}

func (u *untilRunning) Install(options application.Options) error {
	if u.dryRun {
		return nil
	}

	client, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return waitUntilRunning(client, 3*time.Minute, 2*time.Second)
}

func waitUntilRunning(client dynamic.Interface, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		waiting, err := notRunning(client)
		if err != nil {
			return err
		}
		if waiting == "" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s the operator is not running: %s. Look at it with "+
				"`kubectl -n %s get pods` and `kubectl -n %s describe deployment %s`",
				timeout, waiting, operatorNamespace, operatorNamespace, managerName)
		}
		time.Sleep(interval)
	}
}

// notRunning says what the install still waits for, or nothing when the operator is running.
func notRunning(client dynamic.Interface) (string, error) {
	ctx := context.Background()

	for _, name := range crdNames {
		crd, err := client.Resource(crdsGVR).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return "", fmt.Errorf("failed to get the CRD %s: %w", name, err)
		}
		if !hasCondition(crd, "Established") {
			return "the API server does not serve " + name + " yet", nil
		}
	}

	manager, err := client.Resource(deploymentsGVR).Namespace(operatorNamespace).Get(ctx, managerName, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to get the Deployment of the manager: %w", err)
	}
	if !hasCondition(manager, "Available") {
		return "the Deployment " + managerName + " has no Pod available", nil
	}

	return "", nil
}

func hasCondition(object *unstructured.Unstructured, kind string) bool {
	conditions, _, _ := unstructured.NestedSlice(object.Object, "status", "conditions")
	for _, c := range conditions {
		condition, ok := c.(map[string]any)
		if ok && condition["type"] == kind && condition["status"] == "True" {
			return true
		}
	}

	return false
}

// Uninstall has nothing to remove: the step created nothing.
func (u *untilRunning) Uninstall(application.Options) error { return nil }

func (u *untilRunning) SetDryRun() { u.dryRun = true }

func (u *untilRunning) Type() application.InstallerType { return application.ManifestInstaller }

// One object of each kind, for the demo to start with something to look at: an application that is broken on
// purpose, in a namespace of its own, and a workspace that a team got for a few hours.
//
// The namespace of the scenario is the one of the two releases, which the first one created.
const samplesTemplate = `---
apiVersion: labs.eksdemo.io/v1alpha1
kind: ChallengeScenario
metadata:
  name: web-is-down
  namespace: {{ .Namespace }}
spec:
  image: public.ecr.aws/nginx/nginx:stable
  replicas: 2
  steps:
  - name: nobody-home
    fault: ServiceSelector
    task: The Pods of web-is-down-web are running and ready, and a request to the Service web-is-down-web gets no answer. Find out why and fix it.
  - name: new-version
    fault: ImageTag
    task: Somebody released a new version of web-is-down-web, and the rollout does not end. Find out why and get every Pod on a version that works.
  - name: never-ready
    fault: ReadinessProbe
    task: The new Pods of web-is-down-web start, and they never get ready. The application itself is fine. Find out why and fix it.
---
apiVersion: labs.eksdemo.io/v1alpha1
kind: EphemeralWorkspace
metadata:
  name: pr-123
spec:
  ttl: {{ .TTL }}
{{- if .EndOfDay }}
  endOfDay: "{{ .EndOfDay }}"
  timeZone: {{ .TimeZone }}
{{- end }}
  owner: team-checkout
  quota:
    pods: "10"
    requests.cpu: "2"
    requests.memory: 4Gi
  database: {}
`
