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

package api

import (
	"net/http"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
	route "xiaoshiai.cn/common/rest/api"
)

type (
	SKU                 = service.SKU
	SKUClusterResources = service.SKUClusterResources
)

func (a *API) ListRegionSKUResources(resp http.ResponseWriter, req *http.Request) {
	region := api.Path(req, "region", "")
	gpuNames, sgpuNames, npuNames := api.Query(req, "gpu-name", ""), api.Query(req, "sgpu-name", ""), api.Query(req, "npu-name", "")
	vnpuName := api.Query(req, "vnpu-name", "")
	dcuName := api.Query(req, "dcu-name", "")
	vdcuName := api.Query(req, "vdcu-name", "")

	resources, err := a.service.RegionSKUItems(req.Context(), region, service.RegionSKUItemsFilter{
		GPUName: gpuNames, SGPUName: sgpuNames, NPUName: npuNames, VNPUName: vnpuName, DCUName: dcuName, VDCUName: vdcuName,
	})
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, resources)
}

type SKUInfo struct {
	Name      string               `json:"name,omitempty"`
	Resources service.SKUResources `json:"resources,omitempty"`
	Config    service.SKUConfig    `json:"config,omitempty"`
	OnSale    bool                 `json:"onSale"`
}

func (a *API) ListEnabledSkuInfos(resp http.ResponseWriter, req *http.Request) {
	region := api.Path(req, "region", "")
	tenant := api.Path(req, "tenant", "")
	filterdevice := api.Query(req, "device-name", []string{})
	resourceName := api.Query(req, "resource-name", "")
	resourcenames := strings.Split(resourceName, ",")

	filter := service.ListSKUOptions{
		FilterDeviceNames: filterdevice,
		Tenant:            tenant,
	}
	for _, name := range resourcenames {
		filter.ApplyResourceName(name)
	}

	list, err := a.service.ListSKUs(req.Context(), region, filter)
	if err != nil {
		api.Error(resp, err)
		return
	}
	ret := make([]SKUInfo, len(list))
	for i, item := range list {
		ret[i] = SKUInfo{
			Name:      item.Name,
			Resources: item.Resources,
			Config:    item.Config,
			OnSale:    !item.SoldOut,
		}
	}
	api.Success(resp, ret)
}

func (a *API) ListRegionSKUs(resp http.ResponseWriter, req *http.Request) {
	region := api.Path(req, "region", "")
	filterdevice := api.Query(req, "device-name", []string{})
	resourcename := api.Query(req, "resource-name", "")

	filter := service.ListSKUOptions{
		FilterDeviceNames: filterdevice,
		WithDisabled:      true,
	}
	filter.ApplyResourceName(resourcename)

	list, err := a.service.ListSKUs(req.Context(), region, filter)
	if err != nil {
		api.Error(resp, err)
		return
	}
	if listopts := api.GetListOptions(req); listopts.Sort == "" {
		api.Success(resp, PageBaseSort(list, listopts, func(a, b service.SKU) int {
			return cmpSKUResources(a, b, "cpu", "nvidia.com/gpu", "memory")
		}))
	} else {
		api.Success(resp, PageBase(req, list))
	}
}

func cmpSKUResources(a, b service.SKU, resourceNames ...string) int {
	for _, name := range resourceNames {
		ra, rb := getResource(a, name), getResource(b, name)
		if cmp := ra.Cmp(rb); cmp != 0 {
			return cmp
		}
	}
	return 0
}

func getResource(sku service.SKU, name string) resource.Quantity {
	for _, item := range sku.Resources {
		if item.ResourceName == corev1.ResourceName(name) {
			return item.ResourceQuantity.DeepCopy()
		}
	}
	return resource.Quantity{}
}

func (a *API) CreateRegionSKU(resp http.ResponseWriter, req *http.Request) {
	region := api.Path(req, "region", "")
	sku := &SKU{}
	if err := ReadEntityWithValidateCtx(req, sku); err != nil {
		api.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Context(), sku)
	if err := a.service.CreateRegionSKU(req.Context(), region, sku); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, sku)
}

func (a *API) DeleteRegionSKU(resp http.ResponseWriter, req *http.Request) {
	region, name := api.Path(req, "region", ""), api.Path(req, "sku", "")
	if err := a.service.DeleteRegionSKU(req.Context(), region, name); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, nil)
}

func (a *API) GetRegionSKU(resp http.ResponseWriter, req *http.Request) {
	region, name := api.Path(req, "region", ""), api.Path(req, "sku", "")
	sku, err := a.service.GetRegionSKU(req.Context(), region, name)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, sku)
}

func (a *API) UpdateRegionSKU(resp http.ResponseWriter, req *http.Request) {
	region, name := api.Path(req, "region", ""), api.Path(req, "sku", "")
	sku := &SKU{}
	if err := ReadEntityWithValidateCtx(req, sku); err != nil {
		api.Error(resp, err)
		return
	}
	sku.Name = name
	if err := a.service.UpdateRegionSKU(req.Context(), region, sku); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, sku)
}

func (a *API) routesTenantSkus() api.Group {
	return route.NewGroup("/sku-infos").Tag("Region SKU").
		Route(
			route.GET("").Doc("list enabled sku").
				To(a.ListEnabledSkuInfos).
				Param(
					route.QueryParam("device-name",
						"filter by device name. e.g. device-name=A100").Optional(),
					route.QueryParam("resource-name",
						"filter by resource name. e.g. resource-name=cpu").Optional().
						In("cpu", "gpu", "sgpu", "npu", "vnpu", "dcu", "vdcu"),
				).
				Response([]SKUInfo{}),
		)
}

func (a *API) routesSkus() []api.Group {
	return []api.Group{
		route.NewGroup("/sku-resources").Tag("Region SKU").
			Route(
				route.GET("").Doc("list sku resources").
					To(a.ListRegionSKUResources).
					Param(
						route.QueryParam("gpu-name", "filter by gpu name. e.g. gpu-name=A100").Optional(),
						route.QueryParam("sgpu-name", "filter by sgpu name.").Optional(),
						route.QueryParam("npu-name", "filter by npu name.").Optional(),
						route.QueryParam("dcu-name", "filter by dcu name. e.g. dcu-name=K100AI").Optional(),
						route.QueryParam("vdcu-name", "filter by vdcu name. e.g. vdcu-name=DCU-K100 AI").Optional(),
					).
					Response(SKUClusterResources{}),
			),
		route.NewGroup("/sku-infos").Tag("Region SKU").
			Route(
				route.GET("").Doc("list enabled sku").
					To(a.ListEnabledSkuInfos).
					Param(
						route.QueryParam("device-name",
							"filter by device name. e.g. device-name=A100").Optional(),
						route.QueryParam("resource-name",
							"filter by resource name. e.g. resource-name=cpu").Optional().
							In("cpu", "gpu", "sgpu", "npu", "vnpu", "dcu", "vdcu"),
					).
					Response([]SKUInfo{}),
			),
		route.NewGroup("/skus").Tag("Region SKU").
			Route(
				route.GET("").Doc("list skus").
					To(a.ListRegionSKUs).
					Param(pagesParams...).
					Param(
						route.QueryParam("device-name",
							"filter by device name. e.g. device-name=A100").Optional(),
						route.QueryParam("resource-name",
							"filter by resource name. e.g. resource-name=cpu").Optional().
							In("cpu", "gpu", "sgpu", "npu", "vnpu", "dcu", "vdcu"),
					).
					Response([]SKU{}),
				route.POST("").Doc("create sku").
					To(a.CreateRegionSKU).
					Param(
						route.BodyParam("body", SKU{}),
					).
					Response(SKU{}),
				route.GET("/{sku}").Doc("get sku").
					To(a.GetRegionSKU).
					Param(
						route.PathParam("sku", "sku name")).
					Response(SKU{}),
				route.DELETE("/{sku}").Doc("delete sku").
					Param(
						route.PathParam("sku", "sku name")).
					To(a.DeleteRegionSKU),
				route.PUT("/{sku}").Doc("update sku").
					To(a.UpdateRegionSKU).
					Param(
						route.PathParam("sku", "sku name")).
					Response(SKU{}),
			),
	}
}
