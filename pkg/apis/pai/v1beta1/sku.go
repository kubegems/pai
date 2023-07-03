// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package v1beta1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced,shortName=sku
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Available",type="string",JSONPath=".status.available"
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
	Request     resource.Quantity   `json:"request,omitempty"`
	Limit       resource.Quantity   `json:"limit,omitempty"`
	Quantity    resource.Quantity   `json:"quantity,omitempty"`    // Deprecated: use Limit instead
	Labels      map[string]string   `json:"labels,omitempty"`      // node labels to match
	Annotations map[string]string   `json:"annotations,omitempty"` // anonoations to describe the resource
}

type StockKeepingUnitStatus struct {
	Conditions []StockKeepingUnitCondition `json:"conditions,omitempty"`
	Available  bool                        `json:"available"`
}

type StockKeepingUnitConditionType string

const (
	StockKeepingUnitConditionTypeAvailable StockKeepingUnitConditionType = "Available"
)

type StockKeepingUnitCondition struct {
	Type               StockKeepingUnitConditionType `json:"type"`
	Status             corev1.ConditionStatus        `json:"status"`
	LastTransitionTime metav1.Time                   `json:"lastTransitionTime,omitempty"`
	Reason             string                        `json:"reason,omitempty"`
	Details            []SkuMatchDetail              `json:"details,omitempty"`
}

type SkuMatchDetail struct {
	NodeName string         `json:"nodeName,omitempty"`
	Reason   SkuMatchReason `json:"reason,omitempty"`
	Value    string         `json:"value,omitempty"`
}

type SkuMatchReason string

const (
	ReasonLabelNotMatch        SkuMatchReason = "labels not match"
	ReasonInsufficientResource SkuMatchReason = "insufficient resource"
)

// +kubebuilder:object:root=true
type StockKeepingUnitList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []StockKeepingUnit `json:"items"`
}
