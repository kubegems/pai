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
	"net/http"

	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
	route "xiaoshiai.cn/common/rest/api"
)

type Priority = service.Priority

func (a *API) ListPriority(resp http.ResponseWriter, req *http.Request) {
	region := api.Path(req, "region", "")
	prioritys, err := a.service.ListPriority(req.Context(), region)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, SortBase(req, prioritys))
}

func (a *API) CreateUpdatePriority(resp http.ResponseWriter, req *http.Request) {
	region, name := api.Path(req, "region", ""), api.Path(req, "priority", "")
	priority := &Priority{}
	if err := ReadEntityWithValidateCtx(req, priority); err != nil {
		api.Error(resp, err)
		return
	}
	if name != "" {
		priority.Name = name
	}
	if err := a.service.ApplyPriority(req.Context(), region, priority); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, priority)
}

func (a *API) GetRegionPriority(resp http.ResponseWriter, req *http.Request) {
	region, name := api.Path(req, "region", ""), api.Path(req, "priority", "")
	priority, err := a.service.GetPriority(req.Context(), region, name)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, priority)
}

func (a *API) DeleteRegionPriority(resp http.ResponseWriter, req *http.Request) {
	region, name := api.Path(req, "region", ""), api.Path(req, "priority", "")
	if err := a.service.DeletePriority(req.Context(), region, name); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, "ok")
}

func (a *API) routePriority() api.Group {
	return route.NewGroup("/priority").Tag("Region Priority").
		Route(
			route.GET("").Doc("list region priority").
				To(a.ListPriority).
				Response([]Priority{}),
			route.POST("").Doc("create region priority").
				To(a.CreateUpdatePriority).
				Param(
					route.BodyParam("body", Priority{}),
				).
				Response([]Priority{}),
			route.GET("/{priority}").Doc("get region priority").
				Param(
					route.PathParam("priority", "priority name"),
				).
				To(a.GetRegionPriority).
				Response(Priority{}),
			route.PUT("/{priority}").Doc("update region priority").
				To(a.CreateUpdatePriority).
				Param(
					route.PathParam("priority", "priority name"),
					route.BodyParam("body", Priority{}),
				).
				Response(Priority{}),
			route.DELETE("/{priority}").Doc("delete region priority").
				To(a.DeleteRegionPriority).
				Param(
					route.PathParam("priority", "priority name"),
				).
				Response(Priority{}),
		)
}
