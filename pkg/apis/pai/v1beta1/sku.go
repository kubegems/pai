package v1beta1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced,shortName=sku
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="SoldOut",type="string",JSONPath=".status.soldOut"
type StockKeepingUnit struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   StockKeepingUnitSpec   `json:"spec,omitempty"`
	Status StockKeepingUnitStatus `json:"status,omitempty"`
}

type StockKeepingUnitSpec struct {
	// Price is the per hour price of the SKU
	// 10000 means 1.00 CNY/hour
	Price     int                        `json:"price,omitempty"`
	Resources []StockKeepingUnitResource `json:"resources,omitempty"`
}

type StockKeepingUnitResource struct {
	Name        corev1.ResourceName `json:"name,omitempty"` // e.g. "cpu", "memory" resource name
	Quantity    resource.Quantity   `json:"quantity,omitempty"`
	Labels      map[string]string   `json:"labels,omitempty"`      // node labels to match
	Annotations map[string]string   `json:"annotations,omitempty"` // anonoations to describe the resource
}

type StockKeepingUnitStatus struct {
	SoldOut bool `json:"soldOut"`
}

// +kubebuilder:object:root=true
type StockKeepingUnitList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []StockKeepingUnit `json:"items"`
}
