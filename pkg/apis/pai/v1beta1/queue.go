package v1beta1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
type Queue struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   QueueSpec   `json:"spec,omitempty"`
	Status QueueStatus `json:"status,omitempty"`
}

type QueueSpec struct {
	// +kubebuilder:validation:Minimum=1
	Weight        int32          `json:"weight,omitempty"`
	ReclaimPolicy *ReclaimPolicy `json:"reclaimPolicy,omitempty"`
}

type ReclaimPolicy string

const (
	ReclaimPolicyDefault       ReclaimPolicy = "Default"
	ReclaimPolicyAllowEviction ReclaimPolicy = "AllowEviction" // allow eviction of pods using this queue
)

type QueueStatus struct{}

// +kubebuilder:object:root=true
type QueueList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Queue `json:"items"`
}
