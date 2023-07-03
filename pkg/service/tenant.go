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
