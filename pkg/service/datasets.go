package service

import (
	"context"

	batchv1 "k8s.io/api/batch/v1"
)

type DataSet struct {
	StorageSet       `json:",inline"`
	DataSetExtraInfo *DataSetExtraInfo `json:"extra"`
}

type DataSetExtraInfo struct {
	FromHuggingface *FromHuggingface `json:"fromHuggingface,omitempty"`
	FromURL         *FromURL         `json:"fromURL,omitempty"`
}

func (m *CoreService) ListDatasets(ctx context.Context, region string, tenant string) ([]DataSet, error) {
	list := []DataSet{}
	if err := m.onRT(region, tenant).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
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
	return m.onRT(region, tenant).Delete(ctx, name, &DataSet{})
}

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
