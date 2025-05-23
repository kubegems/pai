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
)

type Queue = service.Queue

func (a *API) GetRegionQueue(resp http.ResponseWriter, req *http.Request) {
	region, name := api.Path(req, "region", ""), api.Path(req, "queue", "")
	queue, err := a.service.GetQueue(req.Context(), region, name)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, queue)
}

func (a *API) routeQueue() api.Group {
	return api.NewGroup("/queues").Tag("Region Queue").
		Route(
			api.GET("/{queue}").Doc("get queue").
				To(a.GetRegionQueue).
				Param(
					api.PathParam("queue", "queue name")).
				Response(Queue{}),
		)
}
