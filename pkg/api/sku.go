package api

import (
	"net/http"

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
	resources, err := a.service.SumRegionNodesResources(req.Context(), region, gpuNames...)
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

	withOutGPU := request.Query(req, "no-gpu", false)
	withOutCPU := request.Query(req, "no-cpu", false)

	resourceName := request.Query(req, "resource-name", "")
	switch resourceName {
	case "cpu":
		withOutGPU = true
	case "gpu":
		withOutCPU = true
	}

	list, err := a.service.ListSKUs(req.Context(), region, service.ListSKUOptions{
		FilterDeviceNames: filterdevice,
		WithDisabled:      true,
		WithOutGPU:        withOutGPU,
		WithOutCPU:        withOutCPU,
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, PageBase(req, list))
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
