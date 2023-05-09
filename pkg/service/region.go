package service

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	nodeutil "k8s.io/component-helpers/node/util"
	"kubegems.io/pai/pkg/apis/pai"
)

const (
	LabelNvdiaGPUProductName = "nvidia.com/gpu.product"
	LabelCPUModelName        = pai.LabelFeatureCPUModelName
)

const NvdiaGPUResourceName = corev1.ResourceName("nvidia.com/gpu")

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
	Name        string                    `json:"name"`
	Labels      map[string]string         `json:"labels"`
	Annotations map[string]string         `json:"annotations"`
	Status      map[NodeStatusKind]Status `json:"usage"`
	CPUs        []CPUInstances            `json:"cpus"`
	GPUs        []GPUInstances            `json:"gpus"`
}

const (
	NodeStatusKindCPU    NodeStatusKind = "cpu"
	NodeStatusKindGPU    NodeStatusKind = "gpu"
	NodeStatusKindMemory NodeStatusKind = "memory"
	NodeStatusKindPhase  NodeStatusKind = "phase"
)

type (
	NodeStatusKind string

	Status struct {
		// Values is a slice of string
		// e.g.["34.5"]  ["50%"] ["1/2"], ["Ready"], ["GeForce GTX 1080 Ti", "GeForce GTX 3080"]
		Values []string `json:"values"`
	}
	CPUInstances struct {
		Name  string `json:"name"`
		Count int64  `json:"count"` // kubelet status allocatable cpu cores
	}
	GPUInstances struct {
		Name        string `json:"name"`
		Count       int64  `json:"count"` // kubelet status allocatable cpu cores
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

func (m *CoreService) GetRegion(ctx context.Context, name string) (*Region, error) {
	region := &Region{}
	if err := m.s.Get(ctx, name, region); err != nil {
		return nil, err
	}
	return region, nil
}

func (m *CoreService) GetRegionWithDetails(ctx context.Context, name string) (*RegionWithDetail, error) {
	region, err := m.GetRegion(ctx, name)
	if err != nil {
		return nil, err
	}
	details, err := m.getClusterDetail(ctx, region.ClusterName)
	if err != nil {
		return nil, err
	}
	return &RegionWithDetail{Region: *region, RegionDetail: *details}, nil
}

func (m *CoreService) CreateRegion(ctx context.Context, region *Region) error {
	// import from kubegems's exists clusters
	details, err := m.getClusterDetail(ctx, region.ClusterName)
	if err != nil {
		return err
	}
	_ = details
	return applyStorage(ctx, m.s, region.Name, region)
}

func (m *CoreService) getClusterDetail(ctx context.Context, clustername string) (*RegionDetail, error) {
	cli, err := m.c.RawClientOf(clustername)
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
			Name:        node.Name,
			Labels:      node.GetLabels(),
			Annotations: node.GetAnnotations(),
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
			CPUs: func() []CPUInstances {
				name := GetMapVal(node.Labels, LabelCPUModelName)
				count := node.Status.Capacity.Cpu().Value()
				if name == "" || count == 0 {
					return []CPUInstances{}
				}
				return []CPUInstances{{Name: name, Count: count}}
			}(),
			GPUs: func() []GPUInstances {
				name := GetMapVal(node.Labels, LabelNvdiaGPUProductName)
				count := node.Status.Capacity.Name(NvdiaGPUResourceName, resource.DecimalSI).Value()
				if name == "" || count == 0 {
					return []GPUInstances{}
				}
				return []GPUInstances{{Name: name, Count: count}}
			}(),
		}
	}
	return &RegionDetail{Nodes: regionnodes}, nil
}

func GetMapVal(kvs map[string]string, key string) string {
	if kvs == nil {
		return ""
	}
	return kvs[key]
}

func (m *CoreService) DeleteRegion(ctx context.Context, name string) error {
	region := &Region{}
	return m.s.Delete(ctx, name, region)
}
