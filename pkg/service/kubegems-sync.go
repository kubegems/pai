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

func (m *CoreService) CheckEnabled(ctx context.Context, regionname, tenantname string) (bool, error) {
	_, ok := m.someCache.regionstenantenabled.Load(regionname + "@" + tenantname)
	if ok {
		return true, nil
	}
	if err := m.CheckSyncTenant(ctx, tenantname); err != nil {
		return false, err
	}
	ok, err := m.IsRegionEnabledForTenant(ctx, regionname, tenantname)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	m.someCache.regionstenantenabled.Store(regionname+"@"+tenantname, struct{}{})
	return true, nil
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

func (m *CoreService) CheckSyncRegionVirtualTenant(ctx context.Context, regionname string, tenantname string) error {
	_, ok := m.someCache.regionstenantenabled.Load(regionname + "@" + tenantname)
	if ok {
		return nil
	}
	ok, err := m.IsRegionEnabledForTenant(ctx, regionname, tenantname)
	if err != nil {
		return err
	}
	if !ok {
		if err := m.EnableRegionVirtualTenant(ctx, regionname, tenantname); err != nil {
			return err
		}
	}
	m.someCache.regionstenantenabled.Store(regionname+"@"+tenantname, struct{}{})
	return nil
}
