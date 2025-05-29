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
	"fmt"
	"strings"

	"golang.org/x/exp/slices"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	LabelHuaweiNPUProductName = "feature.node.kubernetes.io/ascend-accelerator"
	LabelNvdiaGPUProductName  = "nvidia.com/gpu.product"
	LabelCPUModelName         = pai.LabelFeatureCPUModelName

	LabelHexaflakeGPUProductName = "hexaflake.com/aigpu.product"
)

const (
	AnnotationVMemorySize = "kubegems.io/vgpu-memory-size" // per vgpu memory size, 1 * volcano.sh/vgpu-memory = AnnotationPerVMemorySize
)

const (
	NvdiaGPUResourceName     = corev1.ResourceName("nvidia.com/gpu")
	HuaweiNPUResourceName910 = corev1.ResourceName("huawei.com/Ascend910")
	HuaweiNPUResourceName310 = corev1.ResourceName("huawei.com/Ascend310")

	HexaflakeGPUResourceName    = corev1.ResourceName("hexaflake/gpu")
	HexaflakeDevMemResourceName = corev1.ResourceName("hexaflake.host/dev_mem")
)

const (
	VolcanoVGPUNumberResourceName = corev1.ResourceName("volcano.sh/vgpu-number")
	VolcanoVGPUMemoryResourceName = corev1.ResourceName("volcano.sh/vgpu-memory")
)
const AnnotationVolcanoVGPURegister = "volcano.sh/node-vgpu-register"

type Region struct {
	Base
	ClusterName               string `json:"clusterName"`               // Region cluster name
	RDMANetworkAttachmentName string `json:"rdmaNetworkAttachmentName"` // 默认rdma网络名字， 例如 iboip/ib_shared_network_a
	// nolint tagliatelle
	RDMANetworkCIDR       string `json:"rdmaNetworkCIDR"`       // 默认rdma网络CIDR， 例如 192.168.5.0/24
	RDMANetworkDeviceName string `json:"rdmaNetworkDeviceName"` // 默认rdma网络设备名字, 例如 rdma/rdma_shared_device_a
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
	Usage       map[string]string         `json:"usage"`
	Resources   map[string]ResourceStatus `json:"resources"`
	Role        string                    `json:"role"`
}

type (
	ResourceStatus struct {
		Name        corev1.ResourceName `json:"name,omitempty"`
		ProductName string              `json:"productName,omitempty"` // human readable name
		Total       resource.Quantity   `json:"total,omitempty"`
		Used        resource.Quantity   `json:"used,omitempty"`
		Selector    map[string]string   `json:"selector,omitempty"` // node selector to match
		Annotations map[string]string   `json:"annotations,omitempty"`
	}
)

func GetCPUStatus(node paiv1beta1.Node) *ResourceStatus {
	instance := GetDeviceInstance(node, LabelCPUModelName, "", corev1.ResourceCPU)
	if instance == nil {
		return nil
	}
	if annotations := node.Status.Annotations; annotations != nil {
		if rawname := annotations[pai.AnnotationFeatureCPUModelNameRaw]; rawname != "" {
			instance.ProductName = rawname
		}
	}
	return instance
}

func GetDeviceInstance(node paiv1beta1.Node,
	productlabel string, productname string, resourcename corev1.ResourceName,
) *ResourceStatus {
	if node.Status.Resource.Capacity == nil {
		node.Status.Resource.Capacity = corev1.ResourceList{}
	}
	if node.Status.Resource.Limits == nil {
		node.Status.Resource.Limits = corev1.ResourceList{}
	}
	total := node.Status.Resource.Capacity.Name(resourcename, resource.DecimalSI)
	if total.IsZero() {
		return nil
	}
	used := node.Status.Resource.Requests.Name(resourcename, resource.DecimalSI)
	instance := &ResourceStatus{Name: resourcename, Total: *total, Used: *used}
	if labels := node.Status.Labels; labels != nil && productlabel != "" {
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
	return applyStorage(ctx, m.s, region)
}

func (m *CoreService) RemoveRegion(ctx context.Context, name string) error {
	return m.s.Delete(ctx, &Region{Base: Base{Name: name}})
}

// nolint funlen
func (m *CoreService) getClusterDetail(ctx context.Context, clustername string) (*RegionDetail, error) {
	cli, err := m.c.RawClientOf(clustername)
	if err != nil {
		return nil, err
	}
	nodelist := &paiv1beta1.NodeList{}
	if err := cli.List(ctx, nodelist); err != nil {
		return nil, err
	}
	regionnodes := make([]Node, 0, len(nodelist.Items))
	for _, node := range nodelist.Items {
		if node.Status.Labels == nil {
			node.Status.Labels = map[string]string{}
		}
		regionnode := Node{
			Name:        node.Name,
			Labels:      node.Status.Labels,
			Annotations: node.Status.Annotations,
			Usage: map[string]string{
				"phase": func() string {
					switch node.Status.Ready {
					case corev1.ConditionFalse:
						return "NotReady"
					case corev1.ConditionTrue:
						return "Ready"
					default:
						return "Unknown"
					}
				}(),
				"ascendNpuDriverVersion":   node.Status.Labels["feature.node.kubernetes.io/npu-driver-version"],
				"ascendNpuFirmwareVersion": node.Status.Labels["feature.node.kubernetes.io/npu-firmware-version"],
				"nvidiaDriverVersion": fmt.Sprintf("%s.%s.%s",
					node.Status.Labels["nvidia.com/cuda.driver.major"],
					node.Status.Labels["nvidia.com/cuda.driver.minor"],
					node.Status.Labels["nvidia.com/cuda.driver.rev"]),
				"nvidiaCudaVersion": fmt.Sprintf("%s.%s",
					node.Status.Labels["nvidia.com/cuda.runtime.major"],
					node.Status.Labels["nvidia.com/cuda.runtime.minor"]),
				"hexaflakeDriverVersion": node.Status.Labels["hexaflake.com/driver"],
			},
			Resources: func() map[string]ResourceStatus {
				resources := map[string]ResourceStatus{}
				if cpu := GetCPUStatus(node); cpu != nil {
					resources[cpu.Name.String()] = *cpu
				}
				if gpu := GetDeviceInstance(node, LabelNvdiaGPUProductName, "", NvdiaGPUResourceName); gpu != nil {
					resources[gpu.Name.String()] = *gpu
				}
				if hexaflake := GetDeviceInstance(node, LabelHexaflakeGPUProductName, "", HexaflakeGPUResourceName); hexaflake != nil {
					resources[hexaflake.Name.String()] = *hexaflake
				}
				if npu910 := GetDeviceInstance(node, LabelHuaweiNPUProductName, "", HuaweiNPUResourceName910); npu910 != nil {
					resources[npu910.Name.String()] = *npu910
				}
				if npu310 := GetDeviceInstance(node, LabelHuaweiNPUProductName, "", HuaweiNPUResourceName910); npu310 != nil {
					resources[npu310.Name.String()] = *npu310
				}
				if mem := GetDeviceInstance(node, "", "memory", corev1.ResourceMemory); mem != nil {
					resources[mem.Name.String()] = *mem
				}
				if vgpu := GetDeviceInstance(node, "", "sgpu", VolcanoVGPUNumberResourceName); vgpu != nil {
					resources[vgpu.Name.String()] = *vgpu
				}
				return resources
			}(),
			Role: node.Status.Labels[pai.LabelNodeRole],
		}
		regionnodes = append(regionnodes, regionnode)
	}
	// sort
	slices.SortFunc(regionnodes, func(i, j Node) int {
		return strings.Compare(i.Name, j.Name)
	})
	return &RegionDetail{Nodes: regionnodes}, nil
}

func GetMapVal(kvs map[string]string, key string) string {
	if kvs == nil {
		return ""
	}
	return kvs[key]
}

func (m *CoreService) LabelNode(ctx context.Context, region string, nodename string, labels map[string]string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	patches := []string{}
	for k, v := range labels {
		if strings.HasSuffix(k, "-") {
			patches = append(patches, fmt.Sprintf(`{"op":"remove","path":"/metadata/labels/%s"}`, strings.TrimSuffix(k, "-")))
		} else {
			patches = append(patches, fmt.Sprintf(`{"op":"replace","path":"/metadata/labels/%s","value":"%s"}`, k, v))
		}
	}
	return cli.Patch(ctx,
		&corev1.Node{ObjectMeta: v1.ObjectMeta{Name: nodename}},
		client.RawPatch(types.JSONPatchType, []byte(fmt.Sprintf("[%s]", strings.Join(patches, ",")))))
}
