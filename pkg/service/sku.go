package service

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

// SKU 为平台预设的资源单元
type SKU struct {
	Base      `json:",inline"`
	Region    string       `json:"region" validate:"required"`
	Resources SKUResources `json:"resources" validate:"required"`
	Config    SKUConfig    `json:"config"`
}

type SKUResources []SKUResource

func (r SKUResources) ToResourceList() corev1.ResourceList {
	list := corev1.ResourceList{}
	for _, resource := range r {
		list[resource.ResourceName] = resource.ResourceQuantity
	}
	return list
}

func (r SKUResources) ToNodeSelector() labels.Set {
	selector := labels.Set{}
	for _, resource := range r {
		for k, v := range resource.Labels {
			selector[k] = v
		}
	}
	return selector
}

type SKUResource struct {
	Name             string              `json:"name"` // device name
	ResourceQuantity resource.Quantity   `json:"resourceQuantity"`
	ResourceName     corev1.ResourceName `json:"resourceName"`
	Labels           map[string]string   `json:"labels"` // node selector labels
}

type SKUConfig struct {
	FLOPS       resource.Quantity `json:"flops"`
	Price       float32           `json:"price"` // unit price per hour
	Accelerator string            `json:"accelerator"`
}

type SKUClusterResources struct {
	CPU SKUResources `json:"cpu"`
	GPU SKUResources `json:"gpu"`
}

func (m *CoreService) SumRegionNodesResources(ctx context.Context, region string) (*SKUClusterResources, error) {
	regiondetails, err := m.GetRegionWithDetails(ctx, region)
	if err != nil {
		return nil, err
	}
	resources := &SKUClusterResources{}
	for _, node := range regiondetails.Nodes {
		for _, cpu := range node.CPUs {
			resources.CPU = append(resources.CPU, SKUResource{
				Name:             cpu.Name,
				ResourceQuantity: *resource.NewQuantity(cpu.Count, resource.DecimalSI),
				ResourceName:     corev1.ResourceCPU,
				Labels: map[string]string{
					LabelCPUModelName: cpu.Name, // cpu model name
				},
			})
		}
		for _, gpu := range node.GPUs {
			resources.GPU = append(resources.GPU, SKUResource{
				Name:             gpu.Name,
				ResourceQuantity: *resource.NewQuantity(gpu.Count, resource.DecimalSI),
				ResourceName:     NvdiaGPUResourceName,
				Labels: map[string]string{
					LabelNvdiaGPUProductName: gpu.Name, // nvidia gpu operator add this node label,we select it as sku resource label
				},
			})
		}
	}
	return resources, nil
}

func (m *CoreService) ListSKUs(ctx context.Context, region string, devicename ...string) ([]SKU, error) {
	list := []SKU{}
	if err := m.s.On(CondEqual("region", region)).List(ctx, &list); err != nil {
		return nil, err
	}
	ret := []SKU{}
	for i, sku := range list {
		if SkuContainsAll(sku.Resources, devicename) {
			ret = append(ret, list[i])
		}
	}
	return ret, nil
}

func SkuContainsAll(list []SKUResource, names []string) bool {
	for _, item := range list {
		for _, name := range names {
			if item.Name != name {
				return false
			}
		}
	}
	return true
}

func (m *CoreService) ListRegionSKUs(ctx context.Context, region string,
	opts request.ListOptions,
	filterContainsResource ...string,
) ([]SKU, int64, error) {
	list := []SKU{}
	var total int64

	if opts.Page == 0 && opts.Size == 0 {
		if err := m.s.On(CondEqual("region", region)).List(ctx, &list); err != nil {
			return nil, total, err
		}
		return list, int64(len(list)), nil
	}

	if err := m.s.On(CondEqual("region", region)).
		ListWithTotal(ctx, &list, &total, storage.WithListOptions(opts)...); err != nil {
		return nil, total, err
	}
	return list, total, nil
}

func (m *CoreService) CreateRegionSKU(ctx context.Context, region string, sku *SKU) error {
	sku.Region = region
	if err := m.s.On(CondEqual("region", region)).Create(ctx, sku.Name, sku); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) DeleteRegionSKU(ctx context.Context, region, name string) error {
	sku := &SKU{}
	sku.Name = name
	sku.Region = region
	if err := m.s.On(CondEqual("region", region)).Delete(ctx, name, sku); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) GetRegionSKU(ctx context.Context, region, name string) (*SKU, error) {
	sku := &SKU{}
	if err := m.s.On(CondEqual("region", region)).Get(ctx, name, sku); err != nil {
		return nil, err
	}
	return sku, nil
}

func (m *CoreService) UpdateRegionSKU(ctx context.Context, region, name string, sku *SKU) error {
	sku.Name = name
	sku.Region = region
	if err := m.s.On(CondEqual("region", region)).Update(ctx, name, sku); err != nil {
		return err
	}
	return nil
}
