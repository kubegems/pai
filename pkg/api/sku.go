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

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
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
	gpuNames := request.Query(req, "gpu-name", []string{})

	maxfn := func(in, exists resource.Quantity) resource.Quantity {
		if in.Cmp(exists) > 0 {
			return in
		}
		return exists
	}
	resources, err := a.service.ReduceRegionNodesResources(req.Context(), maxfn, region, gpuNames...)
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
	filterdevice := request.Query(req, "device-name", []string{})
	list, err := a.service.ListSKUs(req.Context(), region, service.ListSKUOptions{
		FilterDeviceNames: filterdevice,
	})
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

	includes, excludes := []corev1.ResourceName{}, []corev1.ResourceName{}
	switch request.Query(req, "resource-name", "") {
	case "cpu": // select not contains gpu
		excludes = append(excludes, service.NvdiaGPUResourceName)
	case "gpu": // select contains gpu
		includes = append(includes, service.NvdiaGPUResourceName)
	}

	list, err := a.service.ListSKUs(req.Context(), region, service.ListSKUOptions{
		FilterDeviceNames: filterdevice,
		WithDisabled:      true,
		IncludeResources:  includes,
		ExcludeResources:  excludes,
	})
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
