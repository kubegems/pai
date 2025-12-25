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
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type RegionTenant struct {
	Base   `json:",inline"`
	Region string                  `json:"region"`
	Spec   paiv1beta1.TenantSpec   `json:"spec"`
	Status paiv1beta1.TenantStatus `json:"status"`
}

func (rt *RegionTenant) From(tenant *paiv1beta1.Tenant, region string) {
	rt.Base.From(tenant)
	rt.Region = region
	rt.Spec = tenant.Spec
	rt.Status = tenant.Status
}

func (rt RegionTenant) To(tenant *paiv1beta1.Tenant) {
	rt.Base.To(tenant)
	tenant.Spec = *rt.Spec.DeepCopy()
	tenant.Status = *rt.Status.DeepCopy()
}

func (m *CoreService) IsRegionEnabledForTenant(ctx context.Context, region, tenant string) (bool, error) {
	if _, err := m.GetRegionTenant(ctx, region, tenant); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (m *CoreService) ListRegionTenants(ctx context.Context, region string) ([]RegionTenant, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	paitenantList := &paiv1beta1.TenantList{}
	if err := cli.List(ctx, paitenantList); err != nil {
		return nil, err
	}
	list := []RegionTenant{}
	for i := range paitenantList.Items {
		paitenant := &paitenantList.Items[i]
		rt := &RegionTenant{Region: region}
		rt.From(paitenant, region)
		list = append(list, *rt)
	}
	return list, nil
}

func (m *CoreService) GetRegionTenant(ctx context.Context, region, tenant string) (*RegionTenant, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}

	paitenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Namespace: m.options.Namespace}}
	rt := &RegionTenant{Region: region, Base: Base{Name: tenant}}
	rt.To(paitenant)

	if err := cli.Get(ctx, client.ObjectKeyFromObject(paitenant), paitenant); err != nil {
		return nil, err
	}
	rt.From(paitenant, region)
	return rt, nil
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

func (m *CoreService) CreateRegionTenant(ctx context.Context, rt *RegionTenant) error {
	cli, err := m.c.ClientOf(rt.Region)
	if err != nil {
		return err
	}
	paitenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Namespace: m.options.Namespace}}
	rt.To(paitenant)
	return cli.Create(ctx, paitenant)
}

func (m *CoreService) UpdateRegionTenant(ctx context.Context, rt *RegionTenant) error {
	cli, err := m.c.ClientOf(rt.Region)
	if err != nil {
		return err
	}
	paitenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{
		Namespace: m.options.Namespace,
		Name:      rt.ObjectName(),
	}}
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, paitenant, func() error {
		rt.To(paitenant)
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) EnableRegionVirtualTenant(ctx context.Context, region, tenant string) error {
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
		if paitenant.Annotations == nil {
			paitenant.Annotations = map[string]string{}
		}
		paitenant.Annotations[pai.AnnotationTenanIsVirtual] = "true"
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) DeleteRegionTenant(ctx context.Context, region, tenant string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	paitenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Namespace: m.options.Namespace}}
	rt := &RegionTenant{Region: region, Base: Base{Name: tenant}}
	rt.To(paitenant)
	return client.IgnoreNotFound(cli.Delete(ctx, paitenant))
}
