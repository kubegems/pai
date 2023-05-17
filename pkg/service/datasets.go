package service

import (
	"context"

	"k8s.io/apimachinery/pkg/labels"
)

type DataSet = StorageSet[DataSetExtraInfo, any]

type DataSetExtraInfo struct {
	FromHuggingface *FromHuggingface `json:"fromHuggingface,omitempty" validate:"omitempty"`
	FromUrl         *FromUrl         `json:"fromUrl,omitempty" validate:"omitempty"`
}

func (m *CoreService) ListDatasets(ctx context.Context, region string, tenant string, labels labels.Selector,
) ([]DataSet, error) {
	return ListStorageSet[DataSetExtraInfo, any](ctx, m, region, tenant, StorageSetKindDataset, labels)
}

func (m *CoreService) CreateDataset(ctx context.Context, region string, tenant string, dataset *DataSet) error {
	dataset.Region, dataset.Tenant, dataset.Kind = region, tenant, StorageSetKindDataset
	return CreateStorageSet(ctx, m, dataset)
}

func (m *CoreService) UpdateDataset(ctx context.Context, region string, tenant string, dataset *DataSet) error {
	dataset.Region, dataset.Tenant, dataset.Kind = region, tenant, StorageSetKindDataset
	return UpdateStorageSet(ctx, m, dataset)
}

func (m *CoreService) GetDataset(ctx context.Context, region string, tenant string, name string) (*DataSet, error) {
	dataset := &DataSet{}
	dataset.Region, dataset.Tenant, dataset.Kind, dataset.Name = region, tenant, StorageSetKindDataset, name
	err := GetStorageSet(ctx, m, dataset)
	return dataset, err
}

func (m *CoreService) DeleteDataset(ctx context.Context, region string, tenant string, name string) error {
	ds := &DataSet{}
	ds.Region, ds.Tenant, ds.Kind, ds.Name = region, tenant, StorageSetKindDataset, name
	return DeleteStorageSet(ctx, m, ds)
}
