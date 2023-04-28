package service

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	nodeutil "k8s.io/component-helpers/node/util"
)

type Region struct {
	Base
	ClusterName string `json:"clusterName"` // Region cluster name
}

type RegionWithDetail struct {
	Region
	RegionDetail
}

type RegionDetail struct {
	KubernetesVersion string `json:"kubernetesVersion"`
	Nodes             []Node `json:"nodes"`
}

type Node struct {
	Name   string                    `json:"name"`
	Status map[NodeStatusKind]Status `json:"usage"`
	CPUs   []CPUInstance             `json:"cpus"`
	GPUs   []GPUInstance             `json:"gpus"`
}

const (
	NodeStatusKindCPU    NodeStatusKind = "cpu"
	NodeStatusKindGPU    NodeStatusKind = "gpu"
	NodeStatusKindMemory NodeStatusKind = "memory"
	NodeStatusKindPhase  NodeStatusKind = "phase"

	NodeInstanceKindGPU NodeInstanceKind = "gpu"
	NodeInstanceKindCPU NodeInstanceKind = "cpu"
)

type (
	NodeStatusKind string

	Status struct {
		// Values is a slice of string
		// e.g.["34.5"]  ["50%"] ["1/2"], ["Ready"], ["GeForce GTX 1080 Ti", "GeForce GTX 3080"]
		Values []string `json:"values"`
	}

	NodeInstanceKind string

	CPUInstance struct {
		Name   string `json:"name"`
		Family string `json:"family"`
	}

	GPUInstance struct {
		Name        string `json:"name"`
		Cores       int    `json:"cores"`
		Memory      int64  `json:"memory"`
		Accelerator string `json:"accelerator"` // Accelerator 加速器类型（1080/2080/3080/tesla p4/a100/h100)
	}
)

func (m *CoreService) ListRegions(ctx context.Context) ([]Region, error) {
	list := []Region{}
	if err := m.s.List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) GetRegionWithDetails(ctx context.Context, name string) (*RegionWithDetail, error) {
	region := &Region{}
	if err := m.s.Get(ctx, name, region); err != nil {
		return nil, err
	}
	details, err := m.getRegionDetail(ctx, region)
	if err != nil {
		return nil, err
	}
	return &RegionWithDetail{Region: *region, RegionDetail: *details}, nil
}

func (m *CoreService) CreateRegion(ctx context.Context, region *Region) error {
	// import from kubegems's exists clusters
	details, err := m.getRegionDetail(ctx, region)
	if err != nil {
		return err
	}
	_ = details
	return applyStorage(ctx, m.s, region.Name, region)
}

func (m *CoreService) getRegionDetail(ctx context.Context, region *Region) (*RegionDetail, error) {
	cli, err := m.c.ClientOf(region.ClusterName)
	if err != nil {
		return nil, err
	}
	nodes := &corev1.NodeList{}
	if err := cli.List(ctx, nodes); err != nil {
		return nil, err
	}
	regionnodes := make([]Node, len(nodes.Items))
	for i, node := range nodes.Items {
		regionnodes[i] = Node{
			Name: node.Name,
			Status: map[NodeStatusKind]Status{
				NodeStatusKindPhase: {Values: []string{
					func() string {
						readyIdx, nodeReady := nodeutil.GetNodeCondition(&node.Status, corev1.NodeReady)
						if readyIdx == -1 || nodeReady == nil || nodeReady.Status == corev1.ConditionFalse {
							return "NotReady"
						}
						if nodeReady.Status == corev1.ConditionTrue {
							return "Ready"
						}
						return "Unknown"
					}(),
				}},
			},
		}
	}
	return &RegionDetail{Nodes: regionnodes}, nil
}

func (m *CoreService) DeleteRegion(ctx context.Context, name string) error {
	region := &Region{}
	return m.s.Delete(ctx, name, region)
}
