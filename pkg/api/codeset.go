package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type CodeSet = service.CodeSet

func (a *API) ListReginTenantCodeSets(req *restful.Request, resp *restful.Response) {
	region, tentant := req.PathParameter("region"), req.PathParameter("tenant")
	opts := request.GetListOptions(req.Request)
	list, total, err := a.service.ListCodesets(req.Request.Context(), region, tentant, opts)
	if err != nil {
		response.Error(resp, err)
		return
	}
	v := response.Page[CodeSet]{
		Total: int64(total),
		List:  list,
		Page:  int64(opts.Page),
		Size:  int64(opts.Size),
	}
	response.OK(resp, v)
}

func (a *API) CreateRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	region, tentant := req.PathParameter("region"), req.PathParameter("tenant")
	codeset := &CodeSet{}
	if err := req.ReadEntity(codeset); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.CreateCodeset(req.Request.Context(), region, tentant, codeset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, codeset)
}

func (a *API) CreateUpdateRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	region, tentant := req.PathParameter("region"), req.PathParameter("tenant")
	codeset := &CodeSet{}
	if err := ReadEntityWithValidateCtx(req, codeset); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.ApplyCodeset(req.Request.Context(), region, tentant, codeset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, codeset)
}

func (a *API) GetRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	region, tentant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("codeset")
	codeset, err := a.service.GetCodeset(req.Request.Context(), region, tentant, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, codeset)
}

func (a *API) DeleteRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	regin, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("codeset")
	if err := a.service.DeleteCodeset(req.Request.Context(), regin, tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}
