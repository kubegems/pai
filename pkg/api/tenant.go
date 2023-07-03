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
