package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/service"
)

type (
	Region           = service.Region
	RegionWithDetail = service.RegionWithDetail
)

func (a *API) ListRegions(req *restful.Request, resp *restful.Response) {
	regions, err := a.service.ListRegions(req.Request.Context())
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, regions)
}

func (a *API) CreateRegion(req *restful.Request, resp *restful.Response) {
	region := &Region{}
	if err := ReadEntityWithValidate(req, region); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), region)
	if err := a.service.CreateRegion(req.Request.Context(), region); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, region)
}

func (a *API) GetRegion(req *restful.Request, resp *restful.Response) {
	name := req.PathParameter("region")
	region, err := a.service.GetRegionWithDetails(req.Request.Context(), name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, region)
}

type RegionStatus = paiv1beta1.Tenant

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
