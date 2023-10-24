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

	"github.com/containers/image/v5/docker/reference"
	liboci "kubegems.io/library/oci"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
)

type TestImageAuthRequest struct {
	Image    string `json:"image"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *API) TestImageAuth(resp http.ResponseWriter, req *http.Request) {
	data := TestImageAuthRequest{}
	if err := request.Body(req, &data); err != nil {
		return
	}
	named, err := reference.ParseNormalizedNamed(data.Image)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	server := "https://" + reference.Domain(named)
	if err := liboci.Ping(req.Context(), server, liboci.WithAuth(data.Username, data.Password)); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, "ok")
}

func (a *API) routeTools() *route.Group {
	return route.NewGroup("/tools").Tag("Tools").AddRoutes(
		route.POST("/test-image-auth").Doc("test image auth").
			Parameters(
				route.BodyParameter("body", TestImageAuthRequest{}),
			).
			To(a.TestImageAuth).
			Response("ok"),
	)
}
