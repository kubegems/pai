package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Framework = service.Framework

func (a *API) ListGlobalFrameworks(req *restful.Request, resp *restful.Response) {
	list, err := a.service.ListPublicFrameworks(req.Request.Context())
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) ListTenantFrameworks(req *restful.Request, resp *restful.Response) {
	tenant := req.PathParameter("tenant")
	list, err := a.service.ListFrameworks(req.Request.Context(), tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) CreateUpdateTenantFramework(req *restful.Request, resp *restful.Response) {
	tenant := req.PathParameter("tenant")
	framework := Framework{}
	if err := req.ReadEntity(&framework); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.ApplyFramework(req.Request.Context(), tenant, framework); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, framework)
}

func (a *API) DeleteTenantFramework(req *restful.Request, resp *restful.Response) {
	tenant, name := req.PathParameter("tenant"), req.PathParameter("name")
	if err := a.service.DeleteFramework(req.Request.Context(), tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
