package trainjob

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"sigs.k8s.io/yaml"
)

var trainJobsGVR = schema.GroupVersionResource{Group: "trainer.kubeflow.org", Version: "v1alpha1", Resource: "trainjobs"}

// untilAccepted is the step between the runtime and the job: it waits until Kubeflow Trainer would accept the
// TrainJob. It asks with a dry run, which goes through the admission webhook and creates nothing, so the answer is
// the one the real create will get.
type untilAccepted struct {
	dryRun bool
}

func (u *untilAccepted) Install(options application.Options) error {
	if u.dryRun {
		return nil
	}

	manifest, err := (&template.TextTemplate{Template: trainJobTemplate}).Render(options)
	if err != nil {
		return err
	}
	job := &unstructured.Unstructured{}
	if err := yaml.Unmarshal([]byte(manifest), &job.Object); err != nil {
		return fmt.Errorf("failed to read the TrainJob of the example: %w", err)
	}

	client, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return waitUntilAccepted(client, job, time.Minute, 2*time.Second)
}

func waitUntilAccepted(client dynamic.Interface, job *unstructured.Unstructured, timeout, interval time.Duration) error {
	jobs := client.Resource(trainJobsGVR).Namespace(job.GetNamespace())
	deadline := time.Now().Add(timeout)
	for {
		_, err := jobs.Create(context.Background(), job.DeepCopy(), metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}})
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s Kubeflow Trainer still refuses the TrainJob %q: %w", timeout, job.GetName(), err)
		}
		time.Sleep(interval)
	}
}

// Uninstall has nothing to remove: the step created nothing.
func (u *untilAccepted) Uninstall(application.Options) error { return nil }

func (u *untilAccepted) SetDryRun() { u.dryRun = true }

func (u *untilAccepted) Type() application.InstallerType { return application.ManifestInstaller }
