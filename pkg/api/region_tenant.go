package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
)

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
