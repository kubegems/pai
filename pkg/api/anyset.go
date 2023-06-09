package api

import (
	"fmt"
	"net/http"
	"time"

	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type CodeSet = service.StorageSet

func (a *API) ListPublicCodeSets(resp http.ResponseWriter, req *http.Request) {
	a.ListPublicStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) GetPublicCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.GetPublicStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) ListReginTenantCodeSets(resp http.ResponseWriter, req *http.Request) {
	a.ListStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) CreateRegionTenantCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) UpdateRegionTenantCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) GetRegionTenantCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) DeleteRegionTenantCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.DeleteStorageSet(resp, req, service.StorageSetKindCodeset)
}

type DataSet = service.StorageSet

func (a *API) ListPublicDataSets(resp http.ResponseWriter, req *http.Request) {
	a.ListPublicStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) GetPublicDataSet(resp http.ResponseWriter, req *http.Request) {
	a.GetPublicStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) ListRegionTenantDataSets(resp http.ResponseWriter, req *http.Request) {
	a.ListStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) CreateRegionTenantDataSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) UpdateRegionTenantDataSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) GetRegionTenantDataSet(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) DeleteRegionTenantDataSet(resp http.ResponseWriter, req *http.Request) {
	a.DeleteStorageSet(resp, req, service.StorageSetKindDataset)
}

type ModelSet = service.StorageSet

func (a *API) ListPublicModelSets(resp http.ResponseWriter, req *http.Request) {
	a.ListPublicStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) GetPublicModelSet(resp http.ResponseWriter, req *http.Request) {
	a.GetPublicStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) ListRegionTenantModelSets(resp http.ResponseWriter, req *http.Request) {
	a.ListStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) CreateRegionTenantModelSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) UpdateRegionTenantModelSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) GetRegionTenantModelSet(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) DeleteRegionTenantModelSet(resp http.ResponseWriter, req *http.Request) {
	a.DeleteStorageSet(resp, req, service.StorageSetKindModelset)
}

type Workspace = service.StorageSet

func (a *API) ListWorkspaces(resp http.ResponseWriter, req *http.Request) {
	a.ListStorageSet(resp, req, service.StorageSetKindWorkspace)
}

func (a *API) CreateWorkspace(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindWorkspace)
}

func (a *API) UpdateWorkspace(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindWorkspace)
}

func (a *API) GetWorkspace(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindWorkspace)
}

func (a *API) DeleteWorkspace(resp http.ResponseWriter, req *http.Request) {
	a.DeleteStorageSet(resp, req, service.StorageSetKindWorkspace)
}

type Output = service.StorageSet

func (a *API) ListOutputs(resp http.ResponseWriter, req *http.Request) {
	a.ListStorageSet(resp, req, service.StorageSetKindOutput)
}

func (a *API) CreateOutput(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindOutput)
}

func (a *API) UpdateOutput(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindOutput)
}

func (a *API) GetOutput(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindOutput)
}

func (a *API) DeleteOutput(resp http.ResponseWriter, req *http.Request) {
	a.DeleteStorageSet(resp, req, service.StorageSetKindOutput)
}

// storageset is tenant related, when shared, it will become region related
// so storageset's "name" is not unique, it's unique in tenant
// make sure the name is unique before share.

func (a *API) ListPublicStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region := request.Path(req, "region", "")
	labelSelector := request.Query(req, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}
	list, err := a.service.ListStorageSet(req.Context(), region, "", kind,
		service.ListOptions{Selector: labelssel, Shared: true})
	if err != nil {
		response.Error(resp, err)
		return
	}
	paged := response.PageFromRequest(req, list,
		func(item service.StorageSet) string { return item.Name },
		func(item service.StorageSet) time.Time { return item.UpdatedAt })
	response.OK(resp, paged)
}

func (a *API) GetPublicStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region, fullname := request.Path(req, "region", ""), request.Path(req, string(kind), "")
	_, _ = region, fullname
	ss := &service.StorageSet{FullName: fullname}
	if err := a.service.GetStorageSet(req.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, ss)
}

func (a *API) ListStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	labelSelector := request.Query(req, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}
	list, err := a.service.ListStorageSet(req.Context(), region, tenant, kind,
		service.ListOptions{Selector: labelssel})
	if err != nil {
		response.Error(resp, err)
		return
	}
	paged := response.PageFromRequest(req, list,
		func(item service.StorageSet) string { return item.Name },
		func(item service.StorageSet) time.Time { return item.UpdatedAt })
	response.OK(resp, paged)
}

func (a *API) GetStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region, tenant, name := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, string(kind), "")

	ss := &service.StorageSet{}
	ss.Region, ss.Tenant, ss.Name, ss.Kind = region, tenant, name, kind
	if err := a.service.GetStorageSet(req.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, ss)
}

func (a *API) DeleteStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region, tenant, name := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, string(kind), "")

	ss := &service.StorageSet{}
	ss.Region, ss.Tenant, ss.Name, ss.Kind = region, tenant, name, kind
	if err := a.service.DeleteStorageSet(req.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) ApplyStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region, tenant, name := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, string(kind), "")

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
	SetCreatorFromContext(req.Context(), ss)
	if err := a.service.ApplyStorageSet(req.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, ss)
}
