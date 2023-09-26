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
// +kubebuilder:resource:scope=Namespaced,shortName=vc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="URL",type="string",JSONPath=".status.tensorboard.host",description="tensorboard url"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.tensorboard.reason",description="reason"
type VisualConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   VisualConfigSpec   `json:"spec,omitempty"`
	Status VisualConfigStatus `json:"status,omitempty"`
}

type VisualConfigSpec struct {
	// VisualConfig instance can be paused
	// +kubebuilder:default=false
	Paused bool `json:"paused,omitempty"`
	// +kubebuilder:validation:Required
	Owner            OwnerReference    `json:"ownerRef,omitempty"`
	PortExposureSpec *PortExposureSpec `json:"portExposure,omitempty"`
	TensorBoardSpec  *TensorBoardSpec  `json:"tensorboard,omitempty"`
}

type OwnerReference struct {
	// +kubebuilder:validation:Required
	APIVersion string `json:"apiVersion,omitempty"`
	// +kubebuilder:validation:Required
	Kind string `json:"kind,omitempty"`
	// +kubebuilder:validation:Required
	Name string `json:"name,omitempty"`
}

type PVCReference struct {
	// +kubebuilder:validation:Required
	Name string `json:"name,omitempty"`
	// +kubebuilder:validation:Required
	MountPath string `json:"mountPath,omitempty"`
}

type TensorBoardSpec struct {
	// +kubebuilder:default=true
	Enabled bool `json:"enabled,omitempty"`
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	LogDir string `json:"logDir,omitempty"`
	// optional, default to 6006
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +kubebuilder:default=6006
	Port int32 `json:"port,omitempty"`
	// optional, default to 2c2g
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
	// optional, default to paiuniversity/tensorboard:latest
	Image string `json:"image,omitempty"`
	// optional, default to Always
	// +kubebuilder:validation:Enum=Always;Never;IfNotPresent
	ImagePullPolicy corev1.PullPolicy `json:"imagePullPolicy,omitempty"`
	// +kubebuilder:validation:Required
	PVCReference PVCReference `json:"pvcRef,omitempty"`
	// +kubebuilder:validation:Required
	Command []string `json:"command,omitempty"`
}

type PortExposureSpec struct {
	// +kubebuilder:default=true
	Enabled bool `json:"enabled,omitempty"`
	// +kubebuilder:validation:Required
	Selector map[string]string `json:"selector,omitempty"`
	// +kubebuilder:validation:Required
	Ports []corev1.ServicePort `json:"ports,omitempty"`
}

type VisualConfigStatus struct {
	Message            string             `json:"message,omitempty"`
	Status             string             `json:"status,omitempty"`
	TensorBoardStatus  TensorBoardStatus  `json:"tensorboard,omitempty"`
	PortExposureStatus PortExposureStatus `json:"portExposure,omitempty"`
}

type TensorBoardStatus struct {
	// +kubebuilder:validation:Enum=Pending;Running;Succeeded;Failed;Unknown
	Phase string `json:"phase,omitempty"`
	Host  string `json:"host,omitempty"`
	Ready bool   `json:"ready,omitempty"`
}

type PortExposureStatus struct {
	Ready      bool                `json:"ready,omitempty"`
	PortStates []PortExposureState `json:"portStates,omitempty"`
}

type PortExposureState struct {
	Name string `json:"name,omitempty"`
	Port uint32 `json:"port,omitempty"`
	URL  string `json:"url,omitempty"`
}

// +kubebuilder:object:root=true
type VisualConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []VisualConfig `json:"items"`
}
