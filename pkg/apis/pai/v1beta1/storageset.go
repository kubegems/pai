package v1beta1

import (
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
type StorageSet struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   StorageSetSpec   `json:"spec,omitempty"`
	Status StorageSetStatus `json:"status,omitempty"`
}

type StorageProviderKind string

const (
	StorageProviderKindDefault               StorageProviderKind = ""
	StorageProviderKindPersistentVolumeClaim StorageProviderKind = "PersistentVolumeClaim"
	StorageProviderKindGit                   StorageProviderKind = "Git"
)

type StorageSetSpec struct {
	Kind     StorageProviderKind   `json:"kind,omitempty"`
	Config   StorageProviderConfig `json:"config,omitempty"`
	Capacity resource.Quantity     `json:"capacity,omitempty"` // allowed capacity
}

type StorageProviderConfig map[string]string

type StorageSetStatus struct {
	ObservedGeneration        int64                `json:"observedGeneration,omitempty"`
	State                     StorageProviderState `json:"state,omitempty"`
	PersistentVolumeClaimName string               `json:"persistentVolumeClaimName,omitempty"`
	S3                        *S3Endpoint          `json:"s3,omitempty"`
}

type StorageProviderState map[string]string

// +kubebuilder:object:root=true
type StorageSetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []StorageSet `json:"items"`
}
