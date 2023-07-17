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

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type (
	Region           = service.Region
	RegionWithDetail = service.RegionWithDetail
)

func (a *API) ListRegions(w http.ResponseWriter, r *http.Request) {
	regions, err := a.service.ListRegions(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, SortBase(r, regions))
}

func (a *API) CreateRegion(resp http.ResponseWriter, req *http.Request) {
	region := &Region{}
	if err := ReadEntityWithValidateCtx(req, region); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Context(), region)
	if err := a.service.CreateRegion(req.Context(), region); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, region)
}

func (a *API) GetRegion(resp http.ResponseWriter, req *http.Request) {
	name := request.Path(req, "region", "")
	region, err := a.service.GetRegionWithDetails(req.Context(), name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, region)
}

func (a *API) RemoveRegion(resp http.ResponseWriter, req *http.Request) {
	name := request.Path(req, "region", "")
	if err := a.service.RemoveRegion(req.Context(), name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

type RegionStatus struct {
	Enabled bool `json:"enabled"`
}

func (a *API) GetRegionTenantStatus(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	enabled, err := a.service.CheckEnabled(req.Context(), region, tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, RegionStatus{Enabled: enabled})
}

func (a *API) LabelRegionNode(resp http.ResponseWriter, req *http.Request) {
	region, node := request.Path(req, "region", ""), request.Path(req, "node", "")

	labels := map[string]string{}
	if err := request.Body(req, labels); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.LabelNode(req.Context(), region, node, labels); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
