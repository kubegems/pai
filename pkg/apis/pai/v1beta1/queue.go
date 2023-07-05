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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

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
	Weight  int32               `json:"weight,omitempty"`
	Request corev1.ResourceList `json:"request,omitempty"`
	Limit   corev1.ResourceList `json:"limit,omitempty"`
	// Deprecated: Use Limit instead
	Capability    corev1.ResourceList `json:"capability,omitempty"`
	ReclaimPolicy ReclaimPolicy       `json:"reclaimPolicy,omitempty"`
}

type ReclaimPolicy string

const (
	ReclaimPolicyDeny  ReclaimPolicy = "Deny"
	ReclaimPolicyAllow ReclaimPolicy = "Allow"
)

type QueueStatus struct {
	Allocated corev1.ResourceList `json:"allocated,omitempty"`
}

// +kubebuilder:object:root=true
type QueueList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Queue `json:"items"`
}
