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

func (a *API) ListRegionTenants(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenants, err := a.service.ListRegionTenants(req.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, SortBase(req, tenants))
}

func (a *API) GetRegionTenant(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	rt, err := a.service.GetRegionTenant(req.Context(), region, tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, rt)
}

func (a *API) CreateRegionTenant(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	rt := &service.RegionTenant{Region: region}
	if err := request.Body(req, rt); err != nil {
		response.Error(resp, err)
		return
	}
	if rt.Name == "" {
		response.BadRequest(resp, "name cannot be empty")
		return
	}
	SetCreatorFromContext(req.Context(), rt)
	if err := a.service.CreateRegionTenant(req.Context(), rt); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, rt)
}

func (a *API) UpdateRegionTenant(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	rt := &service.RegionTenant{Region: region, Base: service.Base{Name: tenant}}
	if err := request.Body(req, rt); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.UpdateRegionTenant(req.Context(), rt); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, rt)
}

func (a *API) DeleteRegionTenant(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	if err := a.service.DeleteRegionTenant(req.Context(), region, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) routesTenants() *route.Group {
	return route.NewGroup("/tenants").Tag("Tenants").
		AddRoutes(
			route.GET("").Doc("list tenants").
				To(a.ListTenants).
				Response([]Tenant{}).
				Parameters(pagesParams...),
			route.POST("").Doc("create tenant").
				To(a.CreateTenant).
				Parameters(
					route.BodyParameter("tenant", Tenant{})).
				Response(Tenant{}),
			route.GET("/{tenant}").Doc("get tenant").
				To(a.GetTenant).
				Parameters(
					route.PathParameter("tenant", "tenant name")).
				Response(Tenant{}),
			route.PUT("/{tenant}").Doc("update tenant").
				To(a.UpdateTenant).
				Parameters(
					route.PathParameter("tenant", "tenant name"),
					route.BodyParameter("tenant", Tenant{})).
				Response(Tenant{}),
			route.DELETE("/{tenant}").Doc("delete tenant").
				To(a.DeleteTenant).
				Parameters(
					route.PathParameter("tenant", "tenant name")),
		)
}

func (a *API) routeRegionTenant() *route.Group {
	return route.NewGroup("/tenants").Tag("Region Tenant").
		AddRoutes(
			route.GET("").Doc("list tenants").
				To(a.ListRegionTenants).
				Response([]RegionTenant{}),
			route.POST("").Doc("create tenant").
				To(a.CreateRegionTenant).
				Parameters(
					route.BodyParameter("tenant", RegionTenant{})).
				Response(RegionTenant{}),
			route.GET("/{tenant}").Doc("get tenant").
				To(a.GetRegionTenant).
				Response(RegionTenant{}).
				Parameters(
					route.PathParameter("tenant", "tenant name")).
				Response(RegionTenant{}),
			route.PUT("/{tenant}").Doc("update tenant").
				To(a.UpdateRegionTenant).
				Parameters(
					route.PathParameter("tenant", "tenant name"),
					route.BodyParameter("tenant", RegionTenant{})).
				Response(RegionTenant{}),
			route.DELETE("/{tenant}").Doc("delete tenant").
				To(a.DeleteRegionTenant).
				Parameters(
					route.PathParameter("tenant", "tenant name")),
		)
}
