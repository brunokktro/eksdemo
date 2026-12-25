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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// The phases of a workspace.
const (
	WorkspaceActive  = "Active"
	WorkspaceExpired = "Expired"
)

// Why a workspace ends when it does.
const (
	ReasonTTL      = "TTL"
	ReasonEndOfDay = "EndOfDay"
)

// DatabaseSpec asks for a PostgreSQL that lives and dies with the workspace. Its data is on the disk of its Pod.
type DatabaseSpec struct {
	// Image of PostgreSQL.
	// +kubebuilder:default="public.ecr.aws/docker/library/postgres:17-alpine"
	Image string `json:"image,omitempty"`
}

// IngressSpec asks for an Ingress that sends a host name to a Service of the workspace. The Service is the one of
// the application under test, which whoever uses the workspace deploys.
type IngressSpec struct {
	// ClassName of the ingress controller.
	ClassName string `json:"className,omitempty"`
	// Host name of the workspace.
	// +kubebuilder:validation:MinLength=1
	Host string `json:"host"`
	// ServiceName is the Service that receives the requests.
	// +kubebuilder:validation:MinLength=1
	ServiceName string `json:"serviceName"`
	// ServicePort is the port of that Service.
	// +kubebuilder:default=80
	ServicePort int32 `json:"servicePort,omitempty"`
}

// EphemeralWorkspaceSpec is an environment with an end: a namespace and what a pull request needs to be tested.
type EphemeralWorkspaceSpec struct {
	// TTL is how long the workspace lives, counted from its creation, for example "2h" or "45m".
	TTL metav1.Duration `json:"ttl"`
	// EndOfDay is a time of day, as HH:MM, at which the workspace ends even if its TTL is not over: the end of the
	// working day. The workspace ends at whichever comes first.
	// +kubebuilder:validation:Pattern=`^([01][0-9]|2[0-3]):[0-5][0-9]$`
	EndOfDay string `json:"endOfDay,omitempty"`
	// TimeZone of EndOfDay, as an IANA name such as "America/Sao_Paulo".
	// +kubebuilder:default="UTC"
	TimeZone string `json:"timeZone,omitempty"`
	// Owner is who asked for the workspace: a person, a team or a pull request. It becomes a label of the namespace.
	Owner string `json:"owner,omitempty"`
	// Quota is the most the workspace may use, as a ResourceQuota of the namespace.
	Quota corev1.ResourceList `json:"quota,omitempty"`
	// Database asks for a temporary PostgreSQL.
	Database *DatabaseSpec `json:"database,omitempty"`
	// Ingress asks for an Ingress.
	Ingress *IngressSpec `json:"ingress,omitempty"`
}

// EphemeralWorkspaceStatus is what the operator has done.
type EphemeralWorkspaceStatus struct {
	// Phase is Active until the end, then Expired.
	Phase string `json:"phase,omitempty"`
	// Namespace of the workspace.
	Namespace string `json:"namespace,omitempty"`
	// ExpiresAt is when the namespace is deleted. It is set once, when the workspace is created.
	ExpiresAt *metav1.Time `json:"expiresAt,omitempty"`
	// Reason is what set ExpiresAt: TTL or EndOfDay.
	Reason string `json:"reason,omitempty"`
	// DatabaseSecret is the Secret with the address and the credentials of the database.
	DatabaseSecret string `json:"databaseSecret,omitempty"`
	// Conditions has the condition Ready.
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=workspace
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Namespace",type=string,JSONPath=`.status.namespace`
// +kubebuilder:printcolumn:name="Expires",type=string,JSONPath=`.status.expiresAt`
// +kubebuilder:printcolumn:name="Why",type=string,JSONPath=`.status.reason`
// +kubebuilder:printcolumn:name="Owner",type=string,JSONPath=`.spec.owner`

// EphemeralWorkspace is a place to test something that takes itself away. The operator creates a namespace with a
// quota, a database and an Ingress, and deletes it when its time is over or at the end of the working day.
type EphemeralWorkspace struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   EphemeralWorkspaceSpec   `json:"spec,omitempty"`
	Status EphemeralWorkspaceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// EphemeralWorkspaceList contains a list of EphemeralWorkspace.
type EphemeralWorkspaceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []EphemeralWorkspace `json:"items"`
}

func init() {
	SchemeBuilder.Register(&EphemeralWorkspace{}, &EphemeralWorkspaceList{})
}
