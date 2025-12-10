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
	"slices"
	"strconv"
	"strings"

	stdmaps "maps"

	"golang.org/x/exp/maps"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const MB = 1024 * 1024

const SKUPricePrecision = 10000

// SKU 为平台预设的资源单元
type SKU struct {
	Base         `json:",inline"`
	OriginalName string       `json:"originalName"`
	Region       string       `json:"region"       validate:"required"`
	Resources    SKUResources `json:"resources"    validate:"required"`
	Config       SKUConfig    `json:"config"`
	Enabled      bool         `json:"enabled"`
	Kind         string       `json:"kind"` // "modeling", "training", "inference"
	SoldOut      bool         `json:"soldOut"`
}

func (s SKU) To(paisku *paiv1beta1.StockKeepingUnit, ns string) {
	s.Base.To(paisku)
	paisku.Namespace = ns
	paisku.Spec.Resources = s.Resources.PaiSKUResource()
	paisku.Spec.Price = int(s.Config.Price * SKUPricePrecision)
	pai.MergeLabelsAnnotations(paisku,
		map[string]string{
			pai.LabelEnabled: strconv.FormatBool(s.Enabled),
			pai.LabelJobKind: s.Kind,
		}, map[string]string{
			pai.AnnotationSkuConfig: jsonstr(s.Config),
		})
}

func jsonstr(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *SKU) From(paisku *paiv1beta1.StockKeepingUnit) {
	s.Base.From(paisku)
	s.OriginalName = paisku.Name
	if labels := paisku.Labels; labels != nil {
		s.Enabled, _ = strconv.ParseBool(labels[pai.LabelEnabled])
		s.Kind = labels[pai.LabelJobKind]
	}
	for _, resource := range paisku.Spec.Resources {
		s.Resources = append(s.Resources, SKUResource{
			ResourceName:     resource.Name,
			Labels:           resource.Labels,
			Annotations:      resource.Annotations,
			ResourceQuantity: resource.Limit,
			ResourceRequest:  resource.Request,
			Name: func() string {
				if annotations := resource.Annotations; annotations != nil {
					return annotations[pai.AnnotationProductName]
				}
				return ""
			}(),
		})
	}
	if paisku.Annotations != nil {
		if configstr, ok := paisku.Annotations[pai.AnnotationSkuConfig]; ok {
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
			Name:        resource.ResourceName,
			Request:     resource.ResourceRequest,
			Limit:       resource.ResourceQuantity,
			Labels:      resource.Labels,
			Annotations: MergeMap(resource.Annotations, map[string]string{pai.AnnotationProductName: resource.Name}),
		})
	}
	// if contains vgpu memory but without vgpu number, add vgpu number = 1
	if skusContains(skus, pai.VolcanoVGPUMemoryResourceName) && !skusContains(skus, pai.VolcanoVGPUNumberResourceName) {
		skus = append(skus, paiv1beta1.StockKeepingUnitResource{
			Name:    pai.VolcanoVGPUNumberResourceName,
			Request: *resource.NewQuantity(1, resource.DecimalSI),
			Limit:   *resource.NewQuantity(1, resource.DecimalSI),
		})
	}
	return skus
}

func MergeMap(dest, src map[string]string) map[string]string {
	if len(src) == 0 {
		return dest
	}
	if dest == nil {
		dest = make(map[string]string)
	}
	stdmaps.Copy(dest, src)
	return dest
}

func skusContains(resources []paiv1beta1.StockKeepingUnitResource, resourceName corev1.ResourceName) bool {
	return slices.ContainsFunc(resources, func(item paiv1beta1.StockKeepingUnitResource) bool {
		return item.Name == resourceName
	})
}

type SKUResource struct {
	Name             string              `json:"name"`              // device name
	ResourceQuantity resource.Quantity   `json:"resourceQuantity"`  // same as resource limit
	ResourceRequest  resource.Quantity   `json:"resourceRequest"`   //
	ResourceName     corev1.ResourceName `json:"resourceName"`      // cpu, memory, gpu
	Labels           map[string]string   `json:"labels"`            // node selector labels
	Annotations      map[string]string   `json:"annotations"`       // node annotations
	Choices          []string            `json:"choices,omitempty"` // possible choices for this resource
}

type SKUConfig struct {
	FLOPS       float32 `json:"flops"`
	Price       float32 `json:"price"` // unit price per hour
	Accelerator string  `json:"accelerator"`
}

type SKUClusterResources map[string][]SKUResource

type RegionSKUItemsFilter struct {
	GPUName  string
	SGPUName string
	NPUName  string
	VNPUName string
	DCUName  string
	VDCUName string
}

func (m *CoreService) RegionSKUItems(ctx context.Context,
	region string, filter RegionSKUItemsFilter,
) (SKUClusterResources, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	nodelist := &corev1.NodeList{}
	if err := cli.List(ctx, nodelist); err != nil {
		return nil, err
	}

	reducefun := func(into map[string]map[string]SKUResource, kind string, devs []SKUResource) {
		kvs, ok := into[kind]
		if !ok {
			kvs = map[string]SKUResource{}
			into[kind] = kvs
		}
		for _, dev := range devs {
			exists, ok := kvs[dev.Name]
			if !ok || dev.ResourceQuantity.Cmp(exists.ResourceQuantity) > 0 {
				kvs[dev.Name] = dev
			}
		}
	}

	ret := map[string]map[string]SKUResource{}

	for _, node := range nodelist.Items {
		// gpu
		gpudevs := GetSKUResources(node, pai.LabelNvdiaGPUProductName, "", "", pai.NvdiaGPUResourceName)
		reducefun(ret, "gpu", gpudevs)

		// hexaflake gpu
		hexadevs := GetSKUResources(node, pai.LabelHexaflakeGPUProductName, "", "", pai.HexaflakeGPUResourceName)
		reducefun(ret, "gpu", hexadevs)

		// huawei ascend 910 npu
		huawei910npu := GetSKUResources(node, pai.LabelHuaweiNPUProductName, "", "", pai.HuaweiNPUResourceName910)
		reducefun(ret, "npu", huawei910npu)

		// huawei ascend 310 npu
		huawei310npu := GetSKUResources(node, pai.LabelHuaweiNPUProductName, "", "", pai.HuaweiNPUResourceName310)
		reducefun(ret, "npu", huawei310npu)

		// hygon dcu
		hygondcu := GetSKUResources(node, pai.LabelHygonDCUProductName, "", "", pai.HygonDCUResourceName)
		reducefun(ret, "dcu", hygondcu)

		// vdcu (hygon virtual dcu via hami)
		vdcudevs := GetVDCUResources(node)
		reducefun(ret, "vdcu", vdcudevs)

		// sgpu
		sgpudevs := GetSGPUMemoryResources(node)
		reducefun(ret, "sgpu", sgpudevs)

		// vnpu
		vnpudevs := m.hamiConfigAccessor.GetVnpuSKUs(ctx, cli, node)
		reducefun(ret, "vnpu", vnpudevs)

		// cpu
		cpudevs := GetSKUResources(node, pai.LabelCPUModelName, pai.AnnotationFeatureCPUModelNameRaw, "", corev1.ResourceCPU)
		// filter by gpu or sgpu exists on same node
		if filter.GPUName != "" || filter.SGPUName != "" || filter.NPUName != "" || filter.VNPUName != "" || filter.DCUName != "" || filter.VDCUName != "" {
			if hasDeviceNames(gpudevs, filter.GPUName) ||
				hasDeviceNames(hexadevs, filter.GPUName) ||
				hasDeviceNames(sgpudevs, filter.SGPUName) ||
				hasDeviceNames(huawei310npu, filter.NPUName) ||
				hasDeviceNames(vnpudevs, filter.VNPUName) ||
				hasDeviceNames(huawei910npu, filter.NPUName) ||
				hasDeviceNames(hygondcu, filter.DCUName) ||
				hasDeviceNames(vdcudevs, filter.VDCUName) {
				reducefun(ret, "cpu", cpudevs)
			}
		} else {
			reducefun(ret, "cpu", cpudevs)
		}

		// mem
		memdevs := GetSKUResources(node, "", "", "GenericMemory", corev1.ResourceMemory)
		reducefun(ret, "memory", memdevs)
	}

	result := SKUClusterResources{}
	for kind, devs := range ret {
		result[kind] = maps.Values(devs)
	}
	return result, nil
}

func hasDeviceNames(list []SKUResource, name string) bool {
	if name == "" {
		return false
	}
	for _, item := range list {
		if item.Name == name {
			return true
		}
	}
	return false
}

func GetSGPUMemoryResources(node corev1.Node) []SKUResource {
	if node.Annotations == nil {
		return nil
	}
	val, ok := node.Annotations[pai.AnnotationVolcanoVGPURegister]
	if !ok || val == "" {
		return nil
	}
	gpus := ParseVolcanoNodeGPUAnnotations(val)
	if len(gpus) == 0 {
		return nil
	}
	ret := make([]SKUResource, len(gpus))
	for i, gpu := range gpus {
		res := SKUResource{
			Name:             gpu.Type,
			ResourceQuantity: *resource.NewQuantity(int64(gpu.Memory), resource.DecimalSI),
			ResourceName:     pai.VolcanoVGPUMemoryResourceName,
			Annotations: map[string]string{
				pai.AnnotationVMemorySize: strconv.FormatInt(128*MB, 10),
			},
		}
		if labels := node.Labels; labels != nil {
			if product, ok := labels[pai.LabelNvdiaGPUProductName]; ok {
				res.Labels = map[string]string{pai.LabelNvdiaGPUProductName: product}
				res.Name = product
			}
		}
		ret[i] = res
	}
	return ret
}

func GetSKUResources(node corev1.Node,
	label string, anno string, prd string, resname corev1.ResourceName,
) []SKUResource {
	if node.Status.Capacity == nil {
		return nil
	}
	total := node.Status.Capacity.Name(resname, resource.DecimalSI)
	if total.IsZero() {
		return nil
	}
	instance := SKUResource{ResourceName: resname, ResourceQuantity: *total}
	if labels := node.Labels; labels != nil && label != "" {
		if product, ok := labels[label]; ok {
			instance.Name = product
			instance.Labels = map[string]string{label: product}
		}
	}
	if anno != "" && node.Annotations != nil {
		if rawname := node.Annotations[anno]; rawname != "" {
			instance.Name = rawname
		}
	}
	if instance.Name == "" {
		instance.Name = prd
	}
	if instance.Name == "" {
		return nil
	}
	return []SKUResource{instance}
}

// DCUDevice represents a Hygon DCU device parsed from hami.io/node-dcu-register annotation
// Format: 'DCU-0,4,65520,100,DCU-K100 AI,0,true:DCU-1,4,65520,100,DCU-K100 AI,0,true:'
// Fields: Id, Count, Devmem(MB), Devcore(percentage base), Type, Numa, Health
type DCUDevice struct {
	ID     int
	UUID   string // e.g. DCU-0
	Count  uint   // vDCU count per physical card
	Memory uint   // total memory in MB
	Cores  uint   // total cores (percentage base, typically 100)
	Type   string // e.g. DCU-K100 AI
	Numa   int
	Health bool
}

// GetVDCUResources parses node annotation hami.io/node-dcu-register and returns vDCU SKU resources
func GetVDCUResources(node corev1.Node) []SKUResource {
	if node.Annotations == nil {
		return nil
	}
	val, ok := node.Annotations[pai.AnnotationHamiDCURegister]
	if !ok || val == "" {
		return nil
	}
	dcus := ParseHamiNodeDCUAnnotations(val)
	if len(dcus) == 0 {
		return nil
	}
	// Aggregate by device type
	typeMap := make(map[string]DCUDevice)
	for _, dcu := range dcus {
		if !dcu.Health {
			continue
		}
		if existing, ok := typeMap[dcu.Type]; ok {
			// Use the max memory/cores as the baseline
			if dcu.Memory > existing.Memory {
				existing.Memory = dcu.Memory
			}
			if dcu.Cores > existing.Cores {
				existing.Cores = dcu.Cores
			}
			typeMap[dcu.Type] = existing
		} else {
			typeMap[dcu.Type] = dcu
		}
	}

	ret := make([]SKUResource, 0, len(typeMap))
	for _, dcu := range typeMap {
		res := SKUResource{
			Name:             dcu.Type,
			ResourceQuantity: *resource.NewQuantity(int64(dcu.Memory), resource.DecimalSI),
			ResourceName:     pai.HygonVDCUMemoryResourceName,
			Annotations: map[string]string{
				pai.AnnotationVDCUMemorySize: strconv.FormatInt(int64(dcu.Memory), 10),
				pai.AnnotationVDCUCoresSize:  strconv.FormatInt(int64(dcu.Cores), 10),
			},
		}
		// Try to get product name from node label
		if labels := node.Labels; labels != nil {
			if product, ok := labels[pai.LabelHygonDCUProductName]; ok {
				res.Labels = map[string]string{pai.LabelHygonDCUProductName: product}
				res.Name = product
			}
		}
		ret = append(ret, res)
	}
	return ret
}

// ParseHamiNodeDCUAnnotations parses the hami.io/node-dcu-register annotation
// Format: 'DCU-0,4,65520,100,DCU-K100 AI,0,true:DCU-1,4,65520,100,DCU-K100 AI,0,true:'
// Fields: Id, Count, Devmem(MB), Devcore, Type, Numa, Health
func ParseHamiNodeDCUAnnotations(str string) []DCUDevice {
	if !strings.Contains(str, ":") {
		return nil
	}
	retval := []DCUDevice{}
	for i, val := range strings.Split(str, ":") {
		if !strings.Contains(val, ",") {
			continue
		}
		items := strings.Split(val, ",")
		if len(items) < 7 {
			continue
		}
		count, _ := strconv.Atoi(items[1])
		devmem, _ := strconv.Atoi(items[2])
		devcore, _ := strconv.Atoi(items[3])
		numa, _ := strconv.Atoi(items[5])
		health, _ := strconv.ParseBool(items[6])
		retval = append(retval, DCUDevice{
			ID:     i,
			UUID:   items[0],
			Count:  uint(count),
			Memory: uint(devmem),
			Cores:  uint(devcore),
			Type:   items[4],
			Numa:   numa,
			Health: health,
		})
	}
	return retval
}

type GPUDevice struct {
	ID     int
	UUID   string
	Memory uint
	Number uint
	Type   string
	Health bool
}

// nolint lll
// https://github.com/volcano-sh/volcano/blob/0d6d3b6a0dee7fffbc4e71e41f758d6d206e92bb/pkg/scheduler/api/devices/nvidia/vgpu/utils.go#L91-L118
// 'GPU-5a2fd470-109c-a456-9051-f4b09994f610,10,8192,NVIDIA-NVIDIA GeForce GTX 1070,false:'
func ParseVolcanoNodeGPUAnnotations(str string) []GPUDevice {
	if !strings.Contains(str, ":") {
		return nil
	}
	retval := []GPUDevice{}
	for i, val := range strings.Split(str, ":") {
		if !strings.Contains(val, ",") {
			continue
		}
		items := strings.Split(val, ",")
		count, _ := strconv.Atoi(items[1])
		devmem, _ := strconv.Atoi(items[2])
		health, _ := strconv.ParseBool(items[4])
		retval = append(retval, GPUDevice{
			ID:     i,
			UUID:   items[0],
			Number: uint(count),
			Memory: uint(devmem),
			Type:   items[3],
			Health: health,
		})
	}
	return retval
}

type ListSKUOptions struct {
	FilterDeviceNames []string              // product name, nvidia-tesla-v100,Intel(R) Xeon(R) CPU E5-2682 v4 @ 2.50GHz
	IncludeResources  []corev1.ResourceName // include resource name
	ExcludeResources  []corev1.ResourceName // exclude resource name
	WithDisabled      bool                  // list with disabled sku
	Tenant            string                // filter by tenant can use sku
	WithVNPU          bool                  // include vnpu sku
}

func (o *ListSKUOptions) ApplyResourceName(name string) {
	switch name {
	case "cpu": // select not contains gpu
		o.ExcludeResources = append(o.ExcludeResources,
			pai.NvdiaGPUResourceName,          // no gpu
			pai.VolcanoVGPUMemoryResourceName, // no vgpu
			pai.HuaweiNPUResourceName310,      // no npu
			pai.HuaweiNPUResourceName910,      // no npu
			pai.HexaflakeGPUResourceName,      // no hexaflake gpu
			pai.HygonDCUResourceName,          // no hygon dcu
			pai.HygonVDCUMemoryResourceName,   // no hygon vdcu
		)
	case "gpu": // select contains gpu
		o.IncludeResources = append(o.IncludeResources, pai.NvdiaGPUResourceName, pai.HexaflakeGPUResourceName)
	case "sgpu", "vgpu": // select contains vgpu
		o.IncludeResources = append(o.IncludeResources, pai.VolcanoVGPUMemoryResourceName)
	case "npu":
		o.IncludeResources = append(o.IncludeResources, pai.HuaweiNPUResourceName310, pai.HuaweiNPUResourceName910)
	case "vnpu":
		o.WithVNPU = true
	case "dcu": // select contains dcu
		o.IncludeResources = append(o.IncludeResources, pai.HygonDCUResourceName)
	case "vdcu": // select contains vdcu
		o.IncludeResources = append(o.IncludeResources, pai.HygonVDCUMemoryResourceName)
	}
}

func (o *ListSKUOptions) AddIncludeResources(names []corev1.ResourceName) {
	o.IncludeResources = append(o.IncludeResources, names...)
}

func (m *CoreService) ListSKUs(ctx context.Context, region string, opts ListSKUOptions) ([]SKU, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	listOpts := []client.ListOption{
		client.InNamespace(m.options.Namespace),
	}
	if opts.WithVNPU {
		opts.AddIncludeResources(m.hamiConfigAccessor.GetVNPUResources(ctx, cli))
	}
	if !opts.WithDisabled {
		listOpts = append(listOpts, client.MatchingLabels{pai.LabelEnabled: "true"})
	}
	skulist := &paiv1beta1.StockKeepingUnitList{}
	if err := cli.List(ctx, skulist, listOpts...); err != nil {
		return nil, err
	}
	if opts.Tenant != "" {
		paitenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: opts.Tenant, Namespace: m.options.Namespace}}
		if err := cli.Get(ctx, client.ObjectKeyFromObject(paitenant), paitenant); err != nil {
			return nil, err
		}
		enabledSku := map[string]bool{}
		for resname := range paitenant.Spec.Resources.Limits {
			if strings.HasPrefix(string(resname), "sku/") {
				skuname := strings.TrimPrefix(string(resname), "sku/")
				enabledSku[skuname] = true
			}
		}
		// if no sku limit set in tenant, use all sku
		if len(enabledSku) > 0 {
			skulist.Items = slices.DeleteFunc(skulist.Items, func(item paiv1beta1.StockKeepingUnit) bool {
				return !enabledSku[item.Name]
			})
		}
	}
	list := []SKU{}
	for _, item := range skulist.Items {
		sku := SKU{Region: region}
		sku.From(&item)
		if SkuFilter(sku.Resources, opts.FilterDeviceNames, opts.IncludeResources, opts.ExcludeResources) {
			list = append(list, sku)
		}
	}
	// sort
	slices.SortFunc(list, func(i, j SKU) int {
		return strings.Compare(i.Name, j.Name)
	})
	return list, nil
}

func SkuFilter(list []SKUResource, names []string, includes, excludes []corev1.ResourceName) bool {
	nameMatch := len(names) == 0 ||
		slices.ContainsFunc(list, func(item SKUResource) bool { return slices.Contains(names, item.Name) })
	keys := slicesMap(list, func(item SKUResource) corev1.ResourceName { return item.ResourceName })
	includesMatch := len(includes) == 0 || containsAny(keys, includes)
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

func containsAny[T comparable](list []T, names []T) bool {
	for _, name := range names {
		if slices.Contains(list, name) {
			return true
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
	sku := &SKU{Base: Base{Name: name}}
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
