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
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	labsv1alpha1 "github.com/brunokktro/eksdemo/examples/operators/api/v1alpha1"
)

const (
	workspaceLabel = "labs.eksdemo.io/workspace"
	ownerLabel     = "labs.eksdemo.io/owner"
	databaseName   = "database"
	databasePort   = 5432
)

// EphemeralWorkspaceReconciler reconciles a EphemeralWorkspace object
type EphemeralWorkspaceReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// Now is the clock, so that a test can set the time.
	Now func() time.Time
}

// +kubebuilder:rbac:groups=labs.eksdemo.io,resources=ephemeralworkspaces,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=labs.eksdemo.io,resources=ephemeralworkspaces/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=labs.eksdemo.io,resources=ephemeralworkspaces/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=namespaces;resourcequotas;limitranges;secrets;services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch;create;update;patch;delete

// Reconcile gives the workspace its namespace and what was asked for it, until its time is over, and then deletes
// the namespace with everything in it.
//
// The end is decided once, when the workspace is first seen, and written in the status. A change of the TTL
// afterwards does not move it: a workspace that could be extended forever would not be ephemeral.
func (r *EphemeralWorkspaceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	workspace := &labsv1alpha1.EphemeralWorkspace{}
	if err := r.Get(ctx, req.NamespacedName, workspace); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	status := &workspace.Status
	if status.Phase == labsv1alpha1.WorkspaceExpired {
		return ctrl.Result{}, nil
	}

	if status.ExpiresAt == nil {
		expires, reason, err := expiry(workspace.CreationTimestamp.Time, workspace.Spec)
		if err != nil {
			meta.SetStatusCondition(&status.Conditions, metav1.Condition{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "InvalidSpec", Message: err.Error(),
			})
			return r.save(ctx, workspace, ctrl.Result{})
		}
		at := metav1.NewTime(expires)
		status.ExpiresAt, status.Reason = &at, reason
		status.Namespace, status.Phase = "ws-"+workspace.Name, labsv1alpha1.WorkspaceActive
		if result, err := r.save(ctx, workspace, ctrl.Result{}); err != nil || result.RequeueAfter > 0 {
			return result, err
		}
	}

	now := r.now()
	if !now.Before(status.ExpiresAt.Time) {
		gone, err := r.removeNamespace(ctx, status.Namespace)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !gone {
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
		status.Phase, status.DatabaseSecret = labsv1alpha1.WorkspaceExpired, ""
		meta.SetStatusCondition(&status.Conditions, metav1.Condition{
			Type: "Ready", Status: metav1.ConditionFalse, Reason: "Expired",
			Message: fmt.Sprintf("the namespace %s was deleted: %s", status.Namespace, status.Reason),
		})
		log.Info("workspace expired", "namespace", status.Namespace, "reason", status.Reason)
		return r.save(ctx, workspace, ctrl.Result{})
	}

	if err := r.ensure(ctx, workspace); err != nil {
		return ctrl.Result{}, err
	}
	if workspace.Spec.Database != nil {
		status.DatabaseSecret = databaseName
	}
	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type: "Ready", Status: metav1.ConditionTrue, Reason: "Created",
		Message: fmt.Sprintf("the namespace %s is there until %s", status.Namespace, status.ExpiresAt.UTC().Format(time.RFC3339)),
	})
	// Nothing else wakes the operator at the end of a workspace: it asks to be called then.
	return r.save(ctx, workspace, ctrl.Result{RequeueAfter: status.ExpiresAt.Sub(now)})
}

// save writes the status and asks to be called again as the result says. A write that is refused because the
// workspace changed in between is not an error: the next pass reads it again and decides again.
func (r *EphemeralWorkspaceReconciler) save(ctx context.Context, workspace *labsv1alpha1.EphemeralWorkspace, result ctrl.Result) (ctrl.Result, error) {
	err := r.Status().Update(ctx, workspace)
	if apierrors.IsConflict(err) {
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	return result, nil
}

func (r *EphemeralWorkspaceReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// expiry is when a workspace created at that time ends, and what decided it: its TTL, or the end of the working
// day when that comes first.
func expiry(created time.Time, spec labsv1alpha1.EphemeralWorkspaceSpec) (time.Time, string, error) {
	if spec.TTL.Duration <= 0 {
		return time.Time{}, "", fmt.Errorf("ttl must be more than zero")
	}
	end, reason := created.Add(spec.TTL.Duration), labsv1alpha1.ReasonTTL
	if spec.EndOfDay == "" {
		return end, reason, nil
	}

	zone := spec.TimeZone
	if zone == "" {
		zone = "UTC"
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("timeZone %q is not a time zone: %w", zone, err)
	}
	clock, err := time.Parse("15:04", spec.EndOfDay)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("endOfDay %q is not a time of day as HH:MM", spec.EndOfDay)
	}

	local := created.In(location)
	endOfDay := time.Date(local.Year(), local.Month(), local.Day(), clock.Hour(), clock.Minute(), 0, 0, location)
	// A workspace created after the end of the day lives until the end of the next one.
	if !endOfDay.After(local) {
		endOfDay = endOfDay.AddDate(0, 0, 1)
	}
	if endOfDay.Before(end) {
		return endOfDay, labsv1alpha1.ReasonEndOfDay, nil
	}

	return end, reason, nil
}

// removeNamespace deletes the namespace of the workspace and says whether it is gone.
func (r *EphemeralWorkspaceReconciler) removeNamespace(ctx context.Context, name string) (bool, error) {
	namespace := &corev1.Namespace{}
	err := r.Get(ctx, client.ObjectKey{Name: name}, namespace)
	if apierrors.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if namespace.DeletionTimestamp == nil {
		if err := r.Delete(ctx, namespace); err != nil && !apierrors.IsNotFound(err) {
			return false, fmt.Errorf("failed to delete the namespace %s: %w", name, err)
		}
	}

	return false, nil
}

// ensure creates what is missing of the workspace. It does not change what is there: the namespace is a place to
// work in, and whoever uses it may change what they find.
func (r *EphemeralWorkspaceReconciler) ensure(ctx context.Context, workspace *labsv1alpha1.EphemeralWorkspace) error {
	name := workspace.Status.Namespace
	labels := map[string]string{workspaceLabel: workspace.Name}
	if workspace.Spec.Owner != "" {
		labels[ownerLabel] = workspace.Spec.Owner
	}

	// The namespace is owned by the workspace: deleting the workspace before its time deletes the namespace too.
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}}
	if err := ctrl.SetControllerReference(workspace, namespace, r.Scheme); err != nil {
		return err
	}
	objects := []client.Object{namespace}

	if len(workspace.Spec.Quota) > 0 {
		objects = append(objects,
			&corev1.ResourceQuota{
				ObjectMeta: metav1.ObjectMeta{Name: "workspace", Namespace: name, Labels: labels},
				Spec:       corev1.ResourceQuotaSpec{Hard: workspace.Spec.Quota},
			},
			defaultResources(name, labels),
		)
	}
	if workspace.Spec.Database != nil {
		database, err := r.database(name, labels, workspace.Spec.Database)
		if err != nil {
			return err
		}
		objects = append(objects, database...)
	}
	if ingress := workspace.Spec.Ingress; ingress != nil {
		objects = append(objects, r.ingress(name, labels, ingress))
	}

	for _, object := range objects {
		if err := r.Create(ctx, object); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("failed to create %T %s: %w", object, object.GetName(), err)
		}
	}

	return nil
}

// defaultResources is a LimitRange that gives a container with no requests and no limits small ones. A quota on
// CPU or memory refuses every Pod that does not say how much it asks for: without this, the first
// "kubectl create deployment" in the workspace would create no Pod, and say why only in the events of its
// ReplicaSet.
func defaultResources(namespace string, labels map[string]string) *corev1.LimitRange {
	return &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{Name: "workspace", Namespace: namespace, Labels: labels},
		Spec: corev1.LimitRangeSpec{Limits: []corev1.LimitRangeItem{{
			Type: corev1.LimitTypeContainer,
			DefaultRequest: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("128Mi"),
			},
			Default: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("500m"),
				corev1.ResourceMemory: resource.MustParse("256Mi"),
			},
		}}},
	}
}

// database is a PostgreSQL with its data on the disk of its Pod, and a Secret with how to reach it. The password
// is made once: the Secret is created only when it is not there.
func (r *EphemeralWorkspaceReconciler) database(namespace string, labels map[string]string, spec *labsv1alpha1.DatabaseSpec) ([]client.Object, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return nil, fmt.Errorf("failed to make a password: %w", err)
	}
	password := hex.EncodeToString(random)
	host := fmt.Sprintf("%s.%s.svc.cluster.local", databaseName, namespace)
	selector := map[string]string{"app": databaseName}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: databaseName, Namespace: namespace, Labels: labels},
		StringData: map[string]string{
			"host":     host,
			"port":     fmt.Sprint(databasePort),
			"database": "workspace",
			"username": "workspace",
			"password": password,
			"url":      fmt.Sprintf("postgresql://workspace:%s@%s:%d/workspace", password, host, databasePort),
		},
	}

	fromSecret := func(key string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: databaseName}, Key: key,
		}}
	}
	replicas := int32(1)
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: databaseName, Namespace: namespace, Labels: labels},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
			Selector: &metav1.LabelSelector{MatchLabels: selector},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: selector},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{
					Name:  "postgres",
					Image: spec.Image,
					Ports: []corev1.ContainerPort{{ContainerPort: databasePort}},
					Env: []corev1.EnvVar{
						{Name: "POSTGRES_DB", ValueFrom: fromSecret("database")},
						{Name: "POSTGRES_USER", ValueFrom: fromSecret("username")},
						{Name: "POSTGRES_PASSWORD", ValueFrom: fromSecret("password")},
						{Name: "PGDATA", Value: "/var/lib/postgresql/data/pgdata"},
					},
					ReadinessProbe: &corev1.Probe{
						ProbeHandler:  corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"pg_isready", "-U", "workspace"}}},
						PeriodSeconds: 5,
					},
					// Said here, and not left to the LimitRange: the database has to fit in a quota from its first Pod.
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("100m"),
							corev1.ResourceMemory: resource.MustParse("256Mi"),
						},
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("1"),
							corev1.ResourceMemory: resource.MustParse("256Mi"),
						},
					},
					VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/var/lib/postgresql/data"}},
				}},
					Volumes: []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}},
				},
			},
		},
	}

	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: databaseName, Namespace: namespace, Labels: labels},
		Spec: corev1.ServiceSpec{
			Selector: selector,
			Ports:    []corev1.ServicePort{{Port: databasePort, TargetPort: intstr.FromInt32(databasePort)}},
		},
	}

	return []client.Object{secret, deployment, service}, nil
}

func (r *EphemeralWorkspaceReconciler) ingress(namespace string, labels map[string]string, spec *labsv1alpha1.IngressSpec) *networkingv1.Ingress {
	pathType := networkingv1.PathTypePrefix
	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: "workspace", Namespace: namespace, Labels: labels},
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{{
				Host: spec.Host,
				IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
					Paths: []networkingv1.HTTPIngressPath{{
						Path:     "/",
						PathType: &pathType,
						Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
							Name: spec.ServiceName, Port: networkingv1.ServiceBackendPort{Number: spec.ServicePort},
						}},
					}},
				}},
			}},
		},
	}
	if spec.ClassName != "" {
		ingress.Spec.IngressClassName = &spec.ClassName
	}

	return ingress
}

// SetupWithManager sets up the controller with the Manager.
func (r *EphemeralWorkspaceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&labsv1alpha1.EphemeralWorkspace{}).
		Owns(&corev1.Namespace{}).
		Named("ephemeralworkspace").
		Complete(r)
}
