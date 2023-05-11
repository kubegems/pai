package v1beta1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
type Job struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   JobSpec   `json:"spec,omitempty"`
	Status JobStatus `json:"status,omitempty"`
}

type JobSpec struct {
	Paused    bool             `json:"paused,omitempty"`
	TTL       *metav1.Duration `json:"ttl,omitempty"` // max time to live
	Priotiry  string           `json:"priotiry,omitempty"`
	QueueName string           `json:"queueName,omitempty"`
	Roles     []JobRole        `json:"roles,omitempty"`
}

type JobRole struct {
	Name                 string            `json:"name,omitempty"`
	Image                string            `json:"image,omitempty"`
	Replicas             int64             `json:"replicas,omitempty"`
	StockKeepingUnitName string            `json:"stockKeepingUnitName,omitempty"`
	NodeSelector         map[string]string `json:"nodeSelector,omitempty"`
	Command              []string          `json:"command,omitempty"`
	Mounts               []StorageSetMount `json:"mounts,omitempty"`
	Ports                []JobSpecPort     `json:"ports,omitempty"`
}

type JobSpecPort struct {
	Name   string             `json:"name,omitempty"`
	Port   int32              `json:"port,omitempty"`
	Access *JobSpecPortAccess `json:"access,omitempty"`
}

type JobAccessType string

const (
	JobAccessTypeNone JobAccessType = ""
	JobAccessTypeHTTP JobAccessType = "HTTP"
	JobAccessTypeSSH  JobAccessType = "SSH"
)

type JobSpecPortAccess struct {
	Type     JobAccessType `json:"type,omitempty"`
	Host     string        `json:"host,omitempty"`
	Username string        `json:"username,omitempty"`
	Password string        `json:"password,omitempty"`
}

type StorageSetMount struct {
	Name     string `json:"name,omitempty"`
	Path     string `json:"path,omitempty"`
	Readonly bool   `json:"readonly,omitempty"`
}

type JobStatus struct {
	Message            string          `json:"message,omitempty"`
	Roles              []JobRoleStatus `json:"roles,omitempty"`
	ObservedGeneration int64           `json:"observedGeneration,omitempty"`
}

type JobRoleStatus struct {
	Ports []JobRolPortStatus `json:"ports,omitempty"`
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
