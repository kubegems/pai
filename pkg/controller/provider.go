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
