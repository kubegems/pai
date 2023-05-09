package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Workspace = service.Workspace

func (a *API) ListWorkspaces(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	opts := request.GetListOptions(req.Request)
	list, total, err := a.service.ListWorkspaces(req.Request.Context(), region, tenant, opts)
	if err != nil {
		response.Error(resp, err)
		return
	}
	v := response.Page[Workspace]{
		Total: int64(total),
		List:  list,
		Page:  int64(opts.Page),
		Size:  int64(opts.Size),
	}
	response.OK(resp, v)
}

func (a *API) CreateWorkspace(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	workspace := &Workspace{}
	if err := ReadEntityWithValidateCtx(req, workspace); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.CreateWorkspace(req.Request.Context(), region, tenant, workspace); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, workspace)
}

func (a *API) UpdateWorkspace(req *restful.Request, resp *restful.Response) {
	region, tenant, workspacename := req.PathParameter("region"),
		req.PathParameter("tenant"), req.PathParameter("workspace")
	workspace := &Workspace{}
	if err := ReadEntityWithValidateCtx(req, workspace); err != nil {
		response.Error(resp, err)
		return
	}
	workspace.Region, workspace.Tenant, workspace.Name = region, tenant, workspacename
	if err := a.service.UpdateWorkspace(req.Request.Context(), workspace); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, workspace)
}

func (a *API) GetWorkspace(req *restful.Request, resp *restful.Response) {
	region, tenant, workspacename := req.PathParameter("region"),
		req.PathParameter("tenant"), req.PathParameter("workspace")
	workspace, err := a.service.GetWorkspace(req.Request.Context(), region, tenant, workspacename)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, workspace)
}

func (a *API) DeleteWorkspace(req *restful.Request, resp *restful.Response) {
	region, tenant, workspacename := req.PathParameter("region"),
		req.PathParameter("tenant"), req.PathParameter("workspace")
	if err := a.service.DeleteWorkspace(req.Request.Context(), region, tenant, workspacename); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
