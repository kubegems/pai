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

type StorageSetSpec struct {
	// if true, this storage set is virtual, and will not create PVC
	IsVirtual bool              `json:"isVirtual,omitempty"`
	Capacity  resource.Quantity `json:"capacity,omitempty"`
}

type StorageSetStatus struct {
	ObservedGeneration        int64       `json:"observedGeneration,omitempty"`
	PersistentVolumeClaimName string      `json:"persistentVolumeClaimName,omitempty"`
	S3                        *S3Endpoint `json:"s3,omitempty"`
}

// +kubebuilder:object:root=true
type StorageSetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []StorageSet `json:"items"`
}
