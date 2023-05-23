package api

import (
	"net/http"
	"time"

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

func (a *API) ListEnabledSkuInfos(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	list, err := a.service.ListEnabledSKU(req.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) ListRegionSKUs(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	filterdevices := request.Query(req, "device-name", []string{})
	list, err := a.service.ListSKUs(req.Context(), region, filterdevices...)
	if err != nil {
		response.Error(resp, err)
		return
	}
	paged := response.PageFromRequest(req, list,
		func(item SKU) string { return item.Name },
		func(item SKU) time.Time { return item.UpdatedAt })
	response.OK(resp, paged)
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
