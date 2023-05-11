package service

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/storage"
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
	exists := paitenant.DeepCopy()
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, exists, func() error {
		exists.Labels = paitenant.Labels
		exists.Annotations = paitenant.Annotations
		exists.Spec = paitenant.Spec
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

func (m *CoreService) onRT(region, tenant string) storage.Storage {
	return m.s.On(
		CondEqual("region", region),
		CondEqual("tenant", tenant),
	)
}
