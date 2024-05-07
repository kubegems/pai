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
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/labels"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

// SystemTenant is the system tenant for share global resources
const SystemTenantName = "default"

type StorageSet = service.StorageSet

// storageset is tenant related, when shared, it will become region related
// so storageset's "name" is not unique, it's unique in tenant
// make sure the name is unique before share.

func (a *API) ListPublicStorageSet(resp http.ResponseWriter, req *http.Request) {
	tenant := request.Query(req, "tenant", "")
	a.listStorageSet(resp, req, tenant, true)
}

func (a *API) GetPublicStorageSet(resp http.ResponseWriter, req *http.Request) {
	region, fullname := request.Path(req, "region", ""), request.Path(req, "name", "")
	_, _ = region, fullname
	ss := &service.StorageSet{FullName: fullname}
	if err := a.service.GetStorageSet(req.Context(), ss, service.GetStorageSetOptions{}); err != nil {
		response.Error(resp, err)
		return
	}
	if !ss.Public {
		response.Error(resp, fmt.Errorf("not found"))
		return
	}
	response.OK(resp, ss)
}

func (a *API) ListStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.listStorageSet(resp, req, request.Path(req, "tenant", ""), false)
}

func (a *API) listStorageSet(resp http.ResponseWriter, req *http.Request, tenant string, shared bool) {
	region := request.Path(req, "region", "")
	source := request.Query(req, "source", "")

	raw_kind := strings.TrimSuffix(request.Path(req, "kind", ""), "s")
	kind := service.StorageSetKind(raw_kind)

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
			WithStatistics: tenant != "", // show usage info for tenant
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

func (a *API) ApplyStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) error {
		SetCreatorFromContext(req.Context(), ss)
		if err := a.service.ApplyStorageSet(ctx, ss, req.Method); err != nil {
			return err
		}
		response.OK(resp, ss)
		return nil
	})
}

func (a *API) GetStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) error {
		if err := a.service.GetStorageSet(ctx, ss, service.GetStorageSetOptions{WithS3Credential: true}); err != nil {
			return err
		}
		response.OK(resp, ss)
		return nil
	})
}

func (a *API) DeleteStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) error {
		if err := a.service.DeleteStorageSet(ctx, ss); err != nil {
			return err
		}
		response.OK(resp, "ok")
		return nil
	})
}

func (a *API) onStorageSet(resp http.ResponseWriter, req *http.Request,
	callback func(ctx context.Context, ss *service.StorageSet) error,
) {
	raw_kind := strings.TrimSuffix(request.Path(req, "kind", ""), "s")
	kind := service.StorageSetKind(raw_kind)
	region, tenant, name := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "name", "")

	// if name contains a '/' , front pass it in base64 encoding
	namebytes, _ := base64.StdEncoding.DecodeString(name)
	if len(namebytes) != 0 {
		name = string(namebytes)
	}

	ss := &service.StorageSet{}
	if req.Method == http.MethodPost || req.Method == http.MethodPut {
		if err := ReadEntityWithValidateCtx(req, ss); err != nil {
			response.Error(resp, err)
			return
		}
		if name != "" && name != ss.Name {
			response.BadRequest(resp, fmt.Sprintf("name in path [%s] and body [%s] not match", name, ss.Name))
			return
		}
	}
	if name != "" {
		ss.Name = name
	}
	// check storage set name
	// if !validateStoragesetName(ss.Name) {
	// 	response.BadRequest(resp, fmt.Sprintf("invalid name %s", ss.Name))
	// 	return
	// }
	ss.Region, ss.Tenant, ss.Kind = region, tenant, kind

	if err := callback(req.Context(), ss); err != nil {
		response.Error(resp, err)
		return
	}
}

var storagesetRegexp = regexp.MustCompile(`^[A-z0-9]([A-z0-9/\-_]*[A-z0-9])?$`)

func validateStoragesetName(name string) bool {
	return storagesetRegexp.MatchString(name)
}

func (a *API) routesRegionStoragesets() *route.Group {
	return route.NewGroup("/{kind}").Tag("Region Storageset").Parameters(
		route.PathParameter("kind", "storageset kind").
			In("datasets", "modelsets", "codesets", "outputs", "wokspaces"),
	).
		AddRoutes(
			route.GET("").Doc("list storageset").To(a.ListPublicStorageSet).
				Parameters(pagesParams...).
				Parameters(
					route.QueryParameter("source", "filter by source").Optional(),
					route.QueryParameter("tenant", "filter by tenant").Optional(),
					route.QueryParameter("creator", "filter by creator").Optional(),
					route.QueryParameter("exclude-sources", "filter out sources, eg. =a,b,c").Optional(),
				).
				Response([]StorageSet{}),
			route.GET("/{name}*").Doc("get storageset").
				To(a.GetPublicStorageSet).
				Response(StorageSet{}).
				Parameters(
					route.PathParameter("dataset", "dataset name"),
				),
		)
}

// nolint: funlen
func (a *API) routesStoragesets() *route.Group {
	return route.NewGroup("/{kind}").Tag("Tenant Storageset").
		Parameters(
			route.PathParameter("kind", "storageset kind").
				In("datasets", "modelsets", "codesets", "outputs", "wokspaces"),
		).
		AddRoutes(
			route.GET("").Doc("list codesets").
				To(a.ListStorageSet).
				Parameters(pagesParams...).
				Parameters(
					route.QueryParameter("search", "search codeset by name").Optional(),
				).
				Response([]StorageSet{}),
			route.GET("/{name}").Doc("get codeset").
				To(a.GetStorageSet).
				Parameters(
					route.PathParameter("codeset", "codeset name")).
				Response(StorageSet{}),
			route.POST("").Doc("create codeset").
				To(a.ApplyStorageSet).
				Parameters(
					route.BodyParameter("codeset", StorageSet{})).
				Response(StorageSet{}),
			route.PUT("/{name}").Doc("update codeset").
				To(a.ApplyStorageSet).
				Parameters(
					route.PathParameter("codeset", "codeset name"),
					route.BodyParameter("codeset", StorageSet{})).
				Response(StorageSet{}),
			route.DELETE("/{name}").Doc("delete codeset").
				To(a.DeleteStorageSet).
				Parameters(
					route.PathParameter("codeset", "codeset name")),
		).
		AddRoutes(
			route.GET("/{name}/object").Doc("get storageset objects").
				To(a.ListStorageSetObjects).
				Parameters(
					route.QueryParameter("readonly", "operation permission").In(true, false),
					route.QueryParameter("prefix", "list objects prefix").Optional(),
				).
				Response([]service.StorageSetObject{}),
			route.GET("/{name}/object/{object}*").Doc("preview storageset object").
				To(a.PreviewStorageSetObject).
				Parameters(route.QueryParameter("readonly", "operation permission").In(true, false)),

			route.GET("/{name}/download-object/{object}*").Doc("download storageset object").
				To(a.DownloadStorageSetObject).
				Parameters(route.QueryParameter("readonly", "operation permission").In(true, false)),

			route.PUT("/{name}/object").Doc("put storageset object").
				To(a.PutStorageSetObject).
				Parameters(route.QueryParameter("readonly", "operation permission").In(true, false)),
			route.DELETE("/{name}/object").Doc("delete storageset objects").
				To(a.DeleteStorageSetObject).
				Parameters(
					route.QueryParameter("readonly", "operation permission").In(true, false),
					route.QueryParameter("path", "object path"),
					route.QueryParameter("recursive", "recursive delete").In(true, false),
				),
			route.GET("/{name}/usage").Doc("get storageset usage").
				To(a.ListStorageSetUsageInfo).
				Response(service.UsageInfo{}),
			route.POST("/{name}/data-manager").Doc("update manage data cache").
				To(a.UpdateDataManager).
				Parameters(route.BodyParameter("action", service.DataManagerAction{})),
			route.GET("/{name}/data-manager").Doc("get manage data cache").
				To(a.GetDataManager).
				Response(service.DataManagerAction{}),
		)
}
