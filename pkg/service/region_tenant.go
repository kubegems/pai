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
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

func (m *CoreService) IsRegionEnabledForTenant(ctx context.Context, region, tenant string) (bool, error) {
	paitenant, err := m.GetRegionTenant(ctx, region, tenant)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return paitenant.DeletionTimestamp == nil, nil
}

func (m *CoreService) GetRegionTenant(ctx context.Context, region, tenant string) (*paiv1beta1.Tenant, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	paitenant := &paiv1beta1.Tenant{
		ObjectMeta: metav1.ObjectMeta{
			Name:      tenant,
			Namespace: m.options.Namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(paitenant), paitenant); err != nil {
		return nil, err
	}
	return paitenant, nil
}

// check region and tenant exists
func (m *CoreService) CheckRegionTenant(ctx context.Context, region, tenant string) error {
	if region == "" {
		return fmt.Errorf("region cannot be empty")
	}
	if tenant == "" {
		return fmt.Errorf("tenant cannot be empty")
	}
	if _, err := m.GetTenant(ctx, tenant); err != nil {
		return err
	}
	if _, err := m.GetRegion(ctx, region); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) EnableRegionForTenant(ctx context.Context, region, tenant string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	paitenant := &paiv1beta1.Tenant{
		ObjectMeta: metav1.ObjectMeta{
			Name:      tenant,
			Namespace: m.options.Namespace,
		},
	}
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, paitenant, func() error {
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) DisableRegionForTenant(ctx context.Context, region, tenant string) error {
	paitenant := &paiv1beta1.Tenant{
		ObjectMeta: metav1.ObjectMeta{
			Name:      tenant,
			Namespace: m.options.Namespace,
		},
	}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	return client.IgnoreNotFound(cli.Delete(ctx, paitenant))
}
