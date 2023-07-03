// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"golang.org/x/exp/maps"
	"golang.org/x/exp/slices"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const SKUPricePrecision = 10000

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
	Kind      string       `json:"kind"` // "modeling", "training", "inference"
	SoldOut   bool         `json:"soldOut"`
}

func (s SKU) To(paisku *paiv1beta1.StockKeepingUnit, ns string) {
	s.Base.To(paisku)
	paisku.Namespace = ns
	paisku.Spec.Resources = s.Resources.PaiSKUResource()
	paisku.Spec.Price = int(s.Config.Price * SKUPricePrecision)
	pai.MergeLabelsAnnotations(paisku,
		map[string]string{
			LabelEnabled: strconv.FormatBool(s.Enabled),
			LabelJobKind: s.Kind,
		}, map[string]string{
			AnnotationSkuConfig: jsonstr(s.Config),
		})
}

func jsonstr(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *SKU) From(paisku *paiv1beta1.StockKeepingUnit) {
	s.Base.From(paisku)
	if labels := paisku.Labels; labels != nil {
		s.Enabled, _ = strconv.ParseBool(labels[LabelEnabled])
		s.Kind = labels[LabelJobKind]
	}
	for _, resource := range paisku.Spec.Resources {
		s.Resources = append(s.Resources, SKUResource{
			ResourceName:     resource.Name,
			Labels:           resource.Labels,
			ResourceQuantity: resource.Limit,
			ResourceRequest:  resource.Request,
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
	s.SoldOut = !paisku.Status.Available
	s.Config.Price = float32(paisku.Spec.Price) / float32(SKUPricePrecision)
}

type SKUResources []SKUResource

func (r SKUResources) PaiSKUResource() []paiv1beta1.StockKeepingUnitResource {
	skus := make([]paiv1beta1.StockKeepingUnitResource, 0, len(r))
	for _, resource := range r {
		skus = append(skus, paiv1beta1.StockKeepingUnitResource{
			Name:    resource.ResourceName,
			Request: resource.ResourceRequest,
			Limit:   resource.ResourceQuantity,
			Labels:  resource.Labels,
			Annotations: map[string]string{
				AnnotationProductName: resource.Name,
			},
		})
	}
	return skus
}

type SKUResource struct {
	Name             string              `json:"name"`             // device name
	ResourceQuantity resource.Quantity   `json:"resourceQuantity"` // same as resource limit
	ResourceRequest  resource.Quantity   `json:"resourceRequest"`  //
	ResourceName     corev1.ResourceName `json:"resourceName"`     // cpu, memory, gpu
	Labels           map[string]string   `json:"labels"`           // node selector labels
}

type SKUConfig struct {
	FLOPS       resource.Quantity `json:"flops"`
	Price       float32           `json:"price"` // unit price per hour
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

type ListSKUOptions struct {
	FilterDeviceNames []string              // product name, nvidia-tesla-v100,Intel(R) Xeon(R) CPU E5-2682 v4 @ 2.50GHz
	IncludeResources  []corev1.ResourceName // include resource name
	ExcludeResources  []corev1.ResourceName // exclude resource name
	WithDisabled      bool                  // list with disabled sku
}

func (m *CoreService) ListSKUs(ctx context.Context, region string, opts ListSKUOptions) ([]SKU, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	listOpts := []client.ListOption{
		client.InNamespace(m.options.Namespace),
	}
	if !opts.WithDisabled {
		listOpts = append(listOpts, client.MatchingLabels{LabelEnabled: "true"})
	}
	skulist := &paiv1beta1.StockKeepingUnitList{}
	if err := cli.List(ctx, skulist, listOpts...); err != nil {
		return nil, err
	}
	list := []SKU{}
	for _, item := range skulist.Items {
		sku := SKU{Region: region}
		sku.From(&item)
		if SkuFilter(sku.Resources, opts.FilterDeviceNames, opts.IncludeResources, opts.ExcludeResources) {
			list = append(list, sku)
		}
	}
	return list, nil
}

func SkuFilter(list []SKUResource, names []string, includes, excludes []corev1.ResourceName) bool {
	nameMatch := len(names) == 0 ||
		slices.ContainsFunc(list, func(item SKUResource) bool { return slices.Contains(names, item.Name) })
	keys := slicesMap(list, func(item SKUResource) corev1.ResourceName { return item.ResourceName })
	includesMatch := len(includes) == 0 || containsAll(keys, includes)
	excludesMatch := len(excludes) == 0 || !containsAny(keys, excludes)
	return nameMatch && includesMatch && excludesMatch
}

func slicesMap[T, R any](list []T, fn func(T) R) []R {
	result := make([]R, len(list))
	for i, item := range list {
		result[i] = fn(item)
	}
	return result
}

func containsAll[T comparable](list []T, names []T) bool {
	for _, name := range names {
		if !slices.Contains(list, name) {
			return false
		}
	}
	return true
}

func containsAny[T comparable](list []T, names []T) bool {
	for _, name := range names {
		if slices.Contains(list, name) {
			return true
		}
	}
	return false
}

func PureResourceName(name corev1.ResourceName) string {
	str := string(name)
	if i := strings.LastIndex(str, "/"); i != -1 {
		return str[i+1:]
	}
	return str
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
