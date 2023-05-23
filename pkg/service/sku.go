package service

import (
	"context"
	"encoding/json"
	"strconv"

	"golang.org/x/exp/maps"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const (
	LabelEnabled          = "pai.kubegems.io/enabled"
	AnnotationProductName = "pai.kubegems.io/product-name"
	AnnotationSkuConfig   = "pai.kubegems.io/sku-config"
)

// SKU 为平台预设的资源单元
type SKU struct {
	Base      `json:",inline"`
	Region    string       `json:"region" validate:"required"`
	Resources SKUResources `json:"resources" validate:"required"`
	Config    SKUConfig    `json:"config"`
	Enabled   bool         `json:"enabled"`
}

func (s SKU) To(paisku *paiv1beta1.StockKeepingUnit, ns string) {
	s.Base.To(paisku)
	paisku.Namespace = ns
	paisku.Spec.Resources = s.Resources.PaiSKUResource()
	pai.MergeLabelsAnnotations(paisku, map[string]string{LabelEnabled: strconv.FormatBool(s.Enabled)}, map[string]string{
		AnnotationSkuConfig: func() string {
			configstr, _ := json.Marshal(s.Config)
			return string(configstr)
		}(),
	})
}

func (s *SKU) From(paisku *paiv1beta1.StockKeepingUnit) {
	s.Base.From(paisku)
	if labels := paisku.Labels; labels != nil {
		s.Enabled, _ = strconv.ParseBool(labels[LabelEnabled])
	}
	for _, resource := range paisku.Spec.Resources {
		s.Resources = append(s.Resources, SKUResource{
			ResourceName:     resource.Name,
			Labels:           resource.Labels,
			ResourceQuantity: resource.Quantity,
			Name: func() string {
				if annotations := resource.Annotations; annotations != nil {
					return annotations[AnnotationProductName]
				}
				return ""
			}(),
		})
	}
	if paisku.Annotations != nil {
		if configstr, ok := paisku.Annotations[AnnotationSkuConfig]; ok {
			_ = json.Unmarshal([]byte(configstr), &s.Config)
		}
	}
}

type SKUResources []SKUResource

func (r SKUResources) PaiSKUResource() []paiv1beta1.StockKeepingUnitResource {
	skus := make([]paiv1beta1.StockKeepingUnitResource, 0, len(r))
	for _, resource := range r {
		skus = append(skus, paiv1beta1.StockKeepingUnitResource{
			Name:     resource.ResourceName,
			Quantity: resource.ResourceQuantity,
			Labels:   resource.Labels,
			Annotations: map[string]string{
				AnnotationProductName: resource.Name,
			},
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
	CPU    SKUResources `json:"cpu"`
	GPU    SKUResources `json:"gpu"`
	Memory SKUResources `json:"memory"`
}

func (m *CoreService) SumRegionNodesResources(ctx context.Context,
	region string, gpuNames ...string,
) (*SKUClusterResources, error) {
	regiondetails, err := m.GetRegionWithDetails(ctx, region)
	if err != nil {
		return nil, err
	}
	sum := func(into map[string]SKUResource, status ResourceStatus) {
		if exists, ok := into[status.ProductName]; !ok {
			into[status.ProductName] = SKUResource{
				Name:             status.ProductName,
				ResourceQuantity: status.Total.DeepCopy(),
				ResourceName:     status.Name,
				Labels:           status.Selector,
			}
		} else {
			exists.ResourceQuantity.Add(status.Total)
		}
	}
	cpusum := map[string]SKUResource{}
	gpusum := map[string]SKUResource{}
	memsum := map[string]SKUResource{}
	for _, node := range regiondetails.Nodes {
		for _, res := range node.Resources {
			switch res.Name {
			case corev1.ResourceCPU:
				if len(gpuNames) == 0 {
					sum(cpusum, res)
					continue
				}
				// filter cpu by gpu on node
				for _, gpuName := range gpuNames {
					for _, resource := range node.Resources {
						if resource.ProductName == gpuName {
							sum(cpusum, res)
						}
					}
				}
			case NvdiaGPUResourceName:
				sum(gpusum, res)
			case corev1.ResourceMemory:
				sum(memsum, res)
			}
		}
	}
	return &SKUClusterResources{
		CPU:    maps.Values(cpusum),
		GPU:    maps.Values(gpusum),
		Memory: maps.Values(memsum),
	}, nil
}

type SKUInfo struct {
	Name      string       `json:"name,omitempty"`
	Resources SKUResources `json:"resources,omitempty"`
	Config    SKUConfig    `json:"config,omitempty"`
	OnSale    bool         `json:"onSale"`
}

func (m *CoreService) ListEnabledSKU(ctx context.Context, region string) ([]SKUInfo, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	list := &paiv1beta1.StockKeepingUnitList{}
	if err := cli.List(ctx, list,
		client.MatchingLabels{LabelEnabled: "true"},
		client.InNamespace(m.options.Namespace)); err != nil {
		return nil, err
	}
	ret := make([]SKUInfo, 0, len(list.Items))
	for _, item := range list.Items {
		sku := SKU{}
		sku.From(&item)
		ret = append(ret, SKUInfo{
			Name:      sku.Name,
			Resources: sku.Resources,
			Config:    sku.Config,
			OnSale:    !item.Status.SoldOut,
		})
	}
	return ret, nil
}

func (m *CoreService) ListSKUs(ctx context.Context, region string, devicename ...string) ([]SKU, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}

	skulist := &paiv1beta1.StockKeepingUnitList{}
	if err := cli.List(ctx, skulist,
		client.InNamespace(m.options.Namespace)); err != nil {
		return nil, err
	}
	list := []SKU{}
	for _, item := range skulist.Items {
		sku := SKU{Region: region}
		sku.From(&item)
		if len(devicename) != 0 && !SkuContains(sku.Resources, devicename) {
			continue
		}
		list = append(list, sku)
	}
	return list, nil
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
	return m.applyPaiSku(ctx, region, sku)
}

func (m *CoreService) DeleteRegionSKU(ctx context.Context, region, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	sku := &SKU{Base: Base{Name: name}, Region: region}
	paisku := &paiv1beta1.StockKeepingUnit{
		ObjectMeta: metav1.ObjectMeta{
			Name:      sku.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	return client.IgnoreNotFound(cli.Delete(ctx, paisku))
}

func (m *CoreService) GetRegionSKU(ctx context.Context, region, name string) (*SKU, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	sku := &SKU{Base: Base{Name: name}, Region: region}
	paisku := &paiv1beta1.StockKeepingUnit{
		ObjectMeta: metav1.ObjectMeta{
			Name:      sku.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(paisku), paisku); err != nil {
		return nil, err
	}
	sku.From(paisku)
	return sku, nil
}

func (m *CoreService) UpdateRegionSKU(ctx context.Context, region string, sku *SKU) error {
	sku.Region = region
	return m.applyPaiSku(ctx, region, sku)
}

func (m *CoreService) applyPaiSku(ctx context.Context, region string, sku *SKU) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	paisku := &paiv1beta1.StockKeepingUnit{
		ObjectMeta: metav1.ObjectMeta{
			Name:      sku.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, paisku, func() error {
		sku.To(paisku, m.options.Namespace)
		return nil
	}); err != nil {
		return err
	}
	return nil
}
