package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Modelset = service.Modelset

func (a *API) ListRegionTenantModelSets(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	modelsets, err := a.service.ListModelsets(req.Request.Context(), region, tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, modelsets)
}

func (a *API) CreateUpdateRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	modelset := &Modelset{}
	if err := req.ReadEntity(modelset); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.ApplyModelset(req.Request.Context(), region, tenant, modelset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, modelset)
}

func (a *API) GetRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	region, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("name")
	modelset, err := a.service.GetModelset(req.Request.Context(), region, tenant, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, modelset)
}

func (a *API) DeleteRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	region, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("name")
	if err := a.service.DeleteModelset(req.Request.Context(), region, tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
