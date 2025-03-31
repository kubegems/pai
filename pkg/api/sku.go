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
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type (
	SKU                 = service.SKU
	SKUClusterResources = service.SKUClusterResources
)

func (a *API) ListRegionSKUResources(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	gpuNames, sgpuNames, npuNames := request.Query(req, "gpu-name", ""), request.Query(req, "sgpu-name", ""), request.Query(req, "npu-name", "")

	resources, err := a.service.RegionSKUItems(req.Context(), region, service.RegionSKUItemsFilter{
		GPUName: gpuNames, SGPUName: sgpuNames, NPUName: npuNames,
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, resources)
}

type SKUInfo struct {
	Name      string               `json:"name,omitempty"`
	Resources service.SKUResources `json:"resources,omitempty"`
	Config    service.SKUConfig    `json:"config,omitempty"`
	OnSale    bool                 `json:"onSale"`
}

func (a *API) ListEnabledSkuInfos(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	filterdevice := request.Query(req, "device-name", []string{})
	resourceName := request.Query(req, "resource-name", "")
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
		response.Error(resp, err)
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
	response.OK(resp, ret)
}

func (a *API) ListRegionSKUs(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	filterdevice := request.Query(req, "device-name", []string{})
	resourcename := request.Query(req, "resource-name", "")

	filter := service.ListSKUOptions{
		FilterDeviceNames: filterdevice,
		WithDisabled:      true,
	}
	filter.ApplyResourceName(resourcename)

	list, err := a.service.ListSKUs(req.Context(), region, filter)
	if err != nil {
		response.Error(resp, err)
		return
	}
	if listopts := request.GetListOptions(req); listopts.Sort == "" {
		response.OK(resp, PageBaseSort(list, listopts, func(a, b service.SKU) int {
			return cmpSKUResources(a, b, "cpu", "nvidia.com/gpu", "memory")
		}))
	} else {
		response.OK(resp, PageBase(req, list))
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
	region := request.Path(req, "region", "")
	sku := &SKU{}
	if err := ReadEntityWithValidateCtx(req, sku); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Context(), sku)
	if err := a.service.CreateRegionSKU(req.Context(), region, sku); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, sku)
}

func (a *API) DeleteRegionSKU(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "sku", "")
	if err := a.service.DeleteRegionSKU(req.Context(), region, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}

func (a *API) GetRegionSKU(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "sku", "")
	sku, err := a.service.GetRegionSKU(req.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, sku)
}

func (a *API) UpdateRegionSKU(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "sku", "")
	sku := &SKU{}
	if err := ReadEntityWithValidateCtx(req, sku); err != nil {
		response.Error(resp, err)
		return
	}
	sku.Name = name
	if err := a.service.UpdateRegionSKU(req.Context(), region, sku); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, sku)
}

func (a *API) routesTenantSkus() *route.Group {
	return route.NewGroup("/sku-infos").Tag("Region SKU").
		AddRoutes(
			route.GET("").Doc("list enabled sku").
				To(a.ListEnabledSkuInfos).
				Parameters(
					route.QueryParameter("device-name",
						"filter by device name. e.g. device-name=A100").Optional(),
					route.QueryParameter("resource-name",
						"filter by resource name. e.g. resource-name=cpu").Optional().
						In("cpu", "gpu", "sgpu"),
				).
				Response([]SKUInfo{}),
		)
}

func (a *API) routesSkus() []*route.Group {
	return []*route.Group{
		route.NewGroup("/sku-resources").Tag("Region SKU").
			AddRoutes(
				route.GET("").Doc("list sku resources").
					To(a.ListRegionSKUResources).
					Parameters(
						route.QueryParameter("gpu-name", "filter by gpu name. e.g. gpu-name=A100").Optional(),
						route.QueryParameter("sgpu-name", "filter by sgpu name.").Optional(),
						route.QueryParameter("npu-name", "filter by npu name.").Optional(),
					).
					Response(SKUClusterResources{}),
			),
		route.NewGroup("/sku-infos").Tag("Region SKU").
			AddRoutes(
				route.GET("").Doc("list enabled sku").
					To(a.ListEnabledSkuInfos).
					Parameters(
						route.QueryParameter("device-name",
							"filter by device name. e.g. device-name=A100").Optional(),
						route.QueryParameter("resource-name",
							"filter by resource name. e.g. resource-name=cpu").Optional().
							In("cpu", "gpu", "sgpu"),
					).
					Response([]SKUInfo{}),
			),
		route.NewGroup("/skus").Tag("Region SKU").
			AddRoutes(
				route.GET("").Doc("list skus").
					To(a.ListRegionSKUs).
					Parameters(pagesParams...).
					Parameters(
						route.QueryParameter("device-name",
							"filter by device name. e.g. device-name=A100").Optional(),
						route.QueryParameter("resource-name",
							"filter by resource name. e.g. resource-name=cpu").Optional().
							In("cpu", "gpu", "sgpu"),
					).
					Response([]SKU{}),
				route.POST("").Doc("create sku").
					To(a.CreateRegionSKU).
					Parameters(
						route.BodyParameter("body", SKU{}),
					).
					Response(SKU{}),
				route.GET("/{sku}").Doc("get sku").
					To(a.GetRegionSKU).
					Parameters(
						route.PathParameter("sku", "sku name")).
					Response(SKU{}),
				route.DELETE("/{sku}").Doc("delete sku").
					Parameters(
						route.PathParameter("sku", "sku name")).
					To(a.DeleteRegionSKU),
				route.PUT("/{sku}").Doc("update sku").
					To(a.UpdateRegionSKU).
					Parameters(
						route.PathParameter("sku", "sku name")).
					Response(SKU{}),
			),
	}
}
