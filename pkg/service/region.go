package service

import (
	"context"
)

type Region struct {
	Base `json:",inline"`
}

type RegionWithDetail struct {
	Region
	KubernetesVersion string `json:"kubernetesVersion"`
	GPUCount          int    `json:"gpuCount"`
	Nodes             []Node `json:"nodes"`
}

type Node struct {
	HostName string `json:"hostName"`
	Phase    string `json:"phase"`
	// Accelerator 加速器类型（1080/2080/3080/tesla p4/a100/h100)
	Accelerator string  `json:"accelerator"`
	Usgae       []Usage `json:"usage"`
}

type Usage struct {
	Total  int    `json:"total"`
	Used   int    `json:"used"`
	Status string `json:"status"`
}

func (m *CoreService) ListRegions(ctx context.Context) ([]Region, error) {
	list := []Region{}
	if err := m.s.List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) GetRegionWithDetails(ctx context.Context, name string) (*RegionWithDetail, error) {
	region := Region{}
	if err := m.s.Get(ctx, name, &region); err != nil {
		return nil, err
	}
	nodes := []Node{}
	return &RegionWithDetail{Region: region, Nodes: nodes}, nil
}

func (m *CoreService) CreateRegion(ctx context.Context, name string) error {
	region := &Region{Base: Base{Name: name}}
	// import from kubegems's exists clusters

	return applyStorage(ctx, m.s, name, region)
}
