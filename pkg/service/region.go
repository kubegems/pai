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
	Resources   map[string]ResourceStatus `json:"resources"`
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

	ResourceStatus struct {
		Name        corev1.ResourceName `json:"name,omitempty"`
		ProductName string              `json:"productName,omitempty"` // human readable name
		Total       resource.Quantity   `json:"total,omitempty"`
		Used        resource.Quantity   `json:"used,omitempty"`
		Selector    map[string]string   `json:"selector,omitempty"` // node selector to match
		Annotations map[string]string   `json:"annotations,omitempty"`
	}
)

func GetCPUStatus(node *corev1.Node) *ResourceStatus {
	instance := GetDeviceInstance(node, LabelCPUModelName, "", corev1.ResourceCPU)
	if instance == nil {
		return nil
	}
	if annotations := node.Annotations; annotations != nil {
		if rawname := annotations[pai.AnnotationFeatureCPUModelNameRaw]; rawname != "" {
			instance.ProductName = rawname
		}
	}
	return instance
}

func GetDeviceInstance(node *corev1.Node,
	productlabel string, productname string, resourcename corev1.ResourceName,
) *ResourceStatus {
	total := node.Status.Capacity.Name(resourcename, resource.DecimalSI)
	if total.IsZero() {
		return nil
	}
	used := node.Status.Allocatable.Name(resourcename, resource.DecimalSI)
	instance := &ResourceStatus{
		Name:  resourcename,
		Total: *total,
		Used:  *used,
	}
	if labels := node.GetLabels(); labels != nil && productlabel != "" {
		if product, ok := labels[productlabel]; ok {
			instance.ProductName = product
			instance.Selector = map[string]string{productlabel: product}
		}
	}
	if instance.ProductName == "" {
		if productname == "" {
			return nil
		}
		instance.ProductName = productname
	}
	return instance
}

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

func (m *CoreService) RemoveRegion(ctx context.Context, name string) error {
	return m.s.Delete(ctx, name, &Region{})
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
			Resources: func() map[string]ResourceStatus {
				resources := map[string]ResourceStatus{}
				if cpu := GetCPUStatus(&node); cpu != nil {
					resources[cpu.Name.String()] = *cpu
				}
				if gpu := GetDeviceInstance(&node, LabelNvdiaGPUProductName, "", NvdiaGPUResourceName); gpu != nil {
					resources[gpu.Name.String()] = *gpu
				}
				if mem := GetDeviceInstance(&node, "", "memory", corev1.ResourceMemory); mem != nil {
					resources[mem.Name.String()] = *mem
				}
				return resources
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
