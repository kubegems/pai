package v1beta1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
type Job struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   JobSpec   `json:"spec,omitempty"`
	Status JobStatus `json:"status,omitempty"`
}

type JobSpec struct {
	Paused    bool             `json:"paused,omitempty"`
	TTL       *metav1.Duration `json:"ttl,omitempty"` // max time to live
	Priotiry  string           `json:"priotiry,omitempty"`
	QueueName string           `json:"queueName,omitempty"`
	Roles     []JobRole        `json:"roles,omitempty"`
}

type JobRole struct {
	Name                 string            `json:"name,omitempty"`
	Image                string            `json:"image,omitempty"`
	Replicas             int64             `json:"replicas,omitempty"`
	StockKeepingUnitName string            `json:"stockKeepingUnitName,omitempty"`
	Command              []string          `json:"command,omitempty"`
	Mounts               []StorageSetMount `json:"mounts,omitempty"`
}

type StorageSetMount struct {
	Name     string `json:"name,omitempty"`
	Path     string `json:"path,omitempty"`
	Readonly bool   `json:"readonly,omitempty"`
}

type JobStatus struct {
	Message            string `json:"message,omitempty"`
	ObservedGeneration int64  `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true
type JobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Job `json:"items"`
}
