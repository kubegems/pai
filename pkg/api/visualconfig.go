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
	"net/http"
	"strings"
	"time"

	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type (
	VisualConfig = service.VisualConfig
)

func (a *API) ListVisualConfig(resp http.ResponseWriter, req *http.Request) {
	a.VisualConfigFunc(resp, req, func(ctx context.Context, region, tenant, _ string) (any, error) {
		list, err := a.service.ListVisualConfig(ctx, region, tenant)
		if err != nil {
			return nil, err
		}
		options := request.GetListOptions(req)
		if options.Sort == "" {
			options.Sort = DefaultSort
		}
		pickfunc := func(t *VisualConfig) bool {
			return options.Search == "" || strings.Contains(t.GetName(), options.Search)
		}
		namefunc := func(t *VisualConfig) string { return t.GetName() }
		timefunc := func(t *VisualConfig) time.Time { return t.GetCreatedAt() }
		paged := response.PageFrom(
			list,
			options.Page,
			options.Size,
			pickfunc,
			response.SortByFunc(options.Sort, namefunc, timefunc))
		return paged, nil
	})
}

func (a *API) CreateVisualConfig(resp http.ResponseWriter, req *http.Request) {
	a.VisualConfigFunc(resp, req, func(ctx context.Context, region, tenant, _ string) (any, error) {
		vc := &VisualConfig{}
		if err := ReadEntityWithValidateCtx(req, vc); err != nil {
			return nil, err
		}
		SetCreatorFromContext(ctx, vc)
		if err := a.service.CreateVisualConfig(ctx, region, tenant, vc); err != nil {
			return nil, err
		}
		return vc, nil
	})
}

func (a *API) UpdateVisualConfig(resp http.ResponseWriter, req *http.Request) {
	a.VisualConfigFunc(resp, req, func(ctx context.Context, region, tenant, name string) (any, error) {
		vc := &VisualConfig{}
		if err := ReadEntityWithValidateCtx(req, vc); err != nil {
			return nil, err
		}
		SetCreatorFromContext(ctx, vc)
		if err := a.service.UpdateVisualConfig(ctx, region, tenant, vc); err != nil {
			return nil, err
		}
		return vc, nil
	})
}

func (a *API) DeleteVisualConfig(resp http.ResponseWriter, req *http.Request) {
	a.VisualConfigFunc(resp, req, func(ctx context.Context, region, tenant, name string) (any, error) {
		if err := a.service.DeleteVisualConfig(ctx, region, tenant, name); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

func (a *API) GetVisualConfig(resp http.ResponseWriter, req *http.Request) {
	a.VisualConfigFunc(resp, req, func(ctx context.Context, region, tenant, name string) (any, error) {
		vc, err := a.service.GetVisualConfig(ctx, region, tenant, name)
		// 前端有统一的statuscode处理机制，如果返回404，会引起错误的动作，和前端协商后，不返回错误的情况，而是返回空对象
		if err != nil {
			return nil, nil
		}
		return vc, nil
	})
}

func (a *API) VisualConfigFunc(resp http.ResponseWriter, req *http.Request,
	fn func(ctx context.Context, region, tenant, name string) (any, error),
) {
	ctx := req.Context()
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	name := request.Path(req, "name", "")
	val, err := fn(ctx, region, tenant, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, val)
}

func (a *API) routeVisualConfig() *route.Group {
	return route.NewGroup("/visualconfig").Tag("VisualConfig").
		AddRoutes(
			route.GET("").Doc("list visualconfig").
				To(a.ListVisualConfig).
				Parameters(pagesParams...).
				Response(VisualConfig{}),
			route.GET("/{name}").Doc("get visualconfig").
				To(a.GetVisualConfig).
				Response(VisualConfig{}),
			route.POST("").Doc("create visualconfig").
				To(a.CreateVisualConfig).
				Response(VisualConfig{}),
			route.PUT("/{name}").Doc("update visualconfig").
				To(a.UpdateVisualConfig).
				Response(VisualConfig{}),
			route.DELETE("/{name}").Doc("delete visualconfig").
				To(a.DeleteVisualConfig).
				Response(VisualConfig{}),
		)
}
