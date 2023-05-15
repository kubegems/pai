package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Priority = service.Priority

func (a *API) ListPriority(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	prioritys, err := a.service.ListPriority(req.Request.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, prioritys)
}

func (a *API) CreateUpdatePriority(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("priority")
	priority := &Priority{}
	// TODO: priority name must not start with "system-"
	if err := ReadEntityWithValidateCtx(req, priority); err != nil {
		response.Error(resp, err)
		return
	}
	if name != "" {
		priority.Name = name
	}
	if err := a.service.ApplyPriority(req.Request.Context(), region, priority.Name, priority); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, priority)
}

func (a *API) GetRegionPriority(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("priority")
	priority, err := a.service.GetPriority(req.Request.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, priority)
}

func (a *API) DeleteRegionPriority(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("priority")
	if err := a.service.DeletePriority(req.Request.Context(), region, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
