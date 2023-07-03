package api

import (
	"net/http"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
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

type RegionStatus = paiv1beta1.Tenant

func (a *API) GetRegionTenantStatus(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	ctx := req.Context()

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
