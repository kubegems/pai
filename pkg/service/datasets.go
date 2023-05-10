package service

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

type DataSet = StorageSet[DataSetExtraInfo, any]

type DataSetExtraInfo struct {
	FromHuggingface *FromHuggingface `json:"fromHuggingface,omitempty" validate:"omitempty"`
	FromURL         *FromURL         `json:"fromURL,omitempty" validate:"omitempty"`
}

func (m *CoreService) ListDatasets(ctx context.Context, region string, tenant string,
	opts request.ListOptions,
) ([]DataSet, int64, error) {
	return ListStorageSet[DataSetExtraInfo, any](ctx, m, region, tenant, StorageSetKindDataset, storage.ListOptions{
		Page:   opts.Page,
		Size:   opts.Size,
		Order:  opts.Sort,
		Search: opts.Search,
	})
}

func (m *CoreService) CreateDataset(ctx context.Context, region string, tenant string, dataset *DataSet) error {
	dataset.Region, dataset.Tenant, dataset.Kind = region, tenant, StorageSetKindDataset
	return CreateStorageSet(ctx, m, dataset, StorageSetOptions{CreatePvc: true})
}

func (m *CoreService) UpdateDataset(ctx context.Context, region string, tenant string, dataset *DataSet) error {
	dataset.Region, dataset.Tenant, dataset.Kind = region, tenant, StorageSetKindDataset
	return UpdateStorageSet(ctx, m, dataset, StorageSetOptions{CreatePvc: true})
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

func (extra DataSetExtraInfo) InitDataContainerSpec() *v1.Container {
	if extra.FromHuggingface != nil {
		return extra.FromHuggingface.container()
	}
	if extra.FromURL != nil {
		return extra.FromURL.container()
	}
	return nil
}

// genInitDataJob 生成初始化数据集的job
// func (ds *DataSet) genInitDataJob() *batchv1.Job {
// 	if ds.DataSetExtraInfo == nil {
// 		return nil
// 	}
// 	job := ds.genEmptyJob()
// 	if ds.DataSetExtraInfo.FromHuggingface != nil {
// 		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ds.DataSetExtraInfo.FromHuggingface.container())
// 	}
// 	if ds.DataSetExtraInfo.FromURL != nil {
// 		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ds.DataSetExtraInfo.FromURL.container())
// 	}
// 	if len(job.Spec.Template.Spec.Containers) == 0 {
// 		return nil
// 	}
// 	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, ds.pvcVolume())
// 	job.SetName(JobPrefixInitDataSet + ds.pvcName())
// 	return job
// }
