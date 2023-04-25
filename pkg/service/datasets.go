package service

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type StorageSet struct {
	Base     `json:",inline"`
	Region   string `json:"region" validate:"required"`
	Tenant   string `json:"tenant" validate:"required"`
	Capacity string `json:"capacity" validate:"required,disksize"`
	Status   string `json:"status"`
}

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

func (m *CoreService) ApplyDataset(ctx context.Context, region string, tenant string, dataset *DataSet) error {
	dataset.Region = region
	dataset.Tenant = tenant
	return applyStorage(ctx, m.onRT(region, tenant), dataset.Name, dataset)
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

// 为指定storageset启动文件浏览器服务
func (ss *StorageSet) StartFileBrowser(ctx context.Context, cli client.Client) error {
	// TODO
	// 1. create the pod
	// 2. create the service
	// 3. create the ingress ?
	browserPod := &v1.Pod{
		Spec: v1.PodSpec{
			Containers: []v1.Container{},
		},
	}
	browserPod.SetName("browser-for-" + ss.Name)
	browserSvc := &v1.Service{
		Spec: v1.ServiceSpec{
			Ports: []v1.ServicePort{
				{
					Name:       "http",
					Protocol:   v1.ProtocolTCP,
					Port:       8080,
					TargetPort: intstr.FromInt(8080),
				},
			},
		},
	}
	cli.Create(ctx, browserPod)
	cli.Create(ctx, browserSvc)
	return nil
}
