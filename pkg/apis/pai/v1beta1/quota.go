package v1beta1

import (
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
type Quota struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   QuotaSpec   `json:"spec,omitempty"`
	Status QuotaStatus `json:"status,omitempty"`
}

type QuotaSpec struct {
	Limits []Limit `json:"limits,omitempty"`
}

type QuotaStatus struct {
	Message      string        `json:"message,omitempty"`
	LimitsStatus []LimitStatus `json:"limits,omitempty"`
}

type LimitStatus struct {
	Limit `json:",inline"`
	Used  resource.Quantity `json:"used,omitempty"`
}

type Limit struct {
	APIVersion string               `json:"apiVersion,omitempty"`
	Kind       string               `json:"kind,omitempty"`
	Selector   metav1.LabelSelector `json:"selector,omitempty"`
	FieldPath  string               `json:"fieldPath,omitempty"` // jsonpath of the field to match on
	Limit      resource.Quantity    `json:"limit,omitempty"`
}

// +kubebuilder:object:root=true
type QuotaList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Quota `json:"items"`
}
