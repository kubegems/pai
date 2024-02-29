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

	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
)

type StorageProvider interface {
	SyncTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error
	RemoveTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error

	RemoveStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error
	SyncStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error
	SyncS3Info(ctx context.Context, ss *paiv1beta1.StorageSet) error
}

type NetworkProvider interface {
	SyncJobNetwork(ctx context.Context, job *paiv1beta1.Job) error
	RemoveJobNetwork(ctx context.Context, job *paiv1beta1.Job) error
}

type JobProvider interface {
	SyncJob(ctx context.Context, job *paiv1beta1.Job) error
	CheckJob(ctx context.Context, job *paiv1beta1.Job) error
	RemoveJob(ctx context.Context, job *paiv1beta1.Job) error
}
