// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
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

func (a *API) CreateCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) UpdateCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) GetCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindCodeset)
}

func (a *API) DeleteCodeSet(resp http.ResponseWriter, req *http.Request) {
	a.DeleteStorageSet(resp, req, service.StorageSetKindCodeset)
}

type DataSet = service.StorageSet

func (a *API) ListPublicDataSets(resp http.ResponseWriter, req *http.Request) {
	a.ListPublicStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) GetPublicDataSet(resp http.ResponseWriter, req *http.Request) {
	a.GetPublicStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) ListDataSets(resp http.ResponseWriter, req *http.Request) {
	a.ListStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) CreateDataSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) UpdateDataSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) GetRegionDataSet(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) ReCacheDataSet(resp http.ResponseWriter, req *http.Request) {
	a.ReCacheStorageSet(resp, req, service.StorageSetKindDataset)
}

func (a *API) DeleteDataSet(resp http.ResponseWriter, req *http.Request) {
	a.DeleteStorageSet(resp, req, service.StorageSetKindDataset)
}

type ModelSet = service.StorageSet

func (a *API) ListPublicModelSets(resp http.ResponseWriter, req *http.Request) {
	a.ListPublicStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) GetPublicModelSet(resp http.ResponseWriter, req *http.Request) {
	a.GetPublicStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) ListModelSets(resp http.ResponseWriter, req *http.Request) {
	a.ListStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) CreateModelSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) UpdateModelSet(resp http.ResponseWriter, req *http.Request) {
	a.ApplyStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) GetModelSet(resp http.ResponseWriter, req *http.Request) {
	a.GetStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) ReCacheModelSet(resp http.ResponseWriter, req *http.Request) {
	a.ReCacheStorageSet(resp, req, service.StorageSetKindModelset)
}

func (a *API) DeleteModelSet(resp http.ResponseWriter, req *http.Request) {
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
	tenant := request.Query(req, "tenant", "")
	a.listStorageSet(resp, req, tenant, true, kind)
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
	a.listStorageSet(resp, req, request.Path(req, "tenant", ""), false, kind)
}

func (a *API) listStorageSet(resp http.ResponseWriter, req *http.Request,
	tenant string, shared bool, kind service.StorageSetKind,
) {
	region := request.Path(req, "region", "")
	source := request.Query(req, "source", "")
	excludeSources := request.Query(req, "exclude-sources", []string{})
	labelSelector := request.Query(req, "label-selector", labels.Everything().String())
	creator := request.Query(req, "creator", "")
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}
	list, err := a.service.ListStorageSet(req.Context(), region, kind,
		service.ListOptions{
			Selector:       labelssel,
			Shared:         shared,
			ExcludeSources: excludeSources,
			Source:         source,
			Tenant:         tenant,
		})
	if err != nil {
		response.Error(resp, err)
		return
	}
	listopts := request.GetListOptions(req)
	namefunc, timefunc := func(item service.StorageSet) string { return item.Name },
		func(item service.StorageSet) time.Time { return item.UpdatedAt }
	pickfunc := func(item service.StorageSet) bool {
		if creator != "" && item.Creator != creator {
			return false
		}
		return listopts.Search == "" || strings.Contains(item.Name, listopts.Search)
	}
	paged := response.PageFrom(list, listopts.Page, listopts.Size,
		pickfunc,
		response.SortByFunc(listopts.Sort, namefunc, timefunc))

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

func (a *API) ReCacheStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region, tenant, name := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, string(kind), "")
	ss := &service.StorageSet{}
	ss.Region, ss.Tenant, ss.Name, ss.Kind = region, tenant, name, kind
	if err := a.service.RefreshStorageSetDownloaders(req.Context(), region, tenant, name, string(kind)); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) ApplyStorageSetDownloader(resp http.ResponseWriter, req *http.Request) {
	kind := service.StorageSetKind(request.Path(req, "kind", ""))
	region, tenant, ssname := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "name", "")
	pushmodelx := &paiv1beta1.StorageDownloader{}
	if err := request.Body(req, pushmodelx); err != nil {
		response.Error(resp, err)
		return
	}
	if downloaderName := request.Path(req, "job", ""); downloaderName != "" {
		pushmodelx.Name = downloaderName
	}
	if pushmodelx.Name == "" {
		response.BadRequest(resp, "name is required")
		return
	}
	if pushmodelx.Kind == "" {
		response.BadRequest(resp, "kind is required")
		return
	}
	if err := a.service.ApplyStorageSetDownloader(req.Context(), region, tenant, service.Downloader{
		StorageDownloader: *pushmodelx,
		StorageSetName:    ssname,
		StorageSetKind:    kind,
	}); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) DeleteStorageSetDownloader(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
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
	// check storage set name
	if !validateStoragesetName(ss.Name) {
		response.BadRequest(resp, fmt.Sprintf("invalid name %s", ss.Name))
		return
	}
	ss.Region, ss.Tenant, ss.Kind = region, tenant, kind
	SetCreatorFromContext(req.Context(), ss)
	if err := a.service.ApplyStorageSet(req.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, ss)
}

var storagesetRegexp = regexp.MustCompile(`^[A-z0-9]([A-z0-9/\-_]*[A-z0-9])?$`)

func validateStoragesetName(name string) bool {
	return storagesetRegexp.MatchString(name)
}
