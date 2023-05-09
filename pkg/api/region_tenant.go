package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type RegionTenant = service.RegionTenant

func (a *API) ListRegionTenants(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	tenants, err := a.service.ListRegionTenants(req.Request.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, tenants)
}

func (a *API) CreateRegionTenant(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	if err := a.service.EnableRegionForTenant(req.Request.Context(), region, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) DeleteRegionTenant(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	if err := a.service.DisableRegionForTenant(req.Request.Context(), region, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

type RegionStatus struct {
	service.RegionTenant
}

func (a *API) GetRegionTenantStatus(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	ctx := req.Request.Context()

	if err := a.service.CheckSync(ctx, region, tenant); err != nil {
		response.Error(resp, err)
		return
	}
	status, err := a.service.GetRegionTenant(ctx, region, tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, status)
}
