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
	"strings"
	"time"
	"unicode/utf8"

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
	a.listStorageSet(resp, req, ListStorageSetOption{
		Tenant:   request.Query(req, "tenant", ""),
		Shared:   true,
		IsSystem: false, // if IsSystem=true, it only system shared storagesets
	})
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
	a.listStorageSet(resp, req, ListStorageSetOption{
		Tenant:   request.Path(req, "tenant", ""),
		Shared:   request.Query(req, "shared", false),
		IsSystem: request.Query(req, "is-system", false),
	})
}

type ListStorageSetOption struct {
	Tenant   string
	IsSystem bool
	Shared   bool
}

func (a *API) listStorageSet(resp http.ResponseWriter, req *http.Request, options ListStorageSetOption) {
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
			Shared:         options.Shared,
			ExcludeSources: excludeSources,
			Source:         source,
			IsSystem:       options.IsSystem,
			Tenant:         options.Tenant,
			WithStatistics: options.Tenant != "", // show usage info for tenant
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
		return listopts.Search == "" || strings.Contains(strings.ToLower(item.Name), strings.ToLower(listopts.Search))
	}
	paged := response.PageFrom(list, listopts.Page, listopts.Size,
		pickfunc,
		response.SortByFunc(listopts.Sort, namefunc, timefunc))

	response.OK(resp, paged)
}

func (a *API) CreateStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		newss := &service.StorageSet{}
		if err := ReadEntityWithValidateCtx(req, newss); err != nil {
			return nil, err
		}
		SetCreatorFromContext(req.Context(), newss)
		if ss.Name != "" && ss.Name != newss.Name {
			return nil, fmt.Errorf("name in path [%s] and body [%s] not match", ss.Name, newss.Name)
		}
		if err := a.service.CreateStorageSet(ctx, newss); err != nil {
			return nil, err
		}
		return newss, nil
	})
}

func (a *API) UpdateStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		newss := &service.StorageSet{}
		if err := ReadEntityWithValidateCtx(req, newss); err != nil {
			return nil, err
		}
		SetCreatorFromContext(req.Context(), newss)
		if ss.Name != "" && ss.Name != newss.Name {
			return nil, fmt.Errorf("name in path [%s] and body [%s] not match", ss.Name, newss.Name)
		}
		if err := a.service.UpdateStorageSet(ctx, newss); err != nil {
			return nil, err
		}
		return newss, nil
	})
}

func (a *API) GetStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		if err := a.service.GetStorageSet(ctx, ss, service.GetStorageSetOptions{WithS3Credential: true}); err != nil {
			return nil, err
		}
		return ss, nil
	})
}

func (a *API) DeleteStorageSet(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		if err := a.service.DeleteStorageSet(ctx, ss); err != nil {
			return nil, err
		}
		return "ok", nil
	})
}

func (a *API) onStorageSet(resp http.ResponseWriter, req *http.Request,
	callback func(ctx context.Context, ss *service.StorageSet) (any, error),
) {
	raw_kind := strings.TrimSuffix(request.Path(req, "kind", ""), "s")
	kind := service.StorageSetKind(raw_kind)
	region, tenant, name := request.Path(req, "region", ""),
		request.Path(req, "tenant", AdminTenantName), request.Path(req, "name", "")

	// if name contains a '/' , front pass it in base64 encoding
	if b64dec, err := base64.StdEncoding.DecodeString(name); err == nil && utf8.Valid(b64dec) {
		name = string(b64dec)
	}
	ss := &service.StorageSet{}
	ss.Name, ss.Region, ss.Tenant, ss.Kind = name, region, tenant, kind
	data, err := callback(req.Context(), ss)
	if err != nil {
		response.Error(resp, err)
		return
	}
	if data != nil {
		response.OK(resp, data)
	}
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
				In("datasets", "modelsets", "codesets", "outputs", "wokspaces", "conda"),
		).
		AddRoutes(
			route.GET("").Doc("list storageset").
				To(a.ListStorageSet).
				Parameters(pagesParams...).
				Parameters(
					route.QueryParameter("search", "search storageset by name").Optional(),
					route.QueryParameter("shared", "list shared storageset").In(true, false),
					route.QueryParameter("is-system", "list system storageset").In(true, false),
				).
				Response([]StorageSet{}),
			route.GET("/{name}").Doc("get storageset").
				To(a.GetStorageSet).
				Parameters(
					route.PathParameter("storageset", "storageset name")).
				Response(StorageSet{}),
			route.POST("").Doc("create storageset").
				To(a.CreateStorageSet).
				Parameters(
					route.BodyParameter("storageset", StorageSet{})).
				Response(StorageSet{}),
			route.PUT("/{name}").Doc("update storageset").
				To(a.UpdateStorageSet).
				Parameters(
					route.PathParameter("storageset", "codeset name"),
					route.BodyParameter("storageset", StorageSet{})).
				Response(StorageSet{}),
			route.DELETE("/{name}").Doc("delete storageset").
				To(a.DeleteStorageSet).
				Parameters(
					route.PathParameter("storageset", "storageset name")),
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
				Parameters(
					route.QueryParameter("readonly", "operation permission").In(true, false),
				),

			route.GET("/{name}/object-preview/{object}*").Doc("get part storageset object").
				To(a.GetPartStorageSetObject).
				Parameters(
					route.QueryParameter("readonly", "operation permission").In(true, false),
				),

			route.GET("/{name}/download-object/{object}*").Doc("download storageset object").
				To(a.DownloadStorageSetObject).
				Parameters(route.QueryParameter("readonly", "operation permission").In(true, false)),

			route.POST("/{name}/object/move").Doc("move storageset object to another storageset").
				To(a.MoveStorageSetObject).
				Parameters(route.BodyParameter("body", service.MoveObjectInfo{})),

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
