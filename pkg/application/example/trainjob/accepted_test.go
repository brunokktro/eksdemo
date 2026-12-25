package trainjob

import (
	"errors"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clienttesting "k8s.io/client-go/testing"
	"sigs.k8s.io/yaml"

	"github.com/brunokktro/eksdemo/pkg/template"
)

func exampleJob(t *testing.T) *unstructured.Unstructured {
	t.Helper()
	options := &Options{Epochs: 3, Nodes: 2}
	options.Namespace = "training"
	manifest, err := (&template.TextTemplate{Template: trainJobTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	job := &unstructured.Unstructured{}
	if err := yaml.Unmarshal([]byte(manifest), &job.Object); err != nil {
		t.Fatalf("the TrainJob of the example is not valid YAML: %v", err)
	}
	return job
}

// The job is its own release, after the runtime: the webhook refuses a job whose runtime it does not know yet.
func TestTheJobIsNotInTheReleaseOfTheRuntime(t *testing.T) {
	if strings.Contains(runtimeTemplate, "kind: TrainJob") {
		t.Error("the TrainJob is in the same manifest as its TrainingRuntime")
	}
	if !strings.Contains(runtimeTemplate, "kind: TrainingRuntime") || !strings.Contains(trainJobTemplate, "kind: TrainJob") {
		t.Error("a manifest lost its kind")
	}

	job := exampleJob(t)
	if job.GetKind() != "TrainJob" || job.GetName() != "fashion-mnist" || job.GetNamespace() != "training" {
		t.Errorf("the job is %s %s/%s", job.GetKind(), job.GetNamespace(), job.GetName())
	}
	// A number read from YAML into a map is a float64.
	nodes, _, _ := unstructured.NestedFloat64(job.Object, "spec", "trainer", "numNodes")
	if nodes != 2 {
		t.Errorf("numNodes %v, want the 2 of --nodes", nodes)
	}
}

// refusing answers every create the way the webhook does while it does not know the runtime, a number of times,
// and counts the creates that were not a dry run.
func refusing(times int, calls, real *int) clienttesting.ReactionFunc {
	return func(action clienttesting.Action) (bool, runtime.Object, error) {
		create := action.(clienttesting.CreateActionImpl)
		*calls++
		if len(create.CreateOptions.DryRun) != 1 || create.CreateOptions.DryRun[0] != "All" {
			*real++
		}
		if *calls <= times {
			return true, nil, errors.New(`TrainingRuntime.trainer.kubeflow.org "torch-gpu" not found: specified trainingRuntime must be created before the TrainJob is created`)
		}
		return true, create.GetObject(), nil
	}
}

func TestWaitUntilAccepted(t *testing.T) {
	calls, realCreates := 0, 0
	client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	client.PrependReactor("create", "trainjobs", refusing(2, &calls, &realCreates))

	if err := waitUntilAccepted(client, exampleJob(t), time.Second, time.Millisecond); err != nil {
		t.Fatalf("the job was accepted on the third ask: %v", err)
	}
	if calls != 3 {
		t.Errorf("asked %d times, want 3: two refusals and the acceptance", calls)
	}
	if realCreates != 0 {
		t.Errorf("%d of the asks were not a dry run: the wait must create nothing", realCreates)
	}
}

func TestWaitUntilAcceptedGivesUpWithTheReason(t *testing.T) {
	calls, realCreates := 0, 0
	client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	client.PrependReactor("create", "trainjobs", refusing(1000, &calls, &realCreates))

	err := waitUntilAccepted(client, exampleJob(t), 20*time.Millisecond, 5*time.Millisecond)
	if err == nil {
		t.Fatal("a job that is refused until the end must be an error")
	}
	for _, want := range []string{"fashion-mnist", "must be created before the TrainJob"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not say %q: %v", want, err)
		}
	}
	if realCreates != 0 {
		t.Errorf("%d of the asks were not a dry run", realCreates)
	}
}
