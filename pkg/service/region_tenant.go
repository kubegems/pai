package service

import (
	"context"

	"kubegems.io/pai/pkg/storage"
)

type RegionTenant struct {
	Base   `json:",inline"`
	Region string `json:"region"`
	Tenant string `json:"tenant"`
}

func (m *CoreService) ListRegionTenants(ctx context.Context, region string) ([]RegionTenant, error) {
	list := []RegionTenant{}
	if err := m.s.On(CondEqual("region", region)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ListTenantRegions(ctx context.Context, tenant string) ([]RegionTenant, error) {
	list := []RegionTenant{}
	if err := m.s.On(CondEqual("tenant", tenant)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) EnableRegionForTenant(ctx context.Context, region, tenant string) error {
	rt := &RegionTenant{
		Base: Base{
			Name:    region + "-" + tenant,
			Creator: UsernameFromContext(ctx),
		},
		Region: region,
		Tenant: tenant,
	}
	return applyStorage(ctx, m.s, rt.Name, rt)
}

func (m *CoreService) DisableRegionForTenant(ctx context.Context, region, tenant string) error {
	rt := &RegionTenant{Base: Base{Name: region + "-" + tenant}}
	return m.onRT(region, tenant).Delete(ctx, rt.Name, rt)
}

func (m *CoreService) onRT(region, tenant string) storage.Storage {
	return m.s.On(
		CondEqual("region", region),
		CondEqual("tenant", tenant),
	)
}
