package api

import (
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
	resources, err := a.service.SumRegionNodesResources(req.Request.Context(), region)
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
}

func (a *API) ListEnabledSkuInfos(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	list, err := a.service.ListEnabledSKU(req.Request.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	ret := make([]SKUInfo, len(list))
	for i, sku := range list {
		ret[i] = SKUInfo{
			Name:      sku.Name,
			Resources: sku.Resources,
			Config:    sku.Config,
		}
	}
	response.OK(resp, ret)
}

func (a *API) ListRegionSKUs(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	filterdevices := request.Query(req.Request, "device-name", []string{})
	listopts := request.GetListOptions(req.Request)

	list, total, err := a.service.ListSKUs(req.Request.Context(), region, listopts, filterdevices...)
	if err != nil {
		response.Error(resp, err)
		return
	}
	page := response.Page[SKU]{
		Total: total,
		List:  list,
		Page:  int64(listopts.Page),
		Size:  int64(listopts.Size),
	}
	response.OK(resp, page)
}

func (a *API) CreateRegionSKU(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	sku := &SKU{}
	if err := ReadEntityWithValidateCtx(req, sku); err != nil {
		response.Error(resp, err)
		return
	}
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
