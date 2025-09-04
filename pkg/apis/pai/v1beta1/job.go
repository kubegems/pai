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
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
// +kubebuilder:subresource:scale:specpath=.spec.replicas,statuspath=.status.replicas,selectorpath=.status.selector
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.state.phase",description="Job phase"
// +kubebuilder:printcolumn:name="Replicas",type="integer",JSONPath=".status.replicas",description="Job replicas"
type Job struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   JobSpec   `json:"spec,omitempty"`
	Status JobStatus `json:"status,omitempty"`
}

type JobSpec struct {
	// replicas is the number of desired replicas of the last role if it is specified.
	// the design proposal is to support HPA on the last role.
	Replicas              *int32               `json:"replicas,omitempty"`
	Paused                bool                 `json:"paused,omitempty"`
	TTL                   *metav1.Duration     `json:"ttl,omitempty"` // max time to live
	PriorityName          string               `json:"priorityName,omitempty"`
	QueueName             string               `json:"queueName,omitempty"`
	Roles                 []JobRole            `json:"roles,omitempty"`
	HistoryLimit          int                  `json:"historyLimit,omitempty"`
	NetworkAttachmentName string               `json:"networkAttachmentName,omitempty"`
	NetworkRequirement    *NetworkRequirement  `json:"networkRequirement,omitempty"`
	DistributionSpec      *JobDistributionSpec `json:"distributionSpec,omitempty"`
}

type JobRole struct {
	Name                 string                        `json:"name,omitempty"`
	Annotations          map[string]string             `json:"annotations,omitempty"`
	Labels               map[string]string             `json:"labels,omitempty"`
	Image                string                        `json:"image,omitempty"`
	ImagePullPolicy      corev1.PullPolicy             `json:"imagePullPolicy,omitempty"`
	ImagePullSecrets     []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`
	Replicas             int64                         `json:"replicas,omitempty"`
	RestartPolicy        corev1.RestartPolicy          `json:"restartPolicy,omitempty"`
	StockKeepingUnitName string                        `json:"stockKeepingUnitName,omitempty"`
	Resources            corev1.ResourceRequirements   `json:"resources,omitempty"`
	NodeSelector         map[string]string             `json:"nodeSelector,omitempty"`
	Affinity             *corev1.Affinity              `json:"affinity,omitempty"`
	SHMSize              resource.Quantity             `json:"shmSize,omitempty"`
	Command              []string                      `json:"command,omitempty"`
	Args                 []string                      `json:"args,omitempty"`
	Privileged           bool                          `json:"privileged,omitempty"`
	WorkingDir           string                        `json:"workingDir,omitempty"`
	Configs              []ConfigFile                  `json:"configs,omitempty"`
	Mounts               []StorageSetMount             `json:"mounts,omitempty"`
	Env                  []corev1.EnvVar               `json:"env,omitempty"`
	Ports                []JobSpecPort                 `json:"ports,omitempty"`
	Lifecycle            *corev1.Lifecycle             `json:"lifecycle,omitempty"`
	HostNetwork          bool                          `json:"hostNetwork,omitempty"`
	User                 *JobRoleUser                  `json:"user,omitempty"`
	PodSpec              *corev1.PodSpec               `json:"podSpec,omitempty"` // remove validation
}

type JobRoleUser struct {
	UID *int64 `json:"uid,omitempty"`
	// GID is optional, if not set, will be the same as UID
	// if set, auto set fsGroup to GID
	GID *int64 `json:"gid,omitempty"`
}

type NetworkRequirementPolicy string

const (
	NetworkRequirementPolicyRequired  NetworkRequirementPolicy = "Required"  // the role must have a network policy defined
	NetworkRequirementPolicyPreferred NetworkRequirementPolicy = "Preferred" // the role can have a network policy defined
	NetworkRequirementPolicyNone      NetworkRequirementPolicy = "None"      // the role does not require a network policy
)

type NetworkRequirement struct {
	// Policy defines the network policy for the role.
	Policy NetworkRequirementPolicy `json:"policy,omitempty"`
	// AllowCrossNetworkLevel indicates the max level of cross network allowed for the role.
	AllowCrossNetworkLevel int `json:"allowCrossNetworkLevel,omitempty"` // allow cross network level, 0: no, 1: yes
}

type ConfigFile struct {
	// +kubebuilder:validation:Required
	Path  string `json:"path,omitempty"`
	Value string `json:"value,omitempty"`
}

type JobDistributionSpec struct {
	Enabled bool            `json:"enabled,omitempty"`
	Image   string          `json:"image,omitempty"`
	Env     []corev1.EnvVar `json:"env,omitempty"`
}

type JobSpecPort struct {
	Name   string             `json:"name,omitempty"`
	Port   int32              `json:"port,omitempty"`
	Access *JobSpecPortAccess `json:"access,omitempty"`
}

type JobAccessType string

const (
	JobAccessTypeNone  JobAccessType = ""
	JobAccessTypeHTTP  JobAccessType = "HTTP"
	JobAccessTypeHTTPS JobAccessType = "HTTPS"
	JobAccessTypeSSH   JobAccessType = "SSH"
)

type JobSpecPortAccess struct {
	Type     JobAccessType `json:"type,omitempty"`
	Host     string        `json:"host,omitempty"`
	Username string        `json:"username,omitempty"`
	Password string        `json:"password,omitempty"`
}

type StorageSetMount struct {
	Annotations map[string]string `json:"annotations,omitempty"`
	Name        string            `json:"name,omitempty"`
	Path        string            `json:"path,omitempty"`
	Readonly    bool              `json:"readonly,omitempty"`
}

type JobStatus struct {
	Replicas           int32                `json:"replicas,omitempty"`
	Selector           string               `json:"selector,omitempty"` // scale subresource selector
	Conditions         []JobStatusCondition `json:"conditions,omitempty"`
	Roles              []JobRoleStatus      `json:"roles,omitempty"`
	State              JobStatusState       `json:"state,omitempty"`
	History            []JobStatusState     `json:"history,omitempty"`
	Message            string               `json:"message,omitempty"`
	ObservedGeneration int64                `json:"observedGeneration,omitempty"`
}

type JobConditionType string

const (
	JobSummited  JobConditionType = "Summited"
	JobQueued    JobConditionType = "Queued"
	JobScheduled JobConditionType = "Scheduled"
	JobRunning   JobConditionType = "Running"
	JobSucceeded JobConditionType = "Succeeded"
)

type JobStatusCondition struct {
	Type               JobConditionType       `json:"type,omitempty"`
	Status             corev1.ConditionStatus `json:"status,omitempty"`
	LastTransitionTime metav1.Time            `json:"lastTransitionTime,omitempty"`
	Reason             string                 `json:"reason,omitempty"`
	Message            string                 `json:"message,omitempty"`
}

type JobPhase string

const (
	JobPhasePaused    JobPhase = "Paused"
	JobPhasePending   JobPhase = "Pending"
	JobPhaseQueued    JobPhase = "Queued"
	JobPhaseScheduled JobPhase = "Scheduled"
	JobPhaseRunning   JobPhase = "Running"
	JobPhaseFailed    JobPhase = "Failed"
	JobPhaseCompleted JobPhase = "Completed"
	JobPhaseUnknown   JobPhase = "Unknown"
)

type JobStatusState struct {
	LastTransitionTime metav1.Time  `json:"lastTransitionTime,omitempty"`
	StartTimestamp     *metav1.Time `json:"startTimestamp,omitempty"`
	RunningTimestamp   *metav1.Time `json:"runningTimestamp,omitempty"` // job is come into running state
	FinishTimestamp    *metav1.Time `json:"finishTimestamp,omitempty"`
	Phase              JobPhase     `json:"phase,omitempty"`
	Reason             string       `json:"reason,omitempty"`
}

type ReplicasStatus struct {
	Desired int32 `json:"desired,omitempty"`
	Current int32 `json:"current,omitempty"`
	Running int32 `json:"running,omitempty"`
}

type JobRoleStatus struct {
	Name      string                      `json:"name,omitempty"`
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
	Ports     []JobRolPortStatus          `json:"ports,omitempty"`
	Replicas  ReplicasStatus              `json:"replicas,omitempty"`
}

type JobRolPortStatus struct {
	Name   string             `json:"name,omitempty"`
	Port   int32              `json:"port,omitempty"`
	Access *JobSpecPortAccess `json:"access,omitempty"`
}

// +kubebuilder:object:root=true
type JobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Job `json:"items"`
}
