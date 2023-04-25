package service

import (
	"context"
)

type Dataset struct {
	Base   `json:",inline"`
	Region string `json:"region" validate:"required"`
	Tenant string `json:"tenant" validate:"required"`
	Size   string `json:"size" validate:"required,disksize"`
}

func (m *CoreService) ListDatasets(ctx context.Context, region string, tenant string) ([]Dataset, error) {
	list := []Dataset{}
	if err := m.onRT(region, tenant).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ApplyDataset(ctx context.Context, region string, tenant string, dataset *Dataset) error {
	dataset.Region = region
	dataset.Tenant = tenant
	return applyStorage(ctx, m.onRT(region, tenant), dataset.Name, dataset)
}

func (m *CoreService) GetDataset(ctx context.Context, region string, tenant string, name string) (*Dataset, error) {
	dataset := &Dataset{}
	if err := m.onRT(region, tenant).Get(ctx, name, dataset); err != nil {
		return nil, err
	}
	return dataset, nil
}

func (m *CoreService) DeleteDataset(ctx context.Context, region string, tenant string, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &Dataset{})
}
