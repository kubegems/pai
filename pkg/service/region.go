package service

import (
	"context"

	"golang.org/x/exp/slices"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	nodeutil "k8s.io/component-helpers/node/util"
	"kubegems.io/pai/pkg/apis/pai"
	"sigs.k8s.io/controller-runtime/pkg/client"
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

	Status []string

	ResourceStatus struct {
		Name        corev1.ResourceName `json:"name,omitempty"`
		ProductName string              `json:"productName,omitempty"` // human readable name
		Total       resource.Quantity   `json:"total,omitempty"`
		Used        resource.Quantity   `json:"used,omitempty"`
		Selector    map[string]string   `json:"selector,omitempty"` // node selector to match
		Annotations map[string]string   `json:"annotations,omitempty"`
	}
)

func GetCPUStatus(node *NodeResource) *ResourceStatus {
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

func GetDeviceInstance(node *NodeResource,
	productlabel string, productname string, resourcename corev1.ResourceName,
) *ResourceStatus {
	total := node.Capacity.Name(resourcename, resource.DecimalSI)
	if total.IsZero() {
		return nil
	}
	used := node.Limits.Name(resourcename, resource.DecimalSI)
	instance := &ResourceStatus{Name: resourcename, Total: *total, Used: *used}
	if labels := node.Labels; labels != nil && productlabel != "" {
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
	nodes, err := m.getClusterNodeDetail(ctx, cli)
	if err != nil {
		return nil, err
	}
	regionnodes := make([]Node, 0, len(nodes))
	for _, node := range nodes {
		regionnode := Node{
			Name:        node.Name,
			Labels:      node.Labels,
			Annotations: node.Annotations,
			Status: map[NodeStatusKind]Status{
				NodeStatusKindPhase: []string{node.Ready},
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
		regionnodes = append(regionnodes, regionnode)
	}
	// sort
	slices.SortFunc(regionnodes, func(i, j Node) bool {
		return i.Name < j.Name
	})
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

type NodeResources map[string]NodeResource

type NodeResource struct {
	Name        string
	Labels      map[string]string
	Annotations map[string]string
	Phase       corev1.NodePhase
	Ready       string
	Capacity    corev1.ResourceList
	Limits      corev1.ResourceList
	Requests    corev1.ResourceList
}

// nolint: gocognit
func (m *CoreService) getClusterNodeDetail(ctx context.Context, cli client.Client) (NodeResources, error) {
	pods := &corev1.PodList{}
	if err := cli.List(ctx, pods); err != nil {
		return nil, err
	}
	resources := NodeResources{}
	nodes := &corev1.NodeList{}
	if err := cli.List(ctx, nodes); err != nil {
		return nil, err
	}
	for _, node := range nodes.Items {
		resources[node.Name] = NodeResource{
			Name:        node.Name,
			Labels:      node.GetLabels(),
			Annotations: node.GetAnnotations(),
			Capacity:    node.Status.Capacity,
			Limits:      corev1.ResourceList{},
			Requests:    corev1.ResourceList{},
			Phase:       node.Status.Phase,
			Ready: func() string {
				readyIdx, nodeReady := nodeutil.GetNodeCondition(&node.Status, corev1.NodeReady)
				if readyIdx == -1 || nodeReady == nil || nodeReady.Status == corev1.ConditionFalse {
					return "NotReady"
				}
				if nodeReady.Status == corev1.ConditionTrue {
					return "Ready"
				}
				return "Unknown"
			}(),
		}
	}
	for _, pod := range pods.Items {
		if pod.Spec.NodeName == "" || pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		for _, container := range pod.Spec.Containers {
			if state := getContainerSate(pod, container.Name); state == nil || state.Running == nil {
				continue
			}
			resource, ok := resources[pod.Spec.NodeName]
			if !ok {
				continue
			}
			AddResourceList(resource.Requests, container.Resources.Requests)
			AddResourceList(resource.Limits, container.Resources.Limits)
		}
	}
	return resources, nil
}

func getContainerSate(pod corev1.Pod, containerName string) *corev1.ContainerState {
	for _, container := range pod.Status.ContainerStatuses {
		if container.Name == containerName {
			return &container.State
		}
	}
	return nil
}

func AddResourceList(total corev1.ResourceList, add corev1.ResourceList) {
	ResourceListCollect(total, add, func(_ corev1.ResourceName, into *resource.Quantity, val resource.Quantity) {
		into.Add(val)
	})
}

func SubResourceList(total corev1.ResourceList, sub corev1.ResourceList) {
	ResourceListCollect(total, sub, func(_ corev1.ResourceName, into *resource.Quantity, val resource.Quantity) {
		into.Sub(val)
	})
}

type ResourceListCollectFunc func(corev1.ResourceName, *resource.Quantity, resource.Quantity)

func ResourceListCollect(into, vals corev1.ResourceList, collect ResourceListCollectFunc) corev1.ResourceList {
	for resourceName, quantity := range vals {
		lastQuantity := into[resourceName].DeepCopy()
		collect(resourceName, &lastQuantity, quantity)
		into[resourceName] = lastQuantity
	}
	return into
}
