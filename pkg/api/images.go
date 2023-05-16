package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Image = service.Image

func (a *API) ListGlobalFrameworks(req *restful.Request, resp *restful.Response) {
	list, err := a.service.ListPublicImages(req.Request.Context())
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) ListTenantImages(req *restful.Request, resp *restful.Response) {
	tenant := req.PathParameter("tenant")
	list, err := a.service.ListImages(req.Request.Context(), tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) CreateUpdateTenantImage(req *restful.Request, resp *restful.Response) {
	tenant := req.PathParameter("tenant")
	framework := &Image{}
	if err := req.ReadEntity(framework); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), framework)
	if err := a.service.ApplyImages(req.Request.Context(), tenant, framework); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, framework)
}

func (a *API) DeleteTenantImage(req *restful.Request, resp *restful.Response) {
	tenant, name := req.PathParameter("tenant"), req.PathParameter("name")
	if err := a.service.DeleteImages(req.Request.Context(), tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
