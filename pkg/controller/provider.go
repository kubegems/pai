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
