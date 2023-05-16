package service

import (
	"context"
	"sync"

	"kubegems.io/pai/pkg/storage"
)

type SomeCaches struct {
	tenantssynced        sync.Map
	regionstenantenabled sync.Map
}

func (m *CoreService) CheckSync(ctx context.Context, regionname, tenantname string) error {
	if err := m.CheckSyncTenant(ctx, tenantname); err != nil {
		return err
	}
	if err := m.CheckSyncTenantRegion(ctx, regionname, tenantname); err != nil {
		return err
	}
	return nil
}

// check if the tenant is sync from the kubegems
func (m *CoreService) CheckSyncTenant(ctx context.Context, tenantname string) error {
	if _, ok := m.someCache.tenantssynced.Load(tenantname); ok {
		return nil
	}
	// check local exists
	if _, err := m.GetTenant(ctx, tenantname); err != nil {
		if !storage.IsNotFound(err) {
			return err
		}
		// not found, check remote
		tenant, err := m.c.GetTenant(ctx, tenantname)
		if err != nil {
			return err
		}
		if err := m.CreateTenant(ctx, tenant); err != nil {
			return err
		}
	}
	m.someCache.tenantssynced.Store(tenantname, struct{}{})
	return nil
}

func (m *CoreService) CheckSyncTenantRegion(ctx context.Context, regionname string, tenantname string) error {
	_, ok := m.someCache.regionstenantenabled.Load(regionname + "@" + tenantname)
	if ok {
		return nil
	}
	ok, err := m.IsRegionEnabledForTenant(ctx, regionname, tenantname)
	if err != nil {
		return err
	}
	if !ok {
		if err := m.EnableRegionForTenant(ctx, regionname, tenantname); err != nil {
			return err
		}
	}
	m.someCache.regionstenantenabled.Store(regionname+"@"+tenantname, struct{}{})
	return nil
}
