package service

import (
	"context"

	"golang.org/x/exp/maps"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// SKU 为平台预设的资源单元
type SKU struct {
	Base      `json:",inline"`
	Region    string       `json:"region" validate:"required"`
	Resources SKUResources `json:"resources" validate:"required"`
	Config    SKUConfig    `json:"config"`
	Enabled   bool         `json:"enabled"`
}

type SKUResources []SKUResource

func (r SKUResources) PaiSKUResource() []paiv1beta1.StockKeepingUnitResource {
	skus := make([]paiv1beta1.StockKeepingUnitResource, 0, len(r))
	for _, resource := range r {
		skus = append(skus, paiv1beta1.StockKeepingUnitResource{
			Name:     resource.ResourceName.String(),
			Quantity: resource.ResourceQuantity,
			Product:  resource.Name, // device model
			Labels:   resource.Labels,
		})
	}
	return skus
}

type SKUResource struct {
	Name             string              `json:"name"` // device name
	ResourceQuantity resource.Quantity   `json:"resourceQuantity"`
	ResourceName     corev1.ResourceName `json:"resourceName"`
	Labels           map[string]string   `json:"labels"` // node selector labels
}

type SKUConfig struct {
	FLOPS       resource.Quantity `json:"flops"`
	Price       int               `json:"price"` // unit price per hour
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
	cpusum := map[string]SKUResource{}
	gpusum := map[string]SKUResource{}
	for _, node := range regiondetails.Nodes {
		for _, cpu := range node.CPUs {
			if exists, ok := cpusum[cpu.Name]; !ok {
				cpusum[cpu.Name] = SKUResource{
					Name:             cpu.Name,
					ResourceQuantity: *resource.NewQuantity(cpu.Count, resource.DecimalSI),
					ResourceName:     corev1.ResourceCPU,
					Labels: map[string]string{
						LabelCPUModelName: cpu.Name, // cpu model name
					},
				}
			} else {
				exists.ResourceQuantity.Add(*resource.NewQuantity(cpu.Count, resource.DecimalSI))
			}
		}
		for _, gpu := range node.GPUs {
			if exists, ok := gpusum[gpu.Name]; !ok {
				gpusum[gpu.Name] = SKUResource{
					Name:             gpu.Name,
					ResourceQuantity: *resource.NewQuantity(gpu.Count, resource.DecimalSI),
					ResourceName:     NvdiaGPUResourceName,
					Labels: map[string]string{
						// nvidia gpu operator add this node label,we select it as sku resource label
						LabelNvdiaGPUProductName: gpu.Name,
					},
				}
			} else {
				exists.ResourceQuantity.Add(*resource.NewQuantity(gpu.Count, resource.DecimalSI))
			}
		}
	}
	return &SKUClusterResources{CPU: maps.Values(cpusum), GPU: maps.Values(gpusum)}, nil
}

func (m *CoreService) ListEnabledSKU(ctx context.Context, region string) ([]SKU, error) {
	list := []SKU{}
	if err := m.s.On(CondEqual("region", region), CondEqual("enabled", true)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ListSKUs(ctx context.Context, region string,
	opts request.ListOptions, devicename ...string,
) ([]SKU, int64, error) {
	list, total := []SKU{}, int64(0)
	if err := m.s.On(CondEqual("region", region)).
		ListWithTotal(ctx, &list, &total, storage.WithListOptions(opts)...); err != nil {
		return nil, 0, err
	}
	if len(devicename) != 0 {
		ret := []SKU{}
		for i, sku := range list {
			if SkuContains(sku.Resources, devicename) {
				ret = append(ret, list[i])
			}
		}
		list = ret
	}
	return list, total, nil
}

func SkuContains(list []SKUResource, names []string) bool {
	for _, item := range list {
		for _, name := range names {
			if item.Name == name {
				return true
			}
		}
	}
	return false
}

func (m *CoreService) CreateRegionSKU(ctx context.Context, region string, sku *SKU) error {
	sku.Region = region
	if err := m.applyPaiSku(ctx, region, sku); err != nil {
		return err
	}
	if err := m.s.On(CondEqual("region", region)).Create(ctx, sku.Name, sku); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) DeleteRegionSKU(ctx context.Context, region, name string) error {
	paisku := &paiv1beta1.StockKeepingUnit{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: m.options.Namespace,
		},
	}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	if err := client.IgnoreNotFound(cli.Delete(ctx, paisku)); err != nil {
		return err
	}
	if err := m.s.On(CondEqual("region", region)).Delete(ctx, name, &SKU{}); err != nil {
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

func (m *CoreService) UpdateRegionSKU(ctx context.Context, region string, sku *SKU) error {
	sku.Region = region
	if err := m.applyPaiSku(ctx, region, sku); err != nil {
		return err
	}
	if err := m.s.On(CondEqual("region", region)).Update(ctx, sku.Name, sku); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) applyPaiSku(ctx context.Context, region string, sku *SKU) error {
	paisku := &paiv1beta1.StockKeepingUnit{
		ObjectMeta: metav1.ObjectMeta{
			Name:      sku.Name,
			Namespace: m.options.Namespace,
		},
		Spec: paiv1beta1.StockKeepingUnitSpec{
			Resources: sku.Resources.PaiSKUResource(),
		},
	}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	exists := paisku.DeepCopy()
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, exists, func() error {
		exists.Spec = paisku.Spec
		return nil
	}); err != nil {
		return err
	}
	return nil
}
