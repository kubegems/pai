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

type Queue = service.Queue

func (a *API) GetRegionQueue(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "queue", "")
	queue, err := a.service.GetQueue(req.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, queue)
}

func (a *API) routeQueue() *route.Group {
	return route.NewGroup("/queues").Tag("Region Queue").
		AddRoutes(
			route.GET("/{queue}").Doc("get queue").
				To(a.GetRegionQueue).
				Parameters(
					route.PathParameter("queue", "queue name")).
				Response(Queue{}),
		)
}
