package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Tenant = service.Tenant

func (a *API) ListTenants(req *restful.Request, resp *restful.Response) {
	tenants, err := a.service.ListTenants(req.Request.Context())
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenants)
}

func (a *API) CreateTenant(req *restful.Request, resp *restful.Response) {
	tenant := &Tenant{}
	if err := ReadEntityWithValidateCtx(req, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.CreateTenant(req.Request.Context(), *tenant); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenant)
}

func (a *API) UpdateTenant(req *restful.Request, resp *restful.Response) {
	tenantname := req.PathParameter("tenant")
	tenant := &Tenant{}
	if err := ReadEntityWithValidateCtx(req, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	tenant.Name = tenantname
	if err := a.service.UpdateTenant(req.Request.Context(), *tenant); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenant)
}

func (a *API) GetTenant(req *restful.Request, resp *restful.Response) {
	tenantname := req.PathParameter("tenant")
	tenant, err := a.service.GetTenant(req.Request.Context(), tenantname)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenant)
}

func (a *API) DeleteTenant(req *restful.Request, resp *restful.Response) {
}
