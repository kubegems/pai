package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type ModelSet = service.ModelSet

func (a *API) ListRegionTenantModelSets(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	modelsets, err := a.service.ListModelsets(req.Request.Context(), region, tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, modelsets)
}

func (a *API) CreateRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	modelset := &ModelSet{}
	if err := req.ReadEntity(modelset); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.CreateModelset(req.Request.Context(), region, tenant, modelset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, modelset)
}

func (a *API) CreateUpdateRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	modelset := &ModelSet{}
	if err := ReadEntityWithValidateCtx(req, modelset); err != nil {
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
	region, tenant, modelsetname := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("modelset")
	modelset, err := a.service.GetModelset(req.Request.Context(), region, tenant, modelsetname)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, modelset)
}

func (a *API) DeleteRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	region, tenant, modelsetname := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("modelset")
	if err := a.service.DeleteModelset(req.Request.Context(), region, tenant, modelsetname); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
