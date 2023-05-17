package api

import (
	"time"

	"github.com/emicklei/go-restful/v3"
	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Workspace = service.Workspace

func (a *API) ListWorkspaces(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	labelSelector := request.Query(req.Request, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}
	list, err := a.service.ListWorkspaces(req.Request.Context(), region, tenant, labelssel)
	if err != nil {
		response.Error(resp, err)
		return
	}

	paged := response.PageFromRequest(req.Request, list,
		func(item Workspace) string { return item.Name },
		func(item Workspace) time.Time { return item.UpdatedAt })

	response.OK(resp, paged)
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
	workspace.Name = workspacename
	if err := a.service.UpdateWorkspace(req.Request.Context(), region, tenant, workspace); err != nil {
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
