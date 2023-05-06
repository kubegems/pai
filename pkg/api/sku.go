package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type SKU = service.SKU

func (a *API) ListRegionSKUs(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	opts := request.GetListOptions(req.Request)
	list, total, err := a.service.ListRegionSKUs(req.Request.Context(), region, opts)
	if err != nil {
		response.Error(resp, err)
		return
	}
	v := response.Page[SKU]{
		Total: int64(total),
		List:  list,
		Page:  int64(opts.Page),
		Size:  int64(opts.Size),
	}
	response.OK(resp, v)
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
	if err := a.service.UpdateRegionSKU(req.Request.Context(), region, name, sku); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, sku)
}
