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
	StorageProvider `json:",inline"`
	// +patchMergeKey=name
	// +patchStrategy=merge
	Downloaders []StorageDownloader `json:"downloaders,omitempty"`

	Capacity resource.Quantity `json:"capacity,omitempty"` // Deprecated: use StorageProviderConfig instead
}

type StorageSetStatus struct {
	State StorageProviderState `json:"state,omitempty"`

	// +patchMergeKey=name
	// +patchStrategy=merge
	DownloaderStates []StorageDownloaderState `json:"downloaderStates,omitempty" patchStrategy:"merge" patchMergeKey:"name"`

	ObservedGeneration        int64       `json:"observedGeneration,omitempty"`
	PersistentVolumeClaimName string      `json:"persistentVolumeClaimName,omitempty"`
	S3                        *S3Endpoint `json:"s3,omitempty"`
}

type StorageProviderKind string

const (
	StorageProviderKindPersistentVolumeClaim StorageProviderKind = "PersistentVolumeClaim"
	StorageProviderKindGit                   StorageProviderKind = "Git"
)

type StorageProvider struct {
	// +kubebuilder:default=PersistentVolumeClaim
	Kind   StorageProviderKind   `json:"kind,omitempty"`
	Config StorageProviderConfig `json:"config,omitempty"`
}

type StorageProviderConfig map[string]string

type StorageProviderState struct {
	Kind   StorageProviderKind   `json:"kind,omitempty"`
	Config StorageProviderConfig `json:"config,omitempty"`
}

type StorageDownloader struct {
	Name   string                  `json:"name,omitempty"`
	Kind   StorageDownloaderKind   `json:"kind,omitempty"`
	Config StorageDownloaderConfig `json:"config,omitempty"`
}

type StorageDownloaderKind string

const (
	StorageDownloaderKindDefault StorageDownloaderKind = "Default"
)

type StorageDownloaderConfig map[string]string

type StorageDownloaderState struct {
	Name string `json:"name,omitempty"`
	// +kubebuilder:default=Default
	Kind   StorageDownloaderKind   `json:"kind,omitempty"`
	Config StorageDownloaderConfig `json:"config,omitempty"`

	Message             string       `json:"message,omitempty"`
	StartTimestamp      *metav1.Time `json:"startTimestamp,omitempty"`
	CompletionTimestamp *metav1.Time `json:"completionTimestamp,omitempty"`
}

// +kubebuilder:object:root=true
type StorageSetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []StorageSet `json:"items"`
}
