package service

import (
	"context"
)

type Tenant struct {
	Base `json:",inline"`
}

func (m *CoreService) ListTenants(ctx context.Context) ([]Tenant, error) {
	list := []Tenant{}
	if err := m.s.List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) GetTenant(ctx context.Context, name string) (*Tenant, error) {
	tenant := &Tenant{}
	if err := m.s.Get(ctx, name, tenant); err != nil {
		return nil, err
	}
	return tenant, nil
}

func (m *CoreService) CreateTenant(ctx context.Context, tenant *Tenant) error {
	return m.s.Create(ctx, tenant.Name, tenant)
}

func (m *CoreService) UpdateTenant(ctx context.Context, tenant *Tenant) error {
	return m.s.Update(ctx, tenant.Name, tenant)
}
