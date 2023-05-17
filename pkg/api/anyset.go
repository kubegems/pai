package api

import (
	"fmt"
	"time"

	"github.com/emicklei/go-restful/v3"
	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type CodeSet = service.StorageSet

func (a *API) ListReginTenantCodeSets(req *restful.Request, resp *restful.Response) {
	a.ListStorageSet(req, resp, service.StorageSetKindCodeset)
}

func (a *API) CreateRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindCodeset)
}

func (a *API) UpdateRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindCodeset)
}

func (a *API) GetRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	a.GetStorageSet(req, resp, service.StorageSetKindCodeset)
}

func (a *API) DeleteRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	a.DeleteStorageSet(req, resp, service.StorageSetKindCodeset)
}

type DataSet = service.StorageSet

func (a *API) ListRegionTenantDataSets(req *restful.Request, resp *restful.Response) {
	a.ListStorageSet(req, resp, service.StorageSetKindDataset)
}

func (a *API) CreateRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindDataset)
}

func (a *API) UpdateRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindDataset)
}

func (a *API) GetRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	a.GetStorageSet(req, resp, service.StorageSetKindDataset)
}

func (a *API) DeleteRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	a.DeleteStorageSet(req, resp, service.StorageSetKindDataset)
}

type ModelSet = service.StorageSet

func (a *API) ListRegionTenantModelSets(req *restful.Request, resp *restful.Response) {
	a.ListStorageSet(req, resp, service.StorageSetKindModelset)
}

func (a *API) CreateRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindModelset)
}

func (a *API) UpdateRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindModelset)
}

func (a *API) GetRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	a.GetStorageSet(req, resp, service.StorageSetKindModelset)
}

func (a *API) DeleteRegionTenantModelSet(req *restful.Request, resp *restful.Response) {
	a.DeleteStorageSet(req, resp, service.StorageSetKindModelset)
}

type Workspace = service.StorageSet

func (a *API) ListWorkspaces(req *restful.Request, resp *restful.Response) {
	a.ListStorageSet(req, resp, service.StorageSetKindWorkspace)
}

func (a *API) CreateWorkspace(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindWorkspace)
}

func (a *API) UpdateWorkspace(req *restful.Request, resp *restful.Response) {
	a.ApplyStorageSet(req, resp, service.StorageSetKindWorkspace)
}

func (a *API) GetWorkspace(req *restful.Request, resp *restful.Response) {
	a.GetStorageSet(req, resp, service.StorageSetKindWorkspace)
}

func (a *API) DeleteWorkspace(req *restful.Request, resp *restful.Response) {
	a.DeleteStorageSet(req, resp, service.StorageSetKindWorkspace)
}

func (a *API) ListStorageSet(req *restful.Request, resp *restful.Response, kind service.StorageSetKind) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	labelSelector := request.Query(req.Request, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}
	list, err := a.service.ListStorageSet(req.Request.Context(), region, tenant, kind,
		service.ListOptions{Selector: labelssel})
	if err != nil {
		response.Error(resp, err)
		return
	}
	paged := response.PageFromRequest(req.Request, list,
		func(item service.StorageSet) string { return item.Name },
		func(item service.StorageSet) time.Time { return item.UpdatedAt })
	response.OK(resp, paged)
}

func (a *API) GetStorageSet(req *restful.Request, resp *restful.Response, kind service.StorageSetKind) {
	region, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter(string(kind))
	ss := &service.StorageSet{}
	ss.Region, ss.Tenant, ss.Name, ss.Kind = region, tenant, name, kind
	if err := a.service.GetStorageSet(req.Request.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, ss)
}

func (a *API) DeleteStorageSet(req *restful.Request, resp *restful.Response, kind service.StorageSetKind) {
	region, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter(string(kind))
	ss := &service.StorageSet{}
	ss.Region, ss.Tenant, ss.Name, ss.Kind = region, tenant, name, kind
	if err := a.service.DeleteStorageSet(req.Request.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) ApplyStorageSet(req *restful.Request, resp *restful.Response, kind service.StorageSetKind) {
	region, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter(string(kind))
	ss := &service.StorageSet{}
	if err := ReadEntityWithValidateCtx(req, ss); err != nil {
		response.Error(resp, err)
		return
	}
	if name != "" && name != ss.Name {
		response.BadRequest(resp, fmt.Sprintf("name in path [%s] and body [%s] not match", name, ss.Name))
		return
	}
	if name != "" {
		ss.Name = name
	}
	ss.Region, ss.Tenant, ss.Kind = region, tenant, kind
	SetCreatorFromContext(req.Request.Context(), ss)
	if err := a.service.ApplyStorageSet(req.Request.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, ss)
}
