package service

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

// SKU 为平台预设的资源单元
type SKU struct {
	Base      `json:",inline"`
	Region    string              `json:"region" validate:"required"`
	Resources corev1.ResourceList `json:"resources" validate:"required"`
	Config    SKUConfig           `json:"config"`
}

type SKUConfig struct {
	FLOPS       resource.Quantity `json:"flops"`
	Price       float32           `json:"price" validate:"required,gt=0"` // unit price per hour
	Accelerator string            `json:"accelerator"`
}

func (m *CoreService) ListRegionSKUs(ctx context.Context, region string, opts request.ListOptions) ([]SKU, int64, error) {
	list := []SKU{}
	var total int64
	if err := m.s.On(CondEqual("region", region)).ListWithTotal(ctx, &list, &total, storage.WithListOptions(opts)...); err != nil {
		return nil, total, err
	}
	return list, total, nil
}

func (m *CoreService) CreateRegionSKU(ctx context.Context, region string, sku *SKU) error {
	sku.Region = region
	if err := m.s.On(CondEqual("region", region)).Create(ctx, sku.Name, sku); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) DeleteRegionSKU(ctx context.Context, region, name string) error {
	sku := &SKU{}
	sku.Name = name
	sku.Region = region
	if err := m.s.On(CondEqual("region", region)).Delete(ctx, name, sku); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) GetRegionSKU(ctx context.Context, region, name string) (*SKU, error) {
	sku := &SKU{}
	if err := m.s.On(CondEqual("region", region)).Get(ctx, name, sku); err != nil {
		return nil, err
	}
	return sku, nil
}

func (m *CoreService) UpdateRegionSKU(ctx context.Context, region, name string, sku *SKU) error {
	sku.Name = name
	sku.Region = region
	if err := m.s.On(CondEqual("region", region)).Update(ctx, name, sku); err != nil {
		return err
	}
	return nil
}
