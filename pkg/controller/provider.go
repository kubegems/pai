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

package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
)

type StorageProvider interface {
	SyncTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error
	RemoveTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error

	RemoveStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error
	SyncStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error
	SyncS3Info(ctx context.Context, ss *paiv1beta1.StorageSet) error
}

type NetworkProviderStatus struct {
	Message   string
	RolePorts map[string][]paiv1beta1.JobRolPortStatus
}

type NetworkProvider interface {
	SyncJobNetwork(ctx context.Context, job *paiv1beta1.Job) (*NetworkProviderStatus, error)
	RemoveJobNetwork(ctx context.Context, job *paiv1beta1.Job) error
}

type JobProviderStatus struct {
	FinishTimestamp  *metav1.Time
	RunningTimestamp *metav1.Time
	StartTimestamp   *metav1.Time
	Phase            paiv1beta1.JobPhase
	Message          string
	Roles            map[string]JobProviderRoleStatus
}

type JobProviderRoleStatus struct {
	Resources       corev1.ResourceRequirements
	DesiredReplicas int32 // desired replicas
	CurrentReplicas int32 // current replicas
	RunnigReplicas  int32 // running replicas
}

type JobProvider interface {
	// ExistsJob returns true if the job uuid if exists
	CheckJob(ctx context.Context, job *paiv1beta1.Job) (string, *JobProviderStatus, error)
	SyncJob(ctx context.Context, job *paiv1beta1.Job) error
	RemoveJob(ctx context.Context, job *paiv1beta1.Job) error
}
