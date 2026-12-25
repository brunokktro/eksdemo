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

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// FaultType is something the operator breaks on purpose in the application of the lab.
// +kubebuilder:validation:Enum=ServiceSelector;ImageTag;ReadinessProbe
type FaultType string

const (
	// FaultServiceSelector points the Service at a label that no Pod has: the Pods run and nothing reaches them.
	FaultServiceSelector FaultType = "ServiceSelector"
	// FaultImageTag asks for a tag of the image that does not exist: the new Pods cannot pull it.
	FaultImageTag FaultType = "ImageTag"
	// FaultReadinessProbe points the readiness probe at a port nothing listens on: the new Pods never get ready.
	FaultReadinessProbe FaultType = "ReadinessProbe"
)

// The states of a step.
const (
	StepLocked = "Locked"
	StepActive = "Active"
	StepSolved = "Solved"
)

// The phases of a scenario.
const (
	PhasePreparing = "Preparing"
	PhaseRunning   = "Running"
	PhaseSolved    = "Solved"
)

// ChallengeStep is one phase of the lab: a fault, and what the player is told about it.
type ChallengeStep struct {
	// Name of the step, shown in the status.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
	// Fault is what the operator breaks when the step is released.
	Fault FaultType `json:"fault"`
	// Task is what the player reads when the step is released: the symptom, not the cause.
	// +kubebuilder:validation:MinLength=1
	Task string `json:"task"`
}

// ChallengeScenarioSpec is a troubleshooting lab: an application, and the faults to find and fix, in order.
type ChallengeScenarioSpec struct {
	// Image of the web application of the lab. It has to answer HTTP on port 80.
	// +kubebuilder:default="public.ecr.aws/nginx/nginx:stable"
	Image string `json:"image,omitempty"`
	// Replicas of the application.
	// +kubebuilder:default=2
	// +kubebuilder:validation:Minimum=1
	Replicas int32 `json:"replicas,omitempty"`
	// Steps are released one at a time: the next fault is injected when the one before is fixed.
	// +kubebuilder:validation:MinItems=1
	Steps []ChallengeStep `json:"steps"`
}

// StepStatus is where a step stands.
type StepStatus struct {
	Name string `json:"name"`
	// State is Locked, Active or Solved.
	State string `json:"state"`
	// InjectedAt is when the fault was injected.
	InjectedAt *metav1.Time `json:"injectedAt,omitempty"`
	// Observed is true once the operator has seen the fault in the cluster. A step is only solved after that, so
	// that a read from before the injection is not taken for a fix.
	Observed bool `json:"observed,omitempty"`
	// SolvedAt is when the application was seen working again.
	SolvedAt *metav1.Time `json:"solvedAt,omitempty"`
	// Seconds from the injection to the fix.
	Seconds int64 `json:"seconds,omitempty"`
}

// ChallengeScenarioStatus is what the operator has seen.
type ChallengeScenarioStatus struct {
	// Phase is Preparing while the application starts, Running while a step is active, Solved at the end.
	Phase string `json:"phase,omitempty"`
	// Current is the name of the active step.
	Current string `json:"current,omitempty"`
	// Task is what to fix now: the task of the active step.
	Task string `json:"task,omitempty"`
	// Solved is how many steps are solved.
	Solved int32 `json:"solved"`
	// Total is how many steps the scenario has.
	Total int32 `json:"total"`
	// Steps has one entry for each step of the spec, in the same order.
	Steps []StepStatus `json:"steps,omitempty"`
	// Conditions has the condition Solved.
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// The short name is not "challenge": cert-manager has a resource with that name, and on a cluster with both
// "kubectl get challenge" asks cert-manager.
// +kubebuilder:resource:shortName=scenario
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Step",type=string,JSONPath=`.status.current`
// +kubebuilder:printcolumn:name="Solved",type=integer,JSONPath=`.status.solved`
// +kubebuilder:printcolumn:name="Total",type=integer,JSONPath=`.status.total`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ChallengeScenario is a troubleshooting lab that checks itself. The operator runs a small web application, breaks
// it on purpose, watches for the fix, marks the step as solved and releases the next one.
type ChallengeScenario struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ChallengeScenarioSpec   `json:"spec,omitempty"`
	Status ChallengeScenarioStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ChallengeScenarioList contains a list of ChallengeScenario.
type ChallengeScenarioList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ChallengeScenario `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ChallengeScenario{}, &ChallengeScenarioList{})
}
