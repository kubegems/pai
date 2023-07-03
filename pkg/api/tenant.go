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

type Tenant = service.Tenant

func (a *API) ListTenants(resp http.ResponseWriter, req *http.Request) {
	tenants, err := a.service.ListTenants(req.Context())
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, SortBase(req, tenants))
}

func (a *API) CreateTenant(resp http.ResponseWriter, req *http.Request) {
	tenant := &Tenant{}
	if err := ReadEntityWithValidateCtx(req, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.CreateTenant(req.Context(), tenant); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenant)
}

func (a *API) UpdateTenant(resp http.ResponseWriter, req *http.Request) {
	tenantname := request.Path(req, "tenant", "")
	tenant := &Tenant{}
	if err := ReadEntityWithValidateCtx(req, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	tenant.Name = tenantname
	if err := a.service.UpdateTenant(req.Context(), tenant); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenant)
}

func (a *API) GetTenant(resp http.ResponseWriter, req *http.Request) {
	tenantname := request.Path(req, "tenant", "")
	tenant, err := a.service.GetTenant(req.Context(), tenantname)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenant)
}

func (a *API) DeleteTenant(resp http.ResponseWriter, req *http.Request) {
}
