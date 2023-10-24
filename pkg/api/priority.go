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

	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Priority = service.Priority

func (a *API) ListPriority(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	prioritys, err := a.service.ListPriority(req.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, SortBase(req, prioritys))
}

func (a *API) CreateUpdatePriority(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "priority", "")
	priority := &Priority{}
	if err := ReadEntityWithValidateCtx(req, priority); err != nil {
		response.Error(resp, err)
		return
	}
	if name != "" {
		priority.Name = name
	}
	if err := a.service.ApplyPriority(req.Context(), region, priority); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, priority)
}

func (a *API) GetRegionPriority(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "priority", "")
	priority, err := a.service.GetPriority(req.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, priority)
}

func (a *API) DeleteRegionPriority(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "priority", "")
	if err := a.service.DeletePriority(req.Context(), region, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) routePriority() *route.Group {
	return route.NewGroup("/priority").Tag("Region Priority").
		AddRoutes(
			route.GET("").Doc("list region priority").
				To(a.ListPriority).
				Response([]Priority{}),
			route.POST("").Doc("create region priority").
				To(a.CreateUpdatePriority).
				Parameters(
					route.BodyParameter("body", Priority{}),
				).
				Response([]Priority{}),
			route.GET("/{priority}").Doc("get region priority").
				Parameters(
					route.PathParameter("priority", "priority name"),
				).
				To(a.GetRegionPriority).
				Response(Priority{}),
			route.PUT("/{priority}").Doc("update region priority").
				To(a.CreateUpdatePriority).
				Parameters(
					route.PathParameter("priority", "priority name"),
					route.BodyParameter("body", Priority{}),
				).
				Response(Priority{}),
			route.DELETE("/{priority}").Doc("delete region priority").
				To(a.DeleteRegionPriority).
				Parameters(
					route.PathParameter("priority", "priority name"),
				).
				Response(Priority{}),
		)
}
