package service

import (
	"context"

	batchv1 "k8s.io/api/batch/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

type DataSet struct {
	StorageSet       `json:",inline"`
	DataSetExtraInfo *DataSetExtraInfo `json:"extra,omitempty" validate:"omitempty"`
}

type DataSetExtraInfo struct {
	FromHuggingface *FromHuggingface `json:"fromHuggingface,omitempty" validate:"omitempty"`
	FromURL         *FromURL         `json:"fromURL,omitempty" validate:"omitempty"`
}

func (m *CoreService) ListDatasets(ctx context.Context,
	region string, tenant string, opts request.ListOptions,
) ([]DataSet, int64, error) {
	list := []DataSet{}
	var total int64
	if err := m.onRT(region, tenant).ListWithTotal(ctx, &list, &total, storage.WithListOptions(opts)...); err != nil {
		return nil, total, err
	}
	return list, total, nil
}

func (m *CoreService) CreateDataset(ctx context.Context, region string, tenant string, dataset *DataSet) error {
	dataset.Region = region
	dataset.Tenant = tenant
	return m.onRT(region, tenant).Create(ctx, dataset.Name, dataset)
}

func (m *CoreService) ApplyDataset(ctx context.Context, region string, tenant string, dataset *DataSet) error {
	dataset.Region = region
	dataset.Tenant = tenant
	if err := applyStorage(ctx, m.onRT(region, tenant), dataset.Name, dataset); err != nil {
		return err
	}
	return m.RunInitDataJob(ctx, dataset)
}

func (m *CoreService) GetDataset(ctx context.Context, region string, tenant string, name string) (*DataSet, error) {
	dataset := &DataSet{}
	if err := m.onRT(region, tenant).Get(ctx, name, dataset); err != nil {
		return nil, err
	}
	return dataset, nil
}

func (m *CoreService) DeleteDataset(ctx context.Context, region string, tenant string, name string) error {
	ds := &DataSet{}
	ds.SetRegionTenantName(region, tenant, name)
	return m.onRT(region, tenant).Delete(ctx, name, ds)
}

// genInitDataJob 生成初始化数据集的job
func (ds *DataSet) genInitDataJob() *batchv1.Job {
	if ds.DataSetExtraInfo == nil {
		return nil
	}
	job := ds.genEmptyJob()
	if ds.DataSetExtraInfo.FromHuggingface != nil {
		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ds.DataSetExtraInfo.FromHuggingface.container())
	}
	if ds.DataSetExtraInfo.FromURL != nil {
		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ds.DataSetExtraInfo.FromURL.container())
	}
	if len(job.Spec.Template.Spec.Containers) == 0 {
		return nil
	}
	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, ds.pvcVolume())
	job.SetName(JobPrefixInitDataSet + ds.pvcName())
	return job
}
