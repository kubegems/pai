package v1beta1

import (
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced,shortName=sku
// +kubebuilder:subresource:status
type StockKeepingUnit struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   StockKeepingUnitSpec   `json:"spec,omitempty"`
	Status StockKeepingUnitStatus `json:"status,omitempty"`
}

type StockKeepingUnitSpec struct {
	Resources []StockKeepingUnitResource `json:"resources,omitempty"`
}

type StockKeepingUnitResource struct {
	Name     string            `json:"name,omitempty"` // e.g. "cpu", "memory" resource name
	Quantity resource.Quantity `json:"quantity,omitempty"`
	Product  string            `json:"product,omitempty"` // e.g. "Nvidia Tesla V100"
	Labels   map[string]string `json:"labels,omitempty"`  // node labels to match
}

type StockKeepingUnitStatus struct{}

// +kubebuilder:object:root=true
type StockKeepingUnitList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []StockKeepingUnit `json:"items"`
}
