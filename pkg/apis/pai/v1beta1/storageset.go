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
}

type StorageSetStatus struct {
	State   StorageProviderState `json:"state,omitempty"`
	Message string               `json:"message,omitempty"`
	// +patchMergeKey=name
	// +patchStrategy=merge
	DownloaderStates []StorageDownloaderState `json:"downloaderStates,omitempty"`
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

const (
	StorageSetConfigKeyCapacity = "capacity"
	StorageSetConfigKeyReadOnly = "readOnly"
)

type StorageProviderConfig map[string]string

type StorageProviderState struct {
	Kind   StorageProviderKind `json:"kind,omitempty"`
	Status map[string]string   `json:"status,omitempty"`
}

type StorageDownloader struct {
	Name string `json:"name,omitempty"`
	// +kubebuilder:default=Default
	Kind   StorageDownloaderKind   `json:"kind,omitempty"`
	Config StorageDownloaderConfig `json:"config,omitempty"`
}

type StorageDownloaderKind string

const (
	StorageDownloaderKindDefault        StorageDownloaderKind = "Default"
	StorageDownloaderKindGit            StorageDownloaderKind = "Git"
	StorageDownloaderKindURI            StorageDownloaderKind = "URI"
	StorageDownloaderKindHDFS           StorageDownloaderKind = "HDFS"
	StorageDownloaderKindHuggingFace    StorageDownloaderKind = "HuggingFace"
	StorageDownloaderKindModelScope     StorageDownloaderKind = "ModelScope"
	StorageDownloaderKindModelx         StorageDownloaderKind = "ModelX"
	StorageDownloaderKindPythonEnv      StorageDownloaderKind = "PythonEnv"
	StorageDownloaderKindCopyData       StorageDownloaderKind = "CopyData"
	StorageDownloaderKindModelPub       StorageDownloaderKind = "ModelPub"
	StorageDownloaderKindModelPubTask   StorageDownloaderKind = "ModelPubTask" // 一键发布任务
	StorageDownloaderKindWarmUp         StorageDownloaderKind = "WarmUp"
	StorageDownloaderKindClone          StorageDownloaderKind = "Clone"
	StorageDownloaderKindMoha           StorageDownloaderKind = "Moha"
	StorageDownloaderKindGeneralization StorageDownloaderKind = "Generalization" // 数据集泛化任务
)

type StorageDownloaderConfig map[string]string

const StorageDownloaderConfigPaused = "paused"

const StorageDownloaderConfigMaxRetry = "max-retry"

const DownloaderPhaseStopped = "Stopped"

type StorageDownloaderState struct {
	StorageDownloader   `json:",inline"`
	Message             string       `json:"message,omitempty"`
	PodName             string       `json:"podName,omitempty"`
	StartTimestamp      *metav1.Time `json:"startTimestamp,omitempty"`
	CompletionTimestamp *metav1.Time `json:"completionTimestamp,omitempty"`
	PodStatus           string       `json:"podStatus,omitempty"`
	RestartCount        int32        `json:"restartCount,omitempty"`
}

// +kubebuilder:object:root=true
type StorageSetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []StorageSet `json:"items"`
}
