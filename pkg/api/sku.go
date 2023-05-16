package api

import (
	"time"

	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type (
	SKU                 = service.SKU
	SKUClusterResources = service.SKUClusterResources
)

func (a *API) ListRegionSKUResources(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	gpuNames := request.Query(req.Request, "gpu-name", []string{})
	resources, err := a.service.SumRegionNodesResources(req.Request.Context(), region, gpuNames...)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, resources)
}

func (a *API) ListEnabledSkuInfos(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	list, err := a.service.ListEnabledSKU(req.Request.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) ListRegionSKUs(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	filterdevices := request.Query(req.Request, "device-name", []string{})
	list, err := a.service.ListSKUs(req.Request.Context(), region, filterdevices...)
	if err != nil {
		response.Error(resp, err)
		return
	}
	paged := response.PageFromRequest(req.Request, list,
		func(item SKU) string { return item.Name },
		func(item SKU) time.Time { return item.UpdatedAt })
	response.OK(resp, paged)
}

func (a *API) CreateRegionSKU(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	sku := &SKU{}
	if err := ReadEntityWithValidateCtx(req, sku); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), sku)
	if err := a.service.CreateRegionSKU(req.Request.Context(), region, sku); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, sku)
}

func (a *API) DeleteRegionSKU(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("sku")
	if err := a.service.DeleteRegionSKU(req.Request.Context(), region, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}

func (a *API) GetRegionSKU(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("sku")
	sku, err := a.service.GetRegionSKU(req.Request.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, sku)
}

func (a *API) UpdateRegionSKU(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("sku")
	sku := &SKU{}
	if err := ReadEntityWithValidateCtx(req, sku); err != nil {
		response.Error(resp, err)
		return
	}
	sku.Name = name
	if err := a.service.UpdateRegionSKU(req.Request.Context(), region, sku); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, sku)
}
