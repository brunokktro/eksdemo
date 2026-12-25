/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	labsv1alpha1 "github.com/brunokktro/eksdemo/examples/operators/api/v1alpha1"
)

const (
	// What each fault writes, so that the operator can tell whether it is still there.
	brokenLabelSuffix = "-v2"
	brokenTag         = "does-not-exist"
	brokenProbePort   = 8081
	appPort           = 80

	// While a step is active the operator looks again this often. The watches of the Deployment and of the Service
	// bring most changes sooner. This is for the ones that have no watch, such as the endpoints of the Service.
	recheck = 5 * time.Second
)

// ChallengeScenarioReconciler reconciles a ChallengeScenario object
type ChallengeScenarioReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// Reader reads the scenario from the API server and not from the cache of the manager. The cache can be a
	// write behind, and the status says what was already injected: a fault must not be injected twice because
	// of a status that is a moment old. Without it the scenario is read with the Client.
	Reader client.Reader
	// Now is the clock, so that a test can set the time.
	Now func() time.Time
}

// +kubebuilder:rbac:groups=labs.eksdemo.io,resources=challengescenarios,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=labs.eksdemo.io,resources=challengescenarios/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=labs.eksdemo.io,resources=challengescenarios/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=discovery.k8s.io,resources=endpointslices,verbs=get;list;watch

// Reconcile moves a scenario one step forward: start the application, wait until it works, inject the fault of
// the next step, and wait for the fix.
//
// The operator creates the application once and never puts it back the way it was: the Deployment and the
// Service belong to the player from then on. It writes to them again only to inject a fault.
func (r *ChallengeScenarioReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	scenario := &labsv1alpha1.ChallengeScenario{}
	if err := r.reader().Get(ctx, req.NamespacedName, scenario); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if scenario.Status.Phase == labsv1alpha1.PhaseSolved {
		return ctrl.Result{}, nil
	}

	deployment, service, err := r.ensureApplication(ctx, scenario)
	if err != nil {
		return ctrl.Result{}, err
	}

	status := &scenario.Status
	syncSteps(scenario)

	index := activeIndex(status.Steps)
	if index < 0 {
		status.Phase, status.Current, status.Task = labsv1alpha1.PhaseSolved, "", ""
		meta.SetStatusCondition(&status.Conditions, metav1.Condition{
			Type: "Solved", Status: metav1.ConditionTrue, Reason: "AllStepsSolved",
			Message: fmt.Sprintf("%d of %d steps solved", status.Solved, status.Total),
		})
		return r.save(ctx, scenario, ctrl.Result{})
	}

	step, state := scenario.Spec.Steps[index], &status.Steps[index]
	working, err := r.works(ctx, deployment, service)
	if err != nil {
		return ctrl.Result{}, err
	}

	activate := func() {
		now := metav1.NewTime(r.now())
		state.State, state.InjectedAt = labsv1alpha1.StepActive, &now
		status.Phase, status.Current, status.Task = labsv1alpha1.PhaseRunning, step.Name, step.Task
	}

	switch {
	// The fault is in the cluster and the status does not say so: a pass before this one injected it and could
	// not write the status. Seen on a cluster on 2026-12-25: the write was refused as a conflict, the application
	// stayed broken, and the scenario waited for ever for it to work. The fault is not injected again.
	case state.State != labsv1alpha1.StepActive && broken(step.Fault, deployment, service):
		activate()
		log.Info("fault found in the cluster", "step", step.Name, "fault", step.Fault)

	// The next step is released only on an application that works: a fault on top of another could not be told
	// apart from it.
	case state.State != labsv1alpha1.StepActive && !working:
		if status.Phase == "" {
			status.Phase = labsv1alpha1.PhasePreparing
		}

	case state.State != labsv1alpha1.StepActive:
		if err := r.inject(ctx, step.Fault, deployment, service); err != nil {
			return ctrl.Result{}, err
		}
		activate()
		log.Info("fault injected", "step", step.Name, "fault", step.Fault)

	case broken(step.Fault, deployment, service):
		state.Observed = true

	// The fault is gone and the application works. Observed is what makes this a fix: a read from before the
	// injection also shows an application that works with no fault in it.
	case state.Observed && working:
		now := metav1.NewTime(r.now())
		state.State, state.SolvedAt = labsv1alpha1.StepSolved, &now
		state.Seconds = int64(now.Sub(state.InjectedAt.Time).Seconds())
		status.Solved++
		status.Current, status.Task = "", ""
		log.Info("step solved", "step", step.Name, "seconds", state.Seconds)
		// The next step is released by the next pass, on the application as it is now.
		return r.save(ctx, scenario, ctrl.Result{RequeueAfter: time.Second})
	}

	return r.save(ctx, scenario, ctrl.Result{RequeueAfter: recheck})
}

func (r *ChallengeScenarioReconciler) reader() client.Reader {
	if r.Reader != nil {
		return r.Reader
	}
	return r.Client
}

// save writes the status and asks to be called again as the result says. A write that is refused because the
// scenario changed in between is not an error: the next pass reads it again and decides again.
func (r *ChallengeScenarioReconciler) save(ctx context.Context, scenario *labsv1alpha1.ChallengeScenario, result ctrl.Result) (ctrl.Result, error) {
	err := r.Status().Update(ctx, scenario)
	if apierrors.IsConflict(err) {
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	return result, nil
}

func (r *ChallengeScenarioReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// syncSteps gives the status one entry for each step of the spec.
func syncSteps(scenario *labsv1alpha1.ChallengeScenario) {
	status := &scenario.Status
	status.Total = int32(len(scenario.Spec.Steps))
	for i := len(status.Steps); i < len(scenario.Spec.Steps); i++ {
		status.Steps = append(status.Steps, labsv1alpha1.StepStatus{Name: scenario.Spec.Steps[i].Name, State: labsv1alpha1.StepLocked})
	}
}

// activeIndex is the first step that is not solved, or -1 when all are.
func activeIndex(steps []labsv1alpha1.StepStatus) int {
	for i, step := range steps {
		if step.State != labsv1alpha1.StepSolved {
			return i
		}
	}
	return -1
}

func appName(scenario *labsv1alpha1.ChallengeScenario) string {
	return scenario.Name + "-web"
}

// ensureApplication creates the Deployment and the Service of the lab when they are not there, and returns them as
// they are in the cluster. Both are owned by the scenario, so they go away with it.
func (r *ChallengeScenarioReconciler) ensureApplication(ctx context.Context, scenario *labsv1alpha1.ChallengeScenario) (*appsv1.Deployment, *corev1.Service, error) {
	name, labels := appName(scenario), map[string]string{"app": appName(scenario)}
	key := client.ObjectKey{Namespace: scenario.Namespace, Name: name}

	deployment := &appsv1.Deployment{}
	if err := r.Get(ctx, key, deployment); apierrors.IsNotFound(err) {
		probe := &corev1.Probe{
			ProbeHandler:  corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/", Port: intstr.FromInt32(appPort)}},
			PeriodSeconds: 3,
		}
		deployment = &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: scenario.Namespace, Labels: labels},
			Spec: appsv1.DeploymentSpec{
				Replicas: &scenario.Spec.Replicas,
				Selector: &metav1.LabelSelector{MatchLabels: labels},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: labels},
					Spec: corev1.PodSpec{Containers: []corev1.Container{{
						Name:           "web",
						Image:          scenario.Spec.Image,
						Ports:          []corev1.ContainerPort{{ContainerPort: appPort}},
						ReadinessProbe: probe,
					}}},
				},
			},
		}
		if err := ctrl.SetControllerReference(scenario, deployment, r.Scheme); err != nil {
			return nil, nil, err
		}
		if err := r.Create(ctx, deployment); err != nil {
			return nil, nil, fmt.Errorf("failed to create the Deployment of the lab: %w", err)
		}
	} else if err != nil {
		return nil, nil, err
	}

	service := &corev1.Service{}
	if err := r.Get(ctx, key, service); apierrors.IsNotFound(err) {
		service = &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: scenario.Namespace, Labels: labels},
			Spec: corev1.ServiceSpec{
				Selector: labels,
				Ports:    []corev1.ServicePort{{Port: appPort, TargetPort: intstr.FromInt32(appPort)}},
			},
		}
		if err := ctrl.SetControllerReference(scenario, service, r.Scheme); err != nil {
			return nil, nil, err
		}
		if err := r.Create(ctx, service); err != nil {
			return nil, nil, fmt.Errorf("failed to create the Service of the lab: %w", err)
		}
	} else if err != nil {
		return nil, nil, err
	}

	return deployment, service, nil
}

// inject breaks the application the way the fault says.
func (r *ChallengeScenarioReconciler) inject(ctx context.Context, fault labsv1alpha1.FaultType, deployment *appsv1.Deployment, service *corev1.Service) error {
	switch fault {
	case labsv1alpha1.FaultServiceSelector:
		service.Spec.Selector = map[string]string{"app": deployment.Name + brokenLabelSuffix}
		return r.Update(ctx, service)

	case labsv1alpha1.FaultImageTag:
		container := &deployment.Spec.Template.Spec.Containers[0]
		container.Image = repository(container.Image) + ":" + brokenTag
		return r.Update(ctx, deployment)

	case labsv1alpha1.FaultReadinessProbe:
		container := &deployment.Spec.Template.Spec.Containers[0]
		container.ReadinessProbe = &corev1.Probe{
			ProbeHandler:  corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/", Port: intstr.FromInt32(brokenProbePort)}},
			PeriodSeconds: 3,
		}
		return r.Update(ctx, deployment)
	}

	return fmt.Errorf("unknown fault %q", fault)
}

// repository is an image reference without its tag.
func repository(image string) string {
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		return image[:i]
	}
	return image
}

// broken says whether the fault is still in the cluster, as the operator wrote it.
func broken(fault labsv1alpha1.FaultType, deployment *appsv1.Deployment, service *corev1.Service) bool {
	containers := deployment.Spec.Template.Spec.Containers
	switch fault {
	case labsv1alpha1.FaultServiceSelector:
		return strings.HasSuffix(service.Spec.Selector["app"], brokenLabelSuffix)
	case labsv1alpha1.FaultImageTag:
		return len(containers) > 0 && strings.HasSuffix(containers[0].Image, ":"+brokenTag)
	case labsv1alpha1.FaultReadinessProbe:
		if len(containers) == 0 || containers[0].ReadinessProbe == nil || containers[0].ReadinessProbe.HTTPGet == nil {
			return false
		}
		return containers[0].ReadinessProbe.HTTPGet.Port.IntValue() == brokenProbePort
	}
	return false
}

// works says whether the application answers the way a user needs it to: every Pod is of the current template and
// ready, and the Service has at least one of them behind it. It does not look at how the player fixed anything.
func (r *ChallengeScenarioReconciler) works(ctx context.Context, deployment *appsv1.Deployment, service *corev1.Service) (bool, error) {
	if deployment.Spec.Replicas == nil {
		return false, nil
	}
	want, status := *deployment.Spec.Replicas, deployment.Status
	rolledOut := status.ObservedGeneration >= deployment.Generation && want > 0 &&
		status.Replicas == want && status.UpdatedReplicas == want && status.AvailableReplicas == want
	if !rolledOut {
		return false, nil
	}

	slices := &discoveryv1.EndpointSliceList{}
	err := r.List(ctx, slices, client.InNamespace(service.Namespace), client.MatchingLabels{discoveryv1.LabelServiceName: service.Name})
	if err != nil {
		return false, err
	}
	for _, slice := range slices.Items {
		for _, endpoint := range slice.Endpoints {
			if endpoint.Conditions.Ready == nil || *endpoint.Conditions.Ready {
				return true, nil
			}
		}
	}

	return false, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ChallengeScenarioReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&labsv1alpha1.ChallengeScenario{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Named("challengescenario").
		Complete(r)
}
